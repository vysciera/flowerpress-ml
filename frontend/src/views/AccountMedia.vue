<script setup>
// The media library: material (bytes, never edited) and, for images, the
// photograph that gives them meaning. Photographs are reusable; they show
// wherever a published resource uses them.
import { computed, onMounted, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api, apiUpload } from '../lib/api.js'
import { DEFAULT_IMAGE_URL } from '../lib/defaults.js'
import { materialThumb, owner } from '../lib/flowerpress.js'
import { humanBytes } from '../lib/format.js'
import { askConfirm } from '../state/confirm.js'
import { routeClick } from '../state/router.js'

const materials = ref([])
const photographs = ref([])
const activeTab = ref('images')
const loading = ref(true)
const uploading = ref(false)
const progress = ref(0)
const error = ref('')
const message = ref('')
const filter = ref('')

const photoBySHA = computed(() => {
  const map = new Map()
  for (const p of photographs.value) if (p.sha) map.set(p.sha, p)
  return map
})
const visible = computed(() => materials.value.filter((m) => {
  const tab = m.mime.startsWith('image/') ? 'images' : m.mime.startsWith('audio/') ? 'audio' : 'documents'
  if (tab !== activeTab.value) return false
  const text = `${m.title} ${m.original_name} ${photoBySHA.value.get(m.sha)?.title || ''}`.toLowerCase()
  return !filter.value || text.includes(filter.value.toLowerCase())
}))
const counts = computed(() => ({
  images: materials.value.filter((m) => m.mime.startsWith('image/')).length,
  audio: materials.value.filter((m) => m.mime.startsWith('audio/')).length,
  documents: materials.value.filter((m) => !m.mime.startsWith('image/') && !m.mime.startsWith('audio/')).length,
}))

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [list, photos] = await Promise.all([owner.materials(), owner.list({ kind: 'photograph' })])
    // Photograph summaries don't carry their material; fetch each editor view lazily on demand.
    materials.value = list.map((m) => ({ ...m, editing: false, draftTitle: m.title }))
    const details = await Promise.all(photos.map((p) => owner.get(p.id).catch(() => null)))
    photographs.value = details.filter(Boolean).map((view) => ({
      ...view.node, sha: view.links[0]?.sha || '', draft: { title: view.node.title, date: view.node.date, caption: view.node.attributes?.caption || '', alt: view.node.attributes?.alt || '' },
    }))
  } catch (caught) { error.value = caught.message }
  finally { loading.value = false }
}

async function upload(event) {
  const files = [...(event.target.files || [])]
  event.target.value = ''
  if (!files.length) return
  const body = new FormData()
  files.forEach((file) => body.append('files', file))
  uploading.value = true
  progress.value = 0
  error.value = ''
  try {
    const images = activeTab.value === 'images'
    await apiUpload(`/api/materials${images ? '?photograph=1' : ''}`, { body, onProgress: (value) => { progress.value = value }, successMessage: 'uploaded' })
    await load()
  } catch (caught) { error.value = caught.message }
  finally { uploading.value = false }
}

async function saveTitle(material) {
  try {
    await api(`/api/materials/${material.sha}`, { method: 'PATCH', body: JSON.stringify({ title: material.draftTitle }), successMessage: 'saved' })
    material.title = material.draftTitle
  } catch (caught) { error.value = caught.message }
}

async function savePhotograph(photo) {
  try {
    await owner.update(photo.id, { title: photo.draft.title, date: photo.draft.date, attributes: { caption: photo.draft.caption, alt: photo.draft.alt } }, { successMessage: 'photograph saved' })
    Object.assign(photo, { title: photo.draft.title, date: photo.draft.date })
  } catch (caught) { error.value = caught.message }
}

async function makePhotograph(material) {
  try {
    await owner.create({ kind: 'photograph', title: material.title || material.original_name, set_links: true, links: [{ role: 'subject', sha: material.sha }] })
    await load()
  } catch (caught) { error.value = caught.message }
}

async function removePhotograph(photo) {
  const ok = await askConfirm({ title: 'Delete photograph?', message: 'It leaves every resource that shows it. The image stays in the library.', confirmLabel: 'delete photograph', danger: true })
  if (!ok) return
  try { await owner.remove(photo.id); await load() } catch (caught) { error.value = caught.message }
}

async function remove(material) {
  const photo = photoBySHA.value.get(material.sha)
  const ok = await askConfirm({ title: 'Delete media?', message: photo ? 'Delete its photograph first; media in use can\'t be deleted.' : 'The file and its renditions are removed for good.', confirmLabel: 'delete', danger: true })
  if (!ok) return
  try { await api(`/api/materials/${material.sha}`, { method: 'DELETE', successMessage: 'deleted' }); await load() }
  catch (caught) { error.value = caught.message }
}

async function rerender(material) {
  try { await api(`/api/materials/${material.sha}/render`, { method: 'POST', successMessage: 'renditions queued' }) }
  catch (caught) { error.value = caught.message }
}

function renditionState(material) {
  const r = material.renditions || []
  if (!r.length) return material.mime.startsWith('image/') || material.mime.startsWith('audio/') ? 'renditions pending' : 'served as uploaded'
  const states = [...new Set(r.map((x) => x.status))]
  return states.length === 1 && states[0] === 'ready' ? `${r.length} renditions ready` : states.join(', ')
}

onMounted(load)
</script>

<template>
  <section class="account-media-page media-studio">
    <header class="account-page-header"><div><h1>account / media</h1><p>Images and their photographs, audio, documents and archives. Bytes are never edited; meaning lives on the photograph and on each use.</p></div><nav><a href="/account/health" @click="routeClick($event, '/account/health')">archive health →</a></nav></header>
    <FlashMessage :message="error" kind="error" /><FlashMessage :message="message" />

    <nav class="media-tabs" aria-label="Media types">
      <button type="button" :class="{ active: activeTab === 'images' }" @click="activeTab = 'images'">images [{{ counts.images }}]</button>
      <button type="button" :class="{ active: activeTab === 'audio' }" @click="activeTab = 'audio'">audio [{{ counts.audio }}]</button>
      <button type="button" :class="{ active: activeTab === 'documents' }" @click="activeTab = 'documents'">documents & archives [{{ counts.documents }}]</button>
    </nav>

    <div class="media-upload-row">
      <label class="media-upload-panel">upload {{ activeTab }}<input type="file" multiple :accept="activeTab === 'images' ? 'image/jpeg,image/png,image/gif,image/webp' : activeTab === 'audio' ? '.mp3,.wav,.flac' : '.pdf,.txt,.zip,.odt'" :disabled="uploading" @change="upload"><progress v-if="uploading" max="100" :value="progress"></progress></label>
      <input v-model="filter" class="media-filter" placeholder="filter">
    </div>

    <p v-if="loading" class="page-loading">loading…</p>
    <section v-else class="media-library-grid">
      <article v-if="activeTab === 'images'" class="media-library-system-asset">
        <div class="thumbnail-button media-library-image media-library-image--static"><img :src="DEFAULT_IMAGE_URL" alt="Flowerpress default image"></div>
        <div class="media-library-copy"><strong>flowerpress default image</strong><small>bundled · used when a resource has no image</small></div>
      </article>
      <article v-for="material in visible" :key="material.sha">
        <button v-if="material.mime.startsWith('image/')" type="button" class="thumbnail-button media-library-image" @click="material.editing = !material.editing"><img :src="materialThumb(material)" :alt="material.title" loading="lazy"></button>
        <div class="media-library-copy">
          <strong>{{ photoBySHA.get(material.sha)?.title || material.title || material.original_name || material.sha.slice(0, 12) }}</strong>
          <small>{{ material.mime }} · {{ humanBytes(material.size) }}<template v-if="material.width"> · {{ material.width }}×{{ material.height }}</template><template v-if="material.duration_ms"> · {{ Math.round(material.duration_ms / 1000) }}s</template><template v-if="material.pages"> · {{ material.pages }} pages</template></small>
          <small>{{ renditionState(material) }} · used {{ material.uses }}×</small>
          <template v-if="material.mime.startsWith('image/')">
            <form v-if="photoBySHA.get(material.sha)" class="media-photograph-form" @submit.prevent="savePhotograph(photoBySHA.get(material.sha))">
              <label>title<input v-model="photoBySHA.get(material.sha).draft.title" maxlength="200"></label>
              <label>date<input v-model="photoBySHA.get(material.sha).draft.date" maxlength="40"></label>
              <label>caption<textarea v-model="photoBySHA.get(material.sha).draft.caption" rows="2"></textarea></label>
              <label>alt text<input v-model="photoBySHA.get(material.sha).draft.alt" maxlength="500"></label>
              <div class="editor-actions"><button type="submit">save photograph</button><button type="button" @click="removePhotograph(photoBySHA.get(material.sha))">delete photograph</button></div>
            </form>
            <button v-else type="button" @click="makePhotograph(material)">make a photograph</button>
          </template>
          <form v-else class="media-photograph-form" @submit.prevent="saveTitle(material)">
            <label>title<input v-model="material.draftTitle" maxlength="200"></label>
            <button type="submit">save</button>
          </form>
          <div class="editor-actions">
            <a :href="`/m/${material.sha}/original`" target="_blank" rel="noopener">original</a>
            <button v-if="material.mime.startsWith('image/') || material.mime.startsWith('audio/')" type="button" @click="rerender(material)">re-render</button>
            <button type="button" class="danger" :disabled="material.uses > 0" @click="remove(material)">delete</button>
          </div>
        </div>
      </article>
    </section>
  </section>
</template>
