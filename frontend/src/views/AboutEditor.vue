<script setup>
// The About page: a draft you save, and the version visitors see once you
// publish it. Its image is a photograph from the library.
import { computed, onMounted, reactive, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import MarkdownEditor from '../components/MarkdownEditor.vue'
import { api } from '../lib/api.js'
import { owner, typeOf } from '../lib/flowerpress.js'
import { renderMarkdown } from '../lib/text.js'
import { useUnsavedGuard } from '../composables/useUnsavedGuard.js'
import { routeClick } from '../state/router.js'

const form = reactive({ text: '', visibility: 'public', image: '', image_size: 'medium', links: [] })
const published = ref(null)
const hasDraft = ref(false)
const photographs = ref([])
const resources = ref([])
const loading = ref(true)
const error = ref('')
const message = ref('')
const dirty = ref(false)
const previewOpen = ref(false)
useUnsavedGuard(dirty, 'The About draft has unsaved changes.')

const internalLinks = computed(() => resources.value.map((n) => ({ id: n.key, title: n.title || n.key, type: typeOf(n.kind, n.form) })))
const imagePreview = computed(() => photographs.value.find((p) => p.key === form.image)?.cover?.url || '')

function ingest(about) {
  published.value = about
  hasDraft.value = Boolean(about.draft)
  const page = about.draft || about
  Object.assign(form, { text: page.text || '', visibility: page.visibility || 'public', image: page.image || '', image_size: page.image_size || 'medium', links: (page.links || []).map((l) => ({ ...l })) })
  queueMicrotask(() => { dirty.value = false })
}

async function load() {
  try {
    const [about, photos, all] = await Promise.all([api('/api/settings/about'), owner.list({ kind: 'photograph' }), owner.list()])
    photographs.value = photos
    resources.value = all.filter((n) => n.kind !== 'photograph')
    ingest(about)
  } catch (caught) { error.value = caught.message }
  finally { loading.value = false }
}

async function save() {
  error.value = ''
  try {
    ingest(await api('/api/settings/about', { method: 'PUT', body: JSON.stringify(form), successMessage: 'draft saved' }))
    return true
  } catch (caught) { error.value = caught.message; return false }
}

async function publish() {
  if (dirty.value && !(await save())) return
  try { ingest(await api('/api/settings/about/publish', { method: 'POST', successMessage: 'about page published' })); message.value = 'published' }
  catch (caught) { error.value = caught.message }
}

function addLink() { form.links.push({ label: 'website', url: 'https://', new_tab: true }) }

onMounted(load)
</script>

<template>
  <section class="numbered-page project-editor about-editor">
    <header class="project-editor-header">
      <div><h1>account / about</h1><p>/about/ · {{ hasDraft ? 'unpublished draft' : 'published' }}<template v-if="published?.published_at"> · last published {{ new Date(published.published_at).toLocaleString() }}</template></p></div>
      <a href="/account" @click="routeClick($event, '/account')">← back to dashboard</a>
    </header>
    <FlashMessage :message="error" kind="error" /><FlashMessage :message="message" />
    <p v-if="loading" class="page-loading">loading…</p>
    <form v-else class="project-editor-grid" @input="dirty = true" @change="dirty = true" @submit.prevent="save">
      <section class="editor-panel editor-panel--wide">
        <header><span>01</span><div><h2>text</h2><p>Markdown, with <code>[[project:key]]</code> references.</p></div></header>
        <MarkdownEditor v-model="form.text" :rows="18" :internal-links="internalLinks" @update:model-value="dirty = true" />
      </section>
      <section class="editor-panel">
        <header><span>02</span><div><h2>image</h2><p>A photograph from the library.</p></div></header>
        <label>photograph<select v-model="form.image"><option value="">none</option><option v-for="p in photographs" :key="p.id" :value="p.key">{{ p.title || p.key }}</option></select></label>
        <img v-if="imagePreview" :src="imagePreview" alt="" class="about-editor-preview">
        <label>size<select v-model="form.image_size"><option>small</option><option>medium</option><option>large</option><option>full</option></select></label>
      </section>
      <section class="editor-panel">
        <header><span>03</span><div><h2>links and visibility</h2><p>Contact links shown under the text.</p></div></header>
        <div class="segmented" role="group" aria-label="Visibility"><button v-for="v in ['public', 'private']" :key="v" type="button" :class="{ active: form.visibility === v }" @click="form.visibility = v; dirty = true">{{ v }}</button></div>
        <div v-for="(link, index) in form.links" :key="index" class="about-link-row">
          <input v-model="link.label" placeholder="label"><input v-model="link.url" placeholder="https:// or mailto:"><label><input v-model="link.new_tab" type="checkbox"> new tab</label><button type="button" @click="form.links.splice(index, 1); dirty = true">remove</button>
        </div>
        <button type="button" @click="addLink(); dirty = true">add link</button>
      </section>
      <section v-if="previewOpen" class="editor-panel editor-panel--wide"><div class="markdown-body" v-html="renderMarkdown(form.text)"></div></section>
      <footer class="editor-actions">
        <button type="submit">save draft</button>
        <button type="button" @click="publish">publish</button>
        <button type="button" @click="previewOpen = !previewOpen">{{ previewOpen ? 'hide preview' : 'preview' }}</button>
        <a href="/about/" @click="routeClick($event, '/about/')">view</a>
      </footer>
    </form>
  </section>
</template>
