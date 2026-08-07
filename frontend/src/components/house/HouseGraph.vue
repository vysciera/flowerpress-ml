<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { routeClick } from '../../state/router.js'
import {
  ARTIFACT_GLYPHS,
  HOUSE_CENTER,
  HOUSE_HEIGHT,
  HOUSE_WIDTH,
  SATELLITE_GLYPHS,
  buildHouseOrbitFrame,
  clampHouseValue,
  createHouseOrbitModel,
  ellipseHousePoint,
  hashHouseValue,
  isHouseOrbitingNode,
} from '../../lib/house-orbits.js'

const props = defineProps({
  nodes: { type: Array, default: () => [] },
  edges: { type: Array, default: () => [] },
  orbitGlobals: { type: Object, required: true },
  orbitSettings: { type: Array, default: () => [] },
})
const emit = defineEmits(['toggle-pause'])

const svgRef = ref(null)
const clock = ref(0)
const transform = ref({ x: 0, y: 0 })
const scale = ref(0.75)
const graphDragging = ref(false)
const selectedNodeID = ref('')
const selectedBinaryKey = ref('')
const hoveredID = ref('')
const popupAnchor = ref(null)
const orbitalTrails = ref(new Map())
const systemReducedMotion = ref(false)
let graphDragOrigin = null
let cardDragOrigin = null
let animationFrame = 0
let lastFrame = 0
let lastTrailSample = 0
let reducedMotionQuery = null

const nodeMap = computed(() => new Map(props.nodes.map((node) => [node.id, node])))
const model = computed(() => createHouseOrbitModel(props.nodes, props.orbitSettings, props.orbitGlobals))
const frame = computed(() => buildHouseOrbitFrame(props.nodes, model.value, clock.value))
const selectedNode = computed(() => nodeMap.value.get(selectedNodeID.value) || null)
const selectedBinary = computed(() => model.value.binarySystems.find((system) => system.key === selectedBinaryKey.value) || null)
const selectedEntity = computed(() => selectedBinary.value || selectedNode.value)
const selectedPoint = computed(() => selectedBinary.value ? binaryPointFor(selectedBinary.value) : pointFor(selectedNode.value))
const visibleEdges = computed(() => props.edges.filter((edge) => edge.visible !== false && edge.kind !== 'artifact-satellite'))
const selectedAssociations = computed(() => {
  if (!selectedNode.value) return []
  return props.edges
    .filter((edge) => edge.visible !== false && (edge.source === selectedNode.value.id || edge.target === selectedNode.value.id))
    .slice(0, 20)
    .map((edge) => ({ edge, node: nodeMap.value.get(edge.source === selectedNode.value.id ? edge.target : edge.source) }))
    .filter((item) => item.node)
})
const selectedBinarySatellites = computed(() => {
  if (!selectedBinary.value) return []
  return model.value.satelliteNodes.filter((node) => selectedBinary.value.memberIDs.includes(node.host_id))
})
const popupBox = computed(() => popupAnchor.value || { x: 20, y: 20, width: 430, height: 480 })
const popupConnection = computed(() => {
  const point = selectedPoint.value
  const box = popupBox.value
  return {
    x: Math.max(box.x, Math.min(box.x + box.width, point.x)),
    y: Math.max(box.y, Math.min(box.y + box.height, point.y)),
  }
})
const graphTransform = computed(() => `translate(${transform.value.x} ${transform.value.y}) translate(${HOUSE_CENTER.x} ${HOUSE_CENTER.y}) scale(${scale.value}) translate(${-HOUSE_CENTER.x} ${-HOUSE_CENTER.y})`)
const reducedMotionActive = computed(() => props.orbitGlobals.reduced_motion || systemReducedMotion.value)
const orbitingRenderables = computed(() => props.nodes.filter(isHouseOrbitingNode).map((node) => ({ node, point: pointFor(node), orbit: model.value.orbitMap.get(node.id) })))
const binaryRenderables = computed(() => model.value.binarySystems.map((system) => ({ system, point: binaryPointFor(system) })))

function pointFor(node) {
  return frame.value.points.get(node?.id) || { x: HOUSE_CENTER.x, y: HOUSE_CENTER.y, z: 0, center: HOUSE_CENTER }
}
function binaryPointFor(system) {
  return frame.value.binaryPoints.get(system?.key) || { x: HOUSE_CENTER.x, y: HOUSE_CENTER.y, z: 0, center: HOUSE_CENTER }
}
function smoothstepHouse(edge0, edge1, value) {
  const amount = clampHouseValue((value - edge0) / (edge1 - edge0), 0, 1)
  return amount * amount * (3 - 2 * amount)
}
function depthMix(z) {
  if (!props.orbitGlobals.depth_occlusion) return { back: 0, front: 1 }
  const front = smoothstepHouse(-0.18, 0.18, clampHouseValue(z, -1, 1))
  return { back: 1 - front, front }
}
function depthAppearance(z) {
  return 0.55 + smoothstepHouse(-1, 1, clampHouseValue(z, -1, 1)) * 0.45
}
function depthOpacity(z, layer, baseOpacity = 1) {
  return baseOpacity * depthAppearance(z) * depthMix(z)[layer]
}
function depthPointerEvents(z, layer) {
  if (!props.orbitGlobals.depth_occlusion) return layer === 'front' ? 'auto' : 'none'
  return (z < 0 ? layer === 'back' : layer === 'front') ? 'auto' : 'none'
}
function nodeClass(node) {
  return [`kind-${node.kind}`, { selected: selectedNodeID.value === node.id, hovered: hoveredID.value === node.id }]
}
function glyphFor(node) {
  const glyphs = node.host_id ? SATELLITE_GLYPHS : ARTIFACT_GLYPHS
  return glyphs[hashHouseValue(node.id) % glyphs.length]
}
function nodeRotation(node) {
  if (!isHouseOrbitingNode(node)) return 0
  const direction = node.host_id ? -1 : 1
  const speed = node.host_id ? .00032 : .00016
  return direction * ((clock.value * speed + hashHouseValue(node.id) % 360) % 360)
}
function edgePoint(id) {
  return pointFor(nodeMap.value.get(id))
}
function displayNodeType(node) {
  return node?.subtitle || node?.kind || 'node'
}
function projectMarkClass(node) {
  return ['article', 'collection', 'artifact'].includes(node?.kind) ? `project-type-mark--${node.kind}` : ''
}
function associationHeading(node) {
  return node?.kind === 'artifact' ? 'satellites' : 'immediate associations'
}
function positionPopup(point) {
  const width = 430
  const height = 480
  let x = point.x + 34
  let y = point.y - 56
  if (x + width > HOUSE_WIDTH - 12) x = point.x - width - 34
  if (y + height > HOUSE_HEIGHT - 12) y = HOUSE_HEIGHT - height - 12
  if (y < 12) y = 12
  popupAnchor.value = { x, y, width, height }
}
function setSelectedNode(node) {
  selectedBinaryKey.value = ''
  if (!node) {
    selectedNodeID.value = ''
    popupAnchor.value = null
    return
  }
  selectedNodeID.value = node.id
  positionPopup(pointFor(node))
}
function setSelectedBinary(system) {
  selectedNodeID.value = ''
  if (!system) {
    selectedBinaryKey.value = ''
    popupAnchor.value = null
    return
  }
  selectedBinaryKey.value = system.key
  positionPopup(binaryPointFor(system))
}
function clearSelection() {
  selectedNodeID.value = ''
  selectedBinaryKey.value = ''
  popupAnchor.value = null
}
function selectNode(node, event) {
  event.stopPropagation()
  if (selectedNodeID.value === node.id) clearSelection()
  else setSelectedNode(node)
}
function selectBinarySystem(system, event) {
  event.stopPropagation()
  if (selectedBinaryKey.value === system.key) clearSelection()
  else setSelectedBinary(system)
}
function selectAssociation(node) {
  setSelectedNode(node)
}
function clientDeltaToGraph(dx, dy) {
  const rect = svgRef.value?.getBoundingClientRect()
  if (!rect?.width || !rect?.height) return { x: dx, y: dy }
  return { x: dx * HOUSE_WIDTH / rect.width / scale.value, y: dy * HOUSE_HEIGHT / rect.height / scale.value }
}
function beginGraphPan(event) {
  if (event.button !== 0 || event.target.closest('.house-node, .house-popup, .house-binary-node, .house-zoom-controls')) return
  graphDragging.value = true
  graphDragOrigin = { x: event.clientX, y: event.clientY, tx: transform.value.x, ty: transform.value.y }
}
function beginCardDrag(event) {
  if (event.button !== 0 || event.target.closest('button, a, input, select, textarea')) return
  event.stopPropagation()
  cardDragOrigin = { x: event.clientX, y: event.clientY, boxX: popupBox.value.x, boxY: popupBox.value.y }
}
function pointerMove(event) {
  if (cardDragOrigin) {
    const delta = clientDeltaToGraph(event.clientX - cardDragOrigin.x, event.clientY - cardDragOrigin.y)
    popupAnchor.value = {
      ...popupBox.value,
      x: clampHouseValue(cardDragOrigin.boxX + delta.x, 8, HOUSE_WIDTH - popupBox.value.width - 8),
      y: clampHouseValue(cardDragOrigin.boxY + delta.y, 8, HOUSE_HEIGHT - popupBox.value.height - 8),
    }
    return
  }
  if (!graphDragging.value || !graphDragOrigin) return
  const delta = clientDeltaToGraph(event.clientX - graphDragOrigin.x, event.clientY - graphDragOrigin.y)
  transform.value = { x: graphDragOrigin.tx + delta.x, y: graphDragOrigin.ty + delta.y }
}
function endPointerActions() {
  graphDragging.value = false
  graphDragOrigin = null
  cardDragOrigin = null
}
function resetView() {
  transform.value = { x: 0, y: 0 }
  scale.value = 0.75
  clearSelection()
}
function zoomIn() {
  scale.value = clampHouseValue(scale.value + 0.12, 0.55, 2.2)
}
function zoomOut() {
  scale.value = clampHouseValue(scale.value - 0.12, 0.55, 2.2)
}
function clearTrails() {
  orbitalTrails.value = new Map()
}
function trailDurationMS(orbit) {
  return Math.max(250, orbit.period_seconds * 1000 * (orbit.trail_length / 100))
}
function sampleTrails(timestamp) {
  const next = new Map(orbitalTrails.value)
  for (const item of orbitingRenderables.value) {
    const orbit = item.orbit
    if (!orbit?.trail_enabled || !props.orbitGlobals.trail_enabled || orbit.path_visibility === 'hidden' || reducedMotionActive.value) {
      next.delete(item.node.id)
      continue
    }
    const duration = trailDurationMS(orbit)
    const entries = (next.get(item.node.id) || []).filter((entry) => timestamp - entry.t <= duration)
    entries.push({ x: item.point.x, y: item.point.y, z: item.point.z, t: timestamp })
    next.set(item.node.id, entries.slice(-180))
  }
  orbitalTrails.value = next
}
function lineSegments(points, baseOpacity = 1, fadeByAge = false) {
  if (points.length < 2) return []
  const segments = []
  for (let index = 1; index < points.length; index += 1) {
    const start = points[index - 1]
    const end = points[index]
    const z = (start.z + end.z) / 2
    const ageOpacity = fadeByAge ? Math.max(0.06, index / (points.length - 1)) : 1
    const opacity = baseOpacity * ageOpacity
    segments.push({
      x1: start.x,
      y1: start.y,
      x2: end.x,
      y2: end.y,
      backOpacity: depthOpacity(z, 'back', opacity),
      frontOpacity: depthOpacity(z, 'front', opacity),
    })
  }
  return segments
}
function trailSegments(node) {
  const orbit = model.value.orbitMap.get(node.id)
  return lineSegments(orbitalTrails.value.get(node.id) || [], (orbit?.trail_opacity || 0) / 100, true)
}
function pathVisible(node, orbit) {
  if (!orbit || orbit.path_visibility === 'hidden' || orbit.path_visibility === 'trail-only') return false
  if (orbit.path_visibility === 'always-visible') return true
  if (orbit.path_visibility === 'selected-only') {
    if (selectedNodeID.value === node.id) return true
    const system = model.value.binaryMembership.get(node.id)
    return Boolean(system && selectedBinaryKey.value === system.key)
  }
  return false
}
const orbitPathDescriptors = computed(() => {
  const descriptors = []
  const addedBinary = new Set()
  for (const node of props.nodes.filter(isHouseOrbitingNode)) {
    const orbit = model.value.orbitMap.get(node.id)
    if (!pathVisible(node, orbit)) continue
    if (node.host_id) {
      const state = pointFor(node)
      descriptors.push({ id: `satellite:${node.id}`, center: state.center, distance: orbit.distance, eccentricity: orbit.eccentricity, orientation: orbit.orientation, direction: orbit.direction, baseZ: state.center.z || 0, depthScale: orbit.satellite_depth_influence })
      continue
    }
    const system = model.value.binaryMembership.get(node.id)
    if (system) {
      if (addedBinary.has(system.key)) continue
      addedBinary.add(system.key)
      const config = system.config
      const outerCenter = { x: HOUSE_CENTER.x + config.barycenter_x, y: HOUSE_CENTER.y + config.barycenter_y }
      descriptors.push({ id: `binary-outer:${system.key}`, center: outerCenter, distance: config.distance, eccentricity: config.eccentricity, orientation: config.orientation, direction: config.direction, baseZ: 0, depthScale: config.depth_strength })
      const barycenter = binaryPointFor(system)
      descriptors.push({ id: `binary-member-a:${system.key}`, center: barycenter, distance: config.binary_distance_a, eccentricity: config.inner_eccentricity, orientation: config.orientation, direction: config.direction, baseZ: barycenter.z || 0, depthScale: 0.35 })
      descriptors.push({ id: `binary-member-b:${system.key}`, center: barycenter, distance: config.binary_distance_b, eccentricity: config.inner_eccentricity, orientation: config.orientation + 180, direction: config.direction, baseZ: barycenter.z || 0, depthScale: 0.35 })
      continue
    }
    const center = { x: HOUSE_CENTER.x + orbit.barycenter_x, y: HOUSE_CENTER.y + orbit.barycenter_y }
    descriptors.push({ id: `artifact:${node.id}`, center, distance: orbit.distance, eccentricity: orbit.eccentricity, orientation: orbit.orientation, direction: orbit.direction, baseZ: 0, depthScale: orbit.depth_strength })
  }
  return descriptors
})
function descriptorSegments(descriptor) {
  const points = []
  const samples = 96
  for (let index = 0; index <= samples; index += 1) {
    const theta = (index / samples) * Math.PI * 2
    const point = ellipseHousePoint(descriptor.center, descriptor.distance, descriptor.eccentricity, descriptor.orientation, theta, descriptor.direction)
    points.push({ ...point, z: descriptor.baseZ + point.z * descriptor.depthScale })
  }
  return lineSegments(points)
}
function animate(timestamp) {
  if (!lastFrame) lastFrame = timestamp
  const delta = timestamp - lastFrame
  lastFrame = timestamp
  if (!reducedMotionActive.value && !props.orbitGlobals.paused) {
    clock.value += delta * props.orbitGlobals.motion_scale
    if (timestamp - lastTrailSample > 66) {
      sampleTrails(clock.value)
      lastTrailSample = timestamp
    }
  }
  animationFrame = window.requestAnimationFrame(animate)
}

watch(() => props.orbitSettings, clearTrails, { deep: true })
watch(() => props.orbitGlobals, clearTrails, { deep: true })
watch(() => selectedEntity.value, (entity) => {
  if (!entity) return
  positionPopup(selectedBinary.value ? binaryPointFor(selectedBinary.value) : pointFor(selectedNode.value))
})

onMounted(() => {
  reducedMotionQuery = window.matchMedia?.('(prefers-reduced-motion: reduce)') || null
  systemReducedMotion.value = reducedMotionQuery?.matches || false
  reducedMotionQuery?.addEventListener?.('change', (event) => { systemReducedMotion.value = event.matches })
  animationFrame = window.requestAnimationFrame(animate)
  window.addEventListener('pointerup', endPointerActions)
  window.addEventListener('pointermove', pointerMove)
})
onBeforeUnmount(() => {
  window.cancelAnimationFrame(animationFrame)
  window.removeEventListener('pointerup', endPointerActions)
  window.removeEventListener('pointermove', pointerMove)
})

defineExpose({ zoomIn, zoomOut, resetView })
</script>

<template>
  <div class="house-graph-frame">
    <div class="house-zoom-controls"><button type="button" aria-label="Zoom out" @click="zoomOut">[-]</button><span>{{ Math.round(scale * 100) }}%</span><button type="button" aria-label="Zoom in" @click="zoomIn">[+]</button></div>
    <svg ref="svgRef" class="house-graph" :viewBox="`0 0 ${HOUSE_WIDTH} ${HOUSE_HEIGHT}`" role="img" aria-label="Interactive association graph for the Flowerpress archive" @pointerdown="beginGraphPan" @click="clearSelection">
      <g :transform="graphTransform">
        <g class="house-orbit-trails back" aria-hidden="true">
          <template v-for="descriptor in orbitPathDescriptors" :key="`${descriptor.id}-path-back`"><line v-for="(segment, index) in descriptorSegments(descriptor)" :key="`${descriptor.id}-back-${index}`" class="house-orbit-path" :style="{ opacity: segment.backOpacity }" :x1="segment.x1" :y1="segment.y1" :x2="segment.x2" :y2="segment.y2" /></template>
          <template v-for="item in orbitingRenderables" :key="`${item.node.id}-trail-back`"><line v-for="(segment, index) in trailSegments(item.node)" :key="`${item.node.id}-trail-back-${index}`" class="house-trail-segment" :style="{ opacity: segment.backOpacity }" :x1="segment.x1" :y1="segment.y1" :x2="segment.x2" :y2="segment.y2" /></template>
        </g>

        <g class="house-orbits back">
          <g v-for="item in binaryRenderables" :key="`${item.system.key}-binary-back`" class="house-binary-node" :class="{ selected: selectedBinaryKey === item.system.key }" :style="{ opacity: depthOpacity(item.point.z, 'back'), pointerEvents: depthPointerEvents(item.point.z, 'back') }" :transform="`translate(${item.point.x} ${item.point.y})`" role="button" :aria-label="`Binary system: ${item.system.label}`" @click="selectBinarySystem(item.system, $event)"><circle r="10" /><text text-anchor="middle" dominant-baseline="central">×</text></g>
          <g v-for="item in orbitingRenderables" :key="`${item.node.id}-back`" class="house-node" :class="nodeClass(item.node)" :style="{ opacity: depthOpacity(item.point.z, 'back'), pointerEvents: depthPointerEvents(item.point.z, 'back') }" :transform="`translate(${item.point.x} ${item.point.y})`" role="button" :aria-label="`${item.node.kind}: ${item.node.label}`" @pointerenter="hoveredID = item.node.id" @pointerleave="hoveredID = ''" @click="selectNode(item.node, $event)"><circle class="house-node-hit-area" :r="item.node.host_id ? 12 : 24" /><text class="house-orbit-glyph" :class="{ satellite: item.node.host_id }" text-anchor="middle" dominant-baseline="central" :transform="`rotate(${nodeRotation(item.node)})`">{{ glyphFor(item.node) }}</text></g>
        </g>

        <g class="house-edges" aria-hidden="true"><line v-for="edge in visibleEdges" :key="edge.id" :x1="edgePoint(edge.source).x" :y1="edgePoint(edge.source).y" :x2="edgePoint(edge.target).x" :y2="edgePoint(edge.target).y" :class="[`edge-${edge.kind}`, { active: selectedNodeID && (edge.source === selectedNodeID || edge.target === selectedNodeID) }]" /></g>

        <g v-for="node in nodes.filter((entry) => !isHouseOrbitingNode(entry))" :key="node.id" class="house-node" :class="nodeClass(node)" :transform="`translate(${pointFor(node).x} ${pointFor(node).y})`" role="button" :aria-label="`${node.kind}: ${node.label}`" @pointerenter="hoveredID = node.id" @pointerleave="hoveredID = ''" @click="selectNode(node, $event)">
          <template v-if="node.kind === 'flowerpress'"><circle r="25" class="flowerpress-ring" /></template>
          <template v-else-if="node.kind === 'article'"><circle r="12" /><circle r="7" /></template>
          <circle v-else-if="node.kind === 'collection'" r="11" />
          <template v-else-if="node.kind === 'exhibition'"><rect class="house-exhibition-square" x="-8" y="-8" width="16" height="16" /><path class="house-exhibition-half" d="M-8,-8 H8 V0 H-8 Z" /></template>
          <path v-else-if="node.kind === 'group'" d="M-10,-7 H10 M-10,0 H10 M-10,7 H10" />
          <rect v-else-if="node.kind === 'document' || node.kind === 'text' || node.kind === 'archive'" x="-7" y="-7" width="14" height="14" />
          <rect v-else-if="node.kind === 'audio'" x="-6" y="-6" width="12" height="12" rx="6" />
          <circle v-else r="6" />
          <text v-if="node.kind === 'flowerpress' || node.kind === 'article' || node.kind === 'collection' || node.kind === 'exhibition'" class="house-node-label" x="17" y="4">{{ node.label }}</text>
        </g>

        <g class="house-orbit-trails front" aria-hidden="true">
          <template v-for="descriptor in orbitPathDescriptors" :key="`${descriptor.id}-path-front`"><line v-for="(segment, index) in descriptorSegments(descriptor)" :key="`${descriptor.id}-front-${index}`" class="house-orbit-path" :style="{ opacity: segment.frontOpacity }" :x1="segment.x1" :y1="segment.y1" :x2="segment.x2" :y2="segment.y2" /></template>
          <template v-for="item in orbitingRenderables" :key="`${item.node.id}-trail-front`"><line v-for="(segment, index) in trailSegments(item.node)" :key="`${item.node.id}-trail-front-${index}`" class="house-trail-segment" :style="{ opacity: segment.frontOpacity }" :x1="segment.x1" :y1="segment.y1" :x2="segment.x2" :y2="segment.y2" /></template>
        </g>

        <g class="house-orbits front">
          <g v-for="item in binaryRenderables" :key="`${item.system.key}-binary-front`" class="house-binary-node" :class="{ selected: selectedBinaryKey === item.system.key }" :style="{ opacity: depthOpacity(item.point.z, 'front'), pointerEvents: depthPointerEvents(item.point.z, 'front') }" :transform="`translate(${item.point.x} ${item.point.y})`" role="button" :aria-label="`Binary system: ${item.system.label}`" @click="selectBinarySystem(item.system, $event)"><circle r="10" /><text text-anchor="middle" dominant-baseline="central">×</text></g>
          <g v-for="item in orbitingRenderables" :key="`${item.node.id}-front`" class="house-node" :class="nodeClass(item.node)" :style="{ opacity: depthOpacity(item.point.z, 'front'), pointerEvents: depthPointerEvents(item.point.z, 'front') }" :transform="`translate(${item.point.x} ${item.point.y})`" role="button" :aria-label="`${item.node.kind}: ${item.node.label}`" @pointerenter="hoveredID = item.node.id" @pointerleave="hoveredID = ''" @click="selectNode(item.node, $event)"><circle class="house-node-hit-area" :r="item.node.host_id ? 12 : 24" /><text class="house-orbit-glyph" :class="{ satellite: item.node.host_id }" text-anchor="middle" dominant-baseline="central" :transform="`rotate(${nodeRotation(item.node)})`">{{ glyphFor(item.node) }}</text></g>
        </g>

        <g v-if="selectedEntity" class="house-popup" @click.stop>
          <line :x1="selectedPoint.x" :y1="selectedPoint.y" :x2="popupConnection.x" :y2="popupConnection.y" />
          <foreignObject :x="popupBox.x" :y="popupBox.y" :width="popupBox.width" :height="popupBox.height">
            <article xmlns="http://www.w3.org/1999/xhtml" class="house-node-card">
              <template v-if="selectedBinary">
                <header @pointerdown="beginCardDrag"><div class="house-card-identity"><span class="project-type-mark">binary system</span><strong class="house-card-title">{{ selectedBinary.label }}</strong></div><button type="button" aria-label="Close node card" @click="clearSelection">X</button></header>
                <p>Both artifacts orbit a shared barycenter. Their combined satellites orbit the system as one node.</p>
                <section><h2>artifact cards</h2><button v-for="member in [selectedBinary.memberA, selectedBinary.memberB]" :key="member.id" type="button" @click="selectAssociation(member)"><span>{{ displayNodeType(member) }}</span><strong>{{ member.label }}</strong><small>open artifact card</small></button></section>
                <section v-if="selectedBinarySatellites.length"><h2>satellites</h2><button v-for="satellite in selectedBinarySatellites" :key="satellite.id" type="button" @click="selectAssociation(satellite)"><span>{{ displayNodeType(satellite) }}</span><strong>{{ satellite.label }}</strong><small>shared system orbit</small></button></section>
              </template>
              <template v-else-if="selectedNode">
                <header @pointerdown="beginCardDrag"><div class="house-card-identity"><span class="project-type-mark" :class="projectMarkClass(selectedNode)">{{ displayNodeType(selectedNode) }}</span><a v-if="selectedNode.url" class="house-card-title" :href="selectedNode.url" @click="routeClick($event, selectedNode.url)">{{ selectedNode.label }}</a><strong v-else class="house-card-title">{{ selectedNode.label }}</strong></div><button type="button" aria-label="Close node card" @click="clearSelection">X</button></header>
                <img v-if="selectedNode.thumbnail_url" :src="selectedNode.thumbnail_url" :alt="selectedNode.label">
                <small v-if="selectedNode.date">{{ selectedNode.date }}</small>
                <p v-if="selectedNode.description">{{ selectedNode.description }}</p>
                <p v-if="selectedNode.comment" class="house-card-comment"><span>comment</span>{{ selectedNode.comment }}</p>
                <section v-if="selectedNode.show_immediate_associations !== false && selectedAssociations.length"><h2>{{ associationHeading(selectedNode) }}</h2><button v-for="item in selectedAssociations" :key="item.edge.id" type="button" @click="selectAssociation(item.node)"><span>{{ item.edge.label }}</span><strong>{{ item.node.label }}</strong><small>{{ displayNodeType(item.node) }}</small></button></section>
              </template>
            </article>
          </foreignObject>
        </g>
      </g>
    </svg>
  </div>
</template>
