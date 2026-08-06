<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { api } from '../lib/api.js'
import { routeClick } from '../state/router.js'
import { session } from '../state/session.js'

const WIDTH = 1100
const HEIGHT = 680
const CENTER = { x: WIDTH / 2, y: HEIGHT / 2 }
const ARTIFACT_GLYPHS = ['ꕤ', 'ꕥ', '𖧷', '᯽', '𖤓']
const SATELLITE_GLYPHS = ['○', '●', '˖', '⊹']

const loading = ref(true)
const error = ref('')
const nodes = ref([])
const edges = ref([])
const selectedID = ref('')
const hoveredID = ref('')
const popupAnchor = ref(null)
const clock = ref(0)
const transform = ref({ x: 0, y: 0 })
const dragging = ref(false)
const dashboardOpen = ref(false)
const dashboardNodeID = ref('')
const dashboardSearch = ref('')
const dashboardEdges = ref([])
const dashboardSaving = ref(false)
const dashboardMessage = ref('')
const dashboardForm = reactive({ label: '', description: '', date: '', comment: '', show_immediate_associations: true })
let dragOrigin = null
let animationFrame = 0
let lastFrame = 0

function hash(value) {
  let out = 2166136261
  for (const char of String(value || '')) {
    out ^= char.codePointAt(0)
    out = Math.imul(out, 16777619)
  }
  return Math.abs(out >>> 0)
}
function radiusFor(node) {
  if (node.kind === 'flowerpress') return 29
  if (node.kind === 'article' || node.kind === 'collection') return 13
  if (node.kind === 'exhibition') return 14
  if (node.kind === 'artifact') return 22
  if (node.host_id) return 11
  if (node.kind === 'group') return 10
  return 7
}
function layoutMain(inputNodes, inputEdges) {
  const main = inputNodes.filter((node) => node.kind !== 'artifact' && !node.host_id)
  const map = new Map(main.map((node) => [node.id, node]))
  const adjacency = new Map(main.map((node) => [node.id, []]))
  for (const edge of inputEdges.filter((item) => item.visible !== false)) {
    if (!map.has(edge.source) || !map.has(edge.target)) continue
    adjacency.get(edge.source).push(edge.target)
    adjacency.get(edge.target).push(edge.source)
  }
  const levels = new Map([['flowerpress', 0]])
  const queue = ['flowerpress']
  while (queue.length) {
    const current = queue.shift()
    for (const target of adjacency.get(current) || []) {
      if (levels.has(target)) continue
      levels.set(target, levels.get(current) + 1)
      queue.push(target)
    }
  }
  const byLevel = new Map()
  for (const node of main) {
    const level = node.id === 'flowerpress' ? 0 : (levels.get(node.id) || 3)
    if (!byLevel.has(level)) byLevel.set(level, [])
    byLevel.get(level).push(node)
  }
  const positions = new Map([['flowerpress', { x: CENTER.x, y: CENTER.y }]])
  for (const [level, group] of [...byLevel.entries()].sort((a, b) => a[0] - b[0])) {
    if (!level) continue
    group.sort((a, b) => hash(a.id) - hash(b.id))
    const rx = Math.min(390, 135 + level * 96)
    const ry = Math.min(245, 86 + level * 58)
    group.forEach((node, index) => {
      const phase = (hash(node.id) % 1000) / 1000 * Math.PI * 2
      const angle = (index / Math.max(1, group.length)) * Math.PI * 2 + phase * .22
      positions.set(node.id, { x: CENTER.x + Math.cos(angle) * rx, y: CENTER.y + Math.sin(angle) * ry })
    })
  }
  for (let pass = 0; pass < 180; pass += 1) {
    for (let i = 0; i < main.length; i += 1) {
      const a = main[i]
      if (a.id === 'flowerpress') continue
      const pa = positions.get(a.id)
      for (let j = i + 1; j < main.length; j += 1) {
        const b = main[j]
        const pb = positions.get(b.id)
        let dx = pb.x - pa.x
        let dy = pb.y - pa.y
        let distance = Math.hypot(dx, dy)
        const minimum = radiusFor(a) + radiusFor(b) + 31
        if (distance >= minimum) continue
        if (!distance) { dx = 1; dy = .5; distance = Math.hypot(dx, dy) }
        const push = (minimum - distance) * .28
        const ux = dx / distance
        const uy = dy / distance
        if (b.id !== 'flowerpress') { pb.x += ux * push; pb.y += uy * push }
        pa.x -= ux * push
        pa.y -= uy * push
      }
      pa.x = Math.max(70, Math.min(WIDTH - 70, pa.x))
      pa.y = Math.max(65, Math.min(HEIGHT - 65, pa.y))
    }
  }
  return inputNodes.map((node) => ({ ...node, base: positions.get(node.id) || { x: CENTER.x, y: CENTER.y } }))
}
function pointFor(node, time = clock.value) {
  if (!node) return CENTER
  if (node.kind === 'artifact') {
    const hosts = [...artifactHosts.value].sort((a, b) => hash(a.id) - hash(b.id))
    const count = Math.max(1, hosts.length)
    const index = Math.max(0, hosts.findIndex((item) => item.id === node.id))
    const sharedOffset = ((hash('artifact-orbit') % 360) * Math.PI) / 180
    const jitter = (((hash(node.id) % 101) - 50) / 50) * (Math.PI / count) * .12
    const angle = sharedOffset + (index / count) * Math.PI * 2 + jitter + time * .000025 // 0.000006 def.
    return { x: CENTER.x + Math.cos(angle) * 475, y: CENTER.y + Math.sin(angle) * 270 }
  }
  if (node.host_id) {
    const host = nodeMap.value.get(node.host_id)
    const center = pointFor(host, time)
    const satellites = [...(satelliteMap.value.get(node.host_id) || [])].sort((a, b) => hash(a.id) - hash(b.id))
    const count = Math.max(1, satellites.length)
    const index = Math.max(0, satellites.findIndex((item) => item.id === node.id))
    const orbital = index % 5
    const sharedOffset = ((hash(node.host_id) % 360) * Math.PI) / 180
    const direction = index % 2 ? 1 : -1
    const speed = .000038 + orbital * .00006
    const angle = sharedOffset + (index / count) * Math.PI * 2 + direction * time * speed
    const radiusX = 42 + orbital * 15
    const radiusY = 30 + orbital * 7
    return { x: center.x + Math.cos(angle) * radiusX, y: center.y + Math.sin(angle) * radiusY }
  }
  const base = node.base || CENTER
  if (node.kind === 'flowerpress') return base
  const phase = (hash(node.id) % 628) / 100
  return {
    x: base.x + Math.sin(time * .00028 + phase) * 3.5,
    y: base.y + Math.cos(time * .00023 + phase * 1.3) * 2.7,
  }
}

const nodeMap = computed(() => new Map(nodes.value.map((node) => [node.id, node])))
const artifactHosts = computed(() => nodes.value.filter((node) => node.kind === 'artifact'))
const satelliteMap = computed(() => {
  const map = new Map()
  for (const node of nodes.value.filter((item) => item.host_id)) {
    if (!map.has(node.host_id)) map.set(node.host_id, [])
    map.get(node.host_id).push(node)
  }
  return map
})
const visibleEdges = computed(() => edges.value.filter((edge) => edge.visible !== false && edge.kind !== 'artifact-satellite'))
const selected = computed(() => nodeMap.value.get(selectedID.value) || null)
const selectedPoint = computed(() => pointFor(selected.value))
const selectedAssociations = computed(() => {
  if (!selected.value) return []
  return edges.value
    .filter((edge) => edge.visible !== false && (edge.source === selected.value.id || edge.target === selected.value.id))
    .slice(0, 12)
    .map((edge) => ({ edge, node: nodeMap.value.get(edge.source === selected.value.id ? edge.target : edge.source) }))
    .filter((item) => item.node)
})
const popupBox = computed(() => popupAnchor.value || { x: 20, y: 20, width: 410, height: 460 })
const popupConnection = computed(() => {
  const point = selectedPoint.value
  const box = popupBox.value
  return {
    x: Math.max(box.x, Math.min(box.x + box.width, point.x)),
    y: Math.max(box.y, Math.min(box.y + box.height, point.y)),
  }
})
const filteredDashboardNodes = computed(() => {
  const needle = dashboardSearch.value.trim().toLowerCase()
  return [...nodes.value]
    .filter((node) => !needle || `${node.label} ${node.subtitle} ${node.kind}`.toLowerCase().includes(needle))
    .sort((left, right) => `${left.subtitle || left.kind} ${left.label}`.localeCompare(`${right.subtitle || right.kind} ${right.label}`))
})
const dashboardNode = computed(() => nodeMap.value.get(dashboardNodeID.value) || null)

// 0.05 - 0.005

function nodeClass(node) { return [`kind-${node.kind}`, { selected: selectedID.value === node.id, hovered: hoveredID.value === node.id }] }
function glyphFor(node) { const list = node.host_id ? SATELLITE_GLYPHS : ARTIFACT_GLYPHS; return list[hash(node.id) % list.length] }
function nodeRotation(node) {
  if (node.kind !== 'artifact' && !node.host_id) return 0
  const direction = node.host_id ? -1 : 1
  const speed = node.host_id ? 0.025 : .0075
  return -direction * ((clock.value * speed + hash(node.id) % 360) % 360)
}
function edgePoint(id) { return pointFor(nodeMap.value.get(id)) }
function projectMarkClass(node) { return ['article', 'collection', 'artifact'].includes(node?.kind) ? `project-type-mark--${node.kind}` : '' }
function displayNodeType(node) { return node?.subtitle || node?.kind || 'node' }
function positionPopup(node) {
  const point = pointFor(node)
  const width = 410
  const height = 460
  let x = point.x + 34
  let y = point.y - 56
  if (x + width > WIDTH - 12) x = point.x - width - 34
  if (y + height > HEIGHT - 12) y = HEIGHT - height - 12
  if (y < 12) y = 12
  popupAnchor.value = { x, y, width, height }
}
function setSelected(node) {
  if (!node) { selectedID.value = ''; popupAnchor.value = null; return }
  selectedID.value = node.id
  positionPopup(node)
}
function selectNode(node, event) {
  event.stopPropagation()
  if (selectedID.value === node.id) setSelected(null)
  else setSelected(node)
}
function selectAssociation(node) { setSelected(node) }
function beginPan(event) {
  if (event.button !== 0 || event.target.closest('.house-node, .house-popup')) return
  dragging.value = true
  dragOrigin = { x: event.clientX, y: event.clientY, tx: transform.value.x, ty: transform.value.y }
}
function pan(event) {
  if (!dragging.value || !dragOrigin) return
  transform.value = { ...transform.value, x: dragOrigin.tx + event.clientX - dragOrigin.x, y: dragOrigin.ty + event.clientY - dragOrigin.y }
}
function endPan() { dragging.value = false; dragOrigin = null }
function resetView() { transform.value = { x: 0, y: 0 }; setSelected(null) }
function animate(time) {
  if (time - lastFrame > 32) { clock.value = time; lastFrame = time }
  animationFrame = window.requestAnimationFrame(animate)
}
function editDashboardNode(node) {
  if (!node) return
  dashboardNodeID.value = node.id
  dashboardForm.label = node.label === node.default_label ? '' : node.label
  dashboardForm.description = node.description === node.default_description ? '' : (node.description || '')
  dashboardForm.date = node.date === node.default_date ? '' : (node.date || '')
  dashboardForm.comment = node.comment || ''
  dashboardForm.show_immediate_associations = node.show_immediate_associations !== false
  dashboardEdges.value = edges.value
    .filter((edge) => edge.source === node.id || edge.target === node.id)
    .map((edge) => ({
      edge_id: edge.id,
      visible: edge.visible !== false,
      label: edge.label,
      node: nodeMap.value.get(edge.source === node.id ? edge.target : edge.source),
    }))
    .filter((item) => item.node)
  dashboardMessage.value = ''
}
function toggleDashboard() {
  dashboardOpen.value = !dashboardOpen.value
  if (dashboardOpen.value && !dashboardNode.value && nodes.value.length) editDashboardNode(nodes.value.find((node) => node.id === 'flowerpress') || nodes.value[0])
}
async function saveDashboardNode() {
  if (!dashboardNode.value) return
  dashboardSaving.value = true
  dashboardMessage.value = ''
  try {
    const data = await api('/api/account/house', {
      method: 'PUT',
      body: JSON.stringify({
        node: { node_id: dashboardNode.value.id, label: dashboardForm.label, description: dashboardForm.description, date: dashboardForm.date, comment: dashboardForm.comment, hide_associations: !dashboardForm.show_immediate_associations },
        edges: dashboardEdges.value.map((edge) => ({ edge_id: edge.edge_id, hidden: !edge.visible })),
      }),
    })
    nodes.value = layoutMain(data.nodes || [], data.edges || [])
    edges.value = data.edges || []
    const refreshed = nodeMap.value.get(dashboardNodeID.value)
    if (refreshed) editDashboardNode(refreshed)
    if (selectedID.value) {
      const selectedNode = nodeMap.value.get(selectedID.value)
      if (!selectedNode) setSelected(null)
    }
    dashboardMessage.value = 'node card saved'
  } catch (caught) { dashboardMessage.value = caught.message }
  finally { dashboardSaving.value = false }
}
async function load() {
  try {
    let data
    if (session.authenticated) {
      try { data = await api('/api/account/house', { cache: 'no-store' }) }
      catch { data = await api('/api/house', { cache: 'no-store' }) }
    } else data = await api('/api/house', { cache: 'no-store' })
    nodes.value = layoutMain(data.nodes || [], data.edges || [])
    edges.value = data.edges || []
  } catch (caught) { error.value = caught.message }
  finally { loading.value = false }
}
onMounted(() => {
  document.title = 'house — new origami.'
  let robots = document.querySelector('meta[name="robots"]')
  if (!robots) { robots = document.createElement('meta'); robots.name = 'robots'; document.head.appendChild(robots) }
  robots.dataset.houseOwned = 'true'
  robots.content = 'noindex, nofollow'
  void load()
  animationFrame = window.requestAnimationFrame(animate)
  window.addEventListener('pointerup', endPan)
  window.addEventListener('pointermove', pan)
})
onBeforeUnmount(() => {
  window.cancelAnimationFrame(animationFrame)
  window.removeEventListener('pointerup', endPan)
  window.removeEventListener('pointermove', pan)
  const robots = document.querySelector('meta[name="robots"][data-house-owned="true"]')
  robots?.remove()
})
</script>

<template>
  <section class="house-page">
    <header class="house-header">
      <div><h1>house</h1><p>digital rhizome / floral cartography</p></div>
      <nav><button v-if="session.authenticated" type="button" @click="toggleDashboard">{{ dashboardOpen ? 'close dashboard' : 'dashboard' }}</button><button type="button" @click="resetView">reset position</button></nav>
    </header>

    <section v-if="session.authenticated && dashboardOpen" class="house-dashboard">
      <header><div><h2>node cards</h2><p>Edit visitor-facing card information, comments, and visible associations.</p></div><span v-if="dashboardMessage" aria-live="polite">{{ dashboardMessage }}</span></header>
      <div class="house-dashboard-grid">
        <aside class="house-dashboard-roster">
          <label>find node<input v-model="dashboardSearch" type="search" placeholder="title or type"></label>
          <div>
            <button v-for="node in filteredDashboardNodes" :key="node.id" type="button" :class="{ active: dashboardNodeID === node.id }" @click="editDashboardNode(node)"><span>{{ displayNodeType(node) }}</span><strong>{{ node.label }}</strong></button>
          </div>
        </aside>
        <form v-if="dashboardNode" class="house-dashboard-editor" @submit.prevent="saveDashboardNode">
          <div class="house-dashboard-identity"><span class="project-type-mark" :class="projectMarkClass(dashboardNode)">{{ displayNodeType(dashboardNode) }}</span><strong>{{ dashboardNode.default_label || dashboardNode.label }}</strong></div>
          <label>display title<input v-model="dashboardForm.label" :placeholder="dashboardNode.default_label || dashboardNode.label"></label>
          <label>date<input v-model="dashboardForm.date" :placeholder="dashboardNode.default_date || 'archive value'"></label>
          <label class="span-two">description<textarea v-model="dashboardForm.description" rows="4" :placeholder="dashboardNode.default_description || 'archive value'"></textarea></label>
          <label class="span-two">comment<textarea v-model="dashboardForm.comment" rows="3" placeholder="optional visitor-facing note"></textarea></label>
          <label class="span-two house-dashboard-card-toggle"><input v-model="dashboardForm.show_immediate_associations" type="checkbox"><span><strong>show immediate associations on node card</strong><small>The graph remains unchanged when this section is hidden.</small></span></label>
          <fieldset v-if="dashboardEdges.length" class="house-dashboard-associations"><legend>visible associations</legend><label v-for="edge in dashboardEdges" :key="edge.edge_id"><input v-model="edge.visible" type="checkbox"><span><strong>{{ edge.node.label }}</strong><small>{{ edge.label }} · {{ displayNodeType(edge.node) }}</small></span></label></fieldset>
          <button type="submit" :disabled="dashboardSaving">{{ dashboardSaving ? 'saving…' : 'save node card' }}</button>
        </form>
      </div>
    </section>

    <p v-if="loading" class="house-loading">resolving associations…</p>
    <p v-else-if="error" class="field-error">{{ error }}</p>
    <div v-else class="house-graph-frame">
      <svg
        class="house-graph"
        :viewBox="`0 0 ${WIDTH} ${HEIGHT}`"
        role="img"
        aria-label="Interactive association graph for the Flowerpress archive"
        @pointerdown="beginPan"
        @click="setSelected(null)"
      >
        <g :transform="`translate(${transform.x} ${transform.y})`">
          <g class="house-edges" aria-hidden="true">
            <line
              v-for="edge in visibleEdges"
              :key="edge.id"
              :x1="edgePoint(edge.source).x"
              :y1="edgePoint(edge.source).y"
              :x2="edgePoint(edge.target).x"
              :y2="edgePoint(edge.target).y"
              :class="[`edge-${edge.kind}`, { active: selectedID && (edge.source === selectedID || edge.target === selectedID) }]"
            />
          </g>

          <g
            v-for="node in nodes"
            :key="node.id"
            class="house-node"
            :class="nodeClass(node)"
            :transform="`translate(${pointFor(node).x} ${pointFor(node).y})`"
            role="button"
            :aria-label="`${node.kind}: ${node.label}`"
            @pointerenter="hoveredID = node.id"
            @pointerleave="hoveredID = ''"
            @click="selectNode(node, $event)"
          >
            <circle v-if="node.kind === 'artifact' || node.host_id" class="house-node-hit-area" :r="node.host_id ? 12 : 24" />
            <template v-if="node.kind === 'flowerpress'">
              <circle r="25" class="flowerpress-ring" />
            </template>
            <template v-else-if="node.kind === 'article'">
              <circle r="12" /><circle r="7" />
            </template>
            <circle v-else-if="node.kind === 'collection'" r="11" />
            <template v-else-if="node.kind === 'exhibition'"><rect class="house-exhibition-square" x="-8" y="-8" width="16" height="16" /><path class="house-exhibition-half" d="M-8,0 H8 V8 H-8 Z" /></template>
            <text v-else-if="node.kind === 'artifact' || node.host_id" class="house-orbit-glyph" :class="{ satellite: node.host_id }" text-anchor="middle" dominant-baseline="central" :transform="`rotate(${nodeRotation(node)})`">{{ glyphFor(node) }}</text>
            <path v-else-if="node.kind === 'group'" d="M-10,-7 H10 M-10,0 H10 M-10,7 H10" />
            <rect v-else-if="node.kind === 'document' || node.kind === 'text' || node.kind === 'archive'" x="-7" y="-7" width="14" height="14" />
            <rect v-else-if="node.kind === 'audio'" x="-6" y="-6" width="12" height="12" rx="6" />
            <circle v-else r="6" />
            <text v-if="!node.host_id && node.kind !== 'artifact' && (node.kind === 'flowerpress' || node.kind === 'article' || node.kind === 'collection' || node.kind === 'exhibition')" class="house-node-label" x="17" y="4">{{ node.label }}</text>
          </g>

          <g v-if="selected" class="house-popup" @click.stop>
            <line :x1="selectedPoint.x" :y1="selectedPoint.y" :x2="popupConnection.x" :y2="popupConnection.y" />
            <foreignObject :x="popupBox.x" :y="popupBox.y" :width="popupBox.width" :height="popupBox.height">
              <article xmlns="http://www.w3.org/1999/xhtml" class="house-node-card">
                <header><div class="house-card-identity"><span class="project-type-mark" :class="projectMarkClass(selected)">{{ displayNodeType(selected) }}</span><a v-if="selected.url" class="house-card-title" :href="selected.url" @click="routeClick($event, selected.url)">{{ selected.label }}</a><strong v-else class="house-card-title">{{ selected.label }}</strong></div><button type="button" aria-label="Close node card" @click="setSelected(null)">X</button></header>
                <img v-if="selected.thumbnail_url" :src="selected.thumbnail_url" :alt="selected.label">
                <small v-if="selected.date">{{ selected.date }}</small>
                <p v-if="selected.description">{{ selected.description }}</p>
                <p v-if="selected.comment" class="house-card-comment"><span>comment</span>{{ selected.comment }}</p>
                <section v-if="selected.show_immediate_associations !== false && selectedAssociations.length"><h2>immediate associations</h2><button v-for="item in selectedAssociations" :key="item.edge.id" type="button" @click="selectAssociation(item.node)"><span>{{ item.edge.label }}</span><strong>{{ item.node.label }}</strong><small>{{ displayNodeType(item.node) }}</small></button></section>
              </article>
            </foreignObject>
          </g>
        </g>
      </svg>
    </div>
    <p class="house-return"><button @click="routeClick($event, '/projects')">← return to archive</button></p>
  </section>
</template>
