<script setup>
import { computed, ref, watch } from 'vue'
import { renderMarkdown } from '../lib/text.js'
import { DEFAULT_IMAGE_URL } from '../lib/defaults.js'

const props = defineProps({
  form: { type: Object, required: true },
  images: { type: Array, default: () => [] },
  thumbnail: { type: Object, default: null },
  view: { type: String, default: '' },
})
const slide = ref(0)
watch(() => props.images.length, () => { slide.value = Math.min(slide.value, Math.max(0, props.images.length - 1)) })
const activeView = computed(() => props.view || props.form.presentation_profile || 'standard')
const active = computed(() => props.images[slide.value] || props.images[0] || null)
const compositions = computed(() => {
  const groups = []
  const explicit = new Map()
  const emitted = new Set()
  props.images.forEach((image, index) => {
    const key = String(image.spread_id || '').trim()
    if (!key) { groups.push({ key: `image-${image.id || index + 1}`, images: [{ image, index }], note: '' }); return }
    if (!explicit.has(key)) explicit.set(key, { key, images: [], note: '' })
    const group = explicit.get(key)
    group.images.push({ image, index })
    if (!group.note && image.spread_prose_enabled) group.note = image.spread_note || ''
    if (!emitted.has(key)) { groups.push(group); emitted.add(key) }
  })
  return groups
})
function prev() { if (props.images.length) slide.value = (slide.value - 1 + props.images.length) % props.images.length }
function next() { if (props.images.length) slide.value = (slide.value + 1) % props.images.length }
function src(image) { return image?.poster_url || image?.url || DEFAULT_IMAGE_URL }
function alt(image, index = 0) { return image?.alt_text || image?.title || `Photograph ${index + 1}` }
</script>

<template>
  <article class="project-live-preview-page">
    <header class="reading-header project-live-preview-header">
      <u>{{ form.title || 'untitled project' }}</u>
      <span class="project-type-mark" :class="`project-type-mark--${String(form.type || 'document').toLowerCase()}`">{{ String(form.type || 'document').toLowerCase() }}</span>
      <i v-if="form.date_year">{{ form.date_year }}</i>
    </header>

    <div v-if="form.text && form.type === 'Photographic'" class="markdown-body photographic-intro" v-html="renderMarkdown(form.text, { images })"></div>

    <template v-if="form.type === 'Photographic' && images.length">
      <section v-if="activeView === 'slideshow'" class="slideshow photographic-slideshow preview-photo-stage">
        <div class="slideshow-stage"><button type="button" @click="prev">←</button><div class="slideshow-image-button"><img :src="src(active)" :alt="alt(active, slide)"></div><button type="button" @click="next">→</button></div>
        <div class="photographic-slideshow-meta"><span>{{ slide + 1 }} / {{ images.length }}</span><strong v-if="active?.title"><u>{{ active.title }}</u></strong></div>
        <div class="filmstrip"><button v-for="(image, index) in images" :key="`${image.id || image.url}-${index}`" type="button" :class="{ active: slide === index }" @click="slide = index"><img :src="src(image)" :alt="alt(image, index)"></button></div>
      </section>
      <section v-else-if="activeView === 'vertical'" class="collection-vertical photographic-vertical photographic-composed-reading preview-photo-stage"><article v-for="composition in compositions" :key="composition.key" class="photographic-composition"><div class="photographic-composition-stage"><figure v-for="entry in composition.images" :key="entry.image.id || entry.index" :class="`width-${entry.image.display_width || 'large'}`"><img :src="src(entry.image)" :alt="alt(entry.image,entry.index)"><figcaption v-if="entry.image.title || entry.image.date || entry.image.description"><strong v-if="entry.image.title"><u>{{ entry.image.title }}</u></strong><i v-if="entry.image.date">{{ entry.image.date }}</i><p v-if="entry.image.description">{{ entry.image.description }}</p></figcaption></figure></div><div v-if="composition.note" class="markdown-body photographic-composition-note" v-html="renderMarkdown(composition.note)"></div></article></section>
      <section v-else-if="activeView === 'grid'" class="collection-grid photographic-grid preview-photo-stage" :style="{ '--photographic-grid-columns': form.photographic_grid_columns || 2 }"><figure v-for="(image,index) in images" :key="`${image.id || image.url}-${index}`"><img :src="src(image)" :alt="alt(image,index)"><figcaption v-if="image.title"><u>{{ image.title }}</u></figcaption></figure></section>
      <section v-else-if="activeView === 'field'" class="photographic-field photographic-field--composed preview-photo-stage"><article v-for="composition in compositions" :key="composition.key" class="photographic-field-composition"><div class="photographic-field-composition-stage"><figure v-for="entry in composition.images" :key="entry.image.id || entry.index" class="photographic-field-item" :class="`width-${entry.image.display_width || 'large'}`"><img :src="src(entry.image)" :alt="alt(entry.image,entry.index)"><figcaption v-if="entry.image.title || entry.image.date"><strong v-if="entry.image.title"><u>{{ entry.image.title }}</u></strong><i v-if="entry.image.date">{{ entry.image.date }}</i></figcaption></figure></div><div v-if="composition.note" class="markdown-body photographic-composition-note" v-html="renderMarkdown(composition.note)"></div></article></section>
      <section v-else-if="activeView === 'contact_sheet'" class="collection-contact-sheet photographic-contact-sheet preview-photo-stage"><figure v-for="(image,index) in images" :key="`${image.id || image.url}-${index}`"><img :src="src(image)" :alt="alt(image,index)"><small>{{ String(index + 1).padStart(2,'0') }}<template v-if="image.title"> · <u>{{ image.title }}</u></template></small></figure></section>
      <section v-else class="collection-contact-sheet photographic-contact-sheet preview-photo-stage"><figure v-for="(image,index) in images" :key="`${image.id || image.url}-${index}`"><img :src="src(image)" :alt="alt(image,index)"><small>{{ String(index + 1).padStart(2,'0') }}<template v-if="image.title"> · <u>{{ image.title }}</u></template></small></figure></section>
    </template>

    <section v-else-if="form.type === 'Application'" class="application-project application-project--preview"><div class="application-stage"><img :src="thumbnail?.poster_url || thumbnail?.url || DEFAULT_IMAGE_URL" :alt="thumbnail?.alt_text || form.title || 'Application preview'"><div class="application-launch-panel"><span class="application-runtime-state" :data-state="form.application_status">{{ form.application_status }}</span><span class="application-launch-button">launch application ↗</span></div></div><div class="reading-copy application-copy"><div class="markdown-body" v-html="renderMarkdown(form.text, { images })"></div></div></section>
    <section v-else-if="form.type === 'Artifact'" class="artifact-reading artifact-preview-reading"><div class="artifact-media-stage"><img :src="thumbnail?.poster_url || thumbnail?.url || images[0]?.url || DEFAULT_IMAGE_URL" :alt="form.title || 'Artifact preview'"></div></section>
    <section v-else class="reading-copy preview-reading-copy"><img v-if="thumbnail" class="preview-cover-float" :src="thumbnail.poster_url || thumbnail.url" :alt="thumbnail.alt_text || form.title"><div class="markdown-body" v-html="renderMarkdown(form.text, { images })"></div></section>
  </article>
</template>
