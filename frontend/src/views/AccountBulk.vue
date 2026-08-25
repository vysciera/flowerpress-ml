<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api } from '../lib/api.js'
import { DEFAULT_IMAGE_URL } from '../lib/defaults.js'
import { projectPublicationLabel } from '../lib/resources.js'
import { askConfirm } from '../state/confirm.js'
import { routeClick } from '../state/router.js'

const loading = ref(true)
const records = ref([])
const media = ref([])
const selectedProjects = ref([])
const selectedArticles = ref([])
const selectedMedia = ref([])
const projectBulk = reactive({ lifecycle: '', visibility: '', delete: false })
const articleBulk = reactive({ lifecycle: '', visibility: '', delete: false })
const mediaBulk = reactive({ title: '', alt_text: '', regenerate: false, delete_unused: false, delete_referenced: false })
const error = ref('')
const message = ref('')
const projects = computed(() => records.value.filter((item) => item.type !== 'Article'))
const articles = computed(() => records.value.filter((item) => item.type === 'Article'))
const projectSelectionLabel = computed(() => `${selectedProjects.value.length} / ${projects.value.length} selected`)
const articleSelectionLabel = computed(() => `${selectedArticles.value.length} / ${articles.value.length} selected`)
const mediaSelectionLabel = computed(() => `${selectedMedia.value.length} / ${media.value.length} selected`)

async function load() {
  loading.value = true
  try {
    const [projectData, mediaData] = await Promise.all([
      api('/api/projects?admin=1&limit=100'),
      api('/api/media'),
    ])
    records.value = projectData.projects || []
    media.value = mediaData.media || []
  } catch (caught) {
    error.value = caught.message
  } finally {
    loading.value = false
  }
}
function selectAllProjects() { selectedProjects.value = projects.value.map((project) => project.id) }
function selectAllArticles() { selectedArticles.value = articles.value.map((article) => article.id) }
function selectAllMedia() { selectedMedia.value = media.value.map((asset) => asset.id) }

async function applyResourceBulk(kind) {
  const isArticle = kind === 'article'
  const selection = isArticle ? selectedArticles : selectedProjects
  const bulk = isArticle ? articleBulk : projectBulk
  const noun = isArticle ? 'article' : 'project'
  error.value = ''
  message.value = ''
  if (bulk.delete) {
    const count = selection.value.length
    const confirmed = await askConfirm({
      title: `Delete ${count} selected ${noun}${count === 1 ? '' : 's'}?`,
      message: `${isArticle ? 'Articles' : 'Projects'}, revisions, private links, and unreferenced attached files will be permanently removed. This cannot be undone from the bulk editor.`,
      confirmLabel: `delete selected ${noun}${count === 1 ? '' : 's'}`,
      danger: true,
    })
    if (!confirmed) return
  }
  try {
    const data = await api('/api/projects/bulk', {
      method: 'POST',
      body: JSON.stringify({ ids: selection.value, lifecycle: bulk.lifecycle, visibility: bulk.visibility, delete: bulk.delete }),
    })
    message.value = bulk.delete ? `${data.deleted || 0} ${noun}${data.deleted === 1 ? '' : 's'} deleted.` : `${selection.value.length} ${noun}${selection.value.length === 1 ? '' : 's'} updated.`
    selection.value = []
    bulk.delete = false
    await load()
  } catch (caught) {
    error.value = caught.message
  }
}
async function applyMedia() {
  error.value = ''
  message.value = ''
  if (mediaBulk.delete_referenced) {
    const confirmed = await askConfirm({
      title: 'Delete selected images and references?',
      message: 'This permanently removes the selected image files and detaches their structured Project, Photograph, About/avatar, revision, Collection, Exhibition, and relationship references. Authored Markdown text is not rewritten. Use this to recover stale or corrupt media records that cannot otherwise be deleted.',
      confirmLabel: 'delete images + references',
      danger: true,
    })
    if (!confirmed) return
  } else if (mediaBulk.delete_unused) {
    const confirmed = await askConfirm({
      title: 'Delete selected unused images?',
      message: 'Only selected image records with zero usage will be removed. Used images are preserved.',
      confirmLabel: 'delete unused selections',
      danger: true,
    })
    if (!confirmed) return
  }
  try {
    const data = await api('/api/media/bulk', {
      method: 'POST',
      body: JSON.stringify({ ids: selectedMedia.value, ...mediaBulk }),
    })
    message.value = `${data.message}: ${data.updated} updated, ${data.regenerated} regenerated, ${data.deleted} deleted`
    selectedMedia.value = []
    mediaBulk.delete_unused = false
    mediaBulk.delete_referenced = false
    await load()
  } catch (caught) {
    error.value = caught.message
  }
}
onMounted(load)
</script>

<template>
  <section class="account-workspace bulk-workspace bulk-studio">
    <header class="account-page-header bulk-page-header">
      <div><h1>bulk editing/</h1><p>Review selections before applying shared metadata, publication, processing, or deletion actions.</p></div>
      <a href="/account" @click="routeClick($event, '/account')">← dashboard</a>
    </header>
    <template v-if="!loading">
      <FlashMessage :message="error" kind="error" />
      <FlashMessage :message="message" />

      <section class="bulk-studio-panel">
        <header><div><span>01</span><h2>projects</h2></div><small>{{ projectSelectionLabel }}</small></header>
        <div class="bulk-toolbar"><button type="button" @click="selectAllProjects">select all</button><button type="button" @click="selectedProjects = []">clear selection</button></div>
        <div class="bulk-record-list bulk-project-records">
          <label v-for="project in projects" :key="project.id" :class="{ selected: selectedProjects.includes(project.id) }">
            <input v-model="selectedProjects" type="checkbox" :value="project.id">
            <img :src="project.thumbnail_url || project.image_url || DEFAULT_IMAGE_URL" :alt="project.thumbnail_image?.alt_text || project.title || ''">
            <span><strong>{{ project.title }}</strong><small>{{ projectPublicationLabel(project) }} · {{ project.type }}</small><small>{{ project.link_url }}</small></span>
          </label>
        </div>
        <div class="bulk-action-dock">
          <div class="form-grid">
            <label>lifecycle<select v-model="projectBulk.lifecycle" :disabled="projectBulk.delete"><option value="">unchanged</option><option value="draft">draft</option><option value="published">published</option><option value="archived">archived</option></select></label><label>visibility<select v-model="projectBulk.visibility" :disabled="projectBulk.delete"><option value="">unchanged</option><option value="public">public</option><option value="unlisted">unlisted</option><option value="private">private</option></select></label>
          </div>
          <label class="bulk-danger-option"><input v-model="projectBulk.delete" type="checkbox"> delete selected projects</label>
          <button type="button" :class="{ 'danger-button': projectBulk.delete }" :disabled="!selectedProjects.length" @click="applyResourceBulk('project')">{{ projectBulk.delete ? 'review deletion' : `apply to ${selectedProjects.length} projects` }}</button>
        </div>
      </section>

      <section class="bulk-studio-panel">
        <header><div><span>02</span><h2>articles</h2></div><small>{{ articleSelectionLabel }}</small></header>
        <div class="bulk-toolbar"><button type="button" @click="selectAllArticles">select all</button><button type="button" @click="selectedArticles = []">clear selection</button></div>
        <div class="bulk-record-list bulk-project-records">
          <label v-for="article in articles" :key="article.id" :class="{ selected: selectedArticles.includes(article.id) }">
            <input v-model="selectedArticles" type="checkbox" :value="article.id">
            <img :src="article.thumbnail_url || article.image_url || DEFAULT_IMAGE_URL" :alt="article.thumbnail_image?.alt_text || article.title || ''">
            <span><strong>{{ article.title }}</strong><small>{{ projectPublicationLabel(article) }} · Article</small><small>{{ article.link_url }}</small></span>
          </label>
        </div>
        <div class="bulk-action-dock">
          <div class="form-grid">
            <label>lifecycle<select v-model="articleBulk.lifecycle" :disabled="articleBulk.delete"><option value="">unchanged</option><option value="draft">draft</option><option value="published">published</option><option value="archived">archived</option></select></label><label>visibility<select v-model="articleBulk.visibility" :disabled="articleBulk.delete"><option value="">unchanged</option><option value="public">public</option><option value="unlisted">unlisted</option><option value="private">private</option></select></label>
          </div>
          <label class="bulk-danger-option"><input v-model="articleBulk.delete" type="checkbox"> delete selected articles</label>
          <button type="button" :class="{ 'danger-button': articleBulk.delete }" :disabled="!selectedArticles.length" @click="applyResourceBulk('article')">{{ articleBulk.delete ? 'review deletion' : `apply to ${selectedArticles.length} articles` }}</button>
        </div>
      </section>

      <section class="bulk-studio-panel">
        <header><div><span>03</span><h2>image media</h2></div><small>{{ mediaSelectionLabel }}</small></header>
        <div class="bulk-toolbar"><button type="button" @click="selectAllMedia">select all</button><button type="button" @click="selectedMedia = []">clear selection</button></div>
        <div class="bulk-record-list media bulk-media-records">
          <label v-for="asset in media" :key="asset.id" :class="{ selected: selectedMedia.includes(asset.id) }">
            <input v-model="selectedMedia" type="checkbox" :value="asset.id">
            <img :src="asset.url" :alt="asset.alt_text || asset.title || asset.original_name">
            <span><strong>{{ asset.title || asset.original_name }}</strong><small>{{ asset.usage_count }} use{{ asset.usage_count === 1 ? '' : 's' }} · {{ asset.processing_status }}</small><small>{{ asset.width || '?' }}×{{ asset.height || '?' }}</small></span>
          </label>
        </div>
        <div class="bulk-action-dock">
          <div class="form-grid"><label>shared title<input v-model="mediaBulk.title" placeholder="blank preserves current"></label><label>shared alt text<input v-model="mediaBulk.alt_text" placeholder="blank preserves current"></label></div>
          <label><input v-model="mediaBulk.regenerate" type="checkbox"> regenerate responsive derivatives and colour metadata</label>
          <label class="bulk-danger-option"><input v-model="mediaBulk.delete_unused" type="checkbox" :disabled="mediaBulk.delete_referenced"> delete selected images with zero usage</label>
          <label class="bulk-danger-option"><input v-model="mediaBulk.delete_referenced" type="checkbox" :disabled="mediaBulk.delete_unused"> delete selected images + all references</label>
          <button type="button" :class="{ 'danger-button': mediaBulk.delete_unused || mediaBulk.delete_referenced }" :disabled="!selectedMedia.length" @click="applyMedia">{{ mediaBulk.delete_unused || mediaBulk.delete_referenced ? 'review deletion' : `apply to ${selectedMedia.length} media records` }}</button>
        </div>
      </section>
    </template>
  </section>
</template>
