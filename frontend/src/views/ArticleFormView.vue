<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import EditorPanel from '../components/forms/EditorPanel.vue'
import RelationshipsPanel from '../components/forms/RelationshipsPanel.vue'
import ReviewLinksPanel from '../components/forms/ReviewLinksPanel.vue'
import RevisionHistoryPanel from '../components/forms/RevisionHistoryPanel.vue'
import MarkdownEditor from '../components/MarkdownEditor.vue'
import { api, apiUpload } from '../lib/api.js'
import { DEFAULT_IMAGE_URL } from '../lib/defaults.js'
import { changedFieldLabels } from '../lib/format.js'
import { publicationLabel, PUBLICATION_LIFECYCLE_VALUES, PUBLICATION_VISIBILITY_VALUES } from '../lib/resources.js'
import { articleImageReferences, renderMarkdown, slugify } from '../lib/text.js'
import { useFormSections } from '../composables/useFormSections.js'
import { useProjectRevisions } from '../composables/useProjectRevisions.js'
import { useUnsavedGuard } from '../composables/useUnsavedGuard.js'
import { askConfirm } from '../state/confirm.js'
import { showNotice } from '../state/notice.js'
import { openLightbox } from '../state/lightbox.js'
import { articleEditSlug, navigate, route, routeClick } from '../state/router.js'

const editSlug = articleEditSlug(route.path)
const editing = Boolean(editSlug)
const projectAPIBase = editing ? `/api/projects/${encodeURIComponent(editSlug)}` : ''
const initializing = ref(editing)
const loading = ref(false)
const uploadProgress = ref(0)
const error = ref('')
const message = ref('')
const dirty = ref(false)
useUnsavedGuard(dirty, 'You have unsaved article changes that will be lost.')
const editorRef = ref(null)
const previewEditorRef = ref(null)
const previewMode = ref(false)
const imagePickerOpen = ref(false)
const spreadPickerOpen = ref(false)
const spreadSelection = ref([])
const media = ref([])
const allProjects = ref([])
const existingImages = ref([])
const libraryImages = ref([])
const newImages = ref([])
const articleContents = ref([])
const imageSequence = ref([])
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
const { revisions, loadRevisions } = useProjectRevisions(projectAPIBase, editing)
const { collapsed, toggleSection } = useFormSections({ routes: false, identity: false, writing: false, images: true, discovery: true, reviewLinks: true, relationships: true, revisions: true })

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
  lifecycle: 'draft',
  visibility: 'private',
  publish_at: '',
  unpublish_at: '',
  reading_mode: 'Continuous',
  show_backlinks: true,
  password_hint: '',
  project_password: '',
  clear_project_password: false,
  parent_project_id: '',
  previous_project_id: '',
  next_project_id: '',
  related_project_ids: [],
  discovery_title: '',
  discovery_description: '',
  discovery_canonical_url: '',
  discovery_social_title: '',
  discovery_social_description: '',
  discovery_social_image_url: '',
  discovery_indexing: 'inherit',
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
    authored: Boolean(extra.authored || image.authored),
    author_as_photograph: image.author_as_photograph === false ? false : Boolean(extra.author_as_photograph ?? true),
    resource_id: extra.resource_id || image.resource_id || '',
    display_width: extra.display_width || image.display_width || 'large',
    spread_id: extra.spread_id || image.spread_id || '',
    spread_note: extra.spread_note || image.spread_note || '',
  }
}


const publicationStatusLabel = computed(() => publicationLabel(form.lifecycle, form.visibility, form.publish_at))
const keptExisting = computed(() => existingImages.value.filter((image) => image.keep))
function imageToken(source, image) { return `${source}:${source === 'existing' ? image.id : image.localID}` }
function currentImageEntries() {
  return [
    ...keptExisting.value.map((image) => ({ source: 'existing', image, token: imageToken('existing', image) })),
    ...libraryImages.value.map((image) => ({ source: 'library', image, token: imageToken('library', image) })),
    ...newImages.value.map((image) => ({ source: 'new', image, token: imageToken('new', image) })),
  ]
}
function syncImageSequence() {
  const entries = currentImageEntries()
  const valid = new Set(entries.map((entry) => entry.token))
  imageSequence.value = imageSequence.value.filter((token) => valid.has(token))
  const seen = new Set(imageSequence.value)
  entries.forEach((entry) => { if (!seen.has(entry.token)) imageSequence.value.push(entry.token) })
}
const orderedImageEntries = computed(() => {
  const entries = currentImageEntries()
  const byToken = new Map(entries.map((entry) => [entry.token, entry]))
  const ordered = imageSequence.value.map((token) => byToken.get(token)).filter(Boolean)
  const seen = new Set(ordered.map((entry) => entry.token))
  return [...ordered, ...entries.filter((entry) => !seen.has(entry.token))]
})
const activeImages = computed(() => orderedImageEntries.value.map((entry) => entry.image))
const previewImages = computed(() => activeImages.value.map((image) => ({
  ...image,
  url: image.preview || image.poster_url || image.url,
  poster_url: image.preview || image.poster_url || image.url,
})))
const references = computed(() => new Set(articleImageReferences(form.text)))
const articlePath = computed(() => `/articles/${form.slug || slugify(form.title) || 'untitled-article'}`)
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

function normalizeArticleContent(item = {}) {
  return {
    membership_id: Number(item.membership_id) || 0, resource_id: item.resource_id || item.member_resource_id || '',
    kind: item.kind || 'resource', position: Number(item.position) || 0, metadata: { ...(item.metadata || {}) },
    title: item.title || 'untitled', caption: item.caption || '', date: item.date || '', alt_text: item.alt_text || '', media: item.media || null,
  }
}
function contentForImage(image) {
  const url = image?.url || image?.poster_url || ''
  if (!url) return null
  return articleContents.value.find((item) => item.kind === 'photograph' && (item.media?.url === url || item.media?.poster_url === url)) || null
}
function applyContentToImage(image, index = 0) {
  const content = contentForImage(image)
  if (!content) return image
  image.authored = true
  image.resource_id = content.resource_id
  image.display_width = content.metadata?.display_width || 'large'
  image.spread_id = ''
  image.spread_note = ''
  return image
}
const previewHTML = computed(() => renderMarkdown(form.text, { images: previewImages.value }))
function handlePreviewMediaClick(event) {
  const target = event.target?.closest?.('[data-article-image-id]')
  if (!target) return
  const id = String(target.dataset.articleImageId || '')
  const index = previewImages.value.findIndex((image) => String(image.id) === id)
  if (index < 0) return
  event.preventDefault()
  openLightbox(previewImages.value, index, form.title || 'article')
}
const previewCoverReferencedInline = computed(() => Boolean(selectedThumbnailImage.value?.id) && references.value.has(String(selectedThumbnailImage.value.id)))
const usedArticleImages = computed(() => activeImages.value.filter((image) => references.value.has(String(image.id))))
const spreadSelectableImages = computed(() => activeImages.value)
const spreadSelectedImages = computed(() => spreadSelection.value.map((id) => activeImages.value.find((image) => String(image.id) === String(id))).filter(Boolean))

function mark() { dirty.value = true }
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
function articleContentsPayload() {
  return articleContents.value.map((item, index) => ({ member_resource_id: item.resource_id, position: index + 1, metadata: item.metadata || {} }))
}
function serverImageSequence() {
  syncImageSequence()
  return orderedImageEntries.value.map(({ source, image }) => {
    if (source === 'existing') return `existing:${image.id}`
    if (source === 'library') return `library:${libraryImages.value.findIndex((item) => item.localID === image.localID)}`
    return `new:${newImages.value.findIndex((item) => item.localID === image.localID)}`
  })
}
function pendingAuthorPositions() {
  return orderedImageEntries.value.flatMap((entry, index) => entry.image.author_as_photograph && !entry.image.authored ? [index + 1] : [])
}
function pendingAuthorMetadata() {
  return Object.fromEntries(orderedImageEntries.value.flatMap((entry, index) => {
    if (!entry.image.author_as_photograph || entry.image.authored) return []
    return [[String(index + 1), { display_width: entry.image.display_width || 'large' }]]
  }))
}
function activeEditor() {
  return previewMode.value ? previewEditorRef.value : editorRef.value
}
function insertImage(image) {
  activeEditor()?.insertBlock(`::: image ${image.id}`)
  imagePickerOpen.value = false
  mark()
}
function toggleSpreadImage(image) {
  const id = String(image?.id || '')
  if (!id) return
  const next = new Set(spreadSelection.value.map(String))
  if (next.has(id)) next.delete(id)
  else if (next.size < 3) next.add(id)
  spreadSelection.value = [...next]
}
function openSpreadPicker() {
  spreadSelection.value = []
  spreadPickerOpen.value = true
}
function insertSelectedSpread() {
  const images = spreadSelectedImages.value.slice(0, 3)
  if (!images.length) return
  const block = ['::: start-spread', ...images.map((image) => `::: image ${image.id}`), '::: end-spread'].join('\n')
  activeEditor()?.insertBlock(block)
  spreadPickerOpen.value = false
  spreadSelection.value = []
  mark()
}
function addMediaForSpread(asset) {
  const image = addMedia(asset)
  if (image) toggleSpreadImage(image)
}
function imagePlaced(image) { return references.value.has(String(image.id)) }
function clearThumbnailFor(source, image) {
  const selectedID = source === 'existing' ? image?.id : image?.localID
  if (thumbnailChoice.value === `${source}:${selectedID}`) thumbnailChoice.value = ''
}
function removeExisting(image) {
  clearThumbnailFor('existing', image)
  image.keep = false
  syncImageSequence()
  mark()
}
function restoreExisting(image) { image.keep = true; syncImageSequence(); mark() }
function removeLibrary(index) {
  const image = libraryImages.value[index]
  clearThumbnailFor('library', image)
  libraryImages.value.splice(index, 1)
  syncImageSequence()
  mark()
}
function removeNew(index) {
  const image = newImages.value[index]
  clearThumbnailFor('new', image)
  if (image?.preview) URL.revokeObjectURL(image.preview)
  newImages.value.splice(index, 1)
  syncImageSequence()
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
      author_as_photograph: true,
    }))
  }
  if (!thumbnailChoice.value && newImages.value.length) chooseThumbnail('new', newImages.value[0])
  syncImageSequence()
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
  }, { source: 'library', localID: uid('library'), mediaAssetID: asset.id, author_as_photograph: true })
  libraryImages.value.push(image)
  syncImageSequence()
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

function revisionChanges(revision) {
  const snapshot = revision.project || {}
  const fields = [
    ['title', snapshot.title || '', form.title || ''],
    ['slug', snapshot.slug || '', form.slug || ''],
    ['date', snapshot.date_year || '', form.date_year || ''],
    ['description', snapshot.description || '', form.description || ''],
    ['writing', snapshot.text || '', form.text || ''],
    ['lifecycle', snapshot.publication?.lifecycle || 'draft', form.lifecycle],
    ['visibility', snapshot.publication?.visibility || 'private', form.visibility],
    ['reading mode', snapshot.reading_mode || 'Continuous', form.reading_mode || 'Continuous'],
    ['backlinks visibility', snapshot.show_backlinks !== false, form.show_backlinks !== false],
    ['relationships', JSON.stringify([snapshot.parent_project_id || 0, snapshot.previous_project_id || 0, snapshot.next_project_id || 0, snapshot.related_project_ids || []]), JSON.stringify([Number(form.parent_project_id) || 0, Number(form.previous_project_id) || 0, Number(form.next_project_id) || 0, form.related_project_ids || []])],
    ['images', JSON.stringify((snapshot.images || []).map((image) => [image.id, image.url, image.title, image.date, image.description, image.alt_text, image.article_layout])), JSON.stringify(previewImages.value.map((image) => [image.id, image.url, image.title, image.date, image.description, image.alt_text, image.article_layout]))],
    ['thumbnail', snapshot.thumbnail_url || snapshot.image_url || '', selectedThumbnail.value || ''],
  ]
  return changedFieldLabels(fields)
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
      lifecycle: article.publication?.lifecycle || 'draft',
      visibility: article.publication?.visibility || 'private',
      publish_at: article.publication?.publish_at ? new Date(article.publication.publish_at).toISOString().slice(0, 16) : '',
      unpublish_at: article.publication?.unpublish_at ? new Date(article.publication.unpublish_at).toISOString().slice(0, 16) : '',
      reading_mode: article.reading_mode || 'Continuous',
      show_backlinks: article.show_backlinks !== false,
      password_hint: article.password_hint || '',
      project_password: '',
      clear_project_password: false,
      parent_project_id: article.parent_project_id || '',
      previous_project_id: article.previous_project_id || '',
      next_project_id: article.next_project_id || '',
      related_project_ids: article.related_project_ids || [],
      discovery_title: article.discovery?.title || '',
      discovery_description: article.discovery?.description || '',
      discovery_canonical_url: article.discovery?.canonical_url || '',
      discovery_social_title: article.discovery?.social_title || '',
      discovery_social_description: article.discovery?.social_description || '',
      discovery_social_image_url: article.discovery?.social_image_url || '',
      discovery_indexing: article.discovery?.indexing || 'inherit',
    })
    currentArticleID.value = Number(article.id) || 0
    originalSlug.value = article.slug || ''
    originalPath.value = article.link_url || articlePath.value
    currentThumbnailURL.value = article.thumbnail_url || article.image_url || ''
    projectPasswordProtected.value = Boolean(article.password_protected)
    wasPublished.value = article.publication?.lifecycle === 'published' || Boolean(article.working_changes)
    articleContents.value = (data.contents || []).map(normalizeArticleContent)
    existingImages.value = (article.images || []).map((image, index) => applyContentToImage(normalizeImage(image, { source: 'existing', keep: true }), index))
    imageSequence.value = existingImages.value.map((image) => imageToken('existing', image))
    const chosen = existingImages.value.find((image) => String(image.id) === String(article.thumbnail_image?.id) || image.url === currentThumbnailURL.value)
    const selectedMedia = media.value.find((asset) => asset.url === currentThumbnailURL.value)
    thumbnailChoice.value = chosen ? `existing:${chosen.id}` : (selectedMedia ? `media:${selectedMedia.id}` : '')
    await loadRevisions()
  } catch (caught) {
    error.value = caught.message
  } finally {
    initializing.value = false
    dirty.value = false
  }
}

function appendBaseFields(data, mode = 'normal') {
  let lifecycle = form.lifecycle
  let visibility = form.visibility
  let publishAt = form.publish_at
  let unpublishAt = form.unpublish_at
  const workingCopy = mode === 'working'
  if (mode === 'draft') {
    lifecycle = 'draft'
    visibility = 'private'
    publishAt = ''
    unpublishAt = ''
  }
  const fields = {
    type: 'Article',
    title: form.title,
    slug: form.slug,
    date_year: form.date_year,
    description: form.description,
    text: form.text,
    lifecycle,
    visibility,
    publish_at: publishAt,
    unpublish_at: unpublishAt,
    reading_mode: form.reading_mode,
    artifact_layout: 'SideBySide',
    artifact_subtype: 'image',
    sort_order: 0,
    hide_backlinks: form.show_backlinks ? 'false' : 'true',
    hide_artifact_image_info: 'false',
    password_hint: form.password_hint,
    project_password: form.project_password,
    clear_project_password: form.clear_project_password ? 'true' : 'false',
    parent_project_id: form.parent_project_id || '', previous_project_id: form.previous_project_id || '', next_project_id: form.next_project_id || '', related_project_ids: JSON.stringify(form.related_project_ids || []), working_copy: workingCopy ? 'true' : 'false',
    discovery_title: form.discovery_title,
    discovery_description: form.discovery_description,
    discovery_canonical_url: form.discovery_canonical_url,
    discovery_social_title: form.discovery_social_title,
    discovery_social_description: form.discovery_social_description,
    discovery_social_image_url: form.discovery_social_image_url,
    discovery_indexing: form.discovery_indexing,
  }
  Object.entries(fields).forEach(([key, value]) => data.append(key, value ?? ''))
}

async function submit(mode = 'normal') {
  error.value = ''
  message.value = ''
  const workingCopy = mode === 'working'
  const lifecycle = mode === 'draft' ? 'draft' : form.lifecycle
  const scheduled = lifecycle === 'draft' && mode !== 'draft' && Boolean(form.publish_at)
  if (!form.title.trim()) { error.value = 'title is required'; showNotice(error.value, 'error'); return }
  if (!workingCopy && (lifecycle === 'published' || scheduled) && !form.text.trim()) { error.value = 'article content is required before publishing'; showNotice(error.value, 'error'); return }
  if (scheduled && !form.publish_at) { error.value = 'scheduled articles require a publication time'; showNotice(error.value, 'error'); return }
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
    appendBaseFields(data, mode)
    data.append('preserve_redirect', preserveRedirect ? 'true' : 'false')
    data.append('resource_contents', JSON.stringify(articleContentsPayload()))
    data.append('existing_images', JSON.stringify(keptExisting.value.map(imagePayload)))
    data.append('library_images', JSON.stringify(libraryImages.value.map(imagePayload)))
    data.append('new_image_metadata', JSON.stringify(newImages.value.map(imagePayload)))
    data.append('image_sequence', JSON.stringify(serverImageSequence()))
    data.append('author_image_positions', JSON.stringify(pendingAuthorPositions()))
    data.append('author_image_metadata', JSON.stringify(pendingAuthorMetadata()))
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
      successMessage: editing ? 'article saved' : 'article created',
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
})
onBeforeUnmount(() => {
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
        <div><span>{{ previewMode ? 'live preview' : (editing ? 'editing' : 'creating') }}</span><strong>{{ form.title || 'untitled article' }}</strong><small>{{ publicationStatusLabel }} · {{ form.reading_mode }}</small></div>
        <div class="article-publish-actions">
          <button type="button" @click="openSpreadPicker">insert spread</button>
          <button type="button" @click="previewMode = !previewMode">{{ previewMode ? 'back to form' : 'live preview' }}</button>
          <template v-if="!previewMode">
            <button type="submit" :disabled="loading">{{ loading ? 'saving…' : (editing ? 'update article' : 'create article') }}</button>
            <button type="button" :disabled="loading" @click="submit('draft')">save draft</button>
            <button v-if="editing && wasPublished" type="button" :disabled="loading" @click="submit('working')">save working copy</button>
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
            </header>
            <figure v-if="!previewCoverReferencedInline" class="article-reader-cover">
              <img :src="selectedThumbnail" :alt="form.title || 'Article thumbnail'">
            </figure>
            <div class="article-reader-copy markdown-body" @click="handlePreviewMediaClick" v-html="previewHTML"></div>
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
            allow-spread-insert
            @insert-image="imagePickerOpen = true"
            @insert-spread="openSpreadPicker"
          />
          <div class="article-preview-editor-actions">
            <button type="button" @click="imagePickerOpen = true">insert image</button>
            <button type="button" @click="openSpreadPicker">insert spread</button>
            <button type="button" @click="previewMode = false">back to full form</button>
          </div>
        </aside>
      </section>

      <div v-else class="article-authoring-controls">
        <EditorPanel class="article-routing-panel" number="01" title="route / access" description="Article URL, dedicated thumbnail, and optional visitor gate." :collapsed="collapsed.routes" collapse-label="route and access" body-class="article-route-access-body" @toggle="toggleSection('routes')">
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
        </EditorPanel>

        <EditorPanel class="article-identity-panel" number="02" title="article" description="Identity, publication, and reading behavior." :collapsed="collapsed.identity" collapse-label="article identity" @toggle="toggleSection('identity')">
          <div class="form-grid article-identity-grid">
            <label>title *<input v-model="form.title" required></label>
            <label>date<input v-model="form.date_year" placeholder="August 7, 2026"></label>
            <label>lifecycle<select v-model="form.lifecycle"><option v-for="value in PUBLICATION_LIFECYCLE_VALUES" :key="value" :value="value">{{ value }}</option></select></label>
            <label>visibility<select v-model="form.visibility"><option v-for="value in PUBLICATION_VISIBILITY_VALUES" :key="value" :value="value">{{ value }}</option></select></label>
            <label>reading mode<select v-model="form.reading_mode"><option>Continuous</option><option>Paged</option></select></label>
            <label v-if="form.lifecycle === 'draft'" class="span-two">publish at<input v-model="form.publish_at" type="datetime-local"></label>
            <label v-if="form.lifecycle === 'published'" class="span-two">unpublish at<input v-model="form.unpublish_at" type="datetime-local"></label>
            <label class="span-two">description<textarea v-model="form.description" rows="4" placeholder="optional index description"></textarea></label>
          </div>
        </EditorPanel>

        <EditorPanel class="article-writing-panel" number="03" title="writing" description="Markdown body with page breaks, internal links, and inline image placement." :collapsed="collapsed.writing" @toggle="toggleSection('writing')">
          <MarkdownEditor
            ref="editorRef"
            v-model="form.text"
            :rows="30"
            aria-label="Article body"
            :internal-links="relationOptions"
            allow-page-break
            allow-image-insert
            allow-spread-insert
            @insert-image="imagePickerOpen = true"
            @insert-spread="openSpreadPicker"
          />
        </EditorPanel>

        <EditorPanel class="article-image-desk" number="04" title="images in use" description="This is a readout of media currently referenced by the article. Choose or upload images from the insertion dialogs rather than managing a separate article image library." :collapsed="collapsed.images" actions-class="article-image-desk-actions" @toggle="toggleSection('images')">
          <template #actions>
            <button type="button" @click="imagePickerOpen = true">insert image</button>
            <button type="button" @click="openSpreadPicker">insert spread</button>
          </template>
          <div v-if="usedArticleImages.length" class="article-used-image-list">
            <article v-for="image in usedArticleImages" :key="`used-${image.id}`">
              <img :src="image.preview || image.poster_url || image.url" :alt="image.alt_text || image.title">
              <div><strong>{{ image.title || image.file?.name || 'untitled image' }}</strong><small>referenced in article · {{ image.authored || image.author_as_photograph ? 'Photograph' : 'image media' }}</small></div>
              <button type="button" @click="chooseThumbnail(image.source || (image.file ? 'new' : 'existing'), image)">use thumbnail</button>
            </article>
          </div>
          <p v-else class="compact-owner-empty">No images are currently referenced by this article.</p>
        </EditorPanel>

        <EditorPanel class="article-discovery-panel" number="05" title="discovery / sharing" description="Optional search and link-preview overrides. Blank fields inherit the article and site defaults." :collapsed="collapsed.discovery" collapse-label="discovery and sharing" @toggle="toggleSection('discovery')">
          <div class="form-grid">
            <label>search title<input v-model="form.discovery_title" maxlength="180" :placeholder="form.title || 'inherits article title'"></label>
            <label>indexing<select v-model="form.discovery_indexing"><option value="inherit">inherit publication state</option><option value="index">index public publication</option><option value="noindex">noindex</option></select><small>Unlisted, private, draft, and password-gated articles remain noindex regardless.</small></label>
            <label class="span-two">search description<textarea v-model="form.discovery_description" rows="3" maxlength="1000" :placeholder="form.description || 'inherits article description'"></textarea></label>
            <label class="span-two">canonical URL<input v-model="form.discovery_canonical_url" placeholder="blank = current Flowerpress URL"></label>
            <label>share title<input v-model="form.discovery_social_title" maxlength="180" placeholder="blank = search/article title"></label>
            <label>share image URL<input v-model="form.discovery_social_image_url" placeholder="blank = article thumbnail"></label>
            <label class="span-two">share description<textarea v-model="form.discovery_social_description" rows="3" maxlength="1000" placeholder="blank = search/article description"></textarea></label>
          </div>
        </EditorPanel>

        <ReviewLinksPanel
          v-if="editing"
          :api-base="projectAPIBase"
          number="06"
          description="Create revocable, optionally expiring access to this article before public release."
          :collapsed="collapsed.reviewLinks"
          @toggle="toggleSection('reviewLinks')"
          @error="error = $event"
          @message="message = $event"
        />

        <RelationshipsPanel
          class="article-relationships-panel"
          :form="form"
          :options="relationOptions"
          number="07"
          description="Connect this writing to sequences, parent work, and related resources without changing its article route."
          :collapsed="collapsed.relationships"
          noun="resource"
          option-types
          :related-size="6"
          @toggle="toggleSection('relationships')"
        />

        <RevisionHistoryPanel
          v-if="editing"
          class="article-revisions-panel"
          :revisions="revisions"
          :changes="revisionChanges"
          number="08"
          description="Each saved update preserves the previous article state."
          :collapsed="collapsed.revisions"
          @toggle="toggleSection('revisions')"
          @restore="restoreRevision"
        />
      </div>
    </form>

    <div v-if="spreadPickerOpen" class="article-image-picker-overlay" @click.self="spreadPickerOpen = false">
      <section class="article-image-picker-dialog article-spread-picker-dialog" role="dialog" aria-modal="true" aria-label="Insert spread">
        <header class="article-image-picker-header"><div><span>insert spread</span><strong>choose up to three images · {{ spreadSelectedImages.length }} / 3 selected</strong></div><div class="article-image-picker-header-actions"><button type="button" :disabled="!spreadSelectedImages.length" @click="insertSelectedSpread">insert {{ spreadSelectedImages.length }}-image spread</button><button type="button" @click="spreadPickerOpen = false">close</button></div></header>
        <label class="article-image-upload-space">
          <strong>upload image</strong>
          <span>Uploads become reusable Media and are authored as Photographs by default.</span>
          <input type="file" multiple accept="image/jpeg,image/png,image/gif,image/webp" @change="addFiles">
        </label>
        <section v-if="spreadSelectableImages.length" class="article-image-picker-section">
          <header><strong>attached / selected media</strong><small>{{ spreadSelectedImages.length }} / 3 selected</small></header>
          <div class="article-image-picker-grid article-spread-selection-grid">
            <article v-for="image in spreadSelectableImages" :key="`spread-attached-${image.id}`" :class="{ selected: spreadSelection.includes(String(image.id)) }">
              <img :src="image.preview || image.poster_url || image.url" :alt="image.alt_text || image.title">
              <span>{{ image.title || image.file?.name || 'untitled image' }}</span>
              <button type="button" :disabled="!spreadSelection.includes(String(image.id)) && spreadSelection.length >= 3" @click="toggleSpreadImage(image)">{{ spreadSelection.includes(String(image.id)) ? 'selected' : 'select' }}</button>
            </article>
          </div>
        </section>
        <section class="article-image-picker-section">
          <header><strong>media library</strong><small>{{ media.length }}</small></header>
          <div v-if="media.length" class="article-image-picker-grid">
            <article v-for="asset in media" :key="`spread-media-${asset.id}`">
              <img :src="asset.poster_url || asset.url" :alt="asset.alt_text || asset.title || asset.original_name">
              <span>{{ asset.title || asset.original_name || asset.path }}</span>
              <button type="button" :disabled="spreadSelection.length >= 3 && !mediaAdded(asset)" @click="addMediaForSpread(asset)">{{ mediaAdded(asset) ? 'select attached' : 'add + select' }}</button>
            </article>
          </div>
        </section>
        <footer class="article-spread-picker-footer"><span>The spread is inserted directly into Markdown as a bounded block.</span></footer>
      </section>
    </div>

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
