<script setup>
import { computed, onMounted, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import AudioPlayer from '../components/AudioPlayer.vue'
import AssetViewer from '../components/AssetViewer.vue'
import { api, apiUpload } from '../lib/api.js'
import { DEFAULT_IMAGE_URL } from '../lib/defaults.js'
import { askConfirm } from '../state/confirm.js'
import { routeClick } from '../state/router.js'

const media = ref([])
const projectAssets = ref([])
const projects = ref([])
const activeTab = ref('images')
const loading = ref(true)
const uploading = ref(false)
const replacingID = ref(null)
const progress = ref(0)
const error = ref('')
const message = ref('')
const viewer = ref(null)
const projectsByID = computed(() => new Map(projects.value.map((project) => [project.id, project])))
const audioAssets = computed(() => projectAssets.value.filter((asset) => asset.kind === 'audio'))
const documentAssets = computed(() => projectAssets.value.filter((asset) => asset.kind !== 'audio'))

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [mediaData, assetData, projectData] = await Promise.all([
      api('/api/media'),
      api('/api/account/assets'),
      api('/api/projects?admin=1&limit=100'),
    ])
    projects.value = projectData.projects || []
    projectAssets.value = assetData.assets || []
    media.value = (mediaData.media || []).map((asset) => ({
      ...asset,
      editing: false,
      draftTitle: asset.title || '',
      draftAlt: asset.alt_text || '',
    }))
  } catch (caught) {
    error.value = caught.message
  } finally {
    loading.value = false
  }
}
async function upload(event) {
  const files = [...(event.target.files || [])]
  event.target.value = ''
  if (!files.length) return
  const body = new FormData()
  files.forEach((file) => body.append('images', file))
  uploading.value = true
  progress.value = 0
  error.value = ''
  try {
    await apiUpload('/api/media', { body, onProgress: (value) => { progress.value = value } })
    message.value = `${files.length} image${files.length === 1 ? '' : 's'} uploaded.`
    await load()
  } catch (caught) {
    error.value = caught.message
  } finally {
    uploading.value = false
  }
}
async function replaceFile(event, asset) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  const confirmed = await askConfirm({
    title: 'Replace media file?',
    message: `Replace ${asset.original_name || asset.path} everywhere it is used? The replacement must use the same file type. Project-specific titles and descriptions will remain unchanged.`,
    confirmLabel: 'replace file',
  })
  if (!confirmed) return
  const body = new FormData()
  body.append('image', file)
  replacingID.value = asset.id
  progress.value = 0
  error.value = ''
  try {
    const data = await apiUpload(`/api/media/${asset.id}/replace`, { body, onProgress: (value) => { progress.value = value }, successMessage: 'media replaced' })
    Object.assign(asset, data.media, { url: `${data.media.url}?v=${Date.now()}` })
    message.value = 'Media file replaced without changing its project references.'
  } catch (caught) {
    error.value = caught.message
  } finally {
    replacingID.value = null
  }
}
async function save(asset) {
  try {
    await api(`/api/media/${asset.id}`, { method: 'PUT', body: JSON.stringify({ title: asset.draftTitle, alt_text: asset.draftAlt }), busy: true, successMessage: 'media settings saved' })
    asset.title = asset.draftTitle
    asset.alt_text = asset.draftAlt
    asset.editing = false
    message.value = 'Media metadata updated.'
  } catch (caught) {
    error.value = caught.message
  }
}
async function createPhotograph(asset) {
  try {
    const data = await api(`/api/media/${asset.id}/photograph`, { method: 'POST', body: JSON.stringify({}), busy: true, busyMessage: 'creating photograph resource...' })
    asset.photograph_id = data.photograph?.id || 0
    asset.photograph_resource_id = data.photograph?.resource_id || ''
    asset.usage_count = (Number(asset.usage_count) || 0) + 1
    message.value = 'Image promoted to a photograph resource. The media file remains unchanged.'
  } catch (caught) {
    error.value = caught.message
  }
}
async function removePhotograph(asset) {
  if (!asset.photograph_id) return
  const confirmed = await askConfirm({ title: 'Remove photograph resource?', message: 'This removes the authored Photograph identity but keeps the underlying media file and any normal project uses.', confirmLabel: 'remove photograph' })
  if (!confirmed) return
  try {
    await api(`/api/photographs/${asset.photograph_id}`, { method: 'DELETE' })
    asset.photograph_id = 0
    asset.photograph_resource_id = ''
    asset.usage_count = Math.max(0, (Number(asset.usage_count) || 0) - 1)
    message.value = 'Photograph resource removed; media retained.'
  } catch (caught) {
    error.value = caught.message
  }
}
async function remove(asset) {
  if (asset.usage_count) return
  const confirmed = await askConfirm({ title: 'Delete unused media?', message: `Delete ${asset.original_name || asset.path}?`, confirmLabel: 'delete', danger: true })
  if (!confirmed) return
  try {
    await api(`/api/media/${asset.id}`, { method: 'DELETE' })
    media.value = media.value.filter((item) => item.id !== asset.id)
  } catch (caught) {
    error.value = caught.message
  }
}
function bytes(value) {
  const size = Number(value) || 0
  if (!size) return 'unknown size'
  if (size < 1024) return `${size} B`
  if (size < 1024 ** 2) return `${(size / 1024).toFixed(1)} KB`
  if (size < 1024 ** 3) return `${(size / 1024 ** 2).toFixed(1)} MB`
  return `${(size / 1024 ** 3).toFixed(2)} GB`
}
function duration(value) {
  const seconds = Math.max(0, Math.round(Number(value) || 0))
  return `${Math.floor(seconds / 60).toString().padStart(2, '0')}:${String(seconds % 60).padStart(2, '0')}`
}
function usageProjects(asset) {
  return (asset.project_ids || []).map((id) => projectsByID.value.get(id)).filter(Boolean)
}
function replacementAccept(asset) {
  const extension = String(asset.path || '').split('.').pop()?.toLowerCase()
  return ({ jpg: 'image/jpeg', jpeg: 'image/jpeg', png: 'image/png', gif: 'image/gif', webp: 'image/webp' })[extension] || 'image/*'
}
onMounted(load)
</script>

<template>
  <section class="account-media-page media-studio">
    <header class="account-page-header"><div><h1>account / media</h1><p>Images, project audio, archives, and documents stored across the site.</p></div><nav><a href="/account/bulk" @click="routeClick($event, '/account/bulk')">bulk edit</a><a href="/account" @click="routeClick($event, '/account')">← dashboard</a></nav></header>
    <FlashMessage :message="error" kind="error" /><FlashMessage :message="message" />

    <nav class="media-tabs" aria-label="Media types">
      <button type="button" :class="{ active: activeTab === 'images' }" @click="activeTab = 'images'">images [{{ media.length + 1 }}]</button>
      <button type="button" :class="{ active: activeTab === 'audio' }" @click="activeTab = 'audio'">audio [{{ audioAssets.length }}]</button>
      <button type="button" :class="{ active: activeTab === 'documents' }" @click="activeTab = 'documents'">documents & archives [{{ documentAssets.length }}]</button>
    </nav>

    <template v-if="!loading && activeTab === 'images'">
      <label class="media-upload-panel">upload images<input type="file" multiple accept="image/jpeg,image/png,image/gif,image/webp" :disabled="uploading" @change="upload"><progress v-if="uploading" max="100" :value="progress"></progress></label>
      <section class="media-library-grid">
        <article class="media-library-system-asset">
          <div class="thumbnail-button media-library-image media-library-image--static"><img :src="DEFAULT_IMAGE_URL" alt="Flowerpress default image"></div>
          <div class="media-library-copy"><strong>flowerpress default image</strong><small>bundled application asset · view-only</small><small>used whenever a project or article has no thumbnail, and as the default About image</small><div class="editor-actions"><span class="media-system-badge">view-only</span></div></div>
        </article>
        <article v-for="asset in media" :key="asset.id">
          <button type="button" class="thumbnail-button media-library-image" @click="asset.editing = !asset.editing"><img :src="asset.poster_url || asset.url" :srcset="asset.animated ? null : (asset.srcset || null)" sizes="240px" :alt="asset.alt_text || asset.title || asset.original_name"></button>
          <div class="media-library-copy">
            <strong>{{ asset.title || asset.original_name || asset.path }}</strong>
            <small>{{ asset.width || '?' }}×{{ asset.height || '?' }} · {{ bytes(asset.size_bytes) }} · {{ asset.processing_status }}</small>
            <small v-if="asset.animated">animated GIF · {{ asset.frame_count }} frames<template v-if="asset.duration_ms"> · {{ (asset.duration_ms / 1000).toFixed(1) }}s</template> · original animation preserved</small>
            <small>{{ asset.color_profile || 'unprofiled' }} · {{ asset.sources?.length || 0 }} responsive derivative{{ asset.sources?.length === 1 ? '' : 's' }}</small>
            <small v-if="asset.sha256" :title="asset.sha256">sha256 {{ asset.sha256.slice(0, 16) }}…</small>
            <small>{{ asset.usage_count }} use{{ asset.usage_count === 1 ? '' : 's' }}</small>
            <small v-if="asset.photograph_id">photograph resource · {{ asset.photograph_resource_id }}</small>
            <nav v-if="usageProjects(asset).length" class="media-usage-links" aria-label="Projects using this image"><span>used by</span><a v-for="project in usageProjects(asset)" :key="project.id" :href="project.link_url" @click="routeClick($event, project.link_url)">{{ project.title }}</a></nav>
            <template v-if="asset.editing">
              <label>title<input v-model="asset.draftTitle"></label>
              <label>alt text<textarea v-model="asset.draftAlt" rows="3"></textarea></label>
              <div class="editor-actions"><button type="button" @click="save(asset)">save</button><button type="button" @click="asset.editing = false">cancel</button></div>
            </template>
            <div v-else class="editor-actions"><button type="button" @click="asset.editing = true">edit metadata</button><button v-if="!asset.photograph_id" type="button" @click="createPhotograph(asset)">create photograph</button><button v-else type="button" @click="removePhotograph(asset)">remove photograph</button><label class="html-button media-replace-button">replace file<input class="visually-hidden" type="file" :accept="replacementAccept(asset)" :disabled="replacingID !== null" @change="replaceFile($event, asset)"></label><button type="button" :disabled="asset.usage_count > 0" @click="remove(asset)">delete unused</button></div>
            <progress v-if="replacingID === asset.id" max="100" :value="progress"></progress>
          </div>
        </article>
        <p v-if="!media.length">No images have been uploaded.</p>
      </section>
    </template>

    <template v-else-if="!loading && activeTab === 'audio'">
      <p class="media-library-tab-note">Audio is attached and edited through its project. Playback derivatives are presented here as library cards.</p>
      <section class="media-library-grid media-library-asset-grid media-library-asset-grid--audio">
        <article v-for="asset in audioAssets" :key="`${asset.project_id}-${asset.id}`" class="media-library-asset-card">
          <div class="media-library-file-preview media-library-file-preview--audio"><span>audio</span><strong>{{ asset.format.toUpperCase() }}</strong><small>{{ duration(asset.duration_seconds) }}</small></div>
          <div class="media-library-copy"><strong>{{ asset.title || asset.original_name || 'untitled' }}</strong><small>{{ asset.project_title }}</small><small>{{ bytes(asset.size_bytes) }} · {{ asset.processing_state }}</small><p v-if="asset.description">{{ asset.description }}</p><AudioPlayer :src="asset.playback_url || ''" :title="asset.title || asset.original_name || 'audio'" :duration="asset.duration_seconds" :waveform="asset.waveform_url || ''" /><div class="editor-actions"><a class="html-button" :href="asset.project_link_url" @click="routeClick($event, asset.project_link_url)">view project</a><a class="html-button" :href="asset.project_edit_url" @click="routeClick($event, asset.project_edit_url)">edit attachment</a></div></div>
        </article>
        <p v-if="!audioAssets.length">No project audio has been uploaded.</p>
      </section>
    </template>

    <template v-else-if="!loading">
      <p class="media-library-tab-note">PDF, ODT, TXT, ZIP, and other attached files are presented as library cards.</p>
      <section class="media-library-grid media-library-asset-grid">
        <article v-for="asset in documentAssets" :key="`${asset.project_id}-${asset.id}`" class="media-library-asset-card">
          <div class="media-library-file-preview"><span>file</span><strong>{{ asset.format.toUpperCase() }}</strong><small>{{ bytes(asset.size_bytes) }}</small></div>
          <div class="media-library-copy"><strong>{{ asset.title || asset.original_name || 'untitled' }}</strong><small>{{ asset.project_title }}</small><small>{{ asset.processing_state }}</small><p v-if="asset.description">{{ asset.description }}</p><div class="editor-actions"><button v-if="asset.format === 'pdf' || asset.format === 'txt'" type="button" @click="viewer = asset">open</button><a v-if="asset.download_url" class="html-button" :href="asset.download_url">download</a><a class="html-button" :href="asset.project_edit_url" @click="routeClick($event, asset.project_edit_url)">edit attachment</a></div></div>
        </article>
        <p v-if="!documentAssets.length">No project documents or archives have been uploaded.</p>
      </section>
    </template>
    <AssetViewer :asset="viewer" @close="viewer = null" />
  </section>
</template>
