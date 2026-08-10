<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api } from '../lib/api.js'
import { DEFAULT_IMAGE_URL } from '../lib/defaults.js'
import { route, routeClick } from '../state/router.js'

const projects = ref([])
const error = ref('')
const loading = ref(true)
const articleOnly = computed(() => route.path === '/account/articles')
const legacyStatus = computed(() => route.path === '/account/unlisted' ? 'Unlisted' : route.path === '/account/archived' ? 'Archived' : '')
const status = computed(() => new URLSearchParams(route.search).get('status') || legacyStatus.value)
const statusLabel = computed(() => status.value ? status.value.toLowerCase() : '')
const resourceLabel = computed(() => articleOnly.value ? 'articles' : 'projects')
const basePath = computed(() => articleOnly.value ? '/account/articles' : '/account/projects')
const heading = computed(() => `account / ${resourceLabel.value}${statusLabel.value ? ` / ${statusLabel.value}` : ''}`)
const description = computed(() => {
  if (status.value === 'Draft') return `${articleOnly.value ? 'Articles' : 'Projects'} still in progress and not publicly listed.`
  if (status.value === 'Archived') return `${articleOnly.value ? 'Articles' : 'Projects'} retained outside the active public index.`
  if (status.value === 'Unlisted') return `Direct-link ${resourceLabel.value} omitted from the public index.`
  if (status.value === 'Scheduled') return `${articleOnly.value ? 'Articles' : 'Projects'} waiting for their scheduled publication time.`
  return articleOnly.value
    ? 'Article resources, publication state, route, and edit action.'
    : 'Documents, collections, artifacts, and applications, publication state, route, and edit action.'
})

async function load() {
  loading.value = true
  error.value = ''
  const statusQuery = status.value ? `&status=${encodeURIComponent(status.value)}` : ''
  const type = articleOnly.value ? '' : '&type=Document,Collection,Artifact,Application'
  const endpoint = articleOnly.value ? '/api/articles' : '/api/projects'
  try {
    const data = await api(`${endpoint}?admin=1&limit=100${statusQuery}${type}`)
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
        <a v-if="status" :href="basePath" @click="routeClick($event, basePath)">all {{ resourceLabel }}</a>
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
        <span>{{ project.status }}</span>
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
