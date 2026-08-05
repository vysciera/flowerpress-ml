<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api } from '../lib/api.js'
import { route, routeClick } from '../state/router.js'

const projects = ref([])
const error = ref('')
const loading = ref(true)
const unlistedOnly = computed(() => route.path === '/account/unlisted')
const archivedOnly = computed(() => route.path === '/account/archived')
const heading = computed(() => archivedOnly.value ? 'account / archived' : (unlistedOnly.value ? 'account / unlisted' : 'account / projects'))
const description = computed(() => archivedOnly.value
  ? 'Projects retained outside the active project index.'
  : (unlistedOnly.value ? 'Direct-link projects omitted from the public archive.' : 'Active project resources, publication state, route, and edit action.'))

async function load() {
  loading.value = true
  error.value = ''
  const status = unlistedOnly.value ? '&status=Unlisted' : (archivedOnly.value ? '&status=Archived' : '')
  try {
    const data = await api(`/api/projects?admin=1&limit=100${status}`)
    projects.value = archivedOnly.value || unlistedOnly.value ? (data.projects || []) : (data.projects || []).filter((project) => project.status !== 'Archived')
  } catch (caught) {
    error.value = caught.message
  } finally {
    loading.value = false
  }
}

watch(() => route.path, load)
onMounted(load)
</script>

<template>
  <section class="account-project-index">
    <header class="account-page-header">
      <div><h1>{{ heading }}</h1><p>{{ description }}</p></div>
      <div class="page-link-group">
        <a v-if="unlistedOnly || archivedOnly" href="/account/projects" @click="routeClick($event, '/account/projects')">active projects</a>
        <template v-else><a href="/account/unlisted" @click="routeClick($event, '/account/unlisted')">unlisted</a><a href="/account/archived" @click="routeClick($event, '/account/archived')">archived</a></template>
        <a href="/account" @click="routeClick($event, '/account')">← dashboard</a>
      </div>
    </header>
    <FlashMessage :message="error" kind="error" />

    <section v-if="!loading" class="owner-project-list" aria-label="Owner project index">
      <article v-for="project in projects" :key="project.id">
        <img v-if="project.thumbnail_url || project.image_url" :src="project.thumbnail_url || project.image_url" :alt="project.thumbnail_image?.alt_text || ''" :style="{ objectPosition: `${project.thumbnail_image?.focal_x || 50}% ${project.thumbnail_image?.focal_y || 50}%` }">
        <span v-else class="owner-project-image-empty" aria-hidden="true">○</span>
        <div class="owner-project-primary">
          <a :href="project.link_url" @click="routeClick($event, project.link_url)">{{ project.title }}</a>
          <small>{{ project.link_url }}</small>
        </div>
        <span>{{ project.type }}</span>
        <span>{{ project.status }}</span>
        <i>{{ project.date_year || '—' }}</i>
        <a class="owner-project-edit" :href="project.edit_url" @click="routeClick($event, project.edit_url)">edit</a>
      </article>
      <div v-if="!projects.length" class="compact-owner-empty">
        <p>{{ archivedOnly ? 'No archived projects.' : (unlistedOnly ? 'No unlisted projects.' : 'No active projects have been created.') }}</p>
        <a v-if="!unlistedOnly && !archivedOnly" href="/projects/new" @click="routeClick($event, '/projects/new')">new project</a>
      </div>
    </section>
  </section>
</template>
