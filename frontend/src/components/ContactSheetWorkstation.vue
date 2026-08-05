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

const PRESET_KEY = 'neworigami-contact-sheet-presets-v1'
const options = reactive({
  preset: 'sequence', page: 'letter', orientation: 'landscape', columns: 4,
  fit: 'contain', labels: ['number', 'title', 'date'], background: 'white', spacing: 'standard',
  title: '', subtitle: '', pageNumbers: true, margin: 'print', annotationLines: 0,
})
const orderedImages = ref([])
const loadingImages = ref(false)
const previewNonce = ref(0)
const previewURL = ref('')
const previewReady = ref(false)
const previewError = ref('')
const presetName = ref('')
const savedPresets = ref([])

const activeImages = computed(() => orderedImages.value.filter((image) => image.included))
const pageClass = computed(() => `page-${options.page} orientation-${options.orientation}`)

function normalizeImage(image, index) {
  return {
    id: String(image.id || index + 1), url: image.url || image.display_url || image.original_url || '', title: image.title || 'untitled',
    date: image.date || '', included: true,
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
    const images = data.project?.images || []
    resetSequence(images)
  } catch (caught) {
    previewError.value = caught instanceof Error ? caught.message : 'collection images unavailable'
  } finally {
    loadingImages.value = false
  }
}
function moveImage(index, delta) {
  const target = index + delta
  if (target < 0 || target >= orderedImages.value.length) return
  const next = [...orderedImages.value]
  ;[next[index], next[target]] = [next[target], next[index]]
  orderedImages.value = next
}
function includeAll(value) { orderedImages.value.forEach((image) => { image.included = value }) }
function parameters(format, inline = false) {
  const params = new URLSearchParams({
    preset: options.preset, format, page: options.page, orientation: options.orientation,
    columns: String(options.columns), fit: options.fit, labels: options.labels.join(','),
    background: options.background, spacing: options.spacing, title: options.title,
    subtitle: options.subtitle, page_numbers: options.pageNumbers ? '1' : '0', margin: options.margin,
    annotation_lines: String(options.annotationLines), images: activeImages.value.map((image) => image.id).join(','),
  })
  if (inline) params.set('disposition', 'inline')
  if (inline) params.set('_preview', String(previewNonce.value))
  return params
}
const jpegURL = computed(() => `/api/projects/${encodeURIComponent(props.projectSlug)}/contact-sheet?${parameters('jpg').toString()}`)
const pdfURL = computed(() => `/api/projects/${encodeURIComponent(props.projectSlug)}/contact-sheet?${parameters('pdf').toString()}`)

function preview() {
  if (!activeImages.value.length) { previewError.value = 'Select at least one saved image.'; return }
  previewReady.value = false
  previewError.value = ''
  previewNonce.value += 1
  previewURL.value = `/api/projects/${encodeURIComponent(props.projectSlug)}/contact-sheet?${parameters('jpg', true).toString()}`
}
function optionSnapshot() {
  return JSON.parse(JSON.stringify({ ...options, sequence: orderedImages.value.map(({ id, included }) => ({ id, included })) }))
}
function loadLocalState() {
  try { savedPresets.value = JSON.parse(localStorage.getItem(PRESET_KEY) || '[]') } catch { savedPresets.value = [] }
}
function savePreset() {
  const name = presetName.value.trim()
  if (!name) return
  const next = savedPresets.value.filter((preset) => preset.name !== name)
  next.unshift({ name, savedAt: Date.now(), options: optionSnapshot() })
  savedPresets.value = next.slice(0, 12)
  localStorage.setItem(PRESET_KEY, JSON.stringify(savedPresets.value))
  presetName.value = ''
}
function applyPreset(preset) {
  const snapshot = preset?.options || {}
  for (const key of Object.keys(options)) if (key in snapshot) options[key] = Array.isArray(snapshot[key]) ? [...snapshot[key]] : snapshot[key]
  if (Array.isArray(snapshot.sequence)) {
    const order = new Map(snapshot.sequence.map((item, index) => [String(item.id), { ...item, index }]))
    orderedImages.value = [...orderedImages.value]
      .map((image) => ({ ...image, included: order.has(image.id) ? Boolean(order.get(image.id).included) : image.included }))
      .sort((left, right) => (order.get(left.id)?.index ?? 9999) - (order.get(right.id)?.index ?? 9999))
  }
  preview()
}
function removePreset(name) {
  savedPresets.value = savedPresets.value.filter((preset) => preset.name !== name)
  localStorage.setItem(PRESET_KEY, JSON.stringify(savedPresets.value))
}
function close() { emit('close') }
function onKeydown(event) { if (event.key === 'Escape') close() }

onMounted(async () => { await loadSequence(); loadLocalState(); window.addEventListener('keydown', onKeydown); preview() })
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
watch(() => props.projectImages, (images) => { if (images?.length) resetSequence(images) }, { deep: true })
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

          <fieldset class="contact-sheet-sequence"><legend>sheet sequence</legend><p v-if="loadingImages" class="contact-sheet-sequence-status">loading saved collection images…</p>
            <div class="contact-sheet-sequence-tools"><button type="button" @click="includeAll(true)">select all</button><button type="button" @click="includeAll(false)">select none</button><button type="button" @click="resetSequence">reset order</button></div>
            <ol>
              <li v-for="(image, index) in orderedImages" :key="image.id" :class="{ omitted: !image.included }">
                <label><input v-model="image.included" type="checkbox"><img :src="image.url" alt=""><span><strong>{{ image.title || 'untitled' }}</strong><small>{{ image.date || image.id }}</small></span></label>
                <button type="button" :disabled="index === 0" @click="moveImage(index, -1)">↑</button><button type="button" :disabled="index === orderedImages.length - 1" @click="moveImage(index, 1)">↓</button>
              </li>
            </ol>
          </fieldset>

          <fieldset class="contact-sheet-saved-presets"><legend>saved presets</legend>
            <div class="inline-form"><input v-model="presetName" placeholder="preset name"><button type="button" @click="savePreset">save preset</button></div>
            <div class="contact-sheet-preset-list"><span v-for="preset in savedPresets" :key="preset.name"><button type="button" @click="applyPreset(preset)">{{ preset.name }}</button><button type="button" aria-label="Remove saved preset" @click="removePreset(preset.name)">×</button></span><small v-if="!savedPresets.length">No saved presets.</small></div>
          </fieldset>
          <button type="submit">preview contact sheet</button>
          <small>Unsaved image uploads are not included until the project is saved.</small>
        </form>

        <section class="contact-sheet-preview-panel contact-sheet-preview-panel--expanded">
          <header><strong>page preview</strong><span>{{ previewReady ? 'ready' : 'rendering' }}</span></header>
          <div class="contact-sheet-preview-viewport">
            <div class="contact-sheet-page-frame" :class="pageClass">
              <img v-if="previewURL" :key="previewURL" :src="previewURL" :alt="`Contact sheet preview for ${projectTitle}`" @load="previewReady = true; previewError = ''" @error="previewReady = false; previewError = 'preview unavailable'">
              <p v-if="previewError" class="field-error">{{ previewError }}</p><p v-else-if="!activeImages.length" class="contact-sheet-empty-preview">Select at least one saved image.</p>
            </div>
          </div>
          <footer><strong>export</strong><div><a class="html-button" :href="jpegURL">export JPEG</a><a class="html-button" :href="pdfURL">export PDF</a></div></footer>
        </section>
      </div>
    </section>
  </div>
</template>
