<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import ProjectAssets from '../components/ProjectAssets.vue'
import ContactSheetWorkstation from '../components/ContactSheetWorkstation.vue'
import { api } from '../lib/api.js'
import { renderMarkdown } from '../lib/text.js'
import { openLightbox } from '../state/lightbox.js'
import { navigate, projectSlug, route, routeClick } from '../state/router.js'
import { session } from '../state/session.js'

const slug = projectSlug(route.path)
const project = ref(null)
const backlinks = ref([])
const projectIndex = ref([])
const loading = ref(true)
const error = ref('')
const locked = ref(false)
const password = ref('')
const unlocking = ref(false)
const slide = ref(0)
const contactSheetWorkstationOpen = ref(false)
const reviewQuery = computed(() => new URLSearchParams(route.search).get('review') || '')
let reviewValidationTimer = 0
const images = computed(() => project.value?.images?.length
  ? project.value.images
  : (project.value?.image_urls || []).map((url, index) => ({ id: String(index + 1), url, title: '', description: '', date: '', focal_x: 50, focal_y: 50 })))
const imageCount = computed(() => images.value.length)
const coverItem = computed(() => {
  if (project.value?.thumbnail_image?.url) return project.value.thumbnail_image
  const url = project.value?.thumbnail_url || project.value?.image_url || images.value[0]?.url || ''
  return images.value.find((image) => image.url === url) || (url ? { url, title: '', description: '', date: '', focal_x: 50, focal_y: 50 } : null)
})
const coverIndex = computed(() => images.value.findIndex((image) => String(image.id) === String(coverItem.value?.id) || image.url === coverItem.value?.url))
const projectsByID = computed(() => new Map(projectIndex.value.map((item) => [item.id, item])))
const related = computed(() => (project.value?.related_project_ids || []).map((id) => projectsByID.value.get(id)).filter(Boolean))
const parent = computed(() => projectsByID.value.get(project.value?.parent_project_id))
const previous = computed(() => projectsByID.value.get(project.value?.previous_project_id))
const nextProject = computed(() => projectsByID.value.get(project.value?.next_project_id))
const collectionView = computed(() => project.value?.collection_view || 'Slideshow')
const projectAssets = computed(() => project.value?.assets || [])

function imageAlt(image, index) { return image.alt_text || image.title || `${project.value.title} image ${index + 1}` }
function focalStyle(image) { return { objectPosition: `${image.focal_x || 50}% ${image.focal_y || 50}%` } }
function openAt(index) { openLightbox(images.value, index, project.value.title) }
function preload(index) {
  if (!imageCount.value) return
  for (const offset of [-1, 1]) {
    const item = images.value[(index + offset + imageCount.value) % imageCount.value]
    if (!item?.url) continue
    const image = new Image()
    image.srcset = item.srcset || ''
    image.src = item.url
  }
}
watch(slide, preload)

async function applyProjectData(data) {
  project.value = data.project
  backlinks.value = data.backlinks || []
  locked.value = false
  if (data.redirected) await navigate(data.project.link_url + window.location.hash + route.search, { replace: true, bypassGuard: true })
  document.title = `${data.project.title} — new origami.`
  const hash = decodeURIComponent(window.location.hash || '')
  if (hash.startsWith('#image-')) {
    const id = hash.slice('#image-'.length)
    const index = images.value.findIndex((image) => String(image.id) === id)
    if (index >= 0) { slide.value = index; queueMicrotask(() => openAt(index)) }
  }
  preload(slide.value)
}

async function load() {
  try {
    const suffix = reviewQuery.value ? `?review=${encodeURIComponent(reviewQuery.value)}` : ''
    const listingPromise = api(`/api/projects?limit=100${session.authenticated ? '&admin=1' : ''}`)
    try {
      const data = await api(`/api/projects/${encodeURIComponent(slug)}${suffix}`, { cache: 'no-store' })
      await applyProjectData(data)
    } catch (caught) {
      if (caught.status === 423 && caught.data?.project) {
        project.value = caught.data.project
        locked.value = true
      } else throw caught
    }
    const listing = await listingPromise
    projectIndex.value = listing.projects || []
  } catch (caught) {
    error.value = caught.status === 404 ? 'not found' : caught.message
  } finally { loading.value = false }
}
async function unlock() {
  unlocking.value = true
  error.value = ''
  try {
    const data = await api(`/api/projects/${encodeURIComponent(slug)}/unlock`, { method: 'POST', body: JSON.stringify({ password: password.value }) })
    await applyProjectData(data)
    password.value = ''
  } catch (caught) { error.value = caught.message }
  finally { unlocking.value = false }
}
function prev() { if (imageCount.value) slide.value = (slide.value - 1 + imageCount.value) % imageCount.value }
function next() { if (imageCount.value) slide.value = (slide.value + 1) % imageCount.value }
function openCover() {
  if (!coverItem.value) return
  if (coverIndex.value >= 0) openAt(coverIndex.value)
  else openLightbox([coverItem.value], 0, project.value.title)
}

async function validateReviewAccess() {
  if (!reviewQuery.value || !project.value || session.authenticated) return
  try {
    await api(`/api/projects/${encodeURIComponent(slug)}?review=${encodeURIComponent(reviewQuery.value)}`, { cache: 'no-store' })
  } catch {
    project.value = null
    locked.value = false
    error.value = 'private review link is no longer active'
    window.clearInterval(reviewValidationTimer)
    reviewValidationTimer = 0
    window.removeEventListener('focus', validateReviewOnFocus)
  }
}
function validateReviewOnFocus() { void validateReviewAccess() }

onMounted(async () => {
  await load()
  if (reviewQuery.value && !session.authenticated) {
    reviewValidationTimer = window.setInterval(validateReviewAccess, 15000)
    window.addEventListener('focus', validateReviewOnFocus)
  }
})
onBeforeUnmount(() => {
  window.clearInterval(reviewValidationTimer)
  window.removeEventListener('focus', validateReviewOnFocus)
})
</script>

<template>
  <section class="reading-page">
    
    <template v-if="project && locked">
      <div class="page-tools"><a href="/projects" @click="routeClick($event, '/projects')">← back to projects</a></div>
      <section class="project-lock-panel">
        <header><h1>{{ project.title }}</h1><i v-if="project.date_year">{{ project.date_year }}</i></header>
        <p>This project is password protected.</p>
        <p v-if="project.password_hint">hint: {{ project.password_hint }}</p>
        <form @submit.prevent="unlock"><label>project password<input v-model="password" type="password" autocomplete="current-password" autofocus></label><button type="submit" :disabled="unlocking">{{ unlocking ? 'opening...' : 'open project' }}</button></form>
        <p v-if="error" class="field-error">{{ error }}</p>
      </section>
    </template>
    <template v-else-if="project">
      <div class="page-tools">
        <a href="/projects" @click="routeClick($event, '/projects')">← back to projects</a>
        <a v-if="session.authenticated" :href="project.edit_url" @click="routeClick($event, project.edit_url)">edit</a>
      </div>
      <header class="reading-header"><u>{{ project.title }}</u><i v-if="project.date_year">{{ project.date_year }}</i></header>
      <p v-if="parent" class="project-parent">part of <a :href="parent.link_url" @click="routeClick($event, parent.link_url)">{{ parent.title }}</a></p>
      <article class="reading-copy">
        <button v-if="coverItem" class="thumbnail-button cover-float" type="button" @click="openCover">
          <img :src="coverItem.url" :srcset="coverItem.srcset || undefined" :alt="coverItem.alt_text || coverItem.title || project.title" :style="focalStyle(coverItem)">
        </button>
        <div class="markdown-body" v-html="renderMarkdown(project.text)"></div>
      </article>

      <section v-if="project.type === 'Collection' && imageCount && collectionView === 'Slideshow'" class="slideshow" aria-label="Photo collection">
        <div class="slideshow-stage">
          <button type="button" aria-label="Previous image" @click="prev">‹</button>
          <button type="button" class="slideshow-image-button" @click="openAt(slide)">
            <img :src="images[slide].url" :srcset="images[slide].srcset || undefined" :alt="imageAlt(images[slide], slide)">
          </button>
          <button type="button" aria-label="Next image" @click="next">›</button>
        </div>
        <p class="slide-counter">{{ slide + 1 }} / {{ imageCount }}</p>
        <div class="filmstrip" tabindex="0" aria-label="Collection thumbnails">
          <button v-for="(image, index) in images" :key="image.id || `${image.url}-${index}`" type="button" :class="{ active: slide === index }" @click="slide = index">
            <img :src="image.url" :srcset="image.srcset || undefined" :alt="`Select image ${index + 1}`" :style="focalStyle(image)">
          </button>
        </div>
      </section>

      <section v-else-if="project.type === 'Collection' && imageCount && collectionView === 'Vertical'" class="collection-vertical">
        <figure v-for="(image, index) in images" :id="`image-${image.id}`" :key="image.id || `${image.url}-${index}`">
          <button type="button" class="thumbnail-button" @click="openAt(index)"><img :src="image.url" :srcset="image.srcset || undefined" :alt="imageAlt(image, index)"></button>
          <figcaption v-if="image.title || image.date || image.description"><strong v-if="image.title">{{ image.title }}</strong><i v-if="image.date">{{ image.date }}</i><p v-if="image.description">{{ image.description }}</p></figcaption>
        </figure>
      </section>

      <section v-else-if="project.type === 'Collection' && imageCount && collectionView === 'Grid'" class="collection-grid">
        <button v-for="(image, index) in images" :id="`image-${image.id}`" :key="image.id || `${image.url}-${index}`" type="button" class="thumbnail-button" @click="openAt(index)">
          <img :src="image.url" :srcset="image.srcset || undefined" :alt="imageAlt(image, index)" :style="focalStyle(image)"><span v-if="image.title">{{ image.title }}</span>
        </button>
      </section>

      <section v-else-if="project.type === 'Collection' && imageCount && collectionView === 'ContactSheet'" class="collection-contact-sheet">
        <button v-for="(image, index) in images" :id="`image-${image.id}`" :key="image.id || `${image.url}-${index}`" type="button" @click="openAt(index)">
          <img :src="image.url" :srcset="image.srcset || undefined" :alt="imageAlt(image, index)" :style="focalStyle(image)"><small>{{ String(index + 1).padStart(2, '0') }}<template v-if="image.title"> · {{ image.title }}</template></small>
        </button>
      </section>

      <section v-else-if="project.type === 'Collection' && imageCount" class="collection-interspersed">
        <figure v-for="(image, index) in images" :id="`image-${image.id}`" :key="image.id || `${image.url}-${index}`" :class="{ reverse: index % 2 }">
          <button type="button" class="thumbnail-button" @click="openAt(index)"><img :src="image.url" :srcset="image.srcset || undefined" :alt="imageAlt(image, index)"></button>
          <figcaption><strong v-if="image.title">{{ image.title }}</strong><i v-if="image.date">{{ image.date }}</i><p v-if="image.description">{{ image.description }}</p></figcaption>
        </figure>
      </section>

      <ProjectAssets :assets="projectAssets" :review="reviewQuery" />
      <p v-if="session.authenticated && project.working_changes" class="working-copy-notice">A published revision remains live; this page shows the working copy.</p>
      <p v-if="session.authenticated && project.type === 'Collection' && project.images?.length" class="project-contact-sheet">contact sheet / <button type="button" class="link-button" @click="contactSheetWorkstationOpen = true">workstation</button></p>
      <nav v-if="previous || nextProject" class="project-sequence" aria-label="Project sequence">
        <a v-if="previous" :href="previous.link_url" @click="routeClick($event, previous.link_url)">← {{ previous.title }}</a><span v-else></span>
        <a v-if="nextProject" :href="nextProject.link_url" @click="routeClick($event, nextProject.link_url)">{{ nextProject.title }} →</a>
      </nav>
      <aside v-if="related.length" class="related-projects"><h2>related</h2><a v-for="item in related" :key="item.id" :href="item.link_url" @click="routeClick($event, item.link_url)">{{ item.title }}</a></aside>
      <aside v-if="backlinks.length" class="related-projects backlinks"><h2>referenced by</h2><a v-for="item in backlinks" :key="item.id" :href="item.link_url" @click="routeClick($event, item.link_url)">{{ item.title }}</a></aside>
    </template>
    <section v-else class="empty-state">
      <span class="info-icon">i</span><h1>Nothing here!</h1><p>Agent of the wasteland, aren't we?</p>
      <p v-if="error && error !== 'not found'">{{ error }}</p><a class="primary-button" href="/projects" @click="routeClick($event, '/projects')">browse projects</a>
    </section>
    <ContactSheetWorkstation v-if="contactSheetWorkstationOpen && project && project.type === 'Collection'" :project-slug="slug" :project-title="project.title" @close="contactSheetWorkstationOpen = false" />
  </section>
</template>
