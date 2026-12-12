<script setup>
import { onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import HouseDashboard from '../components/house/HouseDashboard.vue'
import HouseGraph from '../components/house/HouseGraph.vue'
import { api } from '../lib/api.js'
import { buildHouse } from '../lib/flowerpress.js'
import { cloneHouseValue, defaultOrbitGlobals, layoutHouseTopology, normalizeOrbitGlobals, normalizeOrbitSetting } from '../lib/house-orbits.js'
import { navigate } from '../state/router.js'
import { session } from '../state/session.js'

const loading = ref(true)
const error = ref('')
const nodes = ref([])
const edges = ref([])
const graphRef = ref(null)
const dashboardOpen = ref(false)
const dashboardSaving = ref(false)
const dashboardMessage = ref('')
const orbitGlobals = reactive(defaultOrbitGlobals())
const orbitSettings = ref([])
const persistedOrbitGlobals = ref(defaultOrbitGlobals())
const persistedOrbitSettings = ref([])
const houseCount = ref(0)
const returnPath = ref('/projects')

function ingestResponse(data) {
  nodes.value = layoutHouseTopology(data.nodes || [], data.edges || [])
  edges.value = data.edges || []
  houseCount.value = Number(data.stats?.houses) || 0
  const globals = normalizeOrbitGlobals(data.orbit_globals || {})
  Object.assign(orbitGlobals, globals)
  persistedOrbitGlobals.value = cloneHouseValue(globals)
  orbitSettings.value = (data.orbit_settings || []).map((setting) => normalizeOrbitSetting(setting, nodes.value.find((node) => node.id === setting.node_id), globals))
  persistedOrbitSettings.value = cloneHouseValue(orbitSettings.value)
}

let houseSettings = {}
async function load() {
  try {
    const data = await api('/api/w/house', { cache: 'no-store' })
    houseSettings = session.authenticated ? await api('/api/settings/house', { cache: 'no-store' }).catch(() => data.settings || {}) : (data.settings || {})
    ingestResponse(buildHouse(data, houseSettings, session.site?.title || 'flowerpress'))
  } catch (caught) {
    error.value = caught.message
  } finally {
    loading.value = false
  }
}

function updateOrbitGlobals(next) {
  Object.assign(orbitGlobals, normalizeOrbitGlobals(next))
}
function updateOrbitSettings(next) {
  orbitSettings.value = cloneHouseValue(next)
}
function discardOrbitalChanges() {
  Object.assign(orbitGlobals, cloneHouseValue(persistedOrbitGlobals.value))
  orbitSettings.value = cloneHouseValue(persistedOrbitSettings.value)
  dashboardMessage.value = 'unsaved orbital changes discarded'
}
async function saveHousePayload(payload, message) {
  dashboardSaving.value = true
  dashboardMessage.value = ''
  try {
    const next = { ...houseSettings, orbit_globals: { ...orbitGlobals, initialized: true }, orbits: orbitSettings.value.map((setting) => ({ ...setting })) }
    if (payload.node) {
      const { node_id: nodeID, ...card } = payload.node
      if (nodeID === 'flowerpress') next.flowerpress = { description: card.description, date: card.date }
      else next.cards = { ...(next.cards || {}), [nodeID]: card }
    }
    if (payload.edges?.length) {
      const hidden = new Set(next.hidden_edges || [])
      for (const edge of payload.edges) {
        if (!edge.edge_id) continue
        if (edge.hidden) hidden.add(edge.edge_id)
        else hidden.delete(edge.edge_id)
      }
      next.hidden_edges = [...hidden]
    }
    houseSettings = await api('/api/settings/house', { method: 'PUT', body: JSON.stringify(next) })
    ingestResponse(buildHouse(await api('/api/w/house', { cache: 'no-store' }), houseSettings, session.site?.title || 'flowerpress'))
    dashboardMessage.value = message
  } catch (caught) {
    dashboardMessage.value = caught.message
  } finally {
    dashboardSaving.value = false
  }
}
function saveOrbits(message) {
  return saveHousePayload({}, message || 'orbital settings saved')
}
function saveNodeCard(payload) {
  return saveHousePayload(payload, 'node card saved')
}
function togglePause() {
  orbitGlobals.paused = !orbitGlobals.paused
}
function returnToPrevious() {
  void navigate(returnPath.value || '/projects', { bypassGuard: true })
}

onMounted(() => {
  const from = String(window.history.state?.from || '')
  returnPath.value = from.startsWith('/') && !from.startsWith('/house') ? from : '/projects'
  document.title = 'house — new origami.'
  let robots = document.querySelector('meta[name="robots"]')
  if (!robots) {
    robots = document.createElement('meta')
    robots.name = 'robots'
    document.head.appendChild(robots)
  }
  robots.dataset.houseOwned = 'true'
  robots.content = 'noindex, nofollow'
  void load()
})
onBeforeUnmount(() => {
  const robots = document.querySelector('meta[name="robots"][data-house-owned="true"]')
  robots?.remove()
})
</script>

<template>
  <section class="house-page">
    <header class="house-header">
      <div><h1>house</h1><p>digital rhizome - floral topology - total of {{ houseCount }} houses in the field</p></div>
      <nav>
        <button v-if="session.authenticated" type="button" @click="dashboardOpen = !dashboardOpen">{{ dashboardOpen ? 'close dashboard' : 'dashboard' }}</button>
        <button type="button" @click="togglePause">{{ orbitGlobals.paused ? 'resume motion' : 'pause motion' }}</button>
        <button type="button" @click="graphRef?.resetView()">reset view</button>
      </nav>
    </header>

    <HouseDashboard
      v-if="session.authenticated && dashboardOpen"
      :nodes="nodes"
      :edges="edges"
      :orbit-globals="orbitGlobals"
      :orbit-settings="orbitSettings"
      :saving="dashboardSaving"
      :message="dashboardMessage"
      @close="dashboardOpen = false"
      @update-orbit-globals="updateOrbitGlobals"
      @update-orbit-settings="updateOrbitSettings"
      @save-orbits="saveOrbits"
      @discard-orbits="discardOrbitalChanges"
      @save-node-card="saveNodeCard"
    />

    <p v-if="loading" class="house-loading">resolving associations…</p>
    <p v-else-if="error" class="field-error">{{ error }}</p>
    <HouseGraph v-else ref="graphRef" :nodes="nodes" :edges="edges" :orbit-globals="orbitGlobals" :orbit-settings="orbitSettings" />
    <p class="house-return"><button type="button" @click="returnToPrevious">← return</button></p>
  </section>
</template>
