<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import {
  ORBIT_PRESETS,
  clampHouseValue,
  cloneHouseValue,
  createHouseOrbitModel,
  defaultBinaryForm,
  defaultOrbitForm,
  defaultOrbitSettingFor,
  normalizeOrbitGlobals,
  normalizeOrbitSetting,
} from '../../lib/house-orbits.js'

const props = defineProps({
  nodes: { type: Array, default: () => [] },
  edges: { type: Array, default: () => [] },
  orbitGlobals: { type: Object, required: true },
  orbitSettings: { type: Array, default: () => [] },
  saving: { type: Boolean, default: false },
  message: { type: String, default: '' },
})
const emit = defineEmits(['close', 'update-orbit-globals', 'update-orbit-settings', 'save-orbits', 'discard-orbits', 'save-node-card'])

const position = ref({ x: 42, y: 86 })
const tab = ref('global')
const globalForm = reactive(normalizeOrbitGlobals(props.orbitGlobals))
const localSettings = ref(cloneHouseValue(props.orbitSettings))
const artifactEditorID = ref('')
const artifactSatelliteEditorID = ref('')
const binaryEditorKey = ref('')
const binarySatelliteEditorID = ref('')
const cardNodeID = ref('')
const cardSearch = ref('')
const cardEdges = ref([])
const artifactForm = reactive(defaultOrbitForm(false))
const artifactSatelliteForm = reactive(defaultOrbitForm(true))
const binaryForm = reactive(defaultBinaryForm())
const binarySatelliteForm = reactive(defaultOrbitForm(true))
const binaryCreateForm = reactive({ name: '', artifact_a_id: '', artifact_b_id: '' })
const cardForm = reactive({ label: '', override_label: false, description: '', date: '', comment: '', show_immediate_associations: true })
let dragOrigin = null

const nodeMap = computed(() => new Map(props.nodes.map((node) => [node.id, node])))
const model = computed(() => createHouseOrbitModel(props.nodes, localSettings.value, globalForm))
const artifactNodes = computed(() => model.value.singleArtifactNodes)
const binarySystems = computed(() => model.value.binarySystems)
const editedArtifact = computed(() => nodeMap.value.get(artifactEditorID.value) || null)
const editedBinary = computed(() => binarySystems.value.find((system) => system.key === binaryEditorKey.value) || null)
const artifactSatellites = computed(() => editedArtifact.value ? model.value.satelliteNodes.filter((node) => node.host_id === editedArtifact.value.id) : [])
const binarySatellites = computed(() => editedBinary.value ? model.value.satelliteNodes.filter((node) => editedBinary.value.memberIDs.includes(node.host_id)) : [])
const editedArtifactSatellite = computed(() => nodeMap.value.get(artifactSatelliteEditorID.value) || null)
const editedBinarySatellite = computed(() => nodeMap.value.get(binarySatelliteEditorID.value) || null)
const cardNode = computed(() => nodeMap.value.get(cardNodeID.value) || null)
const filteredCardNodes = computed(() => {
  const needle = cardSearch.value.trim().toLowerCase()
  return [...props.nodes]
    .filter((node) => !needle || `${node.label} ${node.subtitle || ''} ${node.kind}`.toLowerCase().includes(needle))
    .sort((left, right) => `${left.subtitle || left.kind} ${left.label}`.localeCompare(`${right.subtitle || right.kind} ${right.label}`))
})

watch(() => props.orbitGlobals, (value) => {
  const normalized = normalizeOrbitGlobals(value)
  if (JSON.stringify(normalized) === JSON.stringify(normalizeOrbitGlobals(globalForm))) return
  Object.assign(globalForm, normalized)
}, { deep: true })
watch(() => props.orbitSettings, (value) => {
  if (JSON.stringify(value) === JSON.stringify(localSettings.value)) return
  localSettings.value = cloneHouseValue(value)
  refreshEditors()
}, { deep: true })

function emitGlobals() {
  emit('update-orbit-globals', cloneHouseValue(globalForm))
}
function emitSettings() {
  emit('update-orbit-settings', cloneHouseValue(localSettings.value))
}
function replaceSetting(setting) {
  const node = nodeMap.value.get(setting.node_id)
  if (!node) return
  const normalized = normalizeOrbitSetting(setting, node, globalForm)
  localSettings.value = [...localSettings.value.filter((entry) => entry.node_id !== normalized.node_id), normalized]
  emitSettings()
}
function settingFor(node) {
  return model.value.orbitMap.get(node.id) || defaultOrbitSettingFor(node, globalForm)
}
function openTab(next) {
  tab.value = next
  if (next === 'artifacts' && !artifactEditorID.value && artifactNodes.value.length) selectArtifact(artifactNodes.value[0].id)
  if (next === 'binary' && !binaryEditorKey.value && binarySystems.value.length) selectBinary(binarySystems.value[0].key)
  if (next === 'cards' && !cardNodeID.value && filteredCardNodes.value.length) selectCardNode(filteredCardNodes.value[0])
}
function applyPreset(form, name, preview) {
  const preset = ORBIT_PRESETS[name]
  if (!preset) return
  Object.assign(form, preset)
  preview()
}
function selectArtifact(id) {
  artifactEditorID.value = id
  const node = nodeMap.value.get(id)
  if (!node) return
  Object.assign(artifactForm, defaultOrbitForm(false), settingFor(node), { node_id: id, mode: 'single', companion_id: '', binary_name: '' })
  const satellites = model.value.satelliteNodes.filter((satellite) => satellite.host_id === id)
  const selected = satellites.some((satellite) => satellite.id === artifactSatelliteEditorID.value) ? artifactSatelliteEditorID.value : (satellites[0]?.id || '')
  selectArtifactSatellite(selected)
}
function previewArtifact() {
  if (!editedArtifact.value) return
  replaceSetting({ ...artifactForm, node_id: editedArtifact.value.id, mode: 'single', companion_id: '', binary_name: '' })
}
function selectArtifactSatellite(id) {
  artifactSatelliteEditorID.value = id || ''
  const node = nodeMap.value.get(id)
  if (!node) {
    Object.assign(artifactSatelliteForm, defaultOrbitForm(true))
    return
  }
  Object.assign(artifactSatelliteForm, defaultOrbitForm(true), settingFor(node), { node_id: id, mode: 'single', companion_id: '' })
}
function previewArtifactSatellite() {
  if (!editedArtifactSatellite.value) return
  replaceSetting({ ...artifactSatelliteForm, node_id: editedArtifactSatellite.value.id, mode: 'single', companion_id: '' })
}
function mirroredBinarySettings(form) {
  const shared = {
    mode: 'binary',
    binary_name: form.binary_name,
    distance: form.distance,
    eccentricity: form.eccentricity,
    orientation: form.orientation,
    period_seconds: form.period_seconds,
    phase: form.phase,
    direction: form.direction,
    path_visibility: form.path_visibility,
    trail_enabled: form.trail_enabled,
    trail_length: form.trail_length,
    trail_opacity: form.trail_opacity,
    depth_enabled: form.depth_enabled,
    depth_strength: form.depth_strength,
    satellite_depth_influence: globalForm.default_satellite_depth,
    binary_distance_a: form.binary_distance_a,
    binary_distance_b: form.binary_distance_b,
    binary_period_seconds: form.binary_period_seconds,
    inner_eccentricity: form.inner_eccentricity,
    barycenter_x: form.barycenter_x,
    barycenter_y: form.barycenter_y,
  }
  return [
    normalizeOrbitSetting({ ...shared, node_id: form.artifact_a_id, companion_id: form.artifact_b_id }, nodeMap.value.get(form.artifact_a_id), globalForm),
    normalizeOrbitSetting({ ...shared, node_id: form.artifact_b_id, companion_id: form.artifact_a_id }, nodeMap.value.get(form.artifact_b_id), globalForm),
  ]
}
function previewBinary() {
  if (!binaryForm.artifact_a_id || !binaryForm.artifact_b_id) return
  const replacements = mirroredBinarySettings(binaryForm)
  const ids = new Set(replacements.map((setting) => setting.node_id))
  localSettings.value = [...localSettings.value.filter((entry) => !ids.has(entry.node_id)), ...replacements]
  emitSettings()
}
function createBinary() {
  const first = binaryCreateForm.artifact_a_id
  const second = binaryCreateForm.artifact_b_id
  if (!first || !second || first === second) return
  if (model.value.binaryMembership.has(first) || model.value.binaryMembership.has(second)) return
  const ids = [first, second].sort()
  const firstSetting = settingFor(nodeMap.value.get(ids[0]))
  Object.assign(binaryForm, defaultBinaryForm(), {
    key: ids.join('|'),
    artifact_a_id: ids[0],
    artifact_b_id: ids[1],
    binary_name: binaryCreateForm.name.trim() || `${nodeMap.value.get(ids[0])?.label || 'artifact A'} + ${nodeMap.value.get(ids[1])?.label || 'artifact B'}`,
    distance: firstSetting.distance,
    eccentricity: firstSetting.eccentricity,
    orientation: firstSetting.orientation,
    period_seconds: firstSetting.period_seconds,
    phase: firstSetting.phase,
    direction: firstSetting.direction,
    path_visibility: firstSetting.path_visibility,
    trail_enabled: firstSetting.trail_enabled,
    trail_length: firstSetting.trail_length,
    trail_opacity: firstSetting.trail_opacity,
    depth_enabled: firstSetting.depth_enabled,
    depth_strength: firstSetting.depth_strength,
  })
  previewBinary()
  binaryEditorKey.value = ids.join('|')
  binaryCreateForm.name = ''
  binaryCreateForm.artifact_a_id = ''
  binaryCreateForm.artifact_b_id = ''
  selectBinary(binaryEditorKey.value)
}
function selectBinary(key) {
  binaryEditorKey.value = key
  const system = binarySystems.value.find((entry) => entry.key === key)
  if (!system) return
  Object.assign(binaryForm, defaultBinaryForm(), {
    key: system.key,
    artifact_a_id: system.memberIDs[0],
    artifact_b_id: system.memberIDs[1],
    ...system.config,
    binary_name: system.config.binary_name || system.label,
  })
  const satellites = model.value.satelliteNodes.filter((satellite) => system.memberIDs.includes(satellite.host_id))
  const selected = satellites.some((satellite) => satellite.id === binarySatelliteEditorID.value) ? binarySatelliteEditorID.value : (satellites[0]?.id || '')
  selectBinarySatellite(selected)
}
function removeBinary() {
  if (!editedBinary.value) return
  const memberIDs = new Set(editedBinary.value.memberIDs)
  const next = localSettings.value.filter((entry) => !memberIDs.has(entry.node_id))
  for (const id of editedBinary.value.memberIDs) {
    const node = nodeMap.value.get(id)
    next.push(normalizeOrbitSetting({ ...defaultOrbitSettingFor(node, globalForm), node_id: id, mode: 'single', companion_id: '', binary_name: '' }, node, globalForm))
  }
  localSettings.value = next
  binaryEditorKey.value = ''
  binarySatelliteEditorID.value = ''
  emitSettings()
}
function selectBinarySatellite(id) {
  binarySatelliteEditorID.value = id || ''
  const node = nodeMap.value.get(id)
  if (!node) {
    Object.assign(binarySatelliteForm, defaultOrbitForm(true))
    return
  }
  Object.assign(binarySatelliteForm, defaultOrbitForm(true), settingFor(node), { node_id: id, mode: 'single', companion_id: '' })
}
function previewBinarySatellite() {
  if (!editedBinarySatellite.value) return
  replaceSetting({ ...binarySatelliteForm, node_id: editedBinarySatellite.value.id, mode: 'single', companion_id: '' })
}
function resetAllToGlobals() {
  const next = []
  for (const artifact of model.value.artifactNodes) {
    const system = model.value.binaryMembership.get(artifact.id)
    if (system) {
      const current = settingFor(artifact)
      next.push(normalizeOrbitSetting({
        ...current,
        distance: globalForm.artifact_distance,
        eccentricity: globalForm.artifact_eccentricity,
        orientation: globalForm.artifact_orientation,
        period_seconds: globalForm.artifact_period_seconds,
        direction: globalForm.artifact_direction,
        trail_enabled: globalForm.trail_enabled,
        trail_length: globalForm.trail_length,
        trail_opacity: globalForm.trail_opacity,
        depth_enabled: globalForm.depth_enabled,
        satellite_depth_influence: globalForm.default_satellite_depth,
      }, artifact, globalForm))
    } else next.push(normalizeOrbitSetting(defaultOrbitSettingFor(artifact, globalForm), artifact, globalForm))
  }
  for (const satellite of model.value.satelliteNodes) next.push(normalizeOrbitSetting(defaultOrbitSettingFor(satellite, globalForm), satellite, globalForm))
  localSettings.value = next
  emitSettings()
  refreshEditors()
}
function refreshEditors() {
  if (artifactEditorID.value) selectArtifact(artifactEditorID.value)
  if (binaryEditorKey.value) selectBinary(binaryEditorKey.value)
}
function globalChanged() {
  Object.assign(globalForm, normalizeOrbitGlobals(globalForm))
  emitGlobals()
}
function selectCardNode(node) {
  cardNodeID.value = node.id
  Object.assign(cardForm, {
    label: node.label_overridden ? node.label : (node.default_label || node.label),
    override_label: node.label_overridden === true,
    description: node.description || '',
    date: node.date || '',
    comment: node.comment || '',
    show_immediate_associations: node.show_immediate_associations !== false,
  })
  cardEdges.value = props.edges
    .filter((edge) => edge.source === node.id || edge.target === node.id)
    .map((edge) => ({ edge_id: edge.id, label: edge.label, visible: edge.visible !== false, node: nodeMap.value.get(edge.source === node.id ? edge.target : edge.source) }))
    .filter((entry) => entry.node)
}
function associationHeading(node) {
  return node?.kind === 'artifact' ? 'satellites' : 'visible associations'
}
function displayNodeType(node) {
  return node?.subtitle || node?.kind || 'node'
}
function projectMarkClass(node) {
  return ['article', 'photographic', 'document', 'collection', 'artifact', 'application'].includes(node?.kind) ? `project-type-mark--${node.kind}` : ''
}
function saveCard() {
  if (!cardNode.value) return
  emit('save-node-card', {
    node: {
      node_id: cardNode.value.id,
      label: cardForm.override_label ? cardForm.label : '',
      override_label: cardForm.override_label,
      description: cardForm.description,
      date: cardForm.date,
      comment: cardForm.comment,
      hide_associations: !cardForm.show_immediate_associations,
    },
    edges: cardEdges.value.map((edge) => ({ edge_id: edge.edge_id, hidden: !edge.visible })),
  })
}
function beginDrag(event) {
  if (event.button !== 0 || event.target.closest('button, input, select, textarea, a')) return
  dragOrigin = { x: event.clientX, y: event.clientY, left: position.value.x, top: position.value.y }
}
function moveDrag(event) {
  if (!dragOrigin) return
  const width = Math.min(980, window.innerWidth - 24)
  const height = Math.min(780, window.innerHeight - 24)
  position.value = {
    x: clampHouseValue(dragOrigin.left + event.clientX - dragOrigin.x, 8, Math.max(8, window.innerWidth - width - 8)),
    y: clampHouseValue(dragOrigin.top + event.clientY - dragOrigin.y, 8, Math.max(8, window.innerHeight - height - 8)),
  }
}
function endDrag() { dragOrigin = null }

onMounted(() => {
  window.addEventListener('pointermove', moveDrag)
  window.addEventListener('pointerup', endDrag)
})
onBeforeUnmount(() => {
  window.removeEventListener('pointermove', moveDrag)
  window.removeEventListener('pointerup', endDrag)
})
</script>

<template>
  <section class="house-dashboard house-dashboard--floating" :style="{ left: `${position.x}px`, top: `${position.y}px` }">
    <header class="house-dashboard-drag-handle" @pointerdown="beginDrag">
      <div><h2>house dashboard</h2><p>Graph animation is isolated from this panel. All orbital changes preview live.</p></div>
      <div class="house-dashboard-header-actions"><span v-if="message" aria-live="polite">{{ message }}</span><button type="button" @click="emit('close')">X</button></div>
    </header>

    <nav class="house-dashboard-tabs" aria-label="House dashboard sections">
      <button type="button" :class="{ active: tab === 'global' }" @click="openTab('global')">global orbit</button>
      <button type="button" :class="{ active: tab === 'artifacts' }" @click="openTab('artifacts')">artifact systems</button>
      <button type="button" :class="{ active: tab === 'binary' }" @click="openTab('binary')">binary systems</button>
      <button type="button" :class="{ active: tab === 'cards' }" @click="openTab('cards')">node cards</button>
    </nav>

    <div class="house-dashboard-content">
      <form v-if="tab === 'global'" class="house-orbit-board" @input="globalChanged" @change="globalChanged" @submit.prevent="emit('save-orbits', 'global orbital configuration saved')">
        <header><div><h3>global orbital configuration</h3><p>Playback and reset values. Path visibility remains an individual system setting.</p></div></header>
        <section>
          <h4>playback / depth</h4>
          <label>motion scale<input v-model.number="globalForm.motion_scale" type="range" min="0.1" max="4" step="0.05"><small>{{ globalForm.motion_scale.toFixed(2) }}×</small></label>
          <label>satellite depth influence<input v-model.number="globalForm.default_satellite_depth" type="range" min="0" max="1" step="0.05"><small>{{ globalForm.default_satellite_depth.toFixed(2) }}</small></label>
          <label class="house-dashboard-check"><input v-model="globalForm.paused" type="checkbox"><span>pause orbital motion</span></label>
          <label class="house-dashboard-check"><input v-model="globalForm.depth_enabled" type="checkbox"><span>enable orbital depth by default</span></label>
          <label class="house-dashboard-check"><input v-model="globalForm.depth_occlusion" type="checkbox"><span>allow topology occlusion</span></label>
          <label class="house-dashboard-check"><input v-model="globalForm.reduced_motion" type="checkbox"><span>reduced motion override</span></label>
        </section>
        <section>
          <h4>trails</h4>
          <label>artifact trail length<input v-model.number="globalForm.trail_length" type="range" min="0" max="100"><small>{{ globalForm.trail_length }}%</small></label>
          <label>satellite trail length<input v-model.number="globalForm.satellite_trail_length" type="range" min="0" max="100"><small>{{ globalForm.satellite_trail_length }}%</small></label>
          <label>trail opacity<input v-model.number="globalForm.trail_opacity" type="range" min="0" max="100"><small>{{ globalForm.trail_opacity }}%</small></label>
          <label class="house-dashboard-check"><input v-model="globalForm.trail_enabled" type="checkbox"><span>enable trails by default</span></label>
        </section>
        <section>
          <h4>artifact reset values</h4>
          <label>distance<input v-model.number="globalForm.artifact_distance" type="range" min="150" max="620"><small>{{ globalForm.artifact_distance }}</small></label>
          <label>eccentricity<input v-model.number="globalForm.artifact_eccentricity" type="range" min="0" max="0.85" step="0.01"><small>{{ globalForm.artifact_eccentricity.toFixed(2) }}</small></label>
          <label>orientation<input v-model.number="globalForm.artifact_orientation" type="range" min="-180" max="180"><small>{{ globalForm.artifact_orientation }}°</small></label>
          <label>period<input v-model.number="globalForm.artifact_period_seconds" type="range" min="24" max="240"><small>{{ globalForm.artifact_period_seconds }}s</small></label>
          <label>direction<select v-model.number="globalForm.artifact_direction"><option :value="1">clockwise</option><option :value="-1">counterclockwise</option></select></label>
        </section>
        <section>
          <h4>satellite reset values</h4>
          <label>distance<input v-model.number="globalForm.satellite_distance" type="range" min="18" max="180"><small>{{ globalForm.satellite_distance }}</small></label>
          <label>eccentricity<input v-model.number="globalForm.satellite_eccentricity" type="range" min="0" max="0.85" step="0.01"><small>{{ globalForm.satellite_eccentricity.toFixed(2) }}</small></label>
          <label>orientation<input v-model.number="globalForm.satellite_orientation" type="range" min="-180" max="180"><small>{{ globalForm.satellite_orientation }}°</small></label>
          <label>period<input v-model.number="globalForm.satellite_period_seconds" type="range" min="4" max="120"><small>{{ globalForm.satellite_period_seconds }}s</small></label>
          <label>direction<select v-model.number="globalForm.satellite_direction"><option :value="1">clockwise</option><option :value="-1">counterclockwise</option></select></label>
        </section>
        <footer><button type="button" @click="resetAllToGlobals">reset all systems to these values</button><button type="button" @click="emit('discard-orbits')">discard unsaved changes</button><button type="submit" :disabled="saving">{{ saving ? 'saving…' : 'save global configuration' }}</button></footer>
      </form>

      <form v-else-if="tab === 'artifacts'" class="house-orbit-board" @submit.prevent="emit('save-orbits', 'artifact system saved')">
        <header><div><h3>artifact orbital configuration</h3><p>Satellite orbits are nested under their host artifact.</p></div><label>artifact<select v-model="artifactEditorID" @change="selectArtifact(artifactEditorID)"><option value="">select artifact</option><option v-for="artifact in artifactNodes" :key="artifact.id" :value="artifact.id">{{ artifact.label }}</option></select></label></header>
        <template v-if="editedArtifact">
          <section class="house-orbit-controls" @input="previewArtifact" @change="previewArtifact">
            <h4>{{ editedArtifact.label }}</h4>
            <label>preset<select @change="applyPreset(artifactForm, $event.target.value, previewArtifact)"><option value="">select preset</option><option v-for="(preset, key) in ORBIT_PRESETS" :key="key" :value="key">{{ key }}</option></select></label>
            <label>distance<input v-model.number="artifactForm.distance" type="range" min="150" max="620"><small>{{ artifactForm.distance }}</small></label>
            <label>eccentricity<input v-model.number="artifactForm.eccentricity" type="range" min="0" max="0.85" step="0.01"><small>{{ artifactForm.eccentricity.toFixed(2) }}</small></label>
            <label>orientation<input v-model.number="artifactForm.orientation" type="range" min="-180" max="180"><small>{{ artifactForm.orientation }}°</small></label>
            <label>period<input v-model.number="artifactForm.period_seconds" type="range" min="24" max="240"><small>{{ artifactForm.period_seconds }}s</small></label>
            <label>phase<input v-model.number="artifactForm.phase" type="range" min="0" max="1" step="0.01"><small>{{ artifactForm.phase.toFixed(2) }}</small></label>
            <label>direction<select v-model.number="artifactForm.direction"><option :value="1">clockwise</option><option :value="-1">counterclockwise</option></select></label>
            <label>barycenter horizontal offset<input v-model.number="artifactForm.barycenter_x" type="range" min="-240" max="240"><small>{{ artifactForm.barycenter_x }}</small></label>
            <label>barycenter vertical offset<input v-model.number="artifactForm.barycenter_y" type="range" min="-240" max="240"><small>{{ artifactForm.barycenter_y }}</small></label>
            <label>path visibility<select v-model="artifactForm.path_visibility"><option value="trail-only">trail only</option><option value="selected-only">selected only</option><option value="always-visible">always visible</option><option value="hidden">hidden</option></select></label>
            <label>trail length<input v-model.number="artifactForm.trail_length" type="range" min="0" max="100"><small>{{ artifactForm.trail_length }}%</small></label>
            <label>trail opacity<input v-model.number="artifactForm.trail_opacity" type="range" min="0" max="100"><small>{{ artifactForm.trail_opacity }}%</small></label>
            <label>depth strength<input v-model.number="artifactForm.depth_strength" type="range" min="0" max="1" step="0.05"><small>{{ artifactForm.depth_strength.toFixed(2) }}</small></label>
            <label class="house-dashboard-check"><input v-model="artifactForm.trail_enabled" type="checkbox"><span>show trail</span></label>
            <label class="house-dashboard-check"><input v-model="artifactForm.depth_enabled" type="checkbox"><span>participate in depth</span></label>
          </section>
          <section class="house-satellite-subview">
            <header><div><h4>satellite orbits</h4><p>Choose one satellite belonging to this Artifact.</p></div><label>satellite<select v-model="artifactSatelliteEditorID" @change="selectArtifactSatellite(artifactSatelliteEditorID)"><option value="">select satellite</option><option v-for="satellite in artifactSatellites" :key="satellite.id" :value="satellite.id">{{ satellite.label }}</option></select></label></header>
            <div v-if="editedArtifactSatellite" class="house-orbit-controls" @input="previewArtifactSatellite" @change="previewArtifactSatellite">
              <h4>{{ editedArtifactSatellite.label }}</h4>
              <label>distance<input v-model.number="artifactSatelliteForm.distance" type="range" min="18" max="180"><small>{{ artifactSatelliteForm.distance }}</small></label>
              <label>eccentricity<input v-model.number="artifactSatelliteForm.eccentricity" type="range" min="0" max="0.85" step="0.01"><small>{{ artifactSatelliteForm.eccentricity.toFixed(2) }}</small></label>
              <label>orientation<input v-model.number="artifactSatelliteForm.orientation" type="range" min="-180" max="180"><small>{{ artifactSatelliteForm.orientation }}°</small></label>
              <label>period<input v-model.number="artifactSatelliteForm.period_seconds" type="range" min="4" max="120"><small>{{ artifactSatelliteForm.period_seconds }}s</small></label>
              <label>phase<input v-model.number="artifactSatelliteForm.phase" type="range" min="0" max="1" step="0.01"><small>{{ artifactSatelliteForm.phase.toFixed(2) }}</small></label>
              <label>direction<select v-model.number="artifactSatelliteForm.direction"><option :value="1">clockwise</option><option :value="-1">counterclockwise</option></select></label>
              <label>barycenter horizontal offset<input v-model.number="artifactSatelliteForm.barycenter_x" type="range" min="-240" max="240"><small>{{ artifactSatelliteForm.barycenter_x }}</small></label>
              <label>barycenter vertical offset<input v-model.number="artifactSatelliteForm.barycenter_y" type="range" min="-240" max="240"><small>{{ artifactSatelliteForm.barycenter_y }}</small></label>
              <label>path visibility<select v-model="artifactSatelliteForm.path_visibility"><option value="trail-only">trail only</option><option value="selected-only">selected only</option><option value="always-visible">always visible</option><option value="hidden">hidden</option></select></label>
              <label>trail length<input v-model.number="artifactSatelliteForm.trail_length" type="range" min="0" max="100"><small>{{ artifactSatelliteForm.trail_length }}%</small></label>
              <label>trail opacity<input v-model.number="artifactSatelliteForm.trail_opacity" type="range" min="0" max="100"><small>{{ artifactSatelliteForm.trail_opacity }}%</small></label>
              <label>local depth<input v-model.number="artifactSatelliteForm.satellite_depth_influence" type="range" min="0" max="1" step="0.05"><small>{{ artifactSatelliteForm.satellite_depth_influence.toFixed(2) }}</small></label>
            </div>
            <p v-else class="house-dashboard-empty">This Artifact has no selected satellite.</p>
          </section>
          <footer><button type="button" @click="emit('discard-orbits')">discard unsaved changes</button><button type="submit" :disabled="saving">{{ saving ? 'saving…' : 'save artifact and satellite settings' }}</button></footer>
        </template>
        <p v-else class="house-dashboard-empty">Select a non-binary Artifact.</p>
      </form>

      <section v-else-if="tab === 'binary'" class="house-orbit-board">
        <header><div><h3>binary artifact systems</h3><p>Name a system, choose two Artifacts, and configure its shared barycenter.</p></div></header>
        <form class="house-binary-create house-binary-create--named" @submit.prevent="createBinary">
          <label>system name<input v-model.trim="binaryCreateForm.name" maxlength="160" placeholder="optional"></label>
          <label>artifact A<select v-model="binaryCreateForm.artifact_a_id"><option value="">select artifact</option><option v-for="artifact in artifactNodes" :key="artifact.id" :value="artifact.id">{{ artifact.label }}</option></select></label>
          <label>artifact B<select v-model="binaryCreateForm.artifact_b_id"><option value="">select artifact</option><option v-for="artifact in artifactNodes.filter((item) => item.id !== binaryCreateForm.artifact_a_id)" :key="artifact.id" :value="artifact.id">{{ artifact.label }}</option></select></label>
          <button type="submit">create binary system</button>
        </form>
        <div v-if="binarySystems.length" class="house-binary-roster"><button v-for="system in binarySystems" :key="system.key" type="button" :class="{ active: binaryEditorKey === system.key }" @click="selectBinary(system.key)"><span>binary system</span><strong>{{ system.label }}</strong></button></div>
        <form v-if="editedBinary" @submit.prevent="emit('save-orbits', 'binary system saved')">
          <div class="house-orbit-controls" @input="previewBinary" @change="previewBinary">
            <h4>{{ editedBinary.label }}</h4>
            <label>system name<input v-model.trim="binaryForm.binary_name" maxlength="160"></label>
            <label>outer distance<input v-model.number="binaryForm.distance" type="range" min="150" max="620"><small>{{ binaryForm.distance }}</small></label>
            <label>outer eccentricity<input v-model.number="binaryForm.eccentricity" type="range" min="0" max="0.85" step="0.01"><small>{{ binaryForm.eccentricity.toFixed(2) }}</small></label>
            <label>outer orientation<input v-model.number="binaryForm.orientation" type="range" min="-180" max="180"><small>{{ binaryForm.orientation }}°</small></label>
            <label>outer period<input v-model.number="binaryForm.period_seconds" type="range" min="24" max="240"><small>{{ binaryForm.period_seconds }}s</small></label>
            <label>outer phase<input v-model.number="binaryForm.phase" type="range" min="0" max="1" step="0.01"><small>{{ binaryForm.phase.toFixed(2) }}</small></label>
            <label>direction<select v-model.number="binaryForm.direction"><option :value="1">clockwise</option><option :value="-1">counterclockwise</option></select></label>
            <label>outer barycenter horizontal offset<input v-model.number="binaryForm.barycenter_x" type="range" min="-240" max="240"><small>{{ binaryForm.barycenter_x }}</small></label>
            <label>outer barycenter vertical offset<input v-model.number="binaryForm.barycenter_y" type="range" min="-240" max="240"><small>{{ binaryForm.barycenter_y }}</small></label>
            <label>artifact A from barycenter<input v-model.number="binaryForm.binary_distance_a" type="range" min="8" max="250"><small>{{ binaryForm.binary_distance_a }}</small></label>
            <label>artifact B from barycenter<input v-model.number="binaryForm.binary_distance_b" type="range" min="8" max="250"><small>{{ binaryForm.binary_distance_b }}</small></label>
            <label>inner eccentricity<input v-model.number="binaryForm.inner_eccentricity" type="range" min="0" max="0.85" step="0.01"><small>{{ binaryForm.inner_eccentricity.toFixed(2) }}</small></label>
            <label>binary period<input v-model.number="binaryForm.binary_period_seconds" type="range" min="4" max="120"><small>{{ binaryForm.binary_period_seconds }}s</small></label>
            <label>path visibility<select v-model="binaryForm.path_visibility"><option value="trail-only">trail only</option><option value="selected-only">selected only</option><option value="always-visible">always visible</option><option value="hidden">hidden</option></select></label>
            <label>trail length<input v-model.number="binaryForm.trail_length" type="range" min="0" max="100"><small>{{ binaryForm.trail_length }}%</small></label>
            <label>trail opacity<input v-model.number="binaryForm.trail_opacity" type="range" min="0" max="100"><small>{{ binaryForm.trail_opacity }}%</small></label>
            <label>depth strength<input v-model.number="binaryForm.depth_strength" type="range" min="0" max="1" step="0.05"><small>{{ binaryForm.depth_strength.toFixed(2) }}</small></label>
          </div>
          <section class="house-satellite-subview">
            <header><div><h4>system satellite orbits</h4><p>Satellites from both member Artifacts share this system but retain individual orbit settings.</p></div><label>satellite<select v-model="binarySatelliteEditorID" @change="selectBinarySatellite(binarySatelliteEditorID)"><option value="">select satellite</option><option v-for="satellite in binarySatellites" :key="satellite.id" :value="satellite.id">{{ satellite.label }}</option></select></label></header>
            <div v-if="editedBinarySatellite" class="house-orbit-controls" @input="previewBinarySatellite" @change="previewBinarySatellite">
              <h4>{{ editedBinarySatellite.label }}</h4>
              <label>distance<input v-model.number="binarySatelliteForm.distance" type="range" min="18" max="180"><small>{{ binarySatelliteForm.distance }}</small></label>
              <label>eccentricity<input v-model.number="binarySatelliteForm.eccentricity" type="range" min="0" max="0.85" step="0.01"><small>{{ binarySatelliteForm.eccentricity.toFixed(2) }}</small></label>
              <label>orientation<input v-model.number="binarySatelliteForm.orientation" type="range" min="-180" max="180"><small>{{ binarySatelliteForm.orientation }}°</small></label>
              <label>period<input v-model.number="binarySatelliteForm.period_seconds" type="range" min="4" max="120"><small>{{ binarySatelliteForm.period_seconds }}s</small></label>
              <label>phase<input v-model.number="binarySatelliteForm.phase" type="range" min="0" max="1" step="0.01"><small>{{ binarySatelliteForm.phase.toFixed(2) }}</small></label>
              <label>direction<select v-model.number="binarySatelliteForm.direction"><option :value="1">clockwise</option><option :value="-1">counterclockwise</option></select></label>
              <label>barycenter horizontal offset<input v-model.number="binarySatelliteForm.barycenter_x" type="range" min="-240" max="240"><small>{{ binarySatelliteForm.barycenter_x }}</small></label>
              <label>barycenter vertical offset<input v-model.number="binarySatelliteForm.barycenter_y" type="range" min="-240" max="240"><small>{{ binarySatelliteForm.barycenter_y }}</small></label>
              <label>path visibility<select v-model="binarySatelliteForm.path_visibility"><option value="trail-only">trail only</option><option value="selected-only">selected only</option><option value="always-visible">always visible</option><option value="hidden">hidden</option></select></label>
              <label>trail length<input v-model.number="binarySatelliteForm.trail_length" type="range" min="0" max="100"><small>{{ binarySatelliteForm.trail_length }}%</small></label>
              <label>trail opacity<input v-model.number="binarySatelliteForm.trail_opacity" type="range" min="0" max="100"><small>{{ binarySatelliteForm.trail_opacity }}%</small></label>
              <label>local depth<input v-model.number="binarySatelliteForm.satellite_depth_influence" type="range" min="0" max="1" step="0.05"><small>{{ binarySatelliteForm.satellite_depth_influence.toFixed(2) }}</small></label>
            </div>
          </section>
          <footer><button type="button" @click="removeBinary">remove binary system</button><button type="button" @click="emit('discard-orbits')">discard unsaved changes</button><button type="submit" :disabled="saving">{{ saving ? 'saving…' : 'save binary system and satellites' }}</button></footer>
        </form>
        <p v-else class="house-dashboard-empty">Create or select a binary system.</p>
      </section>

      <section v-else class="house-card-board">
        <aside class="house-dashboard-roster"><label>find node<input v-model="cardSearch" type="search" placeholder="title or type"></label><div><button v-for="node in filteredCardNodes" :key="node.id" type="button" :class="{ active: cardNodeID === node.id }" @click="selectCardNode(node)"><span>{{ displayNodeType(node) }}</span><strong>{{ node.label }}</strong></button></div></aside>
        <form v-if="cardNode" class="house-dashboard-editor" @submit.prevent="saveCard">
          <div class="house-dashboard-identity"><span class="project-type-mark" :class="projectMarkClass(cardNode)">{{ displayNodeType(cardNode) }}</span><strong>{{ cardNode.default_label || cardNode.label }}</strong></div>
          <label class="span-two house-dashboard-card-toggle"><input v-model="cardForm.override_label" type="checkbox"><span><strong>override archive title</strong><small>Leave disabled so project title changes automatically appear in House.</small></span></label>
          <label>display title<input v-model="cardForm.label" :disabled="!cardForm.override_label" :placeholder="cardNode.default_label || cardNode.label"></label>
          <label>date<input v-model="cardForm.date" :placeholder="cardNode.default_date || 'archive value'"></label>
          <label class="span-two">description<textarea v-model="cardForm.description" rows="4" :placeholder="cardNode.default_description || 'archive value'"></textarea></label>
          <label class="span-two">comment<textarea v-model="cardForm.comment" rows="3" placeholder="optional visitor-facing note"></textarea></label>
          <label class="span-two house-dashboard-card-toggle"><input v-model="cardForm.show_immediate_associations" type="checkbox"><span><strong>show {{ associationHeading(cardNode) }} on node card</strong><small>The graph remains unchanged when this section is hidden.</small></span></label>
          <fieldset v-if="cardEdges.length" class="house-dashboard-associations"><legend>{{ associationHeading(cardNode) }}</legend><label v-for="edge in cardEdges" :key="edge.edge_id"><input v-model="edge.visible" type="checkbox"><span><strong>{{ edge.node.label }}</strong><small>{{ edge.label }} · {{ displayNodeType(edge.node) }}</small></span></label></fieldset>
          <button type="submit" :disabled="saving">{{ saving ? 'saving…' : 'save node card' }}</button>
        </form>
      </section>
    </div>
  </section>
</template>
