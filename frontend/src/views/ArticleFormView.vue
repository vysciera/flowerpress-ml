<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import MarkdownEditor from '../components/MarkdownEditor.vue'
import { api, apiUpload } from '../lib/api.js'
import { DEFAULT_IMAGE_URL } from '../lib/defaults.js'
import { articleImageReferences, renderMarkdown, slugify } from '../lib/text.js'
import { askConfirm } from '../state/confirm.js'
import { articleEditSlug, navigate, navigationGuard, route, routeClick } from '../state/router.js'

const editSlug = articleEditSlug(route.path)
const editing = Boolean(editSlug)
const initializing = ref(editing)
const loading = ref(false)
const uploadProgress = ref(0)
const error = ref('')
const message = ref('')
const dirty = ref(false)
const editorRef = ref(null)
const previewEditorRef = ref(null)
const previewMode = ref(false)
const imagePickerOpen = ref(false)
const media = ref([])
const allProjects = ref([])
const existingImages = ref([])
const libraryImages = ref([])
const newImages = ref([])
const thumbnailChoice = ref('')
const thumbnailFile = ref(null)
const thumbnailPreview = ref('')
const currentThumbnailURL = ref('')
const originalSlug = ref('')
const originalPath = ref('')
const projectPasswordProtected = ref(false)
const currentArticleID = ref(0)
const wasPublished = ref(false)
const thumbnailMediaOpen = ref(false)
const revisions = ref([])
const reviewLinks = ref([])
const reviewLabel = ref('')
const reviewExpiresValue = ref(1)
const reviewExpiresUnit = ref('days')
const latestReviewURL = ref('')
const collapsed = reactive({ routes: false, identity: false, writing: false, images: true, reviewLinks: true, relationships: true, revisions: true })

function currentArticleDate() {
  return new Intl.DateTimeFormat('en-US', { month: 'long', day: 'numeric', year: 'numeric' }).format(new Date())
}

const form = reactive({
  type: 'Article',
  title: '',
  slug: '',
  date_year: currentArticleDate(),
  description: '',
  text: '',
  status: 'Draft',
  publish_at: '',
  reading_mode: 'Continuous',
  show_backlinks: true,
  password_hint: '',
  project_password: '',
  clear_project_password: false,
  parent_project_id: '',
  previous_project_id: '',
  next_project_id: '',
  related_project_ids: [],
})

function uid(prefix = 'article-image') {
  const token = globalThis.crypto?.randomUUID?.() || `${Date.now()}-${Math.random().toString(16).slice(2)}`
  return `${prefix}-${token}`.toLowerCase().replace(/[^a-z0-9._:-]+/g, '-')
}

function normalizeImage(image = {}, extra = {}) {
  return {
    id: image.id || extra.id || uid(),
    url: image.url || '',
    poster_url: image.poster_url || '',
    srcset: image.srcset || '',
    title: image.title || '',
    description: image.description || '',
    date: image.date || '',
    alt_text: image.alt_text || '',
    focal_x: Number(image.focal_x) || 50,
    focal_y: Number(image.focal_y) || 50,
    article_layout: image.article_layout || 'center',
    keep: extra.keep ?? true,
    source: extra.source || 'existing',
    localID: extra.localID || uid('local'),
    file: extra.file || null,
    preview: extra.preview || '',
    mediaAssetID: extra.mediaAssetID || null,
  }
}

const keptExisting = computed(() => existingImages.value.filter((image) => image.keep))
const activeImages = computed(() => [...keptExisting.value, ...libraryImages.value, ...newImages.value])
const previewImages = computed(() => activeImages.value.map((image) => ({
  ...image,
  url: image.preview || image.poster_url || image.url,
  poster_url: image.preview || image.poster_url || image.url,
})))
const references = computed(() => new Set(articleImageReferences(form.text)))
const articlePath = computed(() => `/articles/${form.slug || slugify(form.title) || 'untitled-article'}`)
const previewHTML = computed(() => renderMarkdown(form.text, { images: previewImages.value }))
const relationOptions = computed(() => allProjects.value.filter((project) => Number(project.id) !== Number(currentArticleID.value)))
const selectedThumbnailImage = computed(() => {
  const [source, id] = thumbnailChoice.value.split(':')
  const list = source === 'existing' ? keptExisting.value : source === 'library' ? libraryImages.value : source === 'new' ? newImages.value : []
  return list.find((item) => String(item.id) === id || String(item.localID) === id) || null
})
const selectedMediaThumbnail = computed(() => {
  if (!thumbnailChoice.value.startsWith('media:')) return null
  const id = thumbnailChoice.value.slice('media:'.length)
  return media.value.find((asset) => String(asset.id) === id) || null
})
const selectedThumbnail = computed(() => {
  if (thumbnailChoice.value === 'upload' && thumbnailPreview.value) return thumbnailPreview.value
  if (selectedMediaThumbnail.value) return selectedMediaThumbnail.value.poster_url || selectedMediaThumbnail.value.url || DEFAULT_IMAGE_URL
  const image = selectedThumbnailImage.value
  return image?.preview || image?.poster_url || image?.url || currentThumbnailURL.value || DEFAULT_IMAGE_URL
})
const selectedThumbnailLabel = computed(() => {
  if (thumbnailChoice.value === 'upload') return thumbnailFile.value?.name || 'dedicated upload'
  if (selectedMediaThumbnail.value) return selectedMediaThumbnail.value.title || selectedMediaThumbnail.value.original_name || 'media library image'
  if (selectedThumbnailImage.value) return selectedThumbnailImage.value.title || selectedThumbnailImage.value.file?.name || 'attached article image'
  return currentThumbnailURL.value ? 'current thumbnail' : 'Flowerpress default image'
})
const previewCoverReferencedInline = computed(() => Boolean(selectedThumbnailImage.value?.id) && references.value.has(String(selectedThumbnailImage.value.id)))

function mark() { dirty.value = true }
function toggleSection(name) { collapsed[name] = !collapsed[name] }
function imagePayload(image) {
  return {
    id: image.id,
    url: image.url || '',
    title: image.title || '',
    description: image.description || '',
    date: image.date || '',
    alt_text: image.alt_text || '',
    focal_x: Number(image.focal_x) || 50,
    focal_y: Number(image.focal_y) || 50,
    article_layout: image.article_layout || 'center',
  }
}
function activeEditor() {
  return previewMode.value ? previewEditorRef.value : editorRef.value
}
function insertImage(image) {
  activeEditor()?.insertBlock(`::: image ${image.id}`)
  imagePickerOpen.value = false
  mark()
}
function imagePlaced(image) { return references.value.has(String(image.id)) }
function clearThumbnailFor(source, image) {
  const selectedID = source === 'existing' ? image?.id : image?.localID
  if (thumbnailChoice.value === `${source}:${selectedID}`) thumbnailChoice.value = ''
}
function removeExisting(image) {
  clearThumbnailFor('existing', image)
  image.keep = false
  mark()
}
function restoreExisting(image) { image.keep = true; mark() }
function removeLibrary(index) {
  const image = libraryImages.value[index]
  clearThumbnailFor('library', image)
  libraryImages.value.splice(index, 1)
  mark()
}
function removeNew(index) {
  const image = newImages.value[index]
  clearThumbnailFor('new', image)
  if (image?.preview) URL.revokeObjectURL(image.preview)
  newImages.value.splice(index, 1)
  mark()
}
function chooseThumbnail(source, image) {
  thumbnailChoice.value = `${source}:${source === 'existing' ? image.id : image.localID}`
  mark()
}
function selectThumbnail(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  if (thumbnailPreview.value) URL.revokeObjectURL(thumbnailPreview.value)
  thumbnailFile.value = file
  thumbnailPreview.value = URL.createObjectURL(file)
  thumbnailChoice.value = 'upload'
  thumbnailMediaOpen.value = false
  mark()
}
function selectMediaThumbnail(asset) {
  thumbnailChoice.value = `media:${asset.id}`
  thumbnailMediaOpen.value = false
  mark()
}
function mediaIsThumbnail(asset) { return thumbnailChoice.value === `media:${asset.id}` }
function addFiles(event) {
  const files = [...(event.target.files || [])]
  event.target.value = ''
  for (const file of files) {
    const id = uid()
    newImages.value.push(normalizeImage({}, {
      id,
      source: 'new',
      localID: uid('new'),
      file,
      preview: URL.createObjectURL(file),
    }))
  }
  if (!thumbnailChoice.value && newImages.value.length) chooseThumbnail('new', newImages.value[0])
  mark()
}
function addMedia(asset) {
  const existing = libraryImages.value.find((item) => item.url === asset.url) || keptExisting.value.find((item) => item.url === asset.url)
  if (existing) return existing
  const image = normalizeImage({
    id: uid(),
    url: asset.url,
    poster_url: asset.poster_url || '',
    srcset: asset.srcset || '',
    title: asset.title || '',
    alt_text: asset.alt_text || '',
  }, { source: 'library', localID: uid('library'), mediaAssetID: asset.id })
  libraryImages.value.push(image)
  if (!thumbnailChoice.value) chooseThumbnail('library', image)
  mark()
  return image
}
function insertMediaAsset(asset) {
  const image = addMedia(asset)
  if (image) insertImage(image)
}
function mediaAdded(asset) {
  return libraryImages.value.some((item) => item.url === asset.url) || keptExisting.value.some((item) => item.url === asset.url)
}

async function loadRevisions() {
  if (!editing) return
  try { revisions.value = (await api(`/api/projects/${encodeURIComponent(editSlug)}/revisions`)).revisions || [] }
  catch { revisions.value = [] }
}
async function loadReviewLinks() {
  if (!editing) return
  try { reviewLinks.value = (await api(`/api/projects/${encodeURIComponent(editSlug)}/review-links`)).review_links || [] }
  catch { reviewLinks.value = [] }
}
async function createReviewLink() {
  error.value = ''
  latestReviewURL.value = ''
  try {
    const payload = {
      label: reviewLabel.value,
      expires_in: reviewExpiresUnit.value === 'never' ? 0 : Number(reviewExpiresValue.value) || 1,
      expires_unit: reviewExpiresUnit.value,
    }
    const data = await api(`/api/projects/${encodeURIComponent(editSlug)}/review-links`, { method: 'POST', body: JSON.stringify(payload) })
    latestReviewURL.value = new URL(data.url, window.location.origin).href
    reviewLabel.value = ''
    reviewExpiresValue.value = 1
    reviewExpiresUnit.value = 'days'
    await loadReviewLinks()
  } catch (caught) { error.value = caught.message }
}
function validReviewDate(value) {
  if (!value) return false
  const date = new Date(value)
  return Number.isFinite(date.getTime()) && date.getUTCFullYear() > 1
}
function formatReviewDate(value) { return validReviewDate(value) ? new Date(value).toLocaleString() : '' }
function reviewLinkState(link) {
  if (validReviewDate(link.revoked_at)) return 'revoked'
  if (validReviewDate(link.expires_at) && new Date(link.expires_at).getTime() <= Date.now()) return 'expired'
  return 'active'
}
async function revokeReviewLink(link) {
  if (!await askConfirm({ title: 'Revoke review link?', message: 'Anyone using this private URL will lose access immediately.', confirmLabel: 'revoke link', danger: true })) return
  try { await api(`/api/projects/${encodeURIComponent(editSlug)}/review-links/${link.id}`, { method: 'DELETE' }); await loadReviewLinks() }
  catch (caught) { error.value = caught.message }
}
async function copyReviewURL() {
  if (!latestReviewURL.value) return
  try { await navigator.clipboard.writeText(latestReviewURL.value); message.value = 'Review URL copied.' } catch { /* URL remains visible. */ }
}
function revisionChanges(revision) {
  const snapshot = revision.project || {}
  const fields = [
    ['title', snapshot.title || '', form.title || ''],
    ['slug', snapshot.slug || '', form.slug || ''],
    ['date', snapshot.date_year || '', form.date_year || ''],
    ['description', snapshot.description || '', form.description || ''],
    ['writing', snapshot.text || '', form.text || ''],
    ['status', snapshot.status || '', form.status || ''],
    ['reading mode', snapshot.reading_mode || 'Continuous', form.reading_mode || 'Continuous'],
    ['backlinks visibility', snapshot.show_backlinks !== false, form.show_backlinks !== false],
    ['relationships', JSON.stringify([snapshot.parent_project_id || 0, snapshot.previous_project_id || 0, snapshot.next_project_id || 0, snapshot.related_project_ids || []]), JSON.stringify([Number(form.parent_project_id) || 0, Number(form.previous_project_id) || 0, Number(form.next_project_id) || 0, form.related_project_ids || []])],
    ['images', JSON.stringify((snapshot.images || []).map((image) => [image.id, image.url, image.title, image.date, image.description, image.alt_text, image.article_layout])), JSON.stringify(previewImages.value.map((image) => [image.id, image.url, image.title, image.date, image.description, image.alt_text, image.article_layout]))],
    ['thumbnail', snapshot.thumbnail_url || snapshot.image_url || '', selectedThumbnail.value || ''],
  ]
  return fields.filter(([, left, right]) => left !== right).map(([label]) => label)
}
async function restoreRevision(revision) {
  const confirmed = await askConfirm({ title: 'Restore revision?', message: `Restore the saved state from ${new Date(revision.created_at).toLocaleString()}? The current article will be preserved as another revision.`, confirmLabel: 'restore' })
  if (!confirmed) return
  try {
    const result = await api(`/api/projects/${encodeURIComponent(editSlug)}/revisions/${revision.id}`, { method: 'POST' })
    dirty.value = false
    const target = result.project?.edit_url || `/articles/${encodeURIComponent(result.project?.slug || editSlug)}/edit`
    await navigate(target, { bypassGuard: true })
    window.location.reload()
  } catch (caught) { error.value = caught.message }
}

async function loadSupportingData() {
  const [mediaData, projectData] = await Promise.all([
    api('/api/media'),
    api('/api/projects?admin=1&limit=100'),
  ])
  media.value = mediaData.media || []
  allProjects.value = projectData.projects || []
}

async function load() {
  try {
    await loadSupportingData()
    if (!editing) return
    const data = await api(`/api/articles/${encodeURIComponent(editSlug)}`, { cache: 'no-store' })
    const article = data.project
    Object.assign(form, {
      type: 'Article',
      title: article.title || '',
      slug: article.slug || '',
      date_year: article.date_year || currentArticleDate(),
      description: article.description || '',
      text: article.text || '',
      status: article.status || 'Draft',
      publish_at: article.publish_at ? new Date(article.publish_at).toISOString().slice(0, 16) : '',
      reading_mode: article.reading_mode || 'Continuous',
      show_backlinks: article.show_backlinks !== false,
      password_hint: article.password_hint || '',
      project_password: '',
      clear_project_password: false,
      parent_project_id: article.parent_project_id || '',
      previous_project_id: article.previous_project_id || '',
      next_project_id: article.next_project_id || '',
      related_project_ids: article.related_project_ids || [],
    })
    currentArticleID.value = Number(article.id) || 0
    originalSlug.value = article.slug || ''
    originalPath.value = article.link_url || articlePath.value
    currentThumbnailURL.value = article.thumbnail_url || article.image_url || ''
    projectPasswordProtected.value = Boolean(article.password_protected)
    wasPublished.value = article.status === 'Published' || Boolean(article.working_changes)
    existingImages.value = (article.images || []).map((image) => normalizeImage(image, { source: 'existing', keep: true }))
    const chosen = existingImages.value.find((image) => String(image.id) === String(article.thumbnail_image?.id) || image.url === currentThumbnailURL.value)
    const selectedMedia = media.value.find((asset) => asset.url === currentThumbnailURL.value)
    thumbnailChoice.value = chosen ? `existing:${chosen.id}` : (selectedMedia ? `media:${selectedMedia.id}` : '')
    await Promise.all([loadRevisions(), loadReviewLinks()])
  } catch (caught) {
    error.value = caught.message
  } finally {
    initializing.value = false
    dirty.value = false
  }
}

function appendBaseFields(data, statusOverride, workingCopy = false) {
  const status = statusOverride || form.status
  const fields = {
    type: 'Article',
    title: form.title,
    slug: form.slug,
    date_year: form.date_year,
    description: form.description,
    text: form.text,
    status,
    publish_at: form.publish_at,
    reading_mode: form.reading_mode,
    collection_view: 'Slideshow',
    artifact_layout: 'SideBySide',
    artifact_subtype: 'image',
    sort_order: 0,
    group: '',
    hide_backlinks: form.show_backlinks ? 'false' : 'true',
    hide_artifact_image_info: 'false',
    password_hint: form.password_hint,
    project_password: form.project_password,
    clear_project_password: form.clear_project_password ? 'true' : 'false',
    parent_project_id: form.parent_project_id || '', previous_project_id: form.previous_project_id || '', next_project_id: form.next_project_id || '', related_project_ids: JSON.stringify(form.related_project_ids || []), working_copy: workingCopy ? 'true' : 'false',
  }
  Object.entries(fields).forEach(([key, value]) => data.append(key, value ?? ''))
}

async function submit(statusOverride, workingCopy = false) {
  error.value = ''
  message.value = ''
  const status = statusOverride || form.status
  if (!form.title.trim()) { error.value = 'title is required'; return }
  if (status !== 'Draft' && !form.text.trim()) { error.value = 'article content is required before publishing'; return }
  if (status === 'Scheduled' && !form.publish_at) { error.value = 'scheduled articles require a publication time'; return }
  let preserveRedirect = true
  if (editing && (form.slug !== originalSlug.value || articlePath.value !== originalPath.value)) {
    const choice = await askConfirm({
      title: 'Change article URL?',
      message: `The article will be available at ${articlePath.value}. Choose whether the previous address should continue redirecting here.`,
      confirmLabel: 'preserve redirect',
      confirmValue: 'preserve',
      alternateLabel: 'no redirect',
      alternateValue: 'discard',
    })
    if (!choice) return
    preserveRedirect = choice === 'preserve'
  }

  loading.value = true
  uploadProgress.value = 0
  try {
    const data = new FormData()
    appendBaseFields(data, statusOverride, workingCopy)
    data.append('preserve_redirect', preserveRedirect ? 'true' : 'false')
    data.append('existing_images', JSON.stringify(keptExisting.value.map(imagePayload)))
    data.append('library_images', JSON.stringify(libraryImages.value.map(imagePayload)))
    data.append('new_image_metadata', JSON.stringify(newImages.value.map(imagePayload)))
    data.append('image_sequence', JSON.stringify([
      ...keptExisting.value.map((image) => `existing:${image.id}`),
      ...libraryImages.value.map((_image, index) => `library:${index}`),
      ...newImages.value.map((_image, index) => `new:${index}`),
    ]))
    newImages.value.forEach((image) => data.append('images', image.file))

    if (thumbnailChoice.value.startsWith('existing:')) data.append('thumbnail_existing_id', thumbnailChoice.value.slice('existing:'.length))
    if (thumbnailChoice.value.startsWith('library:')) {
      const id = thumbnailChoice.value.slice('library:'.length)
      data.append('thumbnail_new_index', String(libraryImages.value.findIndex((image) => image.localID === id)))
    }
    if (thumbnailChoice.value.startsWith('new:')) {
      const id = thumbnailChoice.value.slice('new:'.length)
      const index = newImages.value.findIndex((image) => image.localID === id)
      data.append('thumbnail_new_index', String(libraryImages.value.length + index))
    }
    if (thumbnailChoice.value.startsWith('media:')) data.append('thumbnail_media_id', thumbnailChoice.value.slice('media:'.length))
    if (thumbnailChoice.value === 'upload' && thumbnailFile.value) data.append('thumbnail', thumbnailFile.value)

    const endpoint = editing ? `/api/articles/${encodeURIComponent(editSlug)}` : '/api/articles'
    const result = await apiUpload(endpoint, {
      method: editing ? 'PUT' : 'POST',
      body: data,
      onProgress: (value) => { uploadProgress.value = value },
      busyMessage: 'saving article...',
    })
    dirty.value = false
    await navigate(result.project.link_url, { bypassGuard: true })
  } catch (caught) {
    error.value = caught.message
  } finally {
    loading.value = false
  }
}

async function removeArticle() {
  if (!editing) return
  const confirmed = await askConfirm({
    title: 'Delete article?',
    message: 'This removes the article and its project-specific media references. Shared media stays in the library.',
    confirmLabel: 'delete article',
    danger: true,
  })
  if (!confirmed) return
  try {
    await api(`/api/articles/${encodeURIComponent(editSlug)}`, { method: 'DELETE' })
    dirty.value = false
    await navigate('/account/articles', { bypassGuard: true })
  } catch (caught) {
    error.value = caught.message
  }
}

onMounted(async () => {
  await load()
  navigationGuard.value = () => dirty.value ? 'You have unsaved article changes that will be lost.' : ''
})
onBeforeUnmount(() => {
  navigationGuard.value = null
  newImages.value.forEach((image) => image.preview && URL.revokeObjectURL(image.preview))
  if (thumbnailPreview.value) URL.revokeObjectURL(thumbnailPreview.value)
})
</script>

<template>
  <section class="article-authoring-page">
    <header class="article-authoring-header">
      <div><h1>account / {{ editing ? 'edit article' : 'new article' }}</h1><p>{{ articlePath }}</p></div>
      <nav><a href="/account/articles" @click="routeClick($event, '/account/articles')">article index</a><a href="/articles" @click="routeClick($event, '/articles')">view articles</a></nav>
    </header>

    <FlashMessage :message="error" kind="error" />
    <FlashMessage :message="message" />
    <p v-if="initializing">opening article editor…</p>

    <form v-else class="article-authoring-form" @submit.prevent="submit()" @input="mark" @change="mark">
      <section class="article-publish-bar">
        <div><span>{{ previewMode ? 'live preview' : (editing ? 'editing' : 'creating') }}</span><strong>{{ form.title || 'untitled article' }}</strong><small>{{ form.status }} · {{ form.reading_mode }}</small></div>
        <div class="article-publish-actions">
          <button type="button" @click="previewMode = !previewMode">{{ previewMode ? 'back to form' : 'live preview' }}</button>
          <template v-if="!previewMode">
            <button type="submit" :disabled="loading">{{ loading ? 'saving…' : (editing ? 'update article' : 'create article') }}</button>
            <button type="button" :disabled="loading" @click="submit('Draft')">save draft</button>
            <button v-if="editing && wasPublished" type="button" :disabled="loading" @click="submit('Draft', true)">save working copy</button>
            <button v-if="editing" type="button" class="danger-button" :disabled="loading" @click="removeArticle">delete</button>
          </template>
        </div>
      </section>
      <progress v-if="loading" max="100" :value="uploadProgress"></progress>

      <section v-if="previewMode" class="article-preview-studio">
        <div class="article-preview-visitor-page">
          <div class="page-tools article-preview-tools"><span>← articles</span><span>visitor preview</span></div>
          <article class="article-reader-shell article-reader-shell--preview">
            <header class="article-reader-header">
              <span class="project-type-mark project-type-mark--article article-reader-kicker">article</span>
              <h1>{{ form.title || 'untitled article' }}</h1>
              <p v-if="form.date_year" class="article-reader-date">{{ form.date_year }}</p>
              <div v-if="form.description" class="article-reader-deck markdown-body" v-html="renderMarkdown(form.description)"></div>
            </header>
            <figure v-if="!previewCoverReferencedInline" class="article-reader-cover">
              <img :src="selectedThumbnail" :alt="form.title || 'Article thumbnail'">
            </figure>
            <div class="article-reader-copy markdown-body" v-html="previewHTML"></div>
          </article>
        </div>

        <aside class="article-preview-editor-dock" aria-label="Live article editor">
          <header><strong>writing</strong><small>changes appear in the visitor preview immediately</small></header>
          <MarkdownEditor
            ref="previewEditorRef"
            v-model="form.text"
            :rows="14"
            aria-label="Live preview article editor"
            :internal-links="relationOptions"
            allow-page-break
            allow-image-insert
            @insert-image="imagePickerOpen = true"
          />
          <div class="article-preview-editor-actions">
            <button type="button" @click="imagePickerOpen = true">insert image</button>
            <button type="button" @click="previewMode = false">back to full form</button>
          </div>
        </aside>
      </section>

      <div v-else class="article-authoring-controls">
        <section class="editor-panel article-routing-panel">
          <header><span>01</span><div><h2>route / access</h2><p>Article URL, dedicated thumbnail, and optional visitor gate.</p></div><button type="button" class="section-collapse-arrow" :aria-expanded="!collapsed.routes" :aria-label="collapsed.routes ? 'expand route and access' : 'collapse route and access'" @click="toggleSection('routes')">{{ collapsed.routes ? '▸' : '▾' }}</button></header>
          <div v-show="!collapsed.routes" class="editor-panel-body article-route-access-body">
            <div class="form-grid article-routing-grid">
              <label>custom slug<input v-model="form.slug" pattern="(?=.*[a-z])[a-z0-9]+(?:-[a-z0-9]+)*" :placeholder="slugify(form.title)"><small>{{ articlePath }}</small></label>
              <label>article password<input v-model="form.project_password" type="password" autocomplete="new-password" placeholder="optional"></label>
              <label>password hint<input v-model="form.password_hint" placeholder="optional public hint"></label>
              <label v-if="editing && projectPasswordProtected"><input v-model="form.clear_project_password" type="checkbox"> remove existing password</label>
              <label><input v-model="form.show_backlinks" type="checkbox"> show referenced-by links</label>
            </div>
            <section class="article-dedicated-thumbnail">
              <header><div><strong>dedicated thumbnail</strong><small>Used on the article index and anywhere this writing needs a cover.</small></div><div class="article-thumbnail-actions"><label class="html-button">upload thumbnail<input class="visually-hidden" type="file" accept="image/jpeg,image/png,image/gif,image/webp" @change="selectThumbnail"></label><button type="button" @click="thumbnailMediaOpen = !thumbnailMediaOpen">{{ thumbnailMediaOpen ? 'close media library' : 'select existing media' }}</button></div></header>
              <div class="article-thumbnail-selected">
                <img :src="selectedThumbnail" alt="Current article thumbnail preview">
                <div><strong>{{ selectedThumbnailLabel }}</strong><span v-if="selectedThumbnailImage">selected from article images</span><span v-else-if="selectedMediaThumbnail">selected from media library</span><span v-else-if="thumbnailChoice === 'upload'">dedicated upload</span><span v-else>default / current thumbnail</span></div>
              </div>
              <div v-if="thumbnailMediaOpen" class="media-picker article-thumbnail-media-picker">
                <article v-for="asset in media" :key="`thumbnail-media-${asset.id}`" :class="{ selected: mediaIsThumbnail(asset) }">
                  <img :src="asset.poster_url || asset.url" :alt="asset.alt_text || asset.title || asset.original_name">
                  <span>{{ asset.title || asset.original_name || asset.path }}</span>
                  <small>{{ asset.width }}×{{ asset.height }} · {{ asset.usage_count }} use{{ asset.usage_count === 1 ? '' : 's' }}</small>
                  <button type="button" :disabled="mediaIsThumbnail(asset)" @click="selectMediaThumbnail(asset)">{{ mediaIsThumbnail(asset) ? 'selected' : 'use thumbnail' }}</button>
                </article>
              </div>
            </section>
          </div>
        </section>

        <section class="editor-panel article-identity-panel">
          <header><span>02</span><div><h2>article</h2><p>Identity, publication, and reading behavior.</p></div><button type="button" class="section-collapse-arrow" :aria-expanded="!collapsed.identity" :aria-label="collapsed.identity ? 'expand article identity' : 'collapse article identity'" @click="toggleSection('identity')">{{ collapsed.identity ? '▸' : '▾' }}</button></header>
          <div v-show="!collapsed.identity" class="editor-panel-body"><div class="form-grid article-identity-grid">
            <label>title *<input v-model="form.title" required></label>
            <label>date<input v-model="form.date_year" placeholder="August 7, 2026"></label>
            <label>publication state<select v-model="form.status"><option>Draft</option><option>Published</option><option>Unlisted</option><option>Scheduled</option><option>Archived</option></select></label>
            <label>reading mode<select v-model="form.reading_mode"><option>Continuous</option><option>Paged</option></select></label>
            <label v-if="form.status === 'Scheduled'" class="span-two">publish at<input v-model="form.publish_at" type="datetime-local" required></label>
            <label class="span-two">description<textarea v-model="form.description" rows="4" placeholder="optional index description"></textarea></label>
          </div></div>
        </section>

        <section class="editor-panel article-writing-panel">
          <header><span>03</span><div><h2>writing</h2><p>Markdown body with page breaks, internal links, and inline image placement.</p></div><button type="button" class="section-collapse-arrow" :aria-expanded="!collapsed.writing" :aria-label="collapsed.writing ? 'expand writing' : 'collapse writing'" @click="toggleSection('writing')">{{ collapsed.writing ? '▸' : '▾' }}</button></header>
          <div v-show="!collapsed.writing" class="editor-panel-body"><MarkdownEditor
            ref="editorRef"
            v-model="form.text"
            :rows="30"
            aria-label="Article body"
            :internal-links="relationOptions"
            allow-page-break
            allow-image-insert
            @insert-image="imagePickerOpen = true"
          /></div>
        </section>

        <section class="editor-panel article-image-desk">
          <header>
            <span>04</span>
            <div><h2>images</h2><p>Attach images, choose their article layout, and place them into the writing.</p></div>
            <div class="article-image-desk-actions">
              <label class="html-button">upload images<input class="visually-hidden" type="file" multiple accept="image/jpeg,image/png,image/gif,image/webp" @change="addFiles"></label>
              <button type="button" @click="imagePickerOpen = true">insert image</button>
              <button type="button" class="section-collapse-arrow" :aria-expanded="!collapsed.images" :aria-label="collapsed.images ? 'expand images' : 'collapse images'" @click="toggleSection('images')">{{ collapsed.images ? '▸' : '▾' }}</button>
            </div>
          </header>
          <div v-show="!collapsed.images" class="editor-panel-body">
            <div v-if="existingImages.length || libraryImages.length || newImages.length" class="article-image-list">
              <article v-for="image in existingImages" :key="`existing-${image.id}`" :class="{ removed: !image.keep }">
                <img :src="image.poster_url || image.url" :alt="image.alt_text || image.title">
                <div class="article-image-fields">
                  <label>title<input v-model="image.title"></label><label>caption<textarea v-model="image.description" rows="2"></textarea></label><label>alt text<input v-model="image.alt_text"></label><label>date<input v-model="image.date"></label>
                  <label>layout<select v-model="image.article_layout"><option value="left">float left</option><option value="right">float right</option><option value="center">center</option><option value="wide">wide</option><option value="full">full width</option></select></label>
                </div>
                <div class="article-image-actions"><button v-if="image.keep" type="button" @click="insertImage(image)">{{ imagePlaced(image) ? 'insert again' : 'insert in article' }}</button><button v-if="image.keep" type="button" @click="chooseThumbnail('existing', image)">{{ thumbnailChoice === `existing:${image.id}` ? 'thumbnail selected' : 'use thumbnail' }}</button><button type="button" @click="image.keep ? removeExisting(image) : restoreExisting(image)">{{ image.keep ? 'remove' : 'restore' }}</button></div>
              </article>
              <article v-for="(image, index) in libraryImages" :key="`library-${image.localID}`">
                <img :src="image.poster_url || image.url" :alt="image.alt_text || image.title">
                <div class="article-image-fields">
                  <label>title<input v-model="image.title"></label><label>caption<textarea v-model="image.description" rows="2"></textarea></label><label>alt text<input v-model="image.alt_text"></label><label>date<input v-model="image.date"></label>
                  <label>layout<select v-model="image.article_layout"><option value="left">float left</option><option value="right">float right</option><option value="center">center</option><option value="wide">wide</option><option value="full">full width</option></select></label>
                </div>
                <div class="article-image-actions"><button type="button" @click="insertImage(image)">{{ imagePlaced(image) ? 'insert again' : 'insert in article' }}</button><button type="button" @click="chooseThumbnail('library', image)">{{ thumbnailChoice === `library:${image.localID}` ? 'thumbnail selected' : 'use thumbnail' }}</button><button type="button" @click="removeLibrary(index)">remove</button></div>
              </article>
              <article v-for="(image, index) in newImages" :key="`new-${image.localID}`">
                <img :src="image.preview" :alt="image.alt_text || image.title || image.file?.name">
                <div class="article-image-fields">
                  <label>title<input v-model="image.title" :placeholder="image.file?.name"></label><label>caption<textarea v-model="image.description" rows="2"></textarea></label><label>alt text<input v-model="image.alt_text"></label><label>date<input v-model="image.date"></label>
                  <label>layout<select v-model="image.article_layout"><option value="left">float left</option><option value="right">float right</option><option value="center">center</option><option value="wide">wide</option><option value="full">full width</option></select></label>
                </div>
                <div class="article-image-actions"><button type="button" @click="insertImage(image)">{{ imagePlaced(image) ? 'insert again' : 'insert in article' }}</button><button type="button" @click="chooseThumbnail('new', image)">{{ thumbnailChoice === `new:${image.localID}` ? 'thumbnail selected' : 'use thumbnail' }}</button><button type="button" @click="removeNew(index)">remove</button></div>
              </article>
            </div>
            <p v-else class="compact-owner-empty">No article images attached.</p>
          </div>
        </section>

        <section v-if="editing" class="editor-panel review-links-panel">
          <header><span>05</span><div><h2>private review links</h2><p>Create revocable, optionally expiring access to this article before public release.</p></div><button type="button" class="section-collapse-arrow" :aria-expanded="!collapsed.reviewLinks" :aria-label="collapsed.reviewLinks ? 'expand private review links' : 'collapse private review links'" @click="toggleSection('reviewLinks')">{{ collapsed.reviewLinks ? '▸' : '▾' }}</button></header>
          <div v-show="!collapsed.reviewLinks" class="editor-panel-body">
            <div class="review-link-create">
              <label>label<input v-model="reviewLabel" placeholder="editor review"></label>
              <label>expires in<input v-model.number="reviewExpiresValue" type="number" min="1" max="365" :disabled="reviewExpiresUnit === 'never'"></label>
              <label>unit<select v-model="reviewExpiresUnit"><option value="hours">hours</option><option value="days">days</option><option value="weeks">weeks</option><option value="never">never</option></select></label>
              <button type="button" @click="createReviewLink">create private URL</button>
            </div>
            <div v-if="latestReviewURL" class="generated-review-url"><input :value="latestReviewURL" readonly><button type="button" @click="copyReviewURL">copy</button></div>
            <div class="review-link-list">
              <article v-for="link in reviewLinks" :key="link.id"><div><strong>{{ link.label || `review ${link.id}` }}</strong><small>created {{ formatReviewDate(link.created_at) }}<template v-if="validReviewDate(link.expires_at)"> · expires {{ formatReviewDate(link.expires_at) }}</template><template v-else> · no expiration</template></small><small v-if="validReviewDate(link.last_used)">last used {{ formatReviewDate(link.last_used) }}</small></div><span>{{ reviewLinkState(link) }}</span><button v-if="reviewLinkState(link) === 'active'" type="button" @click="revokeReviewLink(link)">revoke</button></article>
              <p v-if="!reviewLinks.length">No private review links.</p>
            </div>
          </div>
        </section>

        <section class="editor-panel article-relationships-panel">
          <header><span>06</span><div><h2>relationships</h2><p>Connect this writing to sequences, parent work, and related resources without changing its article route.</p></div><button type="button" class="section-collapse-arrow" :aria-expanded="!collapsed.relationships" :aria-label="collapsed.relationships ? 'expand relationships' : 'collapse relationships'" @click="toggleSection('relationships')">{{ collapsed.relationships ? '▸' : '▾' }}</button></header>
          <div v-show="!collapsed.relationships" class="editor-panel-body"><div class="form-grid relationship-grid">
            <label>parent resource<select v-model="form.parent_project_id"><option value="">none</option><option v-for="project in relationOptions" :key="`parent-${project.id}`" :value="project.id">{{ project.title }} · {{ project.type }}</option></select></label>
            <label>previous resource<select v-model="form.previous_project_id"><option value="">none</option><option v-for="project in relationOptions" :key="`previous-${project.id}`" :value="project.id">{{ project.title }} · {{ project.type }}</option></select></label>
            <label>next resource<select v-model="form.next_project_id"><option value="">none</option><option v-for="project in relationOptions" :key="`next-${project.id}`" :value="project.id">{{ project.title }} · {{ project.type }}</option></select></label>
            <label>related resources<select v-model="form.related_project_ids" multiple size="6"><option v-for="project in relationOptions" :key="`related-${project.id}`" :value="project.id">{{ project.title }} · {{ project.type }}</option></select></label>
          </div></div>
        </section>

        <section v-if="editing" class="editor-panel article-revisions-panel">
          <header><span>07</span><div><h2>revision history</h2><p>Each saved update preserves the previous article state.</p></div><button type="button" class="section-collapse-arrow" :aria-expanded="!collapsed.revisions" :aria-label="collapsed.revisions ? 'expand revision history' : 'collapse revision history'" @click="toggleSection('revisions')">{{ collapsed.revisions ? '▸' : '▾' }}</button></header>
          <div v-show="!collapsed.revisions" class="editor-panel-body revision-list">
            <article v-for="revision in revisions" :key="revision.id"><div><strong>{{ revision.project.title }}</strong><small>{{ revision.label }} · {{ new Date(revision.created_at).toLocaleString() }}</small><small>differs in: {{ revisionChanges(revision).join(', ') || 'no current fields' }}</small></div><span>{{ revision.project.status }}</span><button type="button" @click="restoreRevision(revision)">restore</button></article>
            <p v-if="!revisions.length">No saved revisions yet.</p>
          </div>
        </section>
      </div>
    </form>

    <div v-if="imagePickerOpen" class="article-image-picker-overlay" @click.self="imagePickerOpen = false">
      <section class="article-image-picker-dialog" role="dialog" aria-modal="true" aria-label="Insert image">
        <header class="article-image-picker-header"><div><span>insert image</span><strong>media library</strong></div><button type="button" @click="imagePickerOpen = false">close</button></header>
        <label class="article-image-upload-space">
          <strong>upload image</strong>
          <span>Add one or more images to this article, then insert them at the current cursor.</span>
          <input type="file" multiple accept="image/jpeg,image/png,image/gif,image/webp" @change="addFiles">
        </label>

        <section v-if="activeImages.length" class="article-image-picker-section">
          <header><strong>attached to article</strong><small>{{ activeImages.length }}</small></header>
          <div class="article-image-picker-grid">
            <article v-for="image in activeImages" :key="`picker-attached-${image.localID || image.id}`">
              <img :src="image.preview || image.poster_url || image.url" :alt="image.alt_text || image.title">
              <span>{{ image.title || image.file?.name || 'untitled image' }}</span>
              <button type="button" @click="insertImage(image)">{{ imagePlaced(image) ? 'insert again' : 'insert' }}</button>
            </article>
          </div>
        </section>

        <section class="article-image-picker-section">
          <header><strong>media library</strong><small>{{ media.length }}</small></header>
          <div v-if="media.length" class="article-image-picker-grid">
            <article v-for="asset in media" :key="`picker-media-${asset.id}`">
              <img :src="asset.poster_url || asset.url" :alt="asset.alt_text || asset.title || asset.original_name">
              <span>{{ asset.title || asset.original_name || asset.path }}</span>
              <button type="button" @click="insertMediaAsset(asset)">{{ mediaAdded(asset) ? 'insert' : 'add + insert' }}</button>
            </article>
          </div>
          <p v-else class="compact-owner-empty">No uploaded media.</p>
        </section>
      </section>
    </div>
  </section>
</template>
