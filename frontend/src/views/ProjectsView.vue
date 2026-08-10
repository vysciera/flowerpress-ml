<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import EmptyProjectState from '../components/EmptyProjectState.vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api } from '../lib/api.js'
import { DEFAULT_IMAGE_URL } from '../lib/defaults.js'
import { renderMarkdown } from '../lib/text.js'
import { openLightbox } from '../state/lightbox.js'
import { query, route, routeClick } from '../state/router.js'
import { session } from '../state/session.js'

const projects = ref([])
const loading = ref(true)
const error = ref('')
const page = computed(() => Number(query('page', '1')) || 1)
const pages = ref(1)
const total = ref(0)
const featured = ref([])
const featuredIntro = ref('')
const featuredExhibition = ref(null)
const layout = ref('classic')
const layoutSaving = ref(false)
const layoutOptions = [
  { value: 'visual', label: 'visual' },
  { value: 'classic', label: 'classic' },
  { value: 'contact-sheet', label: 'contact sheet' },
  { value: 'ledger', label: 'ledger' },
  { value: 'field', label: 'field' },
  { value: 'catalogue', label: 'catalogue' },
  { value: 'shelves', label: 'shelves' },
]

const groupedProjects = computed(() => {
  const groups = new Map()
  for (const project of projects.value) {
    const key = String(project.type || 'Document')
    if (!groups.has(key)) groups.set(key, [])
    groups.get(key).push(project)
  }
  const preferred = ['Document', 'Collection', 'Artifact', 'Application']
  return [...groups.entries()]
    .sort(([a], [b]) => {
      const ai = preferred.indexOf(a)
      const bi = preferred.indexOf(b)
      if (ai === -1 && bi === -1) return a.localeCompare(b)
      if (ai === -1) return 1
      if (bi === -1) return -1
      return ai - bi
    })
    .map(([type, items]) => ({ type, items }))
})

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [data, settingsData] = await Promise.all([
      api(`/api/projects?type=Document,Collection,Artifact,Application&page=${page.value}&limit=8`),
      api('/api/settings'),
    ])
    projects.value = data.projects
    pages.value = data.pages
    total.value = Number(data.total) || projects.value.length
    featured.value = (settingsData.featured_projects || []).filter((project) => project.type !== 'Article')
    featuredIntro.value = settingsData.settings?.intro || ''
    featuredExhibition.value = settingsData.featured_exhibition || null
    layout.value = settingsData.settings?.project_index_layout || 'classic'
  } catch (caught) {
    error.value = caught.message
  } finally {
    loading.value = false
  }
}

async function setLayout(value) {
  if (!session.authenticated || value === layout.value || layoutSaving.value) return
  const previous = layout.value
  layout.value = value
  layoutSaving.value = true
  error.value = ''
  try {
    const data = await api('/api/account/settings/project-index-layout', {
      method: 'PUT',
      body: JSON.stringify({ layout: value }),
    })
    layout.value = data.layout || value
  } catch (caught) {
    layout.value = previous
    error.value = caught.message
  } finally {
    layoutSaving.value = false
  }
}

watch(() => route.search, load)
onMounted(load)

function displayPath(project) {
  return String(project.link_url || '')
}
function thumbnailURL(project) { return project.thumbnail_image?.poster_url || project.thumbnail_url || project.image_url || DEFAULT_IMAGE_URL }
function summaryHTML(project) { return renderMarkdown(project.description || '') }
function archiveNumber(index) { return String(((page.value - 1) * 8) + index + 1).padStart(2, '0') }
function typeClass(project) { return `project-type-mark--${String(project.type || 'document').toLowerCase()}` }
function isApplication(project) { return project?.type === 'Application' }
function canLaunchApplication(project) {
  return isApplication(project)
    && Boolean(project?.application_url)
    && String(project?.application_status || '').toLowerCase() !== 'offline'
}
function openProjectThumbnail(project) {
  const item = project.thumbnail_image || {
    url: project.thumbnail_image?.url || project.thumbnail_url || project.image_url || DEFAULT_IMAGE_URL,
    title: '',
    date: '',
    description: '',
  }
  openLightbox([item], 0, project.title)
}
</script>

<template>
  <section class="projects-page" :class="`projects-page--${layout}`">
    <header class="archive-index-header project-archive-header">
      <div>
        <h1>projects/</h1>
        <p>visual archive of projects, collections, documents, artifacts, and applications.</p>
      </div>
      <div class="archive-index-meta">
        <span>{{ total }} {{ total === 1 ? 'work' : 'works' }}</span>
        <label v-if="session.authenticated" class="project-layout-select">
          <span>layout</span>
          <select :value="layout" :disabled="layoutSaving" @change="setLayout($event.target.value)">
            <option v-for="option in layoutOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
          </select>
        </label>
      </div>
    </header>

    <section v-if="featuredIntro || featured.length || featuredExhibition" class="featured-archive">
      <p v-if="featuredIntro" class="featured-intro">{{ featuredIntro }}</p>
      <div v-if="featured.length" class="featured-project-grid">
        <article v-for="project in featured" :key="project.id">
          <button type="button" class="thumbnail-button" @click="openProjectThumbnail(project)"><img :src="thumbnailURL(project)" :alt="project.thumbnail_image?.alt_text || project.title"></button>
          <div><a :href="project.link_url" @click="routeClick($event, project.link_url)">{{ project.title }}</a><div class="project-description markdown-body" v-html="summaryHTML(project)"></div><a v-if="canLaunchApplication(project)" class="project-resource-link" :href="project.application_url" target="_blank" rel="noopener noreferrer">launch application ↗</a></div>
        </article>
      </div>
      <p v-if="featuredExhibition" class="featured-exhibition-link"><a :href="featuredExhibition.link_url" @click="routeClick($event, featuredExhibition.link_url)">featured exhibition / {{ featuredExhibition.title }}</a></p>
    </section>

    <template v-if="!loading">
      <FlashMessage :message="error" kind="error" />
      <EmptyProjectState v-if="!error && !projects.length" />

      <section v-else-if="layout === 'visual'" class="project-visual-grid" aria-label="Projects">
        <article v-for="(project, index) in projects" :key="project.id" class="project-visual-item">
          <header>
            <span class="project-archive-number">{{ archiveNumber(index) }}</span>
            <span class="project-type-mark" :class="typeClass(project)">{{ project.type }}</span>
          </header>
          <button class="thumbnail-button project-visual-thumb" type="button" :aria-label="`Open ${project.title} image`" @click="openProjectThumbnail(project)">
            <img :src="thumbnailURL(project)" :srcset="project.thumbnail_image?.srcset || null" sizes="(max-width: 760px) 46vw, 360px" :alt="project.thumbnail_image?.alt_text || project.title" :style="{ objectPosition: `${project.thumbnail_image?.focal_x || 50}% ${project.thumbnail_image?.focal_y || 50}%` }">
          </button>
          <div class="project-visual-copy">
            <div class="project-visual-heading">
              <h2><a :href="project.link_url" @click="routeClick($event, project.link_url)">{{ project.title }}</a></h2>
              <i v-if="project.date_year">{{ project.date_year }}</i>
            </div>
            <small v-if="project.group" class="project-group">{{ project.group }}</small>
            <div v-if="project.description" class="project-visual-description markdown-body" v-html="summaryHTML(project)"></div>
            <div class="project-resource-actions"><a class="project-resource-link" :href="project.link_url" @click="routeClick($event, project.link_url)">view →</a><a v-if="canLaunchApplication(project)" class="project-resource-link" :href="project.application_url" target="_blank" rel="noopener noreferrer">launch ↗</a></div>
          </div>
        </article>
      </section>

      <section v-else-if="layout === 'classic'" class="project-list project-list--classic" aria-label="Projects">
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
            <div class="project-resource-actions"><a class="project-resource-link" :href="project.link_url" @click="routeClick($event, project.link_url)">{{ displayPath(project) }}</a><a v-if="canLaunchApplication(project)" class="project-resource-link" :href="project.application_url" target="_blank" rel="noopener noreferrer">launch ↗</a></div>
          </div>
        </article>
      </section>

      <section v-else-if="layout === 'contact-sheet'" class="project-contact-sheet" aria-label="Projects contact sheet">
        <article v-for="(project, index) in projects" :key="project.id" class="project-contact-item">
          <button class="thumbnail-button project-contact-thumb" type="button" :aria-label="`Open ${project.title} image`" @click="openProjectThumbnail(project)">
            <img :src="thumbnailURL(project)" :srcset="project.thumbnail_image?.srcset || null" sizes="22vw" :alt="project.thumbnail_image?.alt_text || project.title" :style="{ objectPosition: `${project.thumbnail_image?.focal_x || 50}% ${project.thumbnail_image?.focal_y || 50}%` }">
          </button>
          <div class="project-contact-caption">
            <span class="project-archive-number">{{ archiveNumber(index) }}</span>
            <a :href="project.link_url" @click="routeClick($event, project.link_url)">{{ project.title }}</a>
            <span class="project-type-mark" :class="typeClass(project)">{{ project.type }}</span>
            <a v-if="canLaunchApplication(project)" class="project-resource-link" :href="project.application_url" target="_blank" rel="noopener noreferrer">launch ↗</a>
          </div>
        </article>
      </section>

      <section v-else-if="layout === 'ledger'" class="project-ledger" aria-label="Projects ledger">
        <header class="project-ledger-head" aria-hidden="true"><span>no.</span><span>type</span><span>work</span><span>year</span></header>
        <article v-for="(project, index) in projects" :key="project.id" class="project-ledger-row">
          <span class="project-archive-number">{{ archiveNumber(index) }}</span>
          <span class="project-type-mark" :class="typeClass(project)">{{ project.type }}</span>
          <div class="project-ledger-main">
            <a :href="project.link_url" @click="routeClick($event, project.link_url)">{{ project.title }}</a>
            <small v-if="project.group">{{ project.group }}</small>
            <div v-if="project.description" class="markdown-body" v-html="summaryHTML(project)"></div>
            <a v-if="canLaunchApplication(project)" class="project-resource-link" :href="project.application_url" target="_blank" rel="noopener noreferrer">launch ↗</a>
          </div>
          <span class="project-ledger-year">{{ project.date_year || '—' }}</span>
        </article>
      </section>

      <section v-else-if="layout === 'field'" class="project-field" aria-label="Projects field">
        <article v-for="(project, index) in projects" :key="project.id" class="project-field-item">
          <span class="project-archive-number">{{ archiveNumber(index) }}</span>
          <button class="thumbnail-button project-field-thumb" type="button" :aria-label="`Open ${project.title} image`" @click="openProjectThumbnail(project)">
            <img :src="thumbnailURL(project)" :srcset="project.thumbnail_image?.srcset || null" sizes="32vw" :alt="project.thumbnail_image?.alt_text || project.title" :style="{ objectPosition: `${project.thumbnail_image?.focal_x || 50}% ${project.thumbnail_image?.focal_y || 50}%` }">
          </button>
          <div class="project-field-copy">
            <span class="project-type-mark" :class="typeClass(project)">{{ project.type }}</span>
            <a :href="project.link_url" @click="routeClick($event, project.link_url)">{{ project.title }}</a>
            <small v-if="project.date_year">{{ project.date_year }}</small>
            <a v-if="canLaunchApplication(project)" class="project-resource-link" :href="project.application_url" target="_blank" rel="noopener noreferrer">launch ↗</a>
          </div>
        </article>
      </section>

      <section v-else-if="layout === 'catalogue'" class="project-catalogue" aria-label="Projects catalogue">
        <article v-for="(project, index) in projects" :key="project.id" class="project-catalogue-item">
          <span class="project-archive-number">{{ archiveNumber(index) }}</span>
          <button class="thumbnail-button project-catalogue-thumb" type="button" :aria-label="`Open ${project.title} image`" @click="openProjectThumbnail(project)">
            <img :src="thumbnailURL(project)" :srcset="project.thumbnail_image?.srcset || null" sizes="220px" :alt="project.thumbnail_image?.alt_text || project.title" :style="{ objectPosition: `${project.thumbnail_image?.focal_x || 50}% ${project.thumbnail_image?.focal_y || 50}%` }">
          </button>
          <div class="project-catalogue-copy">
            <div><span class="project-type-mark" :class="typeClass(project)">{{ project.type }}</span><i v-if="project.date_year">{{ project.date_year }}</i></div>
            <h2><a :href="project.link_url" @click="routeClick($event, project.link_url)">{{ project.title }}</a></h2>
            <small v-if="project.group">{{ project.group }}</small>
            <div v-if="project.description" class="markdown-body" v-html="summaryHTML(project)"></div>
            <div class="project-resource-actions"><a class="project-resource-link" :href="project.link_url" @click="routeClick($event, project.link_url)">view →</a><a v-if="canLaunchApplication(project)" class="project-resource-link" :href="project.application_url" target="_blank" rel="noopener noreferrer">launch ↗</a></div>
          </div>
        </article>
      </section>

      <section v-else class="project-shelves" aria-label="Project shelves">
        <section v-for="group in groupedProjects" :key="group.type" class="project-shelf">
          <header><span class="project-type-mark" :class="`project-type-mark--${group.type.toLowerCase()}`">{{ group.type }}</span><span>{{ group.items.length }}</span></header>
          <div class="project-shelf-track">
            <article v-for="project in group.items" :key="project.id" class="project-shelf-item">
              <button class="thumbnail-button project-shelf-thumb" type="button" :aria-label="`Open ${project.title} image`" @click="openProjectThumbnail(project)">
                <img :src="thumbnailURL(project)" :srcset="project.thumbnail_image?.srcset || null" sizes="220px" :alt="project.thumbnail_image?.alt_text || project.title" :style="{ objectPosition: `${project.thumbnail_image?.focal_x || 50}% ${project.thumbnail_image?.focal_y || 50}%` }">
              </button>
              <a :href="project.link_url" @click="routeClick($event, project.link_url)">{{ project.title }}</a>
              <small v-if="project.date_year">{{ project.date_year }}</small>
              <a v-if="canLaunchApplication(project)" class="project-resource-link" :href="project.application_url" target="_blank" rel="noopener noreferrer">launch ↗</a>
            </article>
          </div>
        </section>
      </section>

      <nav v-if="pages > 1" class="pagination" aria-label="Project pages">
        <a v-if="page > 1" :href="page === 2 ? '/projects' : `/projects?page=${page - 1}`" @click="routeClick($event, page === 2 ? '/projects' : `/projects?page=${page - 1}`)">← newer</a>
        <span v-else></span>
        <a v-if="page < pages" :href="`/projects?page=${page + 1}`" @click="routeClick($event, `/projects?page=${page + 1}`)">older →</a>
      </nav>
    </template>
  </section>
</template>
