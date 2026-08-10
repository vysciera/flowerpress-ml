<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { api } from '../lib/api.js'

const props = defineProps({
  projectSlug: { type: String, required: true },
  projectTitle: { type: String, default: 'collection' },
  projectImages: { type: Array, default: () => [] },
  selectedImageIds: { type: Array, default: () => [] },
})
const emit = defineEmits(['close'])

const LEGACY_PRESET_KEY = 'neworigami-contact-sheet-presets-v1'
const options = reactive({
  preset: 'sequence', page: 'letter', orientation: 'landscape', columns: 4,
  fit: 'contain', labels: ['number', 'title', 'date'], background: 'white', spacing: 'standard',
  pageName: '', title: '', subtitle: '', pageNumbers: true, margin: 'print', annotationLines: 0,
})
const orderedImages = ref([])
const loadingImages = ref(false)
const previewNonce = ref(0)
const previewURL = ref('')
const previewReady = ref(false)
const previewError = ref('')
const presetName = ref('')
const savedPresets = ref([])
const presetMessage = ref('')
const savingToMedia = ref(false)
const mediaSaveMessage = ref('')
const draggedImageIndex = ref(-1)
let previewTimer = 0

const activeImages = computed(() => orderedImages.value.filter((image) => image.included))
const pageClass = computed(() => `page-${options.page} orientation-${options.orientation}`)

function normalizeImage(image, index) {
  return {
    id: String(image.id || index + 1),
    url: image.url || image.display_url || image.original_url || '',
    title: image.title || 'untitled',
    date: image.date || '',
    included: true,
    mark: 'neutral',
  }
}
function resetSequence(images = props.projectImages) {
  const preferred = new Set(props.selectedImageIds.map(String))
  const hasPreferred = preferred.size > 0
  orderedImages.value = (images || []).map(normalizeImage).map((image) => ({
    ...image, included: hasPreferred ? preferred.has(image.id) : true,
  }))
}
async function loadSequence() {
  if (props.projectImages.length) { resetSequence(props.projectImages); return }
  loadingImages.value = true
  try {
    const data = await api(`/api/projects/${encodeURIComponent(props.projectSlug)}`)
    resetSequence(data.project?.images || [])
  } catch (caught) {
    previewError.value = caught instanceof Error ? caught.message : 'collection images unavailable'
  } finally {
    loadingImages.value = false
  }
}
async function loadSiteSettings() {
  try {
    const data = await api('/api/settings')
    options.pageName = data.settings?.site_title || 'new origami.'
  } catch {
    options.pageName = 'new origami.'
  }
}
function moveImage(index, delta) {
  const target = index + delta
  if (target < 0 || target >= orderedImages.value.length) return
  const next = [...orderedImages.value]
  ;[next[index], next[target]] = [next[target], next[index]]
  orderedImages.value = next
}
function dragImageStart(index, event) {
  draggedImageIndex.value = index
  event.dataTransfer.effectAllowed = 'move'
  event.dataTransfer.setData('text/plain', String(index))
}
function dropImage(target) {
  const source = draggedImageIndex.value
  draggedImageIndex.value = -1
  if (source < 0 || source >= orderedImages.value.length || source === target) return
  const next = [...orderedImages.value]
  const [image] = next.splice(source, 1)
  next.splice(target, 0, image)
  orderedImages.value = next
}
function includeAll(value) { orderedImages.value.forEach((image) => { image.included = value }) }
function setMark(image, mark) { image.mark = image.mark === mark ? 'neutral' : mark }
function clearMarks() { orderedImages.value.forEach((image) => { image.mark = 'neutral' }) }
function selectMarked() { orderedImages.value.forEach((image) => { image.included = image.mark === 'select' || image.mark === 'key' }) }
function hideRejects() { orderedImages.value.forEach((image) => { if (image.mark === 'reject') image.included = false }) }

function parameters(format, inline = false) {
  const params = new URLSearchParams({
    preset: options.preset, format, page: options.page, orientation: options.orientation,
    columns: String(options.columns), fit: options.fit, labels: options.labels.join(','),
    background: options.background, spacing: options.spacing, page_name: options.pageName,
    title: options.title, subtitle: options.subtitle, page_numbers: options.pageNumbers ? '1' : '0',
    margin: options.margin, annotation_lines: String(options.annotationLines),
    images: activeImages.value.map((image) => image.id).join(','),
  })
  if (inline) params.set('disposition', 'inline')
  if (inline) params.set('_preview', String(previewNonce.value))
  return params
}
const jpegURL = computed(() => `/api/projects/${encodeURIComponent(props.projectSlug)}/contact-sheet?${parameters('jpg').toString()}`)
const pdfURL = computed(() => `/api/projects/${encodeURIComponent(props.projectSlug)}/contact-sheet?${parameters('pdf').toString()}`)

function preview() {
  if (!activeImages.value.length) {
    previewReady.value = false
    previewURL.value = ''
    previewError.value = 'Select at least one saved image.'
    return
  }
  previewReady.value = false
  previewError.value = ''
  previewNonce.value += 1
  previewURL.value = `/api/projects/${encodeURIComponent(props.projectSlug)}/contact-sheet?${parameters('jpg', true).toString()}`
}
function schedulePreview() {
  window.clearTimeout(previewTimer)
  previewTimer = window.setTimeout(preview, 350)
}
function optionSnapshot() {
  return JSON.parse(JSON.stringify({
    ...options,
    sequence: orderedImages.value.map(({ id, included, mark }) => ({ id, included, mark })),
  }))
}
async function persistPresets() {
  const payload = savedPresets.value.slice(0, 12).map((preset) => ({
    name: preset.name,
    saved_at: typeof preset.savedAt === 'string' ? preset.savedAt : new Date(preset.savedAt || Date.now()).toISOString(),
    options: preset.options,
  }))
  const data = await api('/api/account/contact-sheet-presets', { method: 'PUT', body: JSON.stringify({ presets: payload }) })
  savedPresets.value = (data.presets || []).map((preset) => ({ name: preset.name, savedAt: preset.saved_at, options: preset.options || {} }))
}
async function loadPresets() {
  try {
    const data = await api('/api/account/contact-sheet-presets')
    savedPresets.value = (data.presets || []).map((preset) => ({ name: preset.name, savedAt: preset.saved_at, options: preset.options || {} }))
    if (!savedPresets.value.length) {
      let legacy = []
      try { legacy = JSON.parse(localStorage.getItem(LEGACY_PRESET_KEY) || '[]') } catch { legacy = [] }
      if (legacy.length) {
        savedPresets.value = legacy.slice(0, 12)
        await persistPresets()
        localStorage.removeItem(LEGACY_PRESET_KEY)
      }
    }
  } catch (caught) {
    presetMessage.value = caught instanceof Error ? caught.message : 'saved presets unavailable'
  }
}
async function savePreset() {
  const name = presetName.value.trim()
  if (!name) return
  const next = savedPresets.value.filter((preset) => preset.name !== name)
  next.unshift({ name, savedAt: new Date().toISOString(), options: optionSnapshot() })
  savedPresets.value = next.slice(0, 12)
  presetName.value = ''
  presetMessage.value = ''
  try { await persistPresets(); presetMessage.value = 'preset saved' }
  catch (caught) { presetMessage.value = caught instanceof Error ? caught.message : 'could not save preset' }
}
function applyPreset(preset) {
  const snapshot = preset?.options || {}
  for (const key of Object.keys(options)) {
    if (key in snapshot) options[key] = Array.isArray(snapshot[key]) ? [...snapshot[key]] : snapshot[key]
  }
  if (Array.isArray(snapshot.sequence)) {
    const order = new Map(snapshot.sequence.map((item, index) => [String(item.id), { ...item, index }]))
    orderedImages.value = [...orderedImages.value]
      .map((image) => ({
        ...image,
        included: order.has(image.id) ? Boolean(order.get(image.id).included) : image.included,
        mark: order.get(image.id)?.mark || image.mark || 'neutral',
      }))
      .sort((left, right) => (order.get(left.id)?.index ?? 9999) - (order.get(right.id)?.index ?? 9999))
  }
  preview()
}
async function removePreset(name) {
  savedPresets.value = savedPresets.value.filter((preset) => preset.name !== name)
  presetMessage.value = ''
  try { await persistPresets(); presetMessage.value = 'preset removed' }
  catch (caught) { presetMessage.value = caught instanceof Error ? caught.message : 'could not remove preset' }
}
async function saveToMedia() {
  if (!activeImages.value.length || savingToMedia.value) return
  savingToMedia.value = true
  mediaSaveMessage.value = ''
  try {
    const response = await fetch(jpegURL.value, { credentials: 'same-origin' })
    if (!response.ok) throw new Error(`contact sheet render failed (${response.status})`)
    const blob = await response.blob()
    const filename = `${props.projectSlug}-${options.preset}-contact-sheet.jpg`
    const form = new FormData()
    form.append('image', new File([blob], filename, { type: 'image/jpeg' }))
    const data = await api('/api/media', { method: 'POST', body: form, busy: true, busyMessage: 'saving contact sheet to media library...' })
    mediaSaveMessage.value = data?.message || 'saved to media library'
  } catch (caught) {
    mediaSaveMessage.value = caught instanceof Error ? caught.message : 'could not save contact sheet'
  } finally {
    savingToMedia.value = false
  }
}
function close() { emit('close') }
function onKeydown(event) { if (event.key === 'Escape') close() }

onMounted(async () => {
  await Promise.all([loadSequence(), loadSiteSettings(), loadPresets()])
  window.addEventListener('keydown', onKeydown)
  preview()
})
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown)
  window.clearTimeout(previewTimer)
})
watch(() => props.projectImages, (images) => { if (images?.length) resetSequence(images) }, { deep: true })
watch(options, schedulePreview, { deep: true })
watch(() => orderedImages.value.map(({ id, included }) => `${id}:${included ? 1 : 0}`).join('|'), schedulePreview)
</script>

<template>
  <div class="contact-sheet-workstation-overlay" @click.self="close">
    <section class="contact-sheet-workstation contact-sheet-workstation--expanded" role="dialog" aria-modal="true" :aria-label="`Contact sheet workstation for ${projectTitle}`">
      <header class="contact-sheet-workstation-header">
        <div><strong>contact sheet workstation</strong><small>{{ projectTitle }} · {{ activeImages.length }} selected</small></div>
        <button type="button" aria-label="Close contact sheet workstation" @click="close">X</button>
      </header>

      <div class="contact-sheet-workstation-layout contact-sheet-workstation-layout--expanded">
        <form class="contact-sheet-workstation-form" @submit.prevent="preview">
          <fieldset class="contact-sheet-control-group"><legend>document</legend>
            <label>page name<input v-model="options.pageName" placeholder="new origami."></label>
            <label>custom title<input v-model="options.title" :placeholder="projectTitle"></label>
            <label>subtitle<input v-model="options.subtitle" placeholder="optional"></label>
            <div class="contact-sheet-export-grid">
              <label>preset<select v-model="options.preset"><option value="sequence">sequence proof</option><option value="darkroom">darkroom</option><option value="archive">archival catalogue</option><option value="review">annotated review</option><option value="study">diptych / triptych study</option></select></label>
              <label>page<select v-model="options.page"><option value="letter">Letter</option><option value="a4">A4</option><option value="a3">A3</option></select></label>
              <label>orientation<select v-model="options.orientation"><option value="landscape">landscape</option><option value="portrait">portrait</option></select></label>
              <label>columns<input v-model.number="options.columns" type="number" min="2" max="8"></label>
              <label>image fitting<select v-model="options.fit"><option value="contain">contain</option><option value="crop">crop</option></select></label>
              <label>background<select v-model="options.background"><option value="white">white</option><option value="black">black</option><option value="transparent">transparent</option></select></label>
              <label>spacing<select v-model="options.spacing"><option value="compact">compact</option><option value="standard">standard</option><option value="generous">generous</option></select></label>
              <label>print margin<select v-model="options.margin"><option value="edge">narrow</option><option value="print">print safe</option><option value="wide">wide</option></select></label>
              <label>annotation lines<input v-model.number="options.annotationLines" type="number" min="0" max="8"></label>
              <label class="checkbox"><input v-model="options.pageNumbers" type="checkbox">page numbering</label>
            </div>
          </fieldset>

          <fieldset class="contact-sheet-labels"><legend>labels</legend><label><input v-model="options.labels" type="checkbox" value="number">sequence number</label><label><input v-model="options.labels" type="checkbox" value="title">title</label><label><input v-model="options.labels" type="checkbox" value="date">date</label><label><input v-model="options.labels" type="checkbox" value="filename">filename</label><label><input v-model="options.labels" type="checkbox" value="dimensions">dimensions</label></fieldset>

          <fieldset class="contact-sheet-sequence"><legend>sheet sequence + proofing</legend><p v-if="loadingImages" class="contact-sheet-sequence-status">loading saved collection images…</p>
            <div class="contact-sheet-sequence-tools"><button type="button" @click="includeAll(true)">select all</button><button type="button" @click="includeAll(false)">select none</button><button type="button" @click="selectMarked">select marked</button><button type="button" @click="hideRejects">hide rejects</button><button type="button" @click="clearMarks">clear marks</button><button type="button" @click="resetSequence">reset order</button></div>
            <ol>
              <li v-for="(image, index) in orderedImages" :key="image.id" :class="[{ omitted: !image.included }, `proof-${image.mark}`]" draggable="true" @dragstart="dragImageStart(index, $event)" @dragend="draggedImageIndex = -1" @dragover.prevent @drop="dropImage(index)">
                <label><input v-model="image.included" type="checkbox"><img :src="image.url" alt=""><span><strong>{{ image.title || 'untitled' }}</strong><small>{{ image.date || image.id }}</small></span></label>
                <div class="contact-sheet-proof-marks" aria-label="Proofing mark">
                  <button type="button" :class="{ active: image.mark === 'neutral' }" title="neutral" @click="setMark(image, 'neutral')">○</button>
                  <button type="button" :class="{ active: image.mark === 'select' }" title="select" @click="setMark(image, 'select')">●</button>
                  <button type="button" :class="{ active: image.mark === 'reject' }" title="reject" @click="setMark(image, 'reject')">×</button>
                  <button type="button" :class="{ active: image.mark === 'key' }" title="key image" @click="setMark(image, 'key')">★</button>
                </div>
                <div class="contact-sheet-order-actions"><button type="button" :disabled="index === 0" @click="moveImage(index, -1)">↑</button><button type="button" :disabled="index === orderedImages.length - 1" @click="moveImage(index, 1)">↓</button></div>
              </li>
            </ol>
            <small>Drag rows to resequence. Proofing marks are workstation-only until you use them to change selection.</small>
          </fieldset>

          <fieldset class="contact-sheet-saved-presets"><legend>saved presets</legend>
            <div class="inline-form"><input v-model="presetName" placeholder="preset name"><button type="button" @click="savePreset">save preset</button></div>
            <div class="contact-sheet-preset-list"><span v-for="preset in savedPresets" :key="preset.name"><button type="button" @click="applyPreset(preset)">{{ preset.name }}</button><button type="button" aria-label="Remove saved preset" @click="removePreset(preset.name)">×</button></span><small v-if="!savedPresets.length">No saved presets.</small></div>
            <small v-if="presetMessage">{{ presetMessage }}</small>
          </fieldset>
          <button type="submit">refresh preview</button>
          <small>The preview updates automatically. Unsaved image uploads are not included until the project is saved.</small>
        </form>

        <section class="contact-sheet-preview-panel contact-sheet-preview-panel--expanded">
          <header><strong>page preview</strong><span>{{ previewReady ? 'ready' : 'rendering' }}</span></header>
          <div class="contact-sheet-preview-viewport">
            <div class="contact-sheet-page-frame" :class="pageClass">
              <img v-if="previewURL" :key="previewURL" :src="previewURL" :alt="`Contact sheet preview for ${projectTitle}`" @load="previewReady = true; previewError = ''" @error="previewReady = false; previewError = 'preview unavailable'">
              <p v-if="previewError" class="field-error">{{ previewError }}</p><p v-else-if="!activeImages.length" class="contact-sheet-empty-preview">Select at least one saved image.</p>
            </div>
          </div>
          <footer><strong>output</strong><div><a class="html-button" :href="jpegURL">export JPEG</a><a class="html-button" :href="pdfURL">export PDF</a><button type="button" :disabled="savingToMedia || !activeImages.length" @click="saveToMedia">{{ savingToMedia ? 'saving…' : 'save to media library' }}</button></div><small v-if="mediaSaveMessage">{{ mediaSaveMessage }}</small></footer>
        </section>
      </div>
    </section>
  </div>
</template>
