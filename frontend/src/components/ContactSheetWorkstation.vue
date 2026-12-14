<script setup>
// The contact sheet workstation: choose, order and proof a project's
// photographs, then lay them out as printable sheets. Sheets are drawn in
// the browser (lib/contactsheet.js) from renditions, so the preview is live
// and the server needs no image tools for them.
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { api, apiUpload } from '../lib/api.js'
import { uploadMaterial } from '../lib/flowerpress.js'
import {
  LABELS, PRESETS, buildPDF, canvasBlob, defaultOptions, download, effectiveOptions, jpegBytes, renderSheet, sheetImages,
} from '../lib/contactsheet.js'

const props = defineProps({
  projectSlug: { type: String, required: true },
  projectTitle: { type: String, default: 'collection' },
  projectImages: { type: Array, default: () => [] },
  selectedImageIds: { type: Array, default: () => [] },
})
const emit = defineEmits(['close'])

const options = reactive(defaultOptions())
const orderedImages = ref([])
const previewURL = ref('')
const previewPage = ref(0)
const pageCount = ref(1)
const rendering = ref(false)
const previewError = ref('')
const presetName = ref('')
const savedPresets = ref([])
const presetMessage = ref('')
const exportMessage = ref('')
const working = ref('')
const draggedImageIndex = ref(-1)
const siteTitle = ref('')
const filenames = ref(null) // sha -> original name, fetched when a label needs it
let previewTimer = 0
let renderSerial = 0

const labelNames = { number: 'sequence number', title: 'title', date: 'date', filename: 'file name', dimensions: 'dimensions' }
const activeImages = computed(() => orderedImages.value.filter((image) => image.included))
const effective = computed(() => effectiveOptions(options))
const sheetCount = computed(() => sheetImages(activeImages.value, effective.value).length)
const pageClass = computed(() => `page-${options.page} orientation-${options.orientation}`)
const fileStem = computed(() => `${props.projectSlug}-${effective.value.preset}-contact-sheet`)

function shaOf(image) {
  const match = String(image.sources?.[0]?.url || image.url || '').match(/\/m\/([0-9a-f]{64})\//)
  return match ? match[1] : ''
}

function normalizeImage(image, index) {
  return {
    id: String(image.id || index + 1), url: image.url || '', sources: image.sources || [],
    title: image.title || '', date: image.date || '', width: image.width || 0, height: image.height || 0,
    focal_x: image.focal_x ?? 50, focal_y: image.focal_y ?? 50, sha: shaOf(image), included: true, mark: 'neutral',
  }
}

function resetSequence() {
  const preferred = new Set(props.selectedImageIds.map(String))
  orderedImages.value = props.projectImages.filter((image) => image.url && image.processing_status !== 'pending').map(normalizeImage)
    .map((image) => ({ ...image, included: preferred.size ? preferred.has(image.id) : true }))
}

async function ensureFilenames() {
  if (filenames.value || !effective.value.labels.includes('filename')) return
  try {
    const data = await api('/api/materials')
    filenames.value = Object.fromEntries((data.materials || []).map((m) => [m.sha, m.original_name || '']))
  } catch {
    filenames.value = {}
  }
}

function sheetList() {
  return activeImages.value.map((image) => ({ ...image, filename: filenames.value?.[image.sha] || '' }))
}

function meta() {
  return {
    pageName: options.pageName || siteTitle.value || 'flowerpress',
    title: options.title || props.projectTitle,
    subtitle: options.subtitle || PRESETS[effective.value.preset],
    date: new Date().toISOString().slice(0, 10),
  }
}

async function render() {
  await ensureFilenames()
  return renderSheet(sheetList(), effective.value, meta())
}

async function preview() {
  window.clearTimeout(previewTimer)
  if (!activeImages.value.length) {
    if (previewURL.value) URL.revokeObjectURL(previewURL.value)
    previewURL.value = ''
    previewError.value = ''
    pageCount.value = 1
    return
  }
  const serial = ++renderSerial
  rendering.value = true
  previewError.value = ''
  try {
    const { canvases, failed } = await render()
    if (serial !== renderSerial) return
    pageCount.value = canvases.length
    previewPage.value = Math.min(previewPage.value, canvases.length - 1)
    const blob = await canvasBlob(canvases[previewPage.value], 'image/png')
    if (serial !== renderSerial) return
    if (previewURL.value) URL.revokeObjectURL(previewURL.value)
    previewURL.value = URL.createObjectURL(blob)
    if (failed.length) previewError.value = `${failed.length} image(s) couldn't be loaded and show as empty frames`
  } catch (caught) {
    if (serial === renderSerial) previewError.value = caught instanceof Error ? caught.message : 'preview unavailable'
  } finally {
    if (serial === renderSerial) rendering.value = false
  }
}

function schedulePreview() {
  window.clearTimeout(previewTimer)
  previewTimer = window.setTimeout(preview, 300)
}

function turnPage(delta) {
  const next = previewPage.value + delta
  if (next < 0 || next >= pageCount.value) return
  previewPage.value = next
  preview()
}

async function exporting(label, fn) {
  if (!activeImages.value.length || working.value) return
  working.value = label
  exportMessage.value = ''
  try {
    await fn()
  } catch (caught) {
    exportMessage.value = caught instanceof Error ? caught.message : 'export failed'
  } finally {
    working.value = ''
  }
}

async function pdfBlob() {
  const { canvases, layout } = await render()
  const pages = []
  for (const canvas of canvases) pages.push({ jpeg: await jpegBytes(canvas), width: canvas.width, height: canvas.height })
  return { blob: new Blob([buildPDF(pages, layout.inches)], { type: 'application/pdf' }), pages: canvases.length }
}

const exportPDF = () => exporting('pdf', async () => {
  const { blob, pages } = await pdfBlob()
  download(blob, `${fileStem.value}.pdf`)
  exportMessage.value = `PDF, ${pages} page${pages === 1 ? '' : 's'}`
})

const exportJPEG = () => exporting('jpeg', async () => {
  const { canvases } = await render()
  for (const [index, canvas] of canvases.entries()) {
    const suffix = canvases.length > 1 ? `-p${index + 1}` : ''
    download(new Blob([await jpegBytes(canvas)], { type: 'image/jpeg' }), `${fileStem.value}${suffix}.jpg`)
  }
  exportMessage.value = canvases.length > 1 ? `${canvases.length} JPEG pages` : 'JPEG'
})

const exportPNG = () => exporting('png', async () => {
  const { canvases } = await render()
  const canvas = canvases[Math.min(previewPage.value, canvases.length - 1)]
  const suffix = canvases.length > 1 ? `-p${previewPage.value + 1}` : ''
  download(await canvasBlob(canvas, 'image/png'), `${fileStem.value}${suffix}.png`)
  exportMessage.value = 'PNG of this page'
})

// saveToMedia keeps the sheet in the media library: a PDF for several
// pages, a JPEG for one.
const saveToMedia = () => exporting('media', async () => {
  const { canvases, layout } = await render()
  let file
  if (canvases.length > 1) {
    const pages = []
    for (const canvas of canvases) pages.push({ jpeg: await jpegBytes(canvas), width: canvas.width, height: canvas.height })
    file = new File([buildPDF(pages, layout.inches)], `${fileStem.value}.pdf`, { type: 'application/pdf' })
  } else {
    file = new File([await jpegBytes(canvases[0])], `${fileStem.value}.jpg`, { type: 'image/jpeg' })
  }
  const material = await uploadMaterial(file, apiUpload, { busyMessage: 'saving the sheet to media...' })
  exportMessage.value = `saved to media as ${material.original_name || file.name}`
})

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

// Presets.
function snapshot() {
  return JSON.parse(JSON.stringify({ ...options, sequence: orderedImages.value.map(({ id, included, mark }) => ({ id, included, mark })) }))
}
async function persistPresets(next) {
  const data = await api('/api/settings/contact-sheet', { method: 'PUT', body: JSON.stringify({ presets: next }) })
  savedPresets.value = data.presets || []
}
async function savePreset() {
  const name = presetName.value.trim()
  if (!name) { presetMessage.value = 'name the preset first'; return }
  const others = savedPresets.value.filter((preset) => preset.name.toLowerCase() !== name.toLowerCase())
  try {
    await persistPresets([{ name, saved_at: new Date().toISOString(), options: snapshot() }, ...others].slice(0, 12))
    presetName.value = ''
    presetMessage.value = `saved “${name}”`
  } catch (caught) {
    presetMessage.value = caught instanceof Error ? caught.message : 'could not save'
  }
}
function applyPreset(preset) {
  const { sequence, ...saved } = preset.options || {}
  Object.assign(options, defaultOptions(), saved)
  if (Array.isArray(sequence)) {
    const byID = new Map(orderedImages.value.map((image) => [image.id, image]))
    const ordered = []
    for (const entry of sequence) {
      const image = byID.get(String(entry.id))
      if (!image) continue
      byID.delete(image.id)
      ordered.push({ ...image, included: entry.included !== false, mark: entry.mark || 'neutral' })
    }
    orderedImages.value = [...ordered, ...byID.values()]
  }
  presetMessage.value = `applied “${preset.name}”`
}
async function removePreset(preset) {
  try {
    await persistPresets(savedPresets.value.filter((item) => item.name !== preset.name))
    presetMessage.value = `removed “${preset.name}”`
  } catch (caught) {
    presetMessage.value = caught instanceof Error ? caught.message : 'could not remove'
  }
}

function close() { emit('close') }
function onKey(event) { if (event.key === 'Escape') close() }

watch(options, schedulePreview, { deep: true })
watch(orderedImages, schedulePreview, { deep: true })
watch(() => props.projectImages, () => { resetSequence() })

onMounted(async () => {
  resetSequence()
  document.addEventListener('keydown', onKey)
  const [site, presets] = await Promise.allSettled([api('/api/settings/site'), api('/api/settings/contact-sheet')])
  if (site.status === 'fulfilled') siteTitle.value = site.value.title || ''
  if (presets.status === 'fulfilled') savedPresets.value = presets.value.presets || []
  preview()
})
onBeforeUnmount(() => {
  window.clearTimeout(previewTimer)
  document.removeEventListener('keydown', onKey)
  if (previewURL.value) URL.revokeObjectURL(previewURL.value)
})
</script>

<template>
  <div class="contact-sheet-workstation-overlay" @click.self="close">
    <section class="contact-sheet-workstation contact-sheet-workstation--expanded" role="dialog" aria-modal="true" :aria-label="`Contact sheet workstation for ${projectTitle}`">
      <header class="contact-sheet-workstation-header">
        <div><strong>contact sheet workstation</strong><small>{{ projectTitle }} · {{ activeImages.length }} selected<template v-if="sheetCount !== activeImages.length"> · {{ sheetCount }} on the sheet</template></small></div>
        <button type="button" aria-label="Close contact sheet workstation" @click="close">X</button>
      </header>

      <div class="contact-sheet-workstation-layout contact-sheet-workstation-layout--expanded">
        <form class="contact-sheet-workstation-form" @submit.prevent="preview">
          <fieldset class="contact-sheet-control-group"><legend>document</legend>
            <label>page name<input v-model="options.pageName" :placeholder="siteTitle || 'flowerpress'"></label>
            <label>custom title<input v-model="options.title" :placeholder="projectTitle"></label>
            <label>subtitle<input v-model="options.subtitle" :placeholder="PRESETS[effective.preset]"></label>
            <div class="contact-sheet-export-grid">
              <label>preset<select v-model="options.preset"><option v-for="(label, key) in PRESETS" :key="key" :value="key">{{ label }}</option></select></label>
              <label>page<select v-model="options.page"><option value="letter">Letter</option><option value="a4">A4</option><option value="a3">A3</option></select></label>
              <label>orientation<select v-model="options.orientation"><option value="landscape">landscape</option><option value="portrait">portrait</option></select></label>
              <label>columns<input v-model.number="options.columns" type="number" min="2" max="8"></label>
              <label>image fitting<select v-model="options.fit"><option value="contain">contain</option><option value="crop">crop to focal point</option></select></label>
              <label>background<select v-model="options.background"><option value="white">white</option><option value="black">black</option><option value="transparent">transparent (PNG)</option></select></label>
              <label>spacing<select v-model="options.spacing"><option value="compact">compact</option><option value="standard">standard</option><option value="generous">generous</option></select></label>
              <label>print margin<select v-model="options.margin"><option value="edge">narrow</option><option value="print">print safe</option><option value="wide">wide</option></select></label>
              <label>annotation lines<input v-model.number="options.annotationLines" type="number" min="0" max="8"></label>
              <label class="checkbox"><input v-model="options.pageNumbers" type="checkbox">page numbering</label>
            </div>
            <small v-if="effective.preset !== 'sequence'">The {{ PRESETS[effective.preset] }} preset sets {{ effective.columns }} columns, {{ effective.spacing }} spacing and {{ effective.background }} paper unless you change them.</small>
          </fieldset>

          <fieldset class="contact-sheet-labels"><legend>labels</legend>
            <label v-for="label in LABELS" :key="label"><input v-model="options.labels" type="checkbox" :value="label">{{ labelNames[label] }}</label>
          </fieldset>

          <fieldset class="contact-sheet-sequence"><legend>sheet sequence + proofing</legend>
            <p v-if="!orderedImages.length" class="contact-sheet-sequence-status">This project has no photographs with renditions yet.</p>
            <div class="contact-sheet-sequence-tools"><button type="button" @click="includeAll(true)">select all</button><button type="button" @click="includeAll(false)">select none</button><button type="button" @click="selectMarked">select marked</button><button type="button" @click="hideRejects">hide rejects</button><button type="button" @click="clearMarks">clear marks</button></div>
            <ol>
              <li v-for="(image, index) in orderedImages" :key="image.id" :class="[{ omitted: !image.included }, `proof-${image.mark}`]" draggable="true" @dragstart="dragImageStart(index, $event)" @dragend="draggedImageIndex = -1" @dragover.prevent @drop="dropImage(index)">
                <label><input v-model="image.included" type="checkbox"><img :src="image.sources[0]?.url || image.url" alt=""><span><strong>{{ image.title || 'untitled' }}</strong><small>{{ image.date || image.id }}</small></span></label>
                <div class="contact-sheet-proof-marks" aria-label="Proofing mark">
                  <button type="button" :class="{ active: image.mark === 'neutral' }" title="neutral" @click="setMark(image, 'neutral')">○</button>
                  <button type="button" :class="{ active: image.mark === 'select' }" title="select" @click="setMark(image, 'select')">●</button>
                  <button type="button" :class="{ active: image.mark === 'reject' }" title="reject" @click="setMark(image, 'reject')">×</button>
                  <button type="button" :class="{ active: image.mark === 'key' }" title="key image" @click="setMark(image, 'key')">★</button>
                </div>
                <div class="contact-sheet-order-actions"><button type="button" :disabled="index === 0" @click="moveImage(index, -1)">↑</button><button type="button" :disabled="index === orderedImages.length - 1" @click="moveImage(index, 1)">↓</button></div>
              </li>
            </ol>
            <small>Drag rows to resequence. Proofing marks stay in the workstation (and in saved presets); they change the sheet only through selection.</small>
          </fieldset>

          <fieldset class="contact-sheet-saved-presets"><legend>saved presets</legend>
            <div class="inline-form"><input v-model="presetName" placeholder="preset name" maxlength="60"><button type="button" @click="savePreset">save preset</button></div>
            <div class="contact-sheet-preset-list"><span v-for="preset in savedPresets" :key="preset.name"><button type="button" @click="applyPreset(preset)">{{ preset.name }}</button><button type="button" aria-label="Remove saved preset" @click="removePreset(preset)">×</button></span></div>
            <small v-if="presetMessage">{{ presetMessage }}</small>
          </fieldset>
          <button type="submit">refresh preview</button>
          <small>The preview updates as you change things. Sheets use the published renditions; photographs still rendering are left out.</small>
        </form>

        <section class="contact-sheet-preview-panel contact-sheet-preview-panel--expanded">
          <header><strong>page preview</strong><span>{{ rendering ? 'rendering' : `page ${previewPage + 1} / ${pageCount}` }}</span></header>
          <div class="contact-sheet-preview-viewport">
            <div class="contact-sheet-page-frame" :class="pageClass">
              <img v-if="previewURL" :src="previewURL" :alt="`Contact sheet preview for ${projectTitle}, page ${previewPage + 1}`">
              <p v-if="previewError" class="field-error">{{ previewError }}</p><p v-else-if="!activeImages.length" class="contact-sheet-empty-preview">Select at least one photograph.</p>
            </div>
          </div>
          <div v-if="pageCount > 1" class="contact-sheet-page-turn"><button type="button" :disabled="previewPage === 0" @click="turnPage(-1)">← page</button><button type="button" :disabled="previewPage >= pageCount - 1" @click="turnPage(1)">page →</button></div>
          <footer><strong>output</strong><div>
            <button type="button" :disabled="!activeImages.length || !!working" @click="exportPDF">{{ working === 'pdf' ? 'making PDF…' : 'export PDF' }}</button>
            <button type="button" :disabled="!activeImages.length || !!working" @click="exportJPEG">{{ working === 'jpeg' ? 'making JPEG…' : 'export JPEG' }}</button>
            <button type="button" :disabled="!activeImages.length || !!working" @click="exportPNG">{{ working === 'png' ? 'making PNG…' : 'export PNG' }}</button>
            <button type="button" :disabled="!activeImages.length || !!working" @click="saveToMedia">{{ working === 'media' ? 'saving…' : 'save to media' }}</button>
          </div><small v-if="exportMessage">{{ exportMessage }}</small></footer>
        </section>
      </div>
    </section>
  </div>
</template>

<style scoped>
.contact-sheet-page-turn { display: flex; gap: 8px; justify-content: center; margin: 8px 0; }
.contact-sheet-page-frame img { display: block; width: 100%; height: auto; box-shadow: 0 1px 8px rgb(0 0 0 / 18%); }
</style>
