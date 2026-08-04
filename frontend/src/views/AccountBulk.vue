<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api } from '../lib/api.js'
import { askConfirm } from '../state/confirm.js'
import { routeClick } from '../state/router.js'

const loading = ref(true)
const projects = ref([])
const media = ref([])
const selectedProjects = ref([])
const selectedMedia = ref([])
const projectBulk = reactive({ status: '', group: '', delete: false })
const mediaBulk = reactive({ title: '', alt_text: '', regenerate: false, delete_unused: false })
const error = ref('')
const message = ref('')
const projectSelectionLabel = computed(() => `${selectedProjects.value.length} / ${projects.value.length} selected`)
const mediaSelectionLabel = computed(() => `${selectedMedia.value.length} / ${media.value.length} selected`)

async function load() {
  loading.value = true
  try {
    const [projectData, mediaData] = await Promise.all([
      api('/api/projects?admin=1&limit=100'),
      api('/api/media'),
    ])
    projects.value = projectData.projects || []
    media.value = mediaData.media || []
  } catch (caught) {
    error.value = caught.message
  } finally {
    loading.value = false
  }
}
function selectAllProjects() { selectedProjects.value = projects.value.map((project) => project.id) }
function selectAllMedia() { selectedMedia.value = media.value.map((asset) => asset.id) }
async function applyProjects() {
  error.value = ''
  message.value = ''
  if (projectBulk.delete) {
    const confirmed = await askConfirm({
      title: `Delete ${selectedProjects.value.length} selected project${selectedProjects.value.length === 1 ? '' : 's'}?`,
      message: 'Projects, revisions, private links, and unreferenced attached files will be permanently removed. This cannot be undone from the bulk editor.',
      confirmLabel: 'delete selected projects',
      danger: true,
    })
    if (!confirmed) return
  }
  try {
    const data = await api('/api/projects/bulk', {
      method: 'POST',
      body: JSON.stringify({ ids: selectedProjects.value, ...projectBulk }),
    })
    message.value = projectBulk.delete ? `${data.deleted || 0} project${data.deleted === 1 ? '' : 's'} deleted.` : data.message
    selectedProjects.value = []
    projectBulk.delete = false
    await load()
  } catch (caught) {
    error.value = caught.message
  }
}
async function applyMedia() {
  error.value = ''
  message.value = ''
  if (mediaBulk.delete_unused) {
    const confirmed = await askConfirm({
      title: 'Delete selected unused images?',
      message: 'Only selected image records with zero project usage will be removed. Used images are preserved.',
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
            <img v-if="project.thumbnail_url" :src="project.thumbnail_url" :alt="project.thumbnail_image?.alt_text || ''">
            <span v-else class="bulk-empty-thumbnail">○</span>
            <span><strong>{{ project.title }}</strong><small>{{ project.status }} · {{ project.type }} · {{ project.group || 'ungrouped' }}</small><small>{{ project.link_url }}</small></span>
          </label>
        </div>
        <div class="bulk-action-dock">
          <div class="form-grid">
            <label>publication state<select v-model="projectBulk.status" :disabled="projectBulk.delete"><option value="">unchanged</option><option>Draft</option><option>Published</option><option>Unlisted</option><option>Scheduled</option><option>Archived</option></select></label>
            <label>shared group<input v-model="projectBulk.group" :disabled="projectBulk.delete" placeholder="blank preserves current"></label>
          </div>
          <label class="bulk-danger-option"><input v-model="projectBulk.delete" type="checkbox"> delete selected projects</label>
          <button type="button" :class="{ 'danger-button': projectBulk.delete }" :disabled="!selectedProjects.length" @click="applyProjects">{{ projectBulk.delete ? 'review deletion' : `apply to ${selectedProjects.length} projects` }}</button>
        </div>
      </section>

      <section class="bulk-studio-panel">
        <header><div><span>02</span><h2>image media</h2></div><small>{{ mediaSelectionLabel }}</small></header>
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
          <label class="bulk-danger-option"><input v-model="mediaBulk.delete_unused" type="checkbox"> delete selected images with zero usage</label>
          <button type="button" :class="{ 'danger-button': mediaBulk.delete_unused }" :disabled="!selectedMedia.length" @click="applyMedia">{{ mediaBulk.delete_unused ? 'review deletion' : `apply to ${selectedMedia.length} media records` }}</button>
        </div>
      </section>
    </template>
  </section>
</template>
