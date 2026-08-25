<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import ProjectAssets from '../components/ProjectAssets.vue'
import AudioPlayer from '../components/AudioPlayer.vue'
import AssetViewer from '../components/AssetViewer.vue'
import ContactSheetWorkstation from '../components/ContactSheetWorkstation.vue'
import { api } from '../lib/api.js'
import { DEFAULT_IMAGE_URL } from '../lib/defaults.js'
import { articleImageReferences, extractHeadings, renderMarkdown, splitMarkdownPages } from '../lib/text.js'
import { openLightbox } from '../state/lightbox.js'
import { articleSlug, navigate, projectSlug, route, routeClick } from '../state/router.js'
import { session } from '../state/session.js'

const FAVICON_URL = '/favicon.ico'
const articleRoute = route.path.startsWith('/articles/')
const slug = articleRoute ? articleSlug(route.path) : projectSlug(route.path)
const resourceBase = articleRoute ? '/articles' : '/projects'
const apiBase = articleRoute ? '/api/articles' : '/api/projects'
const project = ref(null)
const contents = ref([])
const backlinks = ref([])
const projectIndex = ref([])
const loading = ref(true)
const error = ref('')
const locked = ref(false)
const password = ref('')
const unlocking = ref(false)
const slide = ref(0)
const contactSheetWorkstationOpen = ref(false)
const assetViewer = ref(null)
const filmstripRef = ref(null)
const reviewQuery = computed(() => new URLSearchParams(route.search).get('review') || '')
let reviewValidationTimer = 0
const projectImages = computed(() => project.value?.images?.length
  ? project.value.images
  : (project.value?.image_urls || []).map((url, index) => ({ id: String(index + 1), url, title: '', description: '', date: '', focal_x: 50, focal_y: 50 })))
const authoredPhotographImages = computed(() => contents.value.filter((item) => item.kind === 'photograph' && item.media?.url).map((item, index) => ({
  id: `photograph-${item.membership_id || index + 1}`, resource_id: item.resource_id, url: item.media.url, poster_url: item.media.poster_url || '',
  title: item.title || '', description: item.caption || '', date: item.date || '', alt_text: item.alt_text || item.media.alt_text || item.title || '',
  width: item.media.width || 0, height: item.media.height || 0, size_bytes: item.media.size_bytes || 0, processing_status: item.media.processing_status || 'ready',
  srcset: item.media.srcset || '', sources: item.media.sources || [], animated: Boolean(item.media.animated), frame_count: Number(item.media.frame_count) || 0,
  duration_ms: Number(item.media.duration_ms) || 0, focal_x: 50, focal_y: 50, metadata: { ...(item.metadata || {}) },
  display_width: item.metadata?.display_width || 'large',
  spread_id: item.metadata?.spread_id || '',
  spread_note: item.metadata?.spread_note || '', spread_prose_enabled: item.metadata?.spread_prose_enabled === 'true' || Boolean(item.metadata?.spread_note),
})))
const images = computed(() => {
  const profile = project.value?.presentation_profile || ''
  const photographic = project.value?.type === 'Photographic' || ['slideshow', 'vertical', 'grid', 'field', 'contact_sheet'].includes(profile)
  if (!photographic || !authoredPhotographImages.value.length) return projectImages.value
  const authoredByURL = new Map(authoredPhotographImages.value.map((image) => [image.url, image]))
  const used = new Set()
  const out = projectImages.value.map((image) => {
    const authored = authoredByURL.get(image.url)
    if (!authored) return image
    used.add(authored.resource_id || authored.id)
    return { ...image, ...authored, id: image.id || authored.id, project_image_id: image.id || '', focal_x: image.focal_x || authored.focal_x || 50, focal_y: image.focal_y || authored.focal_y || 50 }
  })
  authoredPhotographImages.value.forEach((image) => { if (!used.has(image.resource_id || image.id)) out.push(image) })
  return out
})
const imageCount = computed(() => images.value.length)
const coverItem = computed(() => {
  if (project.value?.thumbnail_image?.url) return project.value.thumbnail_image
  const url = project.value?.thumbnail_url || project.value?.image_url || images.value[0]?.url || DEFAULT_IMAGE_URL
  return images.value.find((image) => image.url === url) || { url, title: '', description: '', date: '', alt_text: project.value?.title || 'Flowerpress default image', focal_x: 50, focal_y: 50 }
})
const coverReferencedInline = computed(() => articleRoute && articleImageReferences(project.value?.text || '').includes(String(coverItem.value?.id || '')))
const coverIndex = computed(() => images.value.findIndex((image) => String(image.id) === String(coverItem.value?.id) || image.url === coverItem.value?.url))
const projectsByID = computed(() => new Map(projectIndex.value.map((item) => [item.id, item])))
const related = computed(() => (project.value?.related_project_ids || []).map((id) => projectsByID.value.get(id)).filter(Boolean))
const parent = computed(() => projectsByID.value.get(project.value?.parent_project_id))
const previous = computed(() => projectsByID.value.get(project.value?.previous_project_id))
const nextProject = computed(() => projectsByID.value.get(project.value?.next_project_id))
const presentationProfile = computed(() => project.value?.presentation_profile || '')
const photographicReading = computed(() => project.value?.type === 'Photographic' || ['slideshow', 'vertical', 'grid', 'field', 'contact_sheet'].includes(presentationProfile.value))
const primaryPhotographicView = computed(() => presentationProfile.value || 'slideshow')
const photographicViews = computed(() => {
  const allowed = new Set(['contact_sheet', 'vertical', 'grid', 'field', 'slideshow'])
  const out = [primaryPhotographicView.value]
  for (const value of project.value?.alternate_presentations || []) {
    if (allowed.has(value) && !out.includes(value)) out.push(value)
  }
  return out.filter((value) => allowed.has(value))
})
const photographicView = computed(() => {
  const requested = new URLSearchParams(route.search).get('view') || ''
  if (photographicViews.value.includes(requested)) return requested
  return primaryPhotographicView.value
})
const photographicNavigationViews = computed(() => [...photographicViews.value])
const photographicCompositions = computed(() => {
  const groups = []
  const explicit = new Map()
  const emitted = new Set()
  images.value.forEach((image, index) => {
    const spreadID = String(image.spread_id || '').trim()
    if (!spreadID) {
      groups.push({ key: `image-${image.id || index + 1}`, spread: false, images: [{ image, index }], note: '' })
      return
    }
    if (!explicit.has(spreadID)) explicit.set(spreadID, { key: spreadID, spread: true, images: [], note: '' })
    const group = explicit.get(spreadID)
    group.images.push({ image, index })
    if (!group.note && image.spread_prose_enabled) group.note = image.spread_note || ''
    if (!emitted.has(spreadID)) {
      groups.push(group)
      emitted.add(spreadID)
    }
  })
  return groups
})
const compositionByImageIndex = computed(() => {
  const out = new Map()
  photographicCompositions.value.forEach((group) => group.images.forEach((entry) => out.set(entry.index, group)))
  return out
})
const activeComposition = computed(() => compositionByImageIndex.value.get(slide.value) || null)
const projectAssets = computed(() => project.value?.assets || [])
const articlePages = computed(() => splitMarkdownPages(project.value?.text || ''))
const currentPage = computed(() => {
  const requested = Number(new URLSearchParams(route.search).get('page') || 1)
  return Math.min(Math.max(1, Number.isFinite(requested) ? requested : 1), Math.max(1, articlePages.value.length))
})
const textualReading = computed(() => ['Article', 'Document'].includes(project.value?.type))
const applicationReading = computed(() => project.value?.type === 'Application')
const applicationLaunchable = computed(() => Boolean(project.value?.application_url))
const applicationSlide = ref(0)
const applicationSlides = computed(() => {
  const result = []
  const seen = new Set()
  const add = (image) => {
    if (!image?.url) return
    const key = image.id ? `id:${image.id}` : `url:${image.url}`
    if (seen.has(key) || result.some((item) => item.url === image.url)) return
    seen.add(key)
    result.push(image)
  }
  add(coverItem.value)
  images.value.forEach(add)
  return result
})
const applicationImageCount = computed(() => applicationSlides.value.length)
const activeApplicationImage = computed(() => applicationSlides.value[applicationSlide.value] || coverItem.value)
const articleReading = computed(() => articleRoute && project.value?.type === 'Article')
const readerReading = computed(() => articleReading.value || (project.value?.type === 'Document' && presentationProfile.value === 'reader'))
const standardDocumentReading = computed(() => project.value?.type === 'Document' && !readerReading.value)
const pagedArticle = computed(() => textualReading.value && project.value?.reading_mode !== 'Continuous' && articlePages.value.length > 1)
const renderedText = computed(() => pagedArticle.value ? (articlePages.value[currentPage.value - 1] || '') : (project.value?.text || ''))
const tableOfContents = computed(() => pagedArticle.value
  ? articlePages.value.flatMap((page, pageIndex) => extractHeadings(page).map((heading) => ({ ...heading, page: pageIndex + 1 })))
  : extractHeadings(project.value?.text || '').map((heading) => ({ ...heading, page: 1 })))
const artifactImages = computed(() => images.value.slice(0, 3))
const artifactAudio = computed(() => projectAssets.value.find((asset) => asset.kind === 'audio') || null)
const artifactDocument = computed(() => projectAssets.value.find((asset) => asset.kind !== 'audio') || null)
const artifactAsset = computed(() => artifactAudio.value || artifactDocument.value)
const artifactMediaType = computed(() => project.value?.artifact_subtype || (artifactAudio.value ? 'audio' : (artifactDocument.value ? 'file' : 'image')))
const artifactTitle = computed(() => project.value?.title?.trim() || 'untitled')
const artifactLayoutClass = computed(() => project.value?.artifact_layout === 'Stacked' ? 'artifact-layout-stacked' : 'artifact-layout-side-by-side')
const artifactCover = computed(() => coverItem.value || { url: DEFAULT_IMAGE_URL, poster_url: DEFAULT_IMAGE_URL, alt_text: 'Flowerpress default image', focal_x: 50, focal_y: 50 })
const reducedMotion = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches || false

function imageAlt(image, index) { return image.alt_text || image.title || `${project.value.title} image ${index + 1}` }
function focalStyle(image) { return { objectPosition: `${image.focal_x || 50}% ${image.focal_y || 50}%` } }
function imageURL(image, poster = false) {
  if (!image) return ''
  if ((poster || reducedMotion) && image.animated && image.poster_url) return image.poster_url
  return image.url
}
function pageURL(page, heading = '') {
  const params = new URLSearchParams(route.search)
  params.delete('view')
  if (!pagedArticle.value || page <= 1) params.delete('page')
  else params.set('page', String(page))
  const search = params.toString()
  return `${project.value.link_url}${search ? `?${search}` : ''}${heading ? `#${heading}` : ''}`
}
function goToPage(page) { void navigate(pageURL(page)) }
async function openHeading(item, event) {
  if (!pagedArticle.value) return
  event.preventDefault()
  await navigate(pageURL(item.page, item.id))
  window.setTimeout(() => document.getElementById(item.id)?.scrollIntoView({ block: 'start' }), 0)
}
function assetURL(value) {
  if (!value) return ''
  const target = new URL(value, window.location.origin)
  if (reviewQuery.value) target.searchParams.set('review', reviewQuery.value)
  return target.pathname + target.search
}
function openArtifactDocument() {
  if (!artifactDocument.value) return
  if (['pdf', 'txt'].includes(artifactDocument.value.format)) assetViewer.value = artifactDocument.value
  else if (artifactDocument.value.download_url) window.location.href = assetURL(artifactDocument.value.download_url)
}
function openAt(index) { openLightbox(images.value, index, project.value.title) }
function handleArticleMediaClick(event) {
  const target = event.target?.closest?.('[data-article-image-id]')
  if (!target) return
  const id = String(target.dataset.articleImageId || '')
  const index = images.value.findIndex((image) => String(image.id) === id)
  if (index < 0) return
  event.preventDefault()
  openAt(index)
}
function photographicViewLabel(value) { return String(value || '').replaceAll('_', ' ') }
function photographicViewURL(view) {
  const params = new URLSearchParams(route.search)
  if (!view || view === primaryPhotographicView.value) params.delete('view')
  else params.set('view', view)
  params.delete('page')
  const search = params.toString()
  return `${project.value.link_url}${search ? `?${search}` : ''}`
}
async function setPhotographicView(view, index = null) {
  if (Number.isInteger(index) && index >= 0) slide.value = index
  await navigate(photographicViewURL(view))
}
function openSlideshowAt(index) { void setPhotographicView('slideshow', index) }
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
function centerActiveFilmstripItem() {
  nextTick(() => {
    const active = filmstripRef.value?.querySelector('[data-active="true"]')
    active?.scrollIntoView({ behavior: reducedMotion ? 'auto' : 'smooth', block: 'nearest', inline: 'center' })
  })
}
watch(slide, (index) => { preload(index); centerActiveFilmstripItem() })

async function applyProjectData(data) {
  project.value = data.project
  contents.value = data.contents || []
  backlinks.value = data.backlinks || []
  locked.value = false
  if (data.redirected) await navigate(data.project.link_url + route.search + window.location.hash, { replace: true, bypassGuard: true })
  document.title = `${data.project.title} — new origami.`
  const hash = decodeURIComponent(window.location.hash || '')
  if (hash.startsWith('#image-')) {
    const id = hash.slice('#image-'.length)
    const index = images.value.findIndex((image) => String(image.id) === id)
    if (index >= 0) { slide.value = index; queueMicrotask(() => openAt(index)) }
  }
  preload(slide.value)
  centerActiveFilmstripItem()
}

async function load() {
  try {
    const suffix = reviewQuery.value ? `?review=${encodeURIComponent(reviewQuery.value)}` : ''
    const listingPromise = api(`/api/projects?limit=100${session.authenticated ? '&admin=1' : ''}`)
    try {
      const data = await api(`${apiBase}/${encodeURIComponent(slug)}${suffix}`, { cache: 'no-store' })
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
    const data = await api(`${apiBase}/${encodeURIComponent(slug)}/unlock`, { method: 'POST', body: JSON.stringify({ password: password.value }) })
    await applyProjectData(data)
    password.value = ''
  } catch (caught) { error.value = caught.message }
  finally { unlocking.value = false }
}
function prev() { if (imageCount.value) slide.value = (slide.value - 1 + imageCount.value) % imageCount.value }
function next() { if (imageCount.value) slide.value = (slide.value + 1) % imageCount.value }
function previousApplicationImage() {
  if (applicationImageCount.value > 1) applicationSlide.value = (applicationSlide.value - 1 + applicationImageCount.value) % applicationImageCount.value
}
function nextApplicationImage() {
  if (applicationImageCount.value > 1) applicationSlide.value = (applicationSlide.value + 1) % applicationImageCount.value
}
function openApplicationImage() {
  const item = activeApplicationImage.value
  if (!item) return
  const index = images.value.findIndex((image) => String(image.id) === String(item.id) || image.url === item.url)
  if (index >= 0) openAt(index)
  else openLightbox([item], 0, project.value.title)
}
function openCover() {
  if (!coverItem.value) return
  if (coverIndex.value >= 0) openAt(coverIndex.value)
  else openLightbox([coverItem.value], 0, project.value.title)
}

async function validateReviewAccess() {
  if (!reviewQuery.value || !project.value || session.authenticated) return
  try {
    await api(`${apiBase}/${encodeURIComponent(slug)}?review=${encodeURIComponent(reviewQuery.value)}`, { cache: 'no-store' })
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
      <div class="page-tools"><a :href="resourceBase" @click="routeClick($event, resourceBase)">← back to {{ articleRoute ? 'articles' : 'projects' }}</a></div>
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
        <a :href="resourceBase" @click="routeClick($event, resourceBase)">← back to {{ articleRoute ? 'articles' : 'projects' }}</a>
        <a v-if="session.authenticated" :href="project.edit_url" @click="routeClick($event, project.edit_url)">edit</a>
      </div>
      <header v-if="articleReading" class="article-reader-header article-reader-header--public">
        <span class="project-type-mark project-type-mark--article article-reader-kicker">article</span>
        <h1>{{ project.title }}</h1>
        <div class="article-reader-meta">
          <time v-if="project.date_year">{{ project.date_year }}</time>
          <span v-if="pagedArticle">page {{ currentPage }} of {{ articlePages.length }}</span>
        </div>
      </header>
      <header v-else class="reading-header project-reading-header">
        <div><u>{{ project.title }}</u><i v-if="project.date_year">{{ project.date_year }}</i></div>
        <span v-if="pagedArticle" class="project-page-position">page {{ currentPage }} of {{ articlePages.length }}</span>
        <span class="project-type-mark" :class="`project-type-mark--${project.type.toLowerCase()}`">{{ project.type }}</span>
      </header>
      <p v-if="parent" class="project-parent" :class="{ 'article-reader-parent': articleReading }">part of <a :href="parent.link_url" @click="routeClick($event, parent.link_url)">{{ parent.title }}</a></p>

      <section v-if="project.type === 'Artifact'" class="artifact-reading artifact-object-view">
        <dl class="artifact-register artifact-register--identity"><div><dt>artifact</dt><dd>{{ artifactMediaType }}</dd></div><div><dt>title</dt><dd>{{ artifactTitle }}</dd></div><div><dt>date</dt><dd>{{ project.date_year || '—' }}</dd></div></dl>
        <div class="artifact-media-stage" :class="[`study-${artifactImages.length}`, artifactLayoutClass, { 'has-audio': artifactAudio, 'has-document': artifactDocument }]">
          <template v-if="artifactMediaType === 'audio' && artifactAudio">
            <div class="artifact-audio-object">
              <button v-if="coverItem" type="button" class="artifact-audio-cover" @click="openCover"><img :src="imageURL(artifactCover)" :alt="artifactCover.alt_text || artifactTitle" :style="focalStyle(artifactCover)"></button>
              <div v-else class="artifact-audio-cover artifact-default-cover"><img :src="FAVICON_URL" alt="Flowerpress favicon"></div>
              <AudioPlayer :src="assetURL(artifactAudio.playback_url)" :title="artifactAudio.title || artifactAudio.original_name || artifactTitle" :duration="artifactAudio.duration_seconds" :waveform="assetURL(artifactAudio.waveform_url)" />
            </div>
          </template>
          <template v-else-if="artifactMediaType === 'file' && artifactDocument">
            <button type="button" class="artifact-document-button" @click="openArtifactDocument">
              <img class="artifact-document-icon" :src="coverItem ? imageURL(artifactCover, true) : DEFAULT_IMAGE_URL" :alt="coverItem?.alt_text || artifactTitle">
            </button>
          </template>
          <figure v-else v-for="(image, index) in artifactImages" :id="`image-${image.id}`" :key="image.id || image.url" class="artifact-study-image">
            <button type="button" @click="openAt(index)"><img :src="imageURL(image)" :srcset="image.srcset || undefined" :alt="imageAlt(image, index)" :style="focalStyle(image)"></button>
            <figcaption v-if="project.show_artifact_image_info !== false && (image.title || image.date || image.description || image.camera || image.lens)"><strong v-if="image.title">{{ image.title }}</strong><i v-if="image.date">{{ image.date }}</i><p v-if="image.description">{{ image.description }}</p><small v-if="image.camera || image.lens">{{ [image.camera, image.lens].filter(Boolean).join(' · ') }}</small></figcaption>
          </figure>
        </div>
        <a v-if="artifactAsset?.download_enabled && artifactAsset?.download_url" class="artifact-download-link" :href="assetURL(artifactAsset.download_url)">download link</a>
      </section>

      <section v-else-if="applicationReading" class="application-project">
        <div class="application-stage">
          <div v-if="activeApplicationImage" class="application-preview-shell">
            <button type="button" class="thumbnail-button application-preview-image" @click="openApplicationImage"><img :src="imageURL(activeApplicationImage)" :srcset="activeApplicationImage.srcset || undefined" :alt="activeApplicationImage.alt_text || activeApplicationImage.title || project.title" :style="focalStyle(activeApplicationImage)"></button>
            <template v-if="applicationImageCount > 1">
              <button type="button" class="application-slide-arrow application-slide-arrow--previous" aria-label="Previous application image" @click="previousApplicationImage">←</button>
              <button type="button" class="application-slide-arrow application-slide-arrow--next" aria-label="Next application image" @click="nextApplicationImage">→</button>
            </template>
          </div>
          <div class="application-launch-panel">
            <span class="application-runtime-state" :data-state="project.application_status || 'offline'">{{ project.application_status || 'offline' }}</span>
            <a v-if="applicationLaunchable" class="application-launch-button" :href="project.application_url" target="_blank" rel="noopener noreferrer">launch application ↗</a>
            <span v-else class="application-launch-button is-disabled">application unavailable</span>
          </div>
        </div>
        <article class="reading-copy application-copy"><div class="markdown-body" v-html="renderMarkdown(project.text, { images })"></div></article>
      </section>

      <div v-else-if="!photographicReading" class="article-reading-layout" :class="{ 'without-toc': !textualReading || !tableOfContents.length, 'article-reading-layout--reader': readerReading }">
        <aside v-if="textualReading && tableOfContents.length" class="article-toc" :class="{ 'article-reader-toc': readerReading }"><details :open="tableOfContents.length < 8"><summary>contents</summary><ol><li v-for="item in tableOfContents" :key="`${item.page}-${item.id}`" :class="`toc-level-${item.level}`"><a :href="pageURL(item.page, item.id)" @click="openHeading(item, $event)">{{ item.text }}</a><small v-if="pagedArticle">{{ item.page }}</small></li></ol></details></aside>
        <div class="article-reading-main" :class="{ 'article-reader-main': readerReading }">
          <article class="reading-copy" :class="{ 'article-reader-copy': readerReading, 'standard-document-copy': standardDocumentReading }">
            <button v-if="coverItem && !coverReferencedInline" class="thumbnail-button" :class="readerReading ? 'article-reader-cover-button' : 'cover-float'" type="button" @click="openCover">
              <img :src="imageURL(coverItem)" :srcset="coverItem.srcset || undefined" :alt="coverItem.alt_text || coverItem.title || project.title" :style="focalStyle(coverItem)"><span v-if="coverItem.animated" class="animated-media-badge">animated</span>
            </button>
            <div class="markdown-body" @click="handleArticleMediaClick" v-html="renderMarkdown(renderedText, { images })"></div>
          </article>
          <nav v-if="pagedArticle" class="article-pagination" aria-label="Article pages"><button type="button" :disabled="currentPage <= 1" @click="goToPage(currentPage - 1)">← previous page</button><span>{{ currentPage }} / {{ articlePages.length }}</span><button type="button" :disabled="currentPage >= articlePages.length" @click="goToPage(currentPage + 1)">next page →</button></nav>
        </div>
      </div>

      <article v-if="photographicReading && project.text?.trim()" class="photographic-intro">
        <div class="markdown-body" v-html="renderMarkdown(project.text, { images })"></div>
      </article>

      <nav v-if="photographicReading && imageCount && photographicNavigationViews.length > 1" class="photographic-view-switcher" aria-label="Photographic views">
        <a v-for="view in photographicNavigationViews" :key="view" :href="photographicViewURL(view)" :class="{ active: photographicView === view }" @click.prevent="setPhotographicView(view)">{{ photographicViewLabel(view) }}</a>
      </nav>

      <section v-if="photographicReading && imageCount && photographicView === 'slideshow'" class="slideshow photographic-slideshow" aria-label="Photographic slideshow">
        <div class="slideshow-stage">
          <button type="button" aria-label="Previous image" @click="prev">←</button>
          <button type="button" class="slideshow-image-button" @click="openAt(slide)">
            <img :src="imageURL(images[slide])" :srcset="images[slide].srcset || undefined" :alt="imageAlt(images[slide], slide)">
          </button>
          <button type="button" aria-label="Next image" @click="next">→</button>
        </div>
        <div class="photographic-slideshow-meta"><span>{{ slide + 1 }} / {{ imageCount }}</span><strong v-if="images[slide].title"><u>{{ images[slide].title }}</u></strong><i v-if="images[slide].date">{{ images[slide].date }}</i><div v-if="activeComposition?.note" class="markdown-body photographic-composition-note" v-html="renderMarkdown(activeComposition.note)"></div></div>
        <div ref="filmstripRef" class="filmstrip" tabindex="0" aria-label="Photograph thumbnails">
          <button v-for="(image, index) in images" :key="image.id || `${image.url}-${index}`" type="button" :class="{ active: slide === index }" :data-active="slide === index ? 'true' : 'false'" @click="slide = index">
            <img :src="imageURL(image, true)" :alt="`Select image ${index + 1}`" :style="focalStyle(image)">
          </button>
        </div>
      </section>

      <section v-else-if="photographicReading && imageCount && photographicView === 'vertical'" class="collection-vertical photographic-vertical photographic-composed-reading">
        <article v-for="composition in photographicCompositions" :key="composition.key" class="photographic-composition" :class="`count-${Math.min(composition.images.length, 4)}`">
          <div class="photographic-composition-stage">
            <figure v-for="entry in composition.images" :id="`image-${entry.image.id}`" :key="entry.image.id || `${entry.image.url}-${entry.index}`" :class="`width-${entry.image.display_width || 'large'}`">
              <button type="button" class="thumbnail-button" @click="openAt(entry.index)"><img :src="imageURL(entry.image)" :srcset="entry.image.srcset || undefined" :alt="imageAlt(entry.image, entry.index)"><span v-if="entry.image.animated" class="animated-media-badge">animated</span></button>
              <figcaption v-if="entry.image.title || entry.image.date || entry.image.description"><strong v-if="entry.image.title"><u>{{ entry.image.title }}</u></strong><i v-if="entry.image.date">{{ entry.image.date }}</i><p v-if="entry.image.description">{{ entry.image.description }}</p></figcaption>
            </figure>
          </div>
          <div v-if="composition.note" class="markdown-body photographic-composition-note" v-html="renderMarkdown(composition.note)"></div>
        </article>
      </section>

      <section v-else-if="photographicReading && imageCount && photographicView === 'grid'" class="collection-grid photographic-grid" :style="{ '--photographic-grid-columns': project.photographic_grid_columns || 2 }">
        <button v-for="(image, index) in images" :id="`image-${image.id}`" :key="image.id || `${image.url}-${index}`" type="button" class="thumbnail-button" @click="openAt(index)">
          <img :src="imageURL(image, true)" :alt="imageAlt(image, index)"><span v-if="image.animated" class="animated-media-badge">animated</span><span v-if="image.title"><u>{{ image.title }}</u></span>
        </button>
      </section>

      <section v-else-if="photographicReading && imageCount && photographicView === 'field'" class="photographic-field photographic-field--composed" aria-label="Photographic field">
        <article v-for="composition in photographicCompositions" :key="composition.key" class="photographic-field-composition" :class="`count-${Math.min(composition.images.length, 4)}`">
          <div class="photographic-field-composition-stage">
            <figure v-for="entry in composition.images" :id="`image-${entry.image.id}`" :key="entry.image.id || `${entry.image.url}-${entry.index}`" class="photographic-field-item" :class="`width-${entry.image.display_width || 'large'}`">
              <button type="button" class="thumbnail-button" @click="openAt(entry.index)"><img :src="imageURL(entry.image)" :srcset="entry.image.srcset || undefined" :alt="imageAlt(entry.image, entry.index)"></button>
              <figcaption v-if="entry.image.title || entry.image.date"><strong v-if="entry.image.title"><u>{{ entry.image.title }}</u></strong><i v-if="entry.image.date">{{ entry.image.date }}</i></figcaption>
            </figure>
          </div>
          <div v-if="composition.note" class="markdown-body photographic-composition-note" v-html="renderMarkdown(composition.note)"></div>
        </article>
      </section>

      <section v-else-if="photographicReading && imageCount && photographicView === 'contact_sheet'" class="collection-contact-sheet photographic-contact-sheet">
        <button v-for="(image, index) in images" :id="`image-${image.id}`" :key="image.id || `${image.url}-${index}`" type="button" @click="openSlideshowAt(index)">
          <img :src="imageURL(image, true)" :alt="imageAlt(image, index)"><span v-if="image.animated" class="animated-media-badge">animated</span><small>{{ String(index + 1).padStart(2, '0') }}<template v-if="image.title"> · <u>{{ image.title }}</u></template></small>
        </button>
      </section>

      <ProjectAssets v-if="project.type !== 'Artifact'" :assets="projectAssets" :review="reviewQuery" />
      <p v-if="session.authenticated && project.working_changes" class="working-copy-notice">A published revision remains live; this page shows the working copy.</p>
      <p v-if="session.authenticated && photographicReading && project.images?.length" class="project-contact-sheet">contact sheet / <button type="button" class="link-button" @click="contactSheetWorkstationOpen = true">workstation</button></p>
      <nav v-if="previous || nextProject" class="project-sequence" aria-label="Project sequence">
        <a v-if="previous" :href="previous.link_url" @click="routeClick($event, previous.link_url)">← {{ previous.title }}</a><span v-else></span>
        <a v-if="nextProject" :href="nextProject.link_url" @click="routeClick($event, nextProject.link_url)">{{ nextProject.title }} →</a>
      </nav>
      <aside v-if="related.length" class="related-projects"><h2>related</h2><a v-for="item in related" :key="item.id" :href="item.link_url" @click="routeClick($event, item.link_url)">{{ item.title }}</a></aside>
      <aside v-if="backlinks.length" class="related-projects backlinks"><h2>referenced by</h2><a v-for="item in backlinks" :key="item.id" :href="item.link_url" @click="routeClick($event, item.link_url)">{{ item.title }}</a></aside>
    </template>
    <section v-else class="empty-state">
      <span class="info-icon">i</span><h1>Nothing here!</h1><p>Agent of the wasteland, aren't we?</p>
      <p v-if="error && error !== 'not found'">{{ error }}</p><a class="primary-button" :href="resourceBase" @click="routeClick($event, resourceBase)">browse {{ articleRoute ? 'articles' : 'projects' }}</a>
    </section>
    <AssetViewer :asset="assetViewer" :review="reviewQuery" @close="assetViewer = null" />
    <ContactSheetWorkstation v-if="contactSheetWorkstationOpen && project && photographicReading" :project-slug="slug" :project-title="project.title" @close="contactSheetWorkstationOpen = false" />
  </section>
</template>
