<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api } from '../lib/api.js'
import { alternatingSegments, composeLine, defaultLaboratory, formattedTrack, normalizeLaboratory, trainLine, transmissionStyle } from '../lib/transmission.js'
import { routeClick } from '../state/router.js'

const data = ref(null)
const error = ref('')
const message = ref('')
const saving = ref(false)
const sampleIndex = ref(0)
const motdIndex = ref(0)
const segmentIndex = ref(0)
const previewKey = ref(0)

const form = reactive(normalizeLaboratory(defaultLaboratory))

const transmission = computed(() => {
  const value = data.value?.transmission || {}
  return {
    ...value,
    weekly: Array.isArray(value.weekly) ? value.weekly : [],
    motds: Array.isArray(value.motds) ? value.motds : [],
    published: value.published || null,
  }
})
const samples = computed(() => {
  const weekly = transmission.value.weekly
  if (weekly.length) return weekly
  if (transmission.value.published) return [transmission.value.published]
  return [
    { track_name: 'The Rip', artist: 'Portishead', album: 'Third', rank: 7, lastfm_url: 'https://www.last.fm' },
    { track_name: 'Petals', artist: 'TOPS', album: 'Sugar at the Bottom', rank: 12, lastfm_url: 'https://www.last.fm' },
  ]
})
const motds = computed(() => {
  const enabled = transmission.value.motds.filter((item) => item?.enabled && String(item.text || '').trim()).map((item) => item.text)
  return enabled.length ? enabled : ['the weather has gone quiet', 'a small sign of life']
})
const sample = computed(() => samples.value[sampleIndex.value % samples.value.length] || samples.value[0])
const motd = computed(() => motds.value[motdIndex.value % motds.value.length] || '')
const normalizedForm = computed(() => normalizeLaboratory(form))
const previewSegments = computed(() => alternatingSegments(sample.value, motd.value, normalizedForm.value))
const previewPrimary = computed(() => {
  if (form.motion === 'train' || form.preset === 'weekly-train') return trainLine(samples.value, motds.value, normalizedForm.value)
  if (form.motion === 'alternating') return previewSegments.value[segmentIndex.value % Math.max(1, previewSegments.value.length)] || ''
  if (form.motion === 'bidirectional') return formattedTrack(sample.value, normalizedForm.value)
  return composeLine(sample.value, motd.value, normalizedForm.value)
})
const previewSecondary = computed(() => form.motion === 'bidirectional' ? (motd.value || sample.value?.album || '') : '')
const previewClasses = computed(() => {
  const direction = form.direction === 'alternate' ? (previewKey.value % 2 ? 'right' : 'left') : form.direction
  return [`rules-${form.rules}`, `motion-${form.motion}`, `speed-${form.speed}`, `direction-${direction}`, `hover-${form.hover_effect}`, `link-${form.link_style}`]
})
const previewStyle = computed(() => transmissionStyle(normalizedForm.value))
const fieldLabels = { title: 'track title', artist: 'artist', album: 'album' }

function loadForm(value) {
  const normalized = normalizeLaboratory(value)
  Object.keys(form).forEach((key) => delete form[key])
  Object.assign(form, normalized)
}

async function load() {
  error.value = ''
  try {
    const result = await api('/api/settings/listening')
    data.value = result || {}
    loadForm(result?.settings?.laboratory)
  } catch (caught) {
    error.value = caught.message
  }
}

async function save() {
  saving.value = true
  error.value = ''
  message.value = ''
  try {
    const current = (await api('/api/settings/listening')).settings
    const result = await api('/api/settings/listening', { method: 'PUT', body: JSON.stringify({ ...current, laboratory: normalizeLaboratory(form) }), successMessage: 'setting saved' })
    loadForm(result.settings?.laboratory)
    window.dispatchEvent(new Event('listening-updated'))
  } catch (caught) {
    error.value = caught.message
  } finally {
    saving.value = false
  }
}

function toggleField(field) {
  const index = form.fields.indexOf(field)
  if (index >= 0) {
    if (form.fields.length === 1) return
    form.fields.splice(index, 1)
  } else {
    form.fields.push(field)
  }
}

function moveField(index, direction) {
  const next = index + direction
  if (next < 0 || next >= form.fields.length) return
  const fields = [...form.fields]
  ;[fields[index], fields[next]] = [fields[next], fields[index]]
  form.fields = fields
}

function cycleSample(direction = 1) {
  sampleIndex.value = (sampleIndex.value + direction + samples.value.length) % samples.value.length
  motdIndex.value = (motdIndex.value + direction + motds.value.length) % motds.value.length
  segmentIndex.value = 0
  previewKey.value += 1
}

function randomizePreview() {
  sampleIndex.value = Math.floor(Math.random() * samples.value.length)
  motdIndex.value = Math.floor(Math.random() * motds.value.length)
  segmentIndex.value = Math.floor(Math.random() * Math.max(1, previewSegments.value.length))
  previewKey.value += 1
}

function nextSegment() {
  segmentIndex.value = (segmentIndex.value + 1) % Math.max(1, previewSegments.value.length)
  previewKey.value += 1
}

function resetLaboratory() {
  loadForm(defaultLaboratory)
  previewKey.value += 1
}

watch(() => form.speed, (speed) => {
  if (speed === 'slow') form.scroll_seconds = 48
  if (speed === 'medium') form.scroll_seconds = 28
  if (speed === 'quick') form.scroll_seconds = 16
})

onMounted(load)
</script>

<template>
  <section class="account-workspace scroll-laboratory listening-workspace">
    <div class="page-tools"><a href="/account" @click="routeClick($event, '/account')">← account</a></div>
    <header class="section-heading">
      <h1>scroll laboratory/</h1>
      <p>Compose the public transmission strip’s text, motion, timing, rules, and interaction.</p>
    </header>
    <FlashMessage :message="error" kind="error" />
    <FlashMessage :message="message" />

    <div v-if="data" class="laboratory-grid laboratory-grid--expanded">
      <section class="editor-panel">
        <header><span>01</span><div><h2>composition</h2><p>Choose a preset, visible metadata, ornaments, and text treatment.</p></div></header>
        <div class="laboratory-form-grid">
          <label>preset<select v-model="form.preset"><option value="minimal">minimal</option><option value="divided">divided</option><option value="transmission">transmission</option><option value="motd-trailing">MOTD trailing</option><option value="motd-leading">MOTD leading</option><option value="segmented">segmented</option><option value="signal">signal</option><option value="weekly-train">continuous weekly train</option><option value="custom">custom</option></select></label>
          <label>case<select v-model="form.case_mode"><option value="preserve">preserve</option><option value="lowercase">lowercase</option><option value="uppercase">uppercase</option></select></label>
          <label>separator<input v-model="form.separator" maxlength="8"></label>
          <label>optional label<input v-model="form.label_text" maxlength="40" placeholder="listening"></label>
          <label>prefix<input v-model="form.prefix" maxlength="40" placeholder="optional"></label>
          <label>suffix<input v-model="form.suffix" maxlength="40" placeholder="optional"></label>
        </div>
        <label v-if="form.preset === 'custom'" class="laboratory-template">custom template<input v-model="form.custom_template" maxlength="240"><small>{title} {artist} {album} {motd} {rank} {flower} {label}</small></label>
        <fieldset class="laboratory-fields">
          <legend>track fields and order</legend>
          <div v-for="(field, index) in form.fields" :key="field" class="laboratory-field-row">
            <span>{{ index + 1 }} / {{ fieldLabels[field] }}</span>
            <button type="button" :disabled="index === 0" @click="moveField(index, -1)">↑</button>
            <button type="button" :disabled="index === form.fields.length - 1" @click="moveField(index, 1)">↓</button>
            <button type="button" :disabled="form.fields.length === 1" @click="toggleField(field)">remove</button>
          </div>
          <div class="editor-actions"><button v-for="field in ['title', 'artist', 'album'].filter((item) => !form.fields.includes(item))" :key="field" type="button" @click="toggleField(field)">+ {{ fieldLabels[field] }}</button></div>
        </fieldset>
        <label class="checkbox-row"><input v-model="form.show_rank" type="checkbox"> show weekly rank</label>
      </section>

      <section class="editor-panel">
        <header><span>02</span><div><h2>motion and cycle</h2><p>Control movement independently from how long each track remains active.</p></div></header>
        <div class="laboratory-form-grid">
          <label>motion<select v-model="form.motion"><option value="continuous">continuous marquee</option><option value="station">station board</option><option value="alternating">alternating fields</option><option value="train">continuous train</option><option value="bidirectional">bidirectional</option><option value="static">static</option></select></label>
          <label>direction<select v-model="form.direction"><option value="left">left</option><option value="right">right</option><option value="alternate">alternate each cycle</option></select></label>
          <label>pace<select v-model="form.speed"><option value="slow">slow</option><option value="medium">medium</option><option value="quick">quick</option><option value="custom">custom</option></select></label>
          <label>one passage (seconds)<input v-model.number="form.scroll_seconds" type="number" min="8" max="180"></label>
          <label>track active duration (minutes)<input v-model.number="form.rotation_minutes" type="number" min="1" max="1440"></label>
          <label>rotation order<select v-model="form.rotation_strategy"><option value="shuffle-bag">shuffle bag, no repeats</option><option value="random">fully random</option><option value="sequence">weekly rank order</option></select></label>
          <label>alternating segment duration (seconds)<input v-model.number="form.segment_seconds" type="number" min="2" max="120"></label>
          <label>repetition gap (rem)<input v-model.number="form.gap_rem" type="number" min="2" max="24"></label>
        </div>
      </section>

      <section class="editor-panel">
        <header><span>03</span><div><h2>rules and interaction</h2><p>Adjust the strip frame, spacing, hover response, and Last.fm anchor.</p></div></header>
        <div class="laboratory-form-grid">
          <label>rules<select v-model="form.rules"><option value="solid">thin solid</option><option value="dashed">dashed</option><option value="broken">broken center</option><option value="offset">offset</option><option value="double">double</option></select></label>
          <label>rule weight (px)<input v-model.number="form.rule_weight" type="number" min="1" max="4"></label>
          <label>rule inset (%)<input v-model.number="form.rule_inset" type="number" min="0" max="20"></label>
          <label>vertical padding (px)<input v-model.number="form.strip_padding" type="number" min="6" max="32"></label>
          <label>hover effect<select v-model="form.hover_effect"><option value="invert">invert colors</option><option value="underline">underline transmission</option><option value="none">none</option></select></label>
          <label>Last.fm link<select v-model="form.link_style"><option value="flower-label">𖧷 + label</option><option value="flower">𖧷 only</option><option value="label">label only</option></select></label>
        </div>
      </section>

      <section class="editor-panel">
        <header><span>04</span><div><h2>MOTD behavior</h2><p>Set where messages enter the composition and how frequently they are included.</p></div></header>
        <div class="laboratory-form-grid">
          <label>position<select v-model="form.motd_position"><option value="hidden">hidden</option><option value="before">before track</option><option value="after">after track</option><option value="alternate">alternate with fields</option></select></label>
          <label>appearance chance (%)<input v-model.number="form.motd_chance" type="number" min="1" max="100"></label>
        </div>
        <label class="checkbox-row"><input v-model="form.show_motd_alone" type="checkbox"> show an MOTD even when no listening source is available</label>
        <p class="form-hint">MOTDs themselves are written and enabled in transmissions. The laboratory only controls their public behavior.</p>
      </section>

      <section class="editor-panel editor-panel--wide laboratory-preview-panel">
        <header><span>05</span><div><h2>live composition</h2><p>This uses the current weekly showcase, publication, and enabled MOTDs when available.</p></div></header>
        <div class="laboratory-preview-controls">
          <button type="button" @click="cycleSample(-1)">previous</button>
          <button type="button" @click="randomizePreview">randomize pair</button>
          <button type="button" @click="cycleSample(1)">next</button>
          <button v-if="form.motion === 'alternating'" type="button" @click="nextSegment">next segment</button>
        </div>
        <div class="listening-strip laboratory-preview" :class="previewClasses" :style="previewStyle">
          <div class="listening-strip-content">
            <template v-if="form.motion === 'bidirectional'">
              <div class="listening-strip-stack">
                <div class="listening-strip-viewport"><div :key="`preview-a-${previewKey}`" class="listening-strip-track"><span>{{ previewPrimary }}</span><span aria-hidden="true">{{ previewPrimary }}</span></div></div>
                <div class="listening-strip-viewport listening-strip-viewport--secondary"><div :key="`preview-b-${previewKey}`" class="listening-strip-track"><span>{{ previewSecondary }}</span><span aria-hidden="true">{{ previewSecondary }}</span></div></div>
              </div>
            </template>
            <div v-else class="listening-strip-viewport"><div :key="previewKey" class="listening-strip-track"><span>{{ previewPrimary }}</span><span v-if="['continuous', 'train'].includes(form.motion)" aria-hidden="true">{{ previewPrimary }}</span></div></div>
          </div>
          <span class="listening-strip-link"><b v-if="form.link_style !== 'label'">𖧷</b><small v-if="form.link_style !== 'flower'">last.fm</small></span>
        </div>
        <dl class="laboratory-preview-meta">
          <div><dt>source sample</dt><dd>{{ sample.track_name }} — {{ sample.artist }}</dd></div>
          <div><dt>rotation</dt><dd>{{ form.rotation_minutes }} minute{{ form.rotation_minutes === 1 ? '' : 's' }} · {{ form.rotation_strategy }}</dd></div>
          <div><dt>resolved line</dt><dd>{{ [previewPrimary, previewSecondary].filter(Boolean).join(` ${form.separator} `) }}</dd></div>
        </dl>
        <div class="laboratory-save-actions"><button type="button" @click="resetLaboratory">reset defaults</button><button type="button" :disabled="saving" @click="save">save composition</button></div>
      </section>
    </div>
  </section>
</template>
