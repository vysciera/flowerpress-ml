<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api } from '../lib/api.js'
import { DEFAULT_IMAGE_URL } from '../lib/defaults.js'
import { projectPublicationLabel } from '../lib/resources.js'
import { route, routeClick } from '../state/router.js'

const projects = ref([])
const error = ref('')
const loading = ref(true)
const articleOnly = computed(() => route.path === '/account/articles')
const resourceLabel = computed(() => articleOnly.value ? 'articles' : 'projects')
const basePath = computed(() => articleOnly.value ? '/account/articles' : '/account/projects')

function canonicalFilter() {
  const params = new URLSearchParams(route.search)
  let lifecycle = params.get('lifecycle') || ''
  let visibility = params.get('visibility') || ''
  let scheduled = params.get('scheduled') || ''
  if (!lifecycle && !visibility && !scheduled) {
    if (route.path === '/account/drafts') { lifecycle = 'draft'; scheduled = 'false' }
    if (route.path === '/account/scheduled') { lifecycle = 'draft'; scheduled = 'true' }
    if (route.path === '/account/unlisted') { lifecycle = 'published'; visibility = 'unlisted' }
    if (route.path === '/account/archived') lifecycle = 'archived'
  }
  let category = ''
  if (lifecycle === 'archived') category = 'Archived'
  else if (lifecycle === 'draft' && scheduled === 'true') category = 'Scheduled'
  else if (lifecycle === 'draft') category = 'Draft'
  else if (lifecycle === 'published' && visibility === 'unlisted') category = 'Unlisted'
  else if (lifecycle === 'published' && visibility === 'private') category = 'Private'
  else if (lifecycle === 'published' && visibility === 'public') category = 'Published'
  return { lifecycle, visibility, scheduled, category }
}

const publicationFilter = computed(canonicalFilter)
const statusLabel = computed(() => publicationFilter.value.category.toLowerCase())
const heading = computed(() => `account / ${resourceLabel.value}${statusLabel.value ? ` / ${statusLabel.value}` : ''}`)
const description = computed(() => {
  const category = publicationFilter.value.category
  if (category === 'Draft') return `${articleOnly.value ? 'Articles' : 'Projects'} still in progress with no future publication transition.`
  if (category === 'Archived') return `${articleOnly.value ? 'Articles' : 'Projects'} retained outside the active public index.`
  if (category === 'Unlisted') return `Direct-link ${resourceLabel.value} omitted from normal discovery.`
  if (category === 'Private') return `Published ${resourceLabel.value} restricted to owner or review access.`
  if (category === 'Scheduled') return `${articleOnly.value ? 'Articles' : 'Projects'} waiting for their persisted publication transition.`
  return articleOnly.value
    ? 'Article resources, lifecycle, visibility, route, and edit action.'
    : 'Documents, photographic projects, artifacts, and applications, lifecycle, visibility, route, and edit action.'
})

async function load() {
  loading.value = true
  error.value = ''
  const filters = new URLSearchParams({ admin: '1', limit: '100' })
  if (publicationFilter.value.lifecycle) filters.set('lifecycle', publicationFilter.value.lifecycle)
  if (publicationFilter.value.visibility) filters.set('visibility', publicationFilter.value.visibility)
  if (publicationFilter.value.scheduled) filters.set('scheduled', publicationFilter.value.scheduled)
  if (!articleOnly.value) filters.set('type', 'Document,Photographic,Artifact,Application')
  const endpoint = articleOnly.value ? '/api/articles' : '/api/projects'
  try {
    const data = await api(`${endpoint}?${filters.toString()}`)
    projects.value = data.projects || []
  } catch (caught) {
    error.value = caught.message
  } finally {
    loading.value = false
  }
}

watch(() => [route.path, route.search], load)
onMounted(load)
</script>

<template>
  <section class="account-project-index">
    <header class="account-page-header">
      <div><h1>{{ heading }}</h1><p>{{ description }}</p></div>
      <div class="page-link-group">
        <a v-if="publicationFilter.category" :href="basePath" @click="routeClick($event, basePath)">all {{ resourceLabel }}</a>
        <a href="/account" @click="routeClick($event, '/account')">← dashboard</a>
      </div>
    </header>
    <FlashMessage :message="error" kind="error" />

    <section v-if="!loading" class="owner-project-list" :aria-label="`Owner ${resourceLabel} index`">
      <article v-for="project in projects" :key="project.id">
        <img :src="project.thumbnail_url || project.image_url || DEFAULT_IMAGE_URL" :alt="project.thumbnail_image?.alt_text || project.title || ''" :style="{ objectPosition: `${project.thumbnail_image?.focal_x || 50}% ${project.thumbnail_image?.focal_y || 50}%` }">
        <div class="owner-project-primary">
          <a :href="project.link_url" @click="routeClick($event, project.link_url)">{{ project.title }}</a>
          <small>{{ project.link_url }}</small>
        </div>
        <span class="project-type-mark" :class="`project-type-mark--${project.type.toLowerCase()}`">{{ project.type }}</span>
        <span>{{ projectPublicationLabel(project) }}</span>
        <i>{{ project.date_year || '—' }}</i>
        <a class="owner-project-edit" :href="project.edit_url" @click="routeClick($event, project.edit_url)">edit</a>
      </article>
      <div v-if="!projects.length" class="compact-owner-empty">
        <p>No {{ statusLabel ? `${statusLabel} ` : '' }}{{ resourceLabel }}.</p>
        <a :href="articleOnly ? '/articles/new' : '/projects/new'" @click="routeClick($event, articleOnly ? '/articles/new' : '/projects/new')">{{ articleOnly ? 'new article' : 'new project' }}</a>
      </div>
    </section>
  </section>
</template>
