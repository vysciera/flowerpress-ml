<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import EmptyProjectState from '../components/EmptyProjectState.vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api } from '../lib/api.js'
import { renderMarkdown } from '../lib/text.js'
import { openLightbox } from '../state/lightbox.js'
import { query, route, routeClick } from '../state/router.js'

const projects = ref([])
const loading = ref(true)
const error = ref('')
const page = computed(() => Number(query('page', '1')) || 1)
const pages = ref(1)
const featured = ref([])
const featuredIntro = ref('')
const featuredExhibition = ref(null)

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [data, settingsData] = await Promise.all([api(`/api/projects?page=${page.value}&limit=5`), api('/api/settings')])
    projects.value = data.projects
    pages.value = data.pages
    featured.value = settingsData.featured_projects || []
    featuredIntro.value = settingsData.settings?.intro || ''
    featuredExhibition.value = settingsData.featured_exhibition || null
  } catch (caught) {
    error.value = caught.message
  } finally {
    loading.value = false
  }
}

watch(() => route.search, load)
onMounted(load)

function displayPath(project) {
  return String(project.link_url || '')
}
function thumbnailURL(project) { return project.thumbnail_image?.poster_url || project.thumbnail_url || project.image_url }
function summaryHTML(project) { return renderMarkdown(project.description || '') }
function openProjectThumbnail(project) {
  const item = project.thumbnail_image || {
    url: project.thumbnail_image?.url || project.thumbnail_url || project.image_url,
    title: '',
    date: '',
    description: '',
  }
  openLightbox([item], 0, project.title)
}
</script>

<template>
  <section class="projects-page">
    <section v-if="featuredIntro || featured.length || featuredExhibition" class="featured-archive">
      <p v-if="featuredIntro" class="featured-intro">{{ featuredIntro }}</p>
      <div v-if="featured.length" class="featured-project-grid">
        <article v-for="project in featured" :key="project.id">
          <button type="button" class="thumbnail-button" @click="openProjectThumbnail(project)"><img :src="thumbnailURL(project)" :alt="project.thumbnail_image?.alt_text || project.title"></button>
          <div><a :href="project.link_url" @click="routeClick($event, project.link_url)">{{ project.title }}</a><div class="project-description markdown-body" v-html="summaryHTML(project)"></div></div>
        </article>
      </div>
      <p v-if="featuredExhibition" class="featured-exhibition-link"><a :href="featuredExhibition.link_url" @click="routeClick($event, featuredExhibition.link_url)">featured exhibition / {{ featuredExhibition.title }}</a></p>
    </section>
    <template v-if="!loading">
      <FlashMessage :message="error" kind="error" />
      <EmptyProjectState v-if="!error && !projects.length" />
      <section v-else class="project-list" aria-label="Projects">
        <article v-for="project in projects" :key="project.id" class="project-index-item">
          <button class="thumbnail-button project-index-thumb" type="button" :aria-label="`Open ${project.title} image`" @click="openProjectThumbnail(project)">
            <img :src="thumbnailURL(project)" :srcset="project.thumbnail_image?.srcset || null" sizes="128px" :alt="project.thumbnail_image?.alt_text || project.title" :style="{ objectPosition: `${project.thumbnail_image?.focal_x || 50}% ${project.thumbnail_image?.focal_y || 50}%` }">
          </button>
          <div class="project-index-copy">
            <small v-if="project.group" class="project-group">{{ project.group }}</small>
            <div class="project-heading">
              <a :href="project.link_url" @click="routeClick($event, project.link_url)"><u>{{ project.title }}</u></a>
              <i v-if="project.date_year">{{ project.date_year }}</i>
            </div>
            <div class="project-description markdown-body" v-html="summaryHTML(project)"></div>
            <a class="project-resource-link" :href="project.link_url" @click="routeClick($event, project.link_url)">{{ displayPath(project) }}</a>
          </div>
        </article>
      </section>
      <nav v-if="pages > 1" class="pagination" aria-label="Project pages">
        <a v-if="page > 1" :href="page === 2 ? '/projects' : `/projects?page=${page - 1}`" @click="routeClick($event, page === 2 ? '/projects' : `/projects?page=${page - 1}`)">← newer</a>
        <span v-else></span>
        <a v-if="page < pages" :href="`/projects?page=${page + 1}`" @click="routeClick($event, `/projects?page=${page + 1}`)">older →</a>
      </nav>
    </template>
  </section>
</template>
