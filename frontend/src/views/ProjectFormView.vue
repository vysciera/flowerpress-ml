<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import AudioPlayer from '../components/AudioPlayer.vue'
import ContactSheetWorkstation from '../components/ContactSheetWorkstation.vue'
import ImageOrganizer from '../components/ImageOrganizer.vue'
import MarkdownEditor from '../components/MarkdownEditor.vue'
import PreviewDialog from '../components/PreviewDialog.vue'
import { api, apiUpload } from '../lib/api.js'
import { DEFAULT_IMAGE_URL } from '../lib/defaults.js'
import { renderMarkdown, slugify } from '../lib/text.js'
import { askConfirm } from '../state/confirm.js'
import { openLightbox } from '../state/lightbox.js'
import { navigate, navigationGuard, projectEditSlug, route, routeClick } from '../state/router.js'

const editSlug = projectEditSlug(route.path)
const editing = Boolean(editSlug)
const initializing = ref(editing)
const form = reactive({
  type: 'Collection', title: '', slug: '', date_year: '', description: '', text: '', status: 'Draft',
  publish_at: '', sort_order: 0, group: '', collection_view: 'Slideshow', reading_mode: 'Paged', artifact_layout: 'SideBySide', artifact_subtype: 'image', application_id: '', application_url: '', application_status: 'offline', show_artifact_image_info: true, show_backlinks: true, parent_project_id: '',
  previous_project_id: '', next_project_id: '', related_project_ids: [], password_hint: '', project_password: '', clear_project_password: false,
  working_copy: false, use_exif_dates: false, publish_exif: false,
})
const projectID = ref(null)
const resourceName = ref('')
const originalSlug = ref('')
const originalTitle = ref('')
const originalPath = ref('')
const projectUpdatedAt = ref('')
const projectPasswordProtected = ref(false)
const existing = ref([])
const libraryImages = ref([])
const newImages = ref([])
const existingAssets = ref([])
const newAssets = ref([])
const selectedExistingImages = ref([])
const draggedExistingIndex = ref(-1)
const sequenceHistory = ref([])
const imageSequence = ref([])
const sequencePreviewOpen = ref(false)
const wasPublished = ref(false)
const media = ref([])
const assetLibrary = ref([])
const libraryAssets = ref([])
const assetLibraryOpen = ref(false)
const assetLibraryFilter = ref('all')
const allProjects = ref([])
const revisions = ref([])
const currentThumbnailURL = ref('')
const currentThumbnailImage = ref(null)
const thumbnailChoice = ref('')
const thumbnailFile = ref(null)
const thumbnailPreview = ref('')
const previewOpen = ref(false)
const mediaOpen = ref(false)
const thumbnailMediaOpen = ref(false)
const projectImagePickerOpen = ref(false)
const projectEditorRef = ref(null)
const revisionsOpen = ref(false)
const distractionFree = ref(false)
const collapsed = reactive({ identity: false, content: true, relationships: true, images: true, assets: true, reviewLinks: true })
const contactSheetWorkstationOpen = ref(false)
const imageOrganizerOpen = ref(false)
const currentImagesCollapsed = ref(true)
const reviewLinks = ref([])
const reviewLabel = ref('')
const reviewExpiresValue = ref(1)
const reviewExpiresUnit = ref('days')
const latestReviewURL = ref('')
const error = ref('')
const message = ref('')
const loading = ref(false)
const uploadProgress = ref(0)
const dirty = ref(false)
const autosavedAt = ref('')
let autosaveTimer

const autosaveKey = computed(() => `neworigami-project-autosave:${editing ? editSlug : 'new'}`)
const keptExisting = computed(() => existing.value.filter((image) => image.keep))
const totalImages = computed(() => keptExisting.value.length + libraryImages.value.length + newImages.value.length)
function imageSequenceToken(source, image) {
  if (source === 'existing') return `existing:${image.id}`
  return `${source}:${image.localID}`
}
function currentImageSequenceEntries() {
  return [
    ...keptExisting.value.map((image) => ({ source: 'existing', image, token: imageSequenceToken('existing', image) })),
    ...libraryImages.value.map((image) => ({ source: 'library', image, token: imageSequenceToken('library', image) })),
    ...newImages.value.map((image) => ({ source: 'new', image, token: imageSequenceToken('new', image) })),
  ]
}
function syncImageSequence() {
  const entries = currentImageSequenceEntries()
  const available = new Set(entries.map((entry) => entry.token))
  const preserved = imageSequence.value.filter((token) => available.has(token))
  const seen = new Set(preserved)
  for (const entry of entries) if (!seen.has(entry.token)) { preserved.push(entry.token); seen.add(entry.token) }
  imageSequence.value = preserved
}
const orderedImageEntries = computed(() => {
  const entries = currentImageSequenceEntries()
  const byToken = new Map(entries.map((entry) => [entry.token, entry]))
  const ordered = imageSequence.value.map((token) => byToken.get(token)).filter(Boolean)
  const seen = new Set(ordered.map((entry) => entry.token))
  return [...ordered, ...entries.filter((entry) => !seen.has(entry.token))]
})
const organizerImages = computed(() => orderedImageEntries.value.map(({ source, image, token }) => ({
  id: token,
  url: source === 'new' ? image.preview : image.url,
  title: image.title || image.file?.name || 'untitled',
  date: image.date || '',
})))
const totalAssets = computed(() => existingAssets.value.filter((asset) => asset.keep !== false).length + libraryAssets.value.length + newAssets.value.length)
const artifactHasImages = computed(() => form.type === 'Artifact' && totalImages.value > 0)
const artifactHasAsset = computed(() => form.type === 'Artifact' && totalAssets.value > 0)
const artifactAsset = computed(() => previewAssets.value[0] || null)
const artifactMediaType = computed(() => form.artifact_subtype || 'image')
const artifactLayoutClass = computed(() => form.artifact_layout === 'Stacked' ? 'artifact-layout-stacked' : 'artifact-layout-side-by-side')
const applicationURLScheme = ref('https://')
const applicationURLAddress = computed({
  get: () => form.application_url.trim().replace(/^https?:\/\//i, ''),
  set: (value) => {
    const address = String(value || '').trim().replace(/^https?:\/\//i, '')
    form.application_url = address ? `${applicationURLScheme.value}${address}` : ''
  },
})
const applicationPreviewURL = computed(() => /^https?:\/\//i.test(form.application_url.trim()) ? form.application_url.trim() : '')
function updateApplicationURLScheme() {
  const address = applicationURLAddress.value
  form.application_url = address ? `${applicationURLScheme.value}${address}` : ''
}
const assetUploadAccept = computed(() => {
  if (form.type !== 'Artifact') return '.zip,.mp3,.wav,.flac,.pdf,.odt,.txt,audio/mpeg,audio/wav,audio/flac,application/pdf,application/zip,text/plain'
  return form.artifact_subtype === 'audio' ? '.mp3,.wav,.flac,audio/mpeg,audio/wav,audio/flac' : '.zip,.pdf,.odt,.txt,application/pdf,application/zip,text/plain'
})
const compatibleAssetLibrary = computed(() => assetLibrary.value.filter((asset) => {
  if (form.type !== 'Artifact') return true
  return form.artifact_subtype === 'audio' ? asset.kind === 'audio' : asset.kind !== 'audio'
}))
const assetLibraryTypes = computed(() => [...new Set(compatibleAssetLibrary.value.map((asset) => String(asset.format || asset.kind || '').toLowerCase()).filter(Boolean))].sort())
const filteredAssetLibrary = computed(() => compatibleAssetLibrary.value.filter((asset) => assetLibraryFilter.value === 'all' || String(asset.format || asset.kind || '').toLowerCase() === assetLibraryFilter.value))
const defaultResourceName = computed(() => {
  const generated = slugify(form.title)
  if (editing && form.title === originalTitle.value && resourceName.value) return resourceName.value
  return generated || resourceName.value || (projectID.value ? `project-${projectID.value}` : 'untitled-project')
})
const projectPath = computed(() => `/projects/${form.slug || defaultResourceName.value}`)
const hasDedicatedThumbnail = computed(() => currentThumbnailURL.value && !existing.value.some((image) => image.url === currentThumbnailURL.value))
const relationOptions = computed(() => allProjects.value.filter((project) => project.id !== projectID.value))
const selectedMediaThumbnail = computed(() => {
  if (!thumbnailChoice.value.startsWith('media:')) return null
  const id = thumbnailChoice.value.slice('media:'.length)
  return media.value.find((asset) => String(asset.id) === id) || null
})
const selectedProjectThumbnailImage = computed(() => {
  const [source, id] = thumbnailChoice.value.split(':')
  const list = source === 'existing' ? keptExisting.value : source === 'library' ? libraryImages.value : source === 'new' ? newImages.value : []
  return list.find((item) => String(item.id) === id || String(item.localID) === id) || null
})
const projectThumbnailLabel = computed(() => {
  if (thumbnailChoice.value === 'upload') return thumbnailFile.value?.name || 'dedicated upload'
  if (thumbnailChoice.value === 'preserve') return currentThumbnailImage.value?.title || 'current dedicated thumbnail'
  if (selectedMediaThumbnail.value) return selectedMediaThumbnail.value.title || selectedMediaThumbnail.value.original_name || 'media library image'
  if (selectedProjectThumbnailImage.value) return selectedProjectThumbnailImage.value.title || selectedProjectThumbnailImage.value.file?.name || 'attached project image'
  if (previewImages.value.length) return previewImages.value[0]?.title || 'first attached image'
  return 'Flowerpress default image'
})
const projectThumbnailSource = computed(() => {
  if (thumbnailChoice.value === 'upload') return 'dedicated upload'
  if (thumbnailChoice.value === 'preserve') return 'current dedicated thumbnail'
  if (selectedMediaThumbnail.value) return 'selected from media library'
  if (selectedProjectThumbnailImage.value) return 'selected from project images'
  if (previewImages.value.length) return 'first attached image'
  return 'default thumbnail'
})
function mediaIsAdded(asset) {
  return existing.value.some((image) => image.keep && image.url === asset.url) || libraryImages.value.some((image) => image.url === asset.url)
}
function mediaIsThumbnail(asset) { return thumbnailChoice.value === `media:${asset.id}` }
function assetLibraryKey(asset) { return `${asset.project_id}:${asset.id}` }
function assetLibraryIsAdded(asset) {
  const key = assetLibraryKey(asset)
  if (libraryAssets.value.some((item) => item.source_key === key)) return true
  return Number(asset.project_id) === Number(projectID.value) && existingAssets.value.some((item) => item.keep !== false && item.id === asset.id)
}
function addLibraryAsset(asset) {
  if (assetLibraryIsAdded(asset)) return
  if (form.type === 'Artifact' && totalAssets.value > 0) { error.value = 'artifacts support one asset'; return }
  const item = normalizeAsset({ ...asset, id: '' }, {
    source_project_id: Number(asset.project_id), source_asset_id: asset.id, source_key: assetLibraryKey(asset), reused: true,
  })
  libraryAssets.value.push(item)
  mark()
}
function removeLibraryAsset(index) { libraryAssets.value.splice(index, 1); mark() }
const previewImages = computed(() => orderedImageEntries.value.map(({ source, image }) =>
  toLightboxItem(source === 'new' ? { ...image, url: image.preview } : image),
))
const projectInlineImageEntries = computed(() => [
  ...keptExisting.value.map((image) => ({ source: 'existing', image })),
  ...libraryImages.value.map((image) => ({ source: 'library', image })),
  ...newImages.value.map((image) => ({ source: 'new', image })),
])
const previewAssets = computed(() => [
  ...existingAssets.value.filter((asset) => asset.keep !== false),
  ...libraryAssets.value,
  ...newAssets.value,
])
const previewArtifactAsset = computed(() => previewAssets.value[0] || null)
const previewThumbnail = computed(() => {
  if (thumbnailChoice.value.startsWith('existing:')) {
    const id = thumbnailChoice.value.slice('existing:'.length)
    return previewImages.value.find((image) => String(image.id) === id) || null
  }
  if (thumbnailChoice.value.startsWith('library:')) {
    const id = thumbnailChoice.value.slice('library:'.length)
    return previewImages.value.find((image) => image.localID === id) || null
  }
  if (thumbnailChoice.value.startsWith('new:')) {
    const id = thumbnailChoice.value.slice('new:'.length)
    return previewImages.value.find((image) => image.localID === id) || null
  }
  if (thumbnailChoice.value.startsWith('media:')) {
    const asset = selectedMediaThumbnail.value
    if (!asset) return null
    return toLightboxItem({
      id: asset.id,
      url: asset.poster_url || asset.url,
      poster_url: asset.poster_url || '',
      title: asset.title || asset.original_name || '',
      alt_text: asset.alt_text || form.title || '',
      width: asset.width || 0,
      height: asset.height || 0,
      size_bytes: asset.size_bytes || 0,
      processing_status: asset.processing_status || '',
      animated: Boolean(asset.animated),
      frame_count: Number(asset.frame_count) || 0,
      duration_ms: Number(asset.duration_ms) || 0,
      focal_x: 50,
      focal_y: 50,
    })
  }
  if (thumbnailChoice.value === 'upload' && thumbnailPreview.value) {
    return { url: thumbnailPreview.value, title: form.title, description: '', date: form.date_year, alt_text: form.title, focal_x: 50, focal_y: 50 }
  }
  if (thumbnailChoice.value === 'preserve' && currentThumbnailURL.value) {
    return currentThumbnailImage.value || { url: currentThumbnailURL.value, title: form.title, description: '', date: form.date_year, alt_text: form.title, focal_x: 50, focal_y: 50 }
  }
  return previewImages.value[0] || { url: DEFAULT_IMAGE_URL, title: 'untitled', description: '', date: '', alt_text: 'Flowerpress default image', focal_x: 50, focal_y: 50 }
})

function toLightboxItem(image) {
  return {
    id: image.id || '', localID: image.localID || '', url: image.url, title: image.title || '', date: image.date || '',
    description: image.description || '', alt_text: image.alt_text || image.title || form.title,
    focal_x: Number(image.focal_x) || 50, focal_y: Number(image.focal_y) || 50, article_layout: image.article_layout || 'center',
    deep_link: image.deep_link || '', srcset: image.srcset || '', sources: image.sources || [], width: image.width || 0, height: image.height || 0, size_bytes: image.size_bytes || 0, color_profile: image.color_profile || '', processing_status: image.processing_status || '',
    captured_at: image.captured_at || '', camera: image.camera || '', lens: image.lens || '', exposure: image.exposure || '', iso: image.iso || '',
    animated: Boolean(image.animated), frame_count: Number(image.frame_count) || 0, duration_ms: Number(image.duration_ms) || 0, poster_url: image.poster_url || '',
  }
}
function mark() { dirty.value = true }
function toggleSection(name) { collapsed[name] = !collapsed[name] }
watch(form, mark, { deep: true })
watch(() => form.application_url, (url) => {
  if (/^http:\/\//i.test(String(url || '').trim())) applicationURLScheme.value = 'http://'
  else if (/^https:\/\//i.test(String(url || '').trim())) applicationURLScheme.value = 'https://'
})
watch([existing, libraryImages, newImages], () => { syncImageSequence(); mark() }, { deep: true })
watch([existingAssets, newAssets, thumbnailChoice, thumbnailFile], mark, { deep: true })

function normalizeImage(image, extra = {}) {
  return {
    id: image.id || '', localID: extra.localID || image.localID || crypto.randomUUID?.() || `${Date.now()}-${Math.random()}`,
    url: image.url || '', title: image.title || '', description: image.description || '', date: image.date || '',
    alt_text: image.alt_text || '', focal_x: Number(image.focal_x) || 50, focal_y: Number(image.focal_y) || 50, article_layout: image.article_layout || 'center',
    processing_status: image.processing_status || 'ready', width: image.width || 0, height: image.height || 0,
    size_bytes: image.size_bytes || 0, deep_link: image.deep_link || '', srcset: image.srcset || '', sources: image.sources || [], color_profile: image.color_profile || '', sha256: image.sha256 || '',
    captured_at: image.captured_at || '', camera: image.camera || '', lens: image.lens || '', exposure: image.exposure || '', iso: image.iso || '',
    animated: Boolean(image.animated), frame_count: Number(image.frame_count) || 0, duration_ms: Number(image.duration_ms) || 0, poster_url: image.poster_url || '', ...extra,
  }
}
function assetKindForFile(file) {
  const format = String(file?.name || '').split('.').pop()?.toLowerCase() || ''
  if (['mp3', 'wav', 'flac'].includes(format)) return { kind: 'audio', format }
  if (format === 'zip') return { kind: 'archive', format }
  if (format === 'txt') return { kind: 'text', format }
  return { kind: 'document', format }
}
function normalizeAsset(asset, extra = {}) {
  const detected = assetKindForFile(extra.file)
  const kind = asset.kind || detected.kind || ''
  const format = asset.format || detected.format || ''
  let displayMode = asset.display_mode || (kind === 'audio' || kind === 'text' ? 'inline' : 'downloads')
  if (kind === 'audio' && displayMode === 'viewer') displayMode = 'inline'
  if ((format === 'zip' || format === 'odt') && !['downloads', 'hidden'].includes(displayMode)) displayMode = 'downloads'
  const originalName = asset.original_name || extra.file?.name || ''
  return { id: asset.id || '', localID: extra.localID || crypto.randomUUID?.() || `${Date.now()}-${Math.random()}`,
    title: asset.title || originalName, date: asset.date || '', description: asset.description || '', creator: asset.creator || '',
    kind, format, original_name: originalName,
    size_bytes: asset.size_bytes || extra.file?.size || 0, display_mode: displayMode,
    download_enabled: asset.download_enabled !== false, content_url: asset.content_url || '', download_url: asset.download_url || '', playback_url: asset.playback_url || '',
    duration_seconds: asset.duration_seconds || 0, page_count: asset.page_count || 0, text_preview: asset.text_preview || '', processing_state: asset.processing_state || '', version_count: asset.version_count || 0,
    replacementFile: null, replacementPreview: '', ...extra }
}
function assetPayload(asset, replaceID = '') { return { id: asset.id || '', replace_id: replaceID, title: asset.title || '', date: asset.date || '', description: asset.description || '', creator: asset.creator || '', display_mode: asset.display_mode || 'downloads', download_enabled: asset.download_enabled !== false } }
function assetPresentationOptions(asset) {
  const format = String(asset?.format || '').toLowerCase()
  if (asset?.kind === 'audio') return [{ value: 'inline', label: 'inline player' }, { value: 'downloads', label: 'download only' }, { value: 'hidden', label: 'hidden attachment' }]
  if (format === 'pdf' || format === 'txt') return [{ value: 'inline', label: 'inline preview' }, { value: 'viewer', label: 'document viewer' }, { value: 'downloads', label: 'download only' }, { value: 'hidden', label: 'hidden attachment' }]
  return [{ value: 'downloads', label: 'download only' }, { value: 'hidden', label: 'hidden attachment' }]
}
function humanBytes(value) { const size = Number(value) || 0; if (!size) return ''; if (size < 1024) return `${size} B`; if (size < 1024 ** 2) return `${(size / 1024).toFixed(1)} KB`; if (size < 1024 ** 3) return `${(size / 1024 ** 2).toFixed(1)} MB`; return `${(size / 1024 ** 3).toFixed(2)} GB` }

async function loadSupportingData() {
  const [projectData, mediaData, assetData] = await Promise.all([
    api('/api/projects?admin=1&limit=100'),
    api('/api/media'),
    api('/api/account/assets'),
  ])
  allProjects.value = projectData.projects || []
  media.value = mediaData.media || []
  assetLibrary.value = assetData.assets || []
}

async function loadRevisions() {
  if (!editing) return
  try {
    const data = await api(`/api/projects/${encodeURIComponent(editSlug)}/revisions`)
    revisions.value = data.revisions || []
  } catch {
    revisions.value = []
  }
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
function formatReviewDate(value) {
  return validReviewDate(value) ? new Date(value).toLocaleString() : ''
}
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

async function maybeRestoreAutosave() {
  try {
    const stored = JSON.parse(localStorage.getItem(autosaveKey.value) || 'null')
    if (!stored?.saved_at || !stored?.form) return
    const newerThanProject = !projectUpdatedAt.value || new Date(stored.saved_at) > new Date(projectUpdatedAt.value)
    if (!newerThanProject) return
    const restore = await askConfirm({
      title: 'Restore autosaved changes?',
      message: `An unsaved edit from ${new Date(stored.saved_at).toLocaleString()} is available. Uploaded files cannot be restored and must be selected again.`,
      confirmLabel: 'restore autosave',
    })
    if (!restore) return
    Object.assign(form, stored.form)
    if (Array.isArray(stored.existing) && editing) {
      const byURL = new Map(existing.value.map((image) => [image.url, image]))
      existing.value = stored.existing.map((saved) => ({ ...byURL.get(saved.url), ...saved })).filter((image) => image.url)
    }
    libraryImages.value = Array.isArray(stored.libraryImages) ? stored.libraryImages.map((image) => normalizeImage(image)) : []
    if (Array.isArray(stored.existingAssets)) { const byID = new Map(existingAssets.value.map((asset) => [asset.id, asset])); existingAssets.value = stored.existingAssets.map((saved) => ({ ...byID.get(saved.id), ...saved })).filter((asset) => asset.id) }
    libraryAssets.value = Array.isArray(stored.libraryAssets) ? stored.libraryAssets.map((asset) => normalizeAsset(asset, { source_project_id: asset.source_project_id, source_asset_id: asset.source_asset_id, source_key: asset.source_key, reused: true })) : []
    thumbnailChoice.value = stored.thumbnailChoice || thumbnailChoice.value
    imageSequence.value = Array.isArray(stored.imageSequence) ? stored.imageSequence : imageSequence.value
    syncImageSequence()
    autosavedAt.value = stored.saved_at
    dirty.value = true
  } catch {
    // Ignore invalid local autosave data.
  }
}

async function load() {
  try {
    await loadSupportingData()
    if (editing) {
      const data = await api(`/api/projects/${encodeURIComponent(editSlug)}`)
      const project = data.project
      Object.assign(form, {
        type: project.type, title: project.title, slug: project.slug || '', date_year: project.date_year || '',
        description: project.description, text: project.text, status: project.status,
        publish_at: project.publish_at ? new Date(project.publish_at).toISOString().slice(0, 16) : '',
        sort_order: project.sort_order || 0, group: project.group || '', collection_view: project.collection_view || 'Slideshow', reading_mode: project.reading_mode || 'Paged', artifact_layout: project.artifact_layout || 'SideBySide', artifact_subtype: project.artifact_subtype || (project.assets?.[0]?.kind === 'audio' ? 'audio' : (project.assets?.length ? 'file' : 'image')), application_id: project.application_id || '', application_url: project.application_url || '', application_status: project.application_status || 'offline', show_artifact_image_info: project.show_artifact_image_info !== false, show_backlinks: project.show_backlinks !== false,
        parent_project_id: project.parent_project_id || '', previous_project_id: project.previous_project_id || '',
        next_project_id: project.next_project_id || '', related_project_ids: project.related_project_ids || [], password_hint: project.password_hint || '', project_password: '', clear_project_password: false,
        working_copy: Boolean(project.working_changes), use_exif_dates: false, publish_exif: false,
      })
      projectID.value = project.id
      resourceName.value = project.resource_name || ''
      originalSlug.value = project.slug || ''
      originalTitle.value = project.title
      originalPath.value = project.link_url
      projectUpdatedAt.value = project.updated_at
      projectPasswordProtected.value = Boolean(project.password_protected)
      wasPublished.value = project.status === 'Published' || Boolean(project.working_changes)
      existingAssets.value = (project.assets || []).map((asset) => normalizeAsset(asset, { keep: true }))
      const images = project.images?.length ? project.images : (project.image_urls || []).map((url) => ({ url }))
      existing.value = images.map((image) => normalizeImage(image, { keep: true }))
      currentThumbnailURL.value = project.thumbnail_url || project.image_url || ''
      currentThumbnailImage.value = project.thumbnail_image || null
      const selected = existing.value.find((image) => String(image.id) === String(project.thumbnail_image?.id) || image.url === currentThumbnailURL.value)
      const selectedMedia = media.value.find((asset) => asset.url === currentThumbnailURL.value)
      thumbnailChoice.value = selected ? `existing:${selected.id}` : (selectedMedia ? `media:${selectedMedia.id}` : (currentThumbnailURL.value ? 'preserve' : ''))
      ensureThumbnailChoice()
      syncImageSequence()
      await Promise.all([loadRevisions(), loadReviewLinks()])
    }
    await maybeRestoreAutosave()
    await nextTick()
    if (!autosavedAt.value) dirty.value = false
  } catch (caught) {
    error.value = caught.message
  } finally {
    initializing.value = false
  }
}

function saveAutosave() {
  if (!dirty.value) return
  const saved = {
    saved_at: new Date().toISOString(), form: JSON.parse(JSON.stringify(form)),
    existing: existing.value.map(({ file, preview, ...image }) => image),
    libraryImages: libraryImages.value.map(({ file, preview, ...image }) => image),
    existingAssets: existingAssets.value.map(({ file, replacementFile, replacementPreview, ...asset }) => asset),
    libraryAssets: libraryAssets.value.map(({ file, replacementFile, replacementPreview, ...asset }) => asset),
    thumbnailChoice: thumbnailChoice.value, imageSequence: imageSequence.value,
  }
  localStorage.setItem(autosaveKey.value, JSON.stringify(saved))
  autosavedAt.value = saved.saved_at
}

onMounted(async () => {
  await load()
  autosaveTimer = window.setInterval(saveAutosave, 2500)
  navigationGuard.value = () => dirty.value ? 'You have unsaved project changes that will be lost.' : ''
})
onBeforeUnmount(() => {
  navigationGuard.value = null
  window.clearInterval(autosaveTimer)
  newImages.value.forEach((item) => URL.revokeObjectURL(item.preview))
  newAssets.value.forEach((item) => item.preview && URL.revokeObjectURL(item.preview))
  existingAssets.value.forEach((item) => item.replacementPreview && URL.revokeObjectURL(item.replacementPreview))
  if (thumbnailPreview.value) URL.revokeObjectURL(thumbnailPreview.value)
})

async function selectProjectType(next) {
  if (next === form.type) return
  const needsWarning = form.type === 'Collection' && next === 'Document' && totalImages.value > 1
  if (needsWarning) {
    const confirmed = await askConfirm({
      title: 'Change project type?',
      message: 'The collection images will remain attached, but only the selected thumbnail will appear beside the document text.',
      confirmLabel: 'change type',
    })
    if (!confirmed) return
  }
  form.type = next
  if (next === 'Artifact' && !form.artifact_subtype) form.artifact_subtype = 'image'
  if (next === 'Application' && !form.application_status) form.application_status = 'offline'
  mark()
}

function artifactSubtypeChange() {
  if (form.type !== 'Artifact') return
  error.value = ''
  if (form.artifact_subtype === 'image') {
    existingAssets.value.forEach((asset) => { asset.keep = false; clearAssetReplacement(asset) })
    newAssets.value.forEach((asset) => asset.preview && URL.revokeObjectURL(asset.preview))
    newAssets.value = []
    libraryAssets.value = []
  } else {
    existing.value.forEach((image) => { image.keep = false })
    libraryImages.value = []
    newImages.value.forEach((image) => URL.revokeObjectURL(image.preview))
    newImages.value = []
    const wantsAudio = form.artifact_subtype === 'audio'
    existingAssets.value.forEach((asset) => {
      const compatible = wantsAudio ? asset.kind === 'audio' : asset.kind !== 'audio'
      if (!compatible) { asset.keep = false; clearAssetReplacement(asset) }
    })
    newAssets.value = newAssets.value.filter((asset) => wantsAudio ? asset.kind === 'audio' : asset.kind !== 'audio')
    libraryAssets.value = libraryAssets.value.filter((asset) => wantsAudio ? asset.kind === 'audio' : asset.kind !== 'audio')
  }
  ensureThumbnailChoice()
  mark()
}

function makeNewImage(file) {
  return normalizeImage({}, {
    file, preview: URL.createObjectURL(file), title: '', description: '', date: '', alt_text: '', focal_x: 50, focal_y: 50,
  })
}
function selectImages(event) {
  let files = [...(event.target.files || [])]
  if (files.some((file) => file.webkitRelativePath)) files.sort((left, right) => (left.webkitRelativePath || left.name).localeCompare(right.webkitRelativePath || right.name, undefined, { numeric: true, sensitivity: 'base' }))
  if (form.type === 'Artifact') {
    if (form.artifact_subtype !== 'image') {
      error.value = 'only image artifacts can contain project images'
      event.target.value = ''
      return
    }
    if (artifactHasAsset.value) {
      error.value = 'remove the artifact file before adding images'
      event.target.value = ''
      return
    }
    const remaining = Math.max(0, 3 - totalImages.value)
    if (files.length > remaining) error.value = 'artifacts support up to three images'
    files = files.slice(0, remaining)
  }
  newImages.value.push(...files.map(makeNewImage))
  event.target.value = ''
  ensureThumbnailChoice()
  mark()
}
function selectAssets(event) {
  let files = [...(event.target.files || [])]
  if (form.type === 'Artifact') {
    if (form.artifact_subtype === 'image') {
      error.value = 'image artifacts cannot contain audio or file assets'
      event.target.value = ''
      return
    }
    if (artifactHasImages.value) {
      error.value = 'remove the artifact images before adding a file'
      event.target.value = ''
      return
    }
    const remaining = Math.max(0, 1 - totalAssets.value)
    files = files.filter((file) => {
      const audio = file.type.startsWith('audio/') || /\.(mp3|wav|flac)$/i.test(file.name)
      return form.artifact_subtype === 'audio' ? audio : !audio
    })
    if (!files.length) error.value = form.artifact_subtype === 'audio' ? 'select an audio file' : 'select a non-audio file'
    if (files.length > remaining) error.value = 'artifacts support one asset'
    files = files.slice(0, remaining)
  }
  newAssets.value.push(...files.map((file) => normalizeAsset({}, { file, preview: file.type.startsWith('audio/') ? URL.createObjectURL(file) : '' })))
  event.target.value = ''; mark()
}
function removeNewAsset(index) { const item = newAssets.value[index]; if (item?.preview) URL.revokeObjectURL(item.preview); newAssets.value.splice(index, 1); mark() }
function clearAssetReplacement(asset) { if (asset.replacementPreview) URL.revokeObjectURL(asset.replacementPreview); asset.replacementFile = null; asset.replacementPreview = ''; mark() }
function selectAssetReplacement(asset, event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  clearAssetReplacement(asset)
  asset.replacementFile = file
  asset.replacementPreview = file.type.startsWith('audio/') ? URL.createObjectURL(file) : ''
  asset.keep = true
  mark()
}
function toggleExistingAsset(asset) {
  if (form.type === 'Artifact' && asset.keep === false && artifactHasImages.value) { error.value = 'remove the artifact images before restoring this file'; return }
  if (asset.keep) clearAssetReplacement(asset)
  asset.keep = !asset.keep
  mark()
}
function addMedia(asset) {
  if (form.type === 'Artifact' && artifactHasAsset.value) { error.value = 'remove the artifact file before adding images'; return }
  if (form.type === 'Artifact' && totalImages.value >= 3) { error.value = 'artifacts support up to three images'; return }
  const retained = existing.value.find((image) => image.url === asset.url)
  if (retained) {
    retained.keep = true
    ensureThumbnailChoice()
    mark()
    return
  }
  if (libraryImages.value.some((image) => image.url === asset.url)) return
  libraryImages.value.push(normalizeImage({
    url: asset.url, title: asset.title || '', alt_text: asset.alt_text || '', width: asset.width,
    height: asset.height, size_bytes: asset.size_bytes, processing_status: asset.processing_status,
    srcset: asset.srcset || '', sources: asset.sources || [], animated: Boolean(asset.animated),
    frame_count: Number(asset.frame_count) || 0, duration_ms: Number(asset.duration_ms) || 0,
    poster_url: asset.poster_url || '',
  }, { mediaAssetID: asset.id }))
  ensureThumbnailChoice()
  mark()
}
function ensureInlineImageID(image) {
  if (!image.id) {
    const token = globalThis.crypto?.randomUUID?.() || `${Date.now()}-${Math.random().toString(16).slice(2)}`
    image.id = `project-image-${token}`.toLowerCase().replace(/[^a-z0-9._:-]+/g, '-')
  }
  if (!image.article_layout) image.article_layout = 'center'
  return image.id
}
function insertProjectImage(image) {
  const id = ensureInlineImageID(image)
  projectEditorRef.value?.insertBlock(`::: image ${id}`)
  projectImagePickerOpen.value = false
  mark()
}
function addAndInsertMedia(asset) {
  let image = existing.value.find((item) => item.keep && item.url === asset.url) || libraryImages.value.find((item) => item.url === asset.url)
  if (!image) {
    addMedia(asset)
    image = existing.value.find((item) => item.keep && item.url === asset.url) || libraryImages.value.find((item) => item.url === asset.url)
  }
  if (image) insertProjectImage(image)
}

function sequenceKey(item) { return String(item?.id || item?.localID || item?.url || item?.file?.name || '') }
function recordSequenceState() {
  const state = {
    existing: existing.value.map(sequenceKey),
    library: libraryImages.value.map(sequenceKey),
    fresh: newImages.value.map(sequenceKey),
  }
  const previous = sequenceHistory.value.at(-1)
  if (previous && JSON.stringify(previous) === JSON.stringify(state)) return
  sequenceHistory.value = [...sequenceHistory.value.slice(-19), state]
}
function restoreSequence(list, order) {
  const positions = new Map(order.map((key, index) => [key, index]))
  return [...list].sort((left, right) => (positions.get(sequenceKey(left)) ?? 999999) - (positions.get(sequenceKey(right)) ?? 999999))
}
function undoSequence() {
  const history = [...sequenceHistory.value]
  const state = history.pop()
  if (!state) return
  existing.value = restoreSequence(existing.value, state.existing)
  libraryImages.value = restoreSequence(libraryImages.value, state.library)
  newImages.value = restoreSequence(newImages.value, state.fresh)
  sequenceHistory.value = history
  mark()
}
function reorder(listRef, index, delta) {
  const target = index + delta
  if (target < 0 || target >= listRef.value.length) return
  recordSequenceState()
  const copy = [...listRef.value]
  ;[copy[index], copy[target]] = [copy[target], copy[index]]
  listRef.value = copy
  mark()
}
function moveExisting(index, delta) { reorder(existing, index, delta) }
function moveLibrary(index, delta) { reorder(libraryImages, index, delta) }
function moveNew(index, delta) { reorder(newImages, index, delta) }
function moveExistingAsset(index, delta) { reorder(existingAssets, index, delta) }
function moveLibraryAsset(index, delta) { reorder(libraryAssets, index, delta) }
function moveNewAsset(index, delta) { reorder(newAssets, index, delta) }
function moveTo(listRef, index, rawTarget) {
  const target = Math.max(0, Math.min(listRef.value.length - 1, Number(rawTarget) - 1))
  if (!Number.isFinite(target) || target === index) return
  recordSequenceState(); const copy = [...listRef.value]; const [item] = copy.splice(index, 1); copy.splice(target, 0, item); listRef.value = copy; mark()
}
function dragExistingStart(index, event) {
  draggedExistingIndex.value = index
  event.dataTransfer.effectAllowed = 'move'
  event.dataTransfer.setData('text/plain', String(index))
}
function dropExisting(target) {
  const source = draggedExistingIndex.value
  draggedExistingIndex.value = -1
  if (source < 0 || source >= existing.value.length || source === target) return
  recordSequenceState()
  const copy = [...existing.value]
  const [image] = copy.splice(source, 1)
  copy.splice(target, 0, image)
  existing.value = copy
  mark()
}
function moveSelectedExisting(edge) {
  const selected = new Set(selectedExistingImages.value.map(String))
  if (!selected.size) return
  recordSequenceState()
  const moving = existing.value.filter((image) => selected.has(String(image.id)))
  const remaining = existing.value.filter((image) => !selected.has(String(image.id)))
  existing.value = edge === 'start' ? [...moving, ...remaining] : [...remaining, ...moving]
  mark()
}

function moveSelectedExistingStep(delta) {
  const selected = new Set(selectedExistingImages.value.map(String))
  if (!selected.size) return
  recordSequenceState()
  const copy = [...existing.value]
  if (delta < 0) {
    for (let index = 1; index < copy.length; index++) {
      if (selected.has(String(copy[index].id)) && !selected.has(String(copy[index - 1].id))) [copy[index - 1], copy[index]] = [copy[index], copy[index - 1]]
    }
  } else {
    for (let index = copy.length - 2; index >= 0; index--) {
      if (selected.has(String(copy[index].id)) && !selected.has(String(copy[index + 1].id))) [copy[index], copy[index + 1]] = [copy[index + 1], copy[index]]
    }
  }
  existing.value = copy
  mark()
}
function imageSequenceKeydown(event, listRef, index) {
  if (!event.altKey) return
  if (event.key === 'ArrowUp') { event.preventDefault(); reorder(listRef, index, -1) }
  if (event.key === 'ArrowDown') { event.preventDefault(); reorder(listRef, index, 1) }
}

function sortExisting(field) {
  recordSequenceState()
  existing.value = [...existing.value].sort((left, right) => String(left[field] || '').localeCompare(String(right[field] || ''), undefined, { numeric: true, sensitivity: 'base' }))
  mark()
}
function reverseList(listRef) { recordSequenceState(); listRef.value = [...listRef.value].reverse(); mark() }
function sortNewByName() { recordSequenceState(); newImages.value = [...newImages.value].sort((a, b) => a.file.name.localeCompare(b.file.name, undefined, { numeric: true })); mark() }
function applyImageOrganization({ order, selectedIds }) {
  recordSequenceState()
  imageSequence.value = (order || []).map(String)
  const positions = new Map(imageSequence.value.map((token, index) => [token, index]))
  existing.value = [...existing.value].sort((left, right) => (positions.get(imageSequenceToken('existing', left)) ?? 999999) - (positions.get(imageSequenceToken('existing', right)) ?? 999999))
  libraryImages.value = [...libraryImages.value].sort((left, right) => (positions.get(imageSequenceToken('library', left)) ?? 999999) - (positions.get(imageSequenceToken('library', right)) ?? 999999))
  newImages.value = [...newImages.value].sort((left, right) => (positions.get(imageSequenceToken('new', left)) ?? 999999) - (positions.get(imageSequenceToken('new', right)) ?? 999999))
  selectedExistingImages.value = (selectedIds || []).filter((id) => String(id).startsWith('existing:')).map((id) => String(id).slice('existing:'.length))
  imageOrganizerOpen.value = false
  mark()
}
function serverImageSequence() {
  syncImageSequence()
  return imageSequence.value.map((token) => {
    if (token.startsWith('existing:')) return token
    if (token.startsWith('library:')) {
      const localID = token.slice('library:'.length)
      return `library:${libraryImages.value.findIndex((image) => image.localID === localID)}`
    }
    if (token.startsWith('new:')) {
      const localID = token.slice('new:'.length)
      return `new:${newImages.value.findIndex((image) => image.localID === localID)}`
    }
    return ''
  }).filter((token) => !token.endsWith(':-1') && token)
}
function toggleExisting(image) {
  if (form.type === 'Artifact' && !image.keep && artifactHasAsset.value) { error.value = 'remove the artifact file before restoring this image'; return }
  image.keep = !image.keep
  ensureThumbnailChoice()
  mark()
}
function removeLibrary(index) { libraryImages.value.splice(index, 1); ensureThumbnailChoice(); mark() }
function removeNew(index) {
  URL.revokeObjectURL(newImages.value[index].preview)
  newImages.value.splice(index, 1)
  ensureThumbnailChoice()
  mark()
}
function setFocal(event, image) {
  const bounds = event.currentTarget.getBoundingClientRect()
  image.focal_x = Math.round(((event.clientX - bounds.left) / bounds.width) * 100)
  image.focal_y = Math.round(((event.clientY - bounds.top) / bounds.height) * 100)
  mark()
}
function ensureThumbnailChoice() {
  const choice = thumbnailChoice.value
  if (choice.startsWith('existing:')) {
    const id = choice.slice('existing:'.length)
    if (existing.value.some((image) => image.keep && String(image.id) === id)) return
  }
  if (choice.startsWith('library:')) {
    const id = choice.slice('library:'.length)
    if (libraryImages.value.some((image) => image.localID === id)) return
  }
  if (choice.startsWith('new:')) {
    const id = choice.slice('new:'.length)
    if (newImages.value.some((image) => image.localID === id)) return
  }
  if (choice.startsWith('media:')) {
    const id = choice.slice('media:'.length)
    if (media.value.some((asset) => String(asset.id) === id)) return
  }
  if (choice === 'upload' && thumbnailFile.value) return
  if (choice === 'preserve' && hasDedicatedThumbnail.value) return
  if (keptExisting.value.length) thumbnailChoice.value = `existing:${keptExisting.value[0].id}`
  else if (libraryImages.value.length) thumbnailChoice.value = `library:${libraryImages.value[0].localID}`
  else if (newImages.value.length) thumbnailChoice.value = `new:${newImages.value[0].localID}`
  else if (hasDedicatedThumbnail.value) thumbnailChoice.value = 'preserve'
  else thumbnailChoice.value = ''
}
function selectMediaThumbnail(asset) {
  thumbnailChoice.value = `media:${asset.id}`
  thumbnailMediaOpen.value = false
  mark()
}
function selectThumbnail(event) {
  const file = event.target.files?.[0]
  if (!file) return
  if (thumbnailPreview.value) URL.revokeObjectURL(thumbnailPreview.value)
  thumbnailFile.value = file
  thumbnailPreview.value = URL.createObjectURL(file)
  thumbnailChoice.value = 'upload'
  event.target.value = ''
  mark()
}
function removeThumbnailUpload() {
  if (thumbnailPreview.value) URL.revokeObjectURL(thumbnailPreview.value)
  thumbnailFile.value = null
  thumbnailPreview.value = ''
  ensureThumbnailChoice()
  mark()
}
function fileProgress(index) {
  const count = Math.max(newImages.value.length + (thumbnailFile.value ? 1 : 0), 1)
  return Math.max(0, Math.min(100, uploadProgress.value * count - index * 100))
}
function appendProjectFields(data, statusOverride, workingCopy = false) {
  const payload = { ...form, status: statusOverride || form.status, working_copy: workingCopy }
  Object.entries(payload).forEach(([key, value]) => {
    if (key === 'show_backlinks') data.append('hide_backlinks', value ? 'false' : 'true')
    else if (key === 'show_artifact_image_info') data.append('hide_artifact_image_info', value ? 'false' : 'true')
    else if (key === 'related_project_ids') data.append(key, JSON.stringify(value || []))
    else data.append(key, value ?? '')
  })
}
function imagePayload(image) {
  return {
    id: image.id || '', url: image.url || '', title: image.title || '', description: image.description || '', date: image.date || '',
    alt_text: image.alt_text || '', focal_x: Number(image.focal_x) || 50, focal_y: Number(image.focal_y) || 50, article_layout: image.article_layout || 'center',
  }
}

async function submit(statusOverride, workingCopy = false) {
  error.value = ''
  message.value = ''
  const effectiveStatus = statusOverride || form.status
  if (form.type === 'Artifact') {
    if (form.artifact_subtype === 'image') {
      if (totalImages.value > 3) { error.value = 'image artifacts support up to three images'; return }
      if (totalAssets.value) { error.value = 'image artifacts cannot contain audio or file assets'; return }
    } else {
      if (totalImages.value) { error.value = `${form.artifact_subtype} artifacts cannot contain project images`; return }
      if (totalAssets.value > 1) { error.value = 'artifacts support one asset'; return }
      const asset = previewAssets.value[0]
      if (asset && form.artifact_subtype === 'audio' && asset.kind !== 'audio') { error.value = 'audio artifacts require an audio file'; return }
      if (asset && form.artifact_subtype === 'file' && asset.kind === 'audio') { error.value = 'file artifacts require a non-audio file'; return }
    }
  }
  if (effectiveStatus !== 'Draft') {
    if (form.type === 'Artifact' && form.artifact_subtype === 'image' && !totalImages.value) { error.value = 'add at least one image before publishing'; return }
    if (form.type === 'Artifact' && form.artifact_subtype !== 'image' && !totalAssets.value) { error.value = `add a ${form.artifact_subtype} asset before publishing`; return }
    if (form.type !== 'Artifact' && !form.text.trim()) { error.value = 'content is required before publishing'; return }
    if (form.type === 'Collection' && !totalImages.value) { error.value = 'collections require at least one image before publishing'; return }
    if (form.type === 'Application' && !form.application_url.trim()) { error.value = 'applications require a public URL before publishing'; return }
  }
  let preserveRedirect = true
  if (editing && (form.slug !== originalSlug.value || projectPath.value !== originalPath.value)) {
    const resourceLabel = form.type === 'Artifact' ? 'artifact' : 'project'
    const choice = await askConfirm({
      title: `Change ${resourceLabel} URL?`,
      message: `The ${resourceLabel} will be available at ${projectPath.value}. Choose whether the previous address should continue redirecting here.`,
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
    appendProjectFields(data, statusOverride, workingCopy)
    data.append('preserve_redirect', preserveRedirect ? 'true' : 'false')
    data.append('existing_images', JSON.stringify(keptExisting.value.map(imagePayload)))
    data.append('library_images', JSON.stringify(libraryImages.value.map(imagePayload)))
    data.append('new_image_metadata', JSON.stringify(newImages.value.map(imagePayload)))
    data.append('image_sequence', JSON.stringify(serverImageSequence()))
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
    const retainedAssetList = existingAssets.value.filter((asset) => asset.keep !== false)
    const replacementAssets = retainedAssetList.filter((asset) => asset.replacementFile)
    const uploadingAssets = [...newAssets.value, ...replacementAssets]
    data.append('existing_assets', JSON.stringify(retainedAssetList.map((asset) => assetPayload(asset))))
    data.append('library_assets', JSON.stringify(libraryAssets.value.map((asset) => ({
      project_id: asset.source_project_id, asset_id: asset.source_asset_id, ...assetPayload(asset),
    }))))
    data.append('new_asset_metadata', JSON.stringify(uploadingAssets.map((asset) => assetPayload(asset, asset.replacementFile ? asset.id : ''))))
    uploadingAssets.forEach((asset) => data.append('assets', asset.file || asset.replacementFile))
    const endpoint = editing ? `/api/projects/${encodeURIComponent(editSlug)}` : '/api/projects'
    const result = await apiUpload(endpoint, { method: editing ? 'PUT' : 'POST', body: data, onProgress: (value) => { uploadProgress.value = value } })
    localStorage.removeItem(autosaveKey.value)
    dirty.value = false
    await navigate(result.project.link_url, { bypassGuard: true })
  } catch (caught) {
    error.value = caught.message
  } finally {
    loading.value = false
  }
}

async function duplicate() {
  try {
    const data = await api(`/api/projects/${encodeURIComponent(editSlug)}/duplicate`, { method: 'POST' })
    await navigate(data.project.edit_url, { bypassGuard: true })
  } catch (caught) { error.value = caught.message }
}
async function removeProject() {
  const confirmed = await askConfirm({ title: 'Delete project?', message: 'The project and its revision history will be removed. Shared media remains available.', confirmLabel: 'delete project', danger: true })
  if (!confirmed) return
  try {
    await api(`/api/projects/${encodeURIComponent(editSlug)}`, { method: 'DELETE' })
    localStorage.removeItem(autosaveKey.value)
    dirty.value = false
    await navigate('/account', { bypassGuard: true })
  } catch (caught) { error.value = caught.message }
}
function revisionChanges(revision) {
  const snapshot = revision.project || {}
  const fields = [
    ['type', snapshot.type, form.type], ['title', snapshot.title, form.title], ['slug', snapshot.slug || '', form.slug || ''],
    ['date', snapshot.date_year || '', form.date_year || ''], ['description', snapshot.description || '', form.description || ''],
    ['content', snapshot.text || '', form.text || ''], ['status', snapshot.status || '', form.status || ''],
    ['group', snapshot.group || '', form.group || ''], ['sort order', Number(snapshot.sort_order) || 0, Number(form.sort_order) || 0],
    ['collection view', snapshot.collection_view || 'Slideshow', form.collection_view || 'Slideshow'], ['reading mode', snapshot.reading_mode || 'Paged', form.reading_mode || 'Paged'], ['artifact layout', snapshot.artifact_layout || 'SideBySide', form.artifact_layout || 'SideBySide'], ['artifact subtype', snapshot.artifact_subtype || 'image', form.artifact_subtype || 'image'], ['artifact image information', snapshot.show_artifact_image_info !== false, form.show_artifact_image_info !== false], ['backlinks visibility', snapshot.show_backlinks !== false, form.show_backlinks !== false],
    ['relationships', JSON.stringify([snapshot.parent_project_id || 0, snapshot.previous_project_id || 0, snapshot.next_project_id || 0, snapshot.related_project_ids || []]), JSON.stringify([Number(form.parent_project_id) || 0, Number(form.previous_project_id) || 0, Number(form.next_project_id) || 0, form.related_project_ids || []])],
    ['images', JSON.stringify((snapshot.images || []).map((image) => [image.url, image.title, image.date, image.description, image.alt_text, image.focal_x, image.focal_y])), JSON.stringify(previewImages.value.map((image) => [image.url, image.title, image.date, image.description, image.alt_text, image.focal_x, image.focal_y]))],
    ['thumbnail', snapshot.thumbnail_url || snapshot.image_url || '', previewThumbnail.value?.url || ''],
    ['files', JSON.stringify((snapshot.assets || []).map((asset) => [asset.id, asset.title, asset.display_mode, asset.download_enabled])), JSON.stringify([...existingAssets.value.filter((asset) => asset.keep !== false), ...libraryAssets.value, ...newAssets.value].map((asset) => [asset.id || asset.source_key || asset.localID, asset.title, asset.display_mode, asset.download_enabled]))],
  ]
  return fields.filter(([, left, right]) => left !== right).map(([label]) => label)
}

async function restoreRevision(revision) {
  const confirmed = await askConfirm({ title: 'Restore revision?', message: `Restore the saved state from ${new Date(revision.created_at).toLocaleString()}? The current state will be preserved as another revision.`, confirmLabel: 'restore' })
  if (!confirmed) return
  try {
    await api(`/api/projects/${encodeURIComponent(editSlug)}/revisions/${revision.id}`, { method: 'POST' })
    localStorage.removeItem(autosaveKey.value)
    dirty.value = false
    window.location.reload()
  } catch (caught) { error.value = caught.message }
}
</script>

<template>
  <section class="numbered-page project-editor project-editor--refreshed">
    <form v-if="!initializing" @submit.prevent="submit()">
      <header class="project-editor-header">
        <div><h1>account / {{ editing ? 'edit project' : 'new project' }}</h1><p>{{ projectPath }}</p></div>
        <a href="/account" @click="routeClick($event, '/account')">← back to dashboard</a>
      </header>
      <FlashMessage :message="error" kind="error" />
      <FlashMessage :message="message" />

      <div class="project-editor-grid">
        <section class="editor-panel editor-panel--wide editor-panel--actions publishing-routing-panel">
          <header><span>01</span><div><h2>project setup</h2><p>Choose the project form, visitor presentation, publication state, and route.</p></div></header>
          <div class="project-setup-grid">
            <section class="project-setup-block project-setup-type">
              <h3>type / view</h3>
              <div class="segmented project-type-selector" role="group" aria-label="Project type">
                <button type="button" :class="{ active: form.type === 'Document' }" :aria-pressed="form.type === 'Document'" @click="selectProjectType('Document')">document</button>
                <button type="button" :class="{ active: form.type === 'Collection' }" :aria-pressed="form.type === 'Collection'" @click="selectProjectType('Collection')">collection</button>
                <button type="button" :class="{ active: form.type === 'Artifact' }" :aria-pressed="form.type === 'Artifact'" @click="selectProjectType('Artifact')">artifact</button>
                <button type="button" :class="{ active: form.type === 'Application' }" :aria-pressed="form.type === 'Application'" @click="selectProjectType('Application')">application</button>
              </div>
              <div class="project-view-setting">
                <label v-if="form.type === 'Collection'">visitor presentation
                  <select v-model="form.collection_view"><option>Slideshow</option><option>Vertical</option><option>Grid</option><option value="ContactSheet">contact sheet</option><option>Interspersed</option></select>
                </label>
                <label v-else-if="form.type === 'Document'">document presentation
                  <select v-model="form.reading_mode"><option>Paged</option><option>Continuous</option></select>
                </label>
                <label v-else-if="form.type === 'Artifact'">artifact subtype
                  <select v-model="form.artifact_subtype" aria-label="Artifact subtype" @change="artifactSubtypeChange"><option value="image">image</option><option value="audio">audio</option><option value="file">file</option></select>
                </label>
                <template v-else-if="form.type === 'Application'">
                  <span class="application-view-summary">Flowerpress presents the project record; the application launches on its Microgarden-hosted address.</span>
                </template>
                <small>Presentation is authored here. Visitors see the selected view without an alternate reading-mode control.</small>
              </div>
            </section>
            <section v-if="form.type === 'Application'" class="project-setup-block application-binding-editor">
              <h3>application / microgarden</h3>
              <label>deployment reference<input v-model.trim="form.application_id" maxlength="160" placeholder="flowers"></label>
              <label class="application-url-field">public application URL
                <span class="application-url-control">
                  <select v-model="applicationURLScheme" aria-label="Application URL scheme" @change="updateApplicationURLScheme"><option value="https://">https://</option><option value="http://">http://</option></select>
                  <input v-model="applicationURLAddress" type="text" inputmode="url" maxlength="2040" placeholder="flowers.example.com">
                </span>
              </label>
              <label>runtime state<select v-model="form.application_status"><option value="online">online</option><option value="starting">starting</option><option value="offline">offline</option><option value="unavailable">unavailable</option></select></label>
              <small>The deployment reference and state are manual in this first pass. The public URL is the only value visitors need to launch the application.</small>
            </section>
            <section class="project-setup-block project-setup-thumbnail">
              <h3>dedicated thumbnail</h3>
              <div class="project-thumbnail-selected">
                <img :src="previewThumbnail?.poster_url || previewThumbnail?.url || DEFAULT_IMAGE_URL" :alt="previewThumbnail?.alt_text || form.title || 'Project thumbnail preview'" :style="{ objectPosition: `${previewThumbnail?.focal_x || 50}% ${previewThumbnail?.focal_y || 50}%` }">
                <div><strong>{{ projectThumbnailLabel }}</strong><span>{{ projectThumbnailSource }}</span></div>
              </div>
              <div class="thumbnail-setup-grid thumbnail-setup-grid--preview">
                <label v-if="hasDedicatedThumbnail && thumbnailChoice !== 'preserve'" class="thumbnail-source-option"><input v-model="thumbnailChoice" type="radio" value="preserve"><span>restore current dedicated thumbnail</span></label>
                <div class="thumbnail-setup-actions">
                  <label class="thumbnail-upload-button">upload thumbnail<input class="visually-hidden" type="file" accept="image/jpeg,image/png,image/gif,image/webp" @change="selectThumbnail"></label>
                  <button type="button" @click="thumbnailMediaOpen = !thumbnailMediaOpen">{{ thumbnailMediaOpen ? 'close media library' : 'select existing media' }}</button>
                  <button v-if="thumbnailFile" type="button" @click="removeThumbnailUpload">remove upload</button>
                </div>
              </div>
              <div v-if="thumbnailMediaOpen" class="media-picker thumbnail-media-picker">
                <article v-for="asset in media" :key="asset.id" :class="{ selected: mediaIsThumbnail(asset) }">
                  <img :src="asset.poster_url || asset.url" :alt="asset.alt_text || asset.title || asset.original_name">
                  <span>{{ asset.title || asset.original_name || asset.path }}</span>
                  <small>{{ asset.width }}×{{ asset.height }} · {{ asset.usage_count }} use{{ asset.usage_count === 1 ? '' : 's' }}</small>
                  <button type="button" :disabled="mediaIsThumbnail(asset)" @click="selectMediaThumbnail(asset)">{{ mediaIsThumbnail(asset) ? 'selected' : 'use thumbnail' }}</button>
                </article>
              </div>
              <small>{{ form.type === 'Artifact' && artifactHasAsset ? 'Used as the audio cover or file icon. Defaults to favicon.ico when omitted.' : 'Choose a reusable media item, upload a dedicated image, or use an attached image below.' }}</small>
            </section>
            <section class="project-setup-block project-setup-publication">
              <h3>publication</h3>
              <label>publication state
                <select v-model="form.status"><option>Draft</option><option>Published</option><option>Unlisted</option><option>Scheduled</option><option>Archived</option></select>
              </label>
              <label v-if="form.status === 'Scheduled'">publish at<input v-model="form.publish_at" type="datetime-local" required></label>
              <small>Unlisted projects remain available by direct URL. Archived projects are omitted from the primary archive.</small>
              <div class="editor-actions project-action-stack publication-actions">
                <button type="submit" :disabled="loading">{{ loading ? 'saving...' : (editing ? 'update project' : 'create project') }}</button>
                <button type="button" :disabled="loading" @click="submit('Draft')">save as draft</button>
                <button v-if="editing && wasPublished" type="button" :disabled="loading" @click="submit('Draft', true)">save working copy</button>
                <button type="button" :disabled="loading" @click="previewOpen = true">preview</button>
                <button v-if="editing" type="button" :disabled="loading" @click="duplicate">duplicate</button>
                <button v-if="editing" type="button" class="danger-button" :disabled="loading" @click="removeProject">delete project</button>
              </div>
              <p class="autosave-status">{{ autosavedAt ? `local autosave: ${new Date(autosavedAt).toLocaleTimeString()}` : 'local autosave begins after the first change' }}</p>
            </section>
            <section class="project-setup-block project-setup-routing">
              <h3>routing / access</h3>
              <label>custom slug<input v-model="form.slug" pattern="(?=.*[a-z])[a-z0-9]+(?:-[a-z0-9]+)*" placeholder="optional-project-url"><small>Current address: {{ projectPath }}</small></label>
              <label>project password<input v-model="form.project_password" type="password" autocomplete="new-password" placeholder="leave blank to preserve / disable"></label>
              <label>password hint<input v-model="form.password_hint" placeholder="optional public hint"></label>
              <label v-if="editing && projectPasswordProtected"><input v-model="form.clear_project_password" type="checkbox"> remove existing project password</label>
            </section>
          </div>
        </section>

        <section class="editor-panel editor-panel--wide identity-description-panel">
          <header><span>02</span><div><h2>identity / description</h2><p>Title, date, archive placement, and optional descriptive text.</p></div><button type="button" class="section-collapse-arrow" :aria-expanded="!collapsed.identity" :aria-label="collapsed.identity ? 'expand identity and description' : 'collapse identity and description'" @click="toggleSection('identity')">{{ collapsed.identity ? '▸' : '▾' }}</button></header>
          <div v-show="!collapsed.identity" class="editor-panel-body identity-description-body">
          <div v-if="form.type === 'Artifact'" class="artifact-editor-card">
            <div class="artifact-editor-register">
              <div class="artifact-editor-register-value"><span>artifact</span><strong>{{ form.artifact_subtype }}</strong></div>
              <label><span>title</span><input v-model="form.title" placeholder="untitled"></label>
              <label><span>date</span><input v-model="form.date_year" placeholder="optional"></label>
            </div>
            <div class="artifact-editor-placement"><label>group<input v-model="form.group" placeholder="optional sequence or section"></label><label>sort order<input v-model.number="form.sort_order" type="number" min="0" placeholder="0"></label></div>
            <label v-if="form.artifact_subtype === 'image' && totalImages === 2" class="artifact-layout-control">diptych layout<select v-model="form.artifact_layout"><option value="SideBySide">side by side</option><option value="Stacked">stacked</option></select></label>
            <p v-else-if="form.artifact_subtype === 'image' && totalImages === 3" class="artifact-layout-note">triptych layout · three vertical panels</p>
            <label v-if="form.artifact_subtype === 'image'" class="artifact-image-info-toggle"><input v-model="form.show_artifact_image_info" type="checkbox"><span><strong>show image information</strong><small>Titles and metadata stay available in the lightbox when omitted here.</small></span></label>
            <div class="editor-field artifact-editor-description compact-description-editor"><span class="editor-field-label">description</span><MarkdownEditor v-model="form.description" :rows="3" aria-label="Artifact description" :internal-links="relationOptions" /><small>Optional. Appears beneath the artifact media.</small></div>
          </div>
          <div v-else class="form-grid project-details-grid">
            <label>title *<input v-model="form.title" required></label>
            <label>date<input v-model="form.date_year" placeholder="optional"></label>
            <label>group<input v-model="form.group" placeholder="optional sequence or section"></label>
            <label>sort order<input v-model.number="form.sort_order" type="number" min="0" placeholder="0"></label>
            <div class="span-two editor-field compact-description-editor"><span class="editor-field-label">description</span><MarkdownEditor v-model="form.description" :rows="3" aria-label="Project description" :internal-links="relationOptions" /><small>Optional. Displayed on the archive page when present.</small></div>
          </div>
          <div v-if="editing && form.type === 'Collection' && existing.length" class="project-details-workstation">
            <div><strong>contact sheet</strong><small>Preview and export saved collection images from the workstation.</small></div>
            <button type="button" @click="contactSheetWorkstationOpen = true">workstation</button>
          </div>
          </div>
        </section>

        <section v-if="form.type !== 'Artifact'" class="editor-panel editor-panel--wide content-editor-panel" :class="{ 'distraction-free-editor': distractionFree }">
          <header><span>03</span><div><h2>content</h2><p>Expanded archive Markdown, stable internal links, alignment blocks, and authored page breaks are rendered in the reading view.</p></div><div class="panel-header-actions"><button type="button" @click="distractionFree = !distractionFree">{{ distractionFree ? 'exit focus' : 'focus editor' }}</button><button type="button" class="section-collapse-arrow" :aria-expanded="!collapsed.content" :aria-label="collapsed.content ? 'expand content' : 'collapse content'" @click="toggleSection('content')">{{ collapsed.content ? '▸' : '▾' }}</button></div></header>
          <div v-show="!collapsed.content || distractionFree" class="editor-panel-body"><div class="editor-field"><span class="editor-field-label">content</span><MarkdownEditor ref="projectEditorRef" v-model="form.text" :rows="distractionFree ? 38 : 24" aria-label="Project text" :internal-links="relationOptions" :allow-page-break="form.type === 'Document'" allow-image-insert @insert-image="projectImagePickerOpen = true" /></div></div>
        </section>

        <section v-if="form.type !== 'Artifact' || form.artifact_subtype === 'image'" class="editor-panel editor-panel--wide image-editor-panel">
          <header><span>05</span><div><h2>images</h2><p>{{ form.type === 'Artifact' ? 'Attach up to three images for a single, diptych, or triptych study.' : 'Order images, edit metadata and focal points, reuse media, and select the project thumbnail.' }}</p></div><button type="button" class="section-collapse-arrow" :aria-expanded="!collapsed.images" :aria-label="collapsed.images ? 'expand images' : 'collapse images'" @click="toggleSection('images')">{{ collapsed.images ? '▸' : '▾' }}</button></header>
          <div v-show="!collapsed.images" class="editor-panel-body">

          <section v-if="totalImages" class="image-fieldset current-images-section">
            <header class="current-images-header"><strong>current images</strong><div><button type="button" @click="imageOrganizerOpen = true">organize</button><button type="button" class="section-collapse-arrow" :aria-expanded="!currentImagesCollapsed" :aria-label="currentImagesCollapsed ? 'expand current images' : 'collapse current images'" @click="currentImagesCollapsed = !currentImagesCollapsed">{{ currentImagesCollapsed ? '▸' : '▾' }}</button></div></header>
            <div v-show="!currentImagesCollapsed" class="current-images-body">
              <div v-if="existing.length" class="image-manager image-manager--vertical">
                <article v-for="(image, index) in existing" :key="image.id || `${image.url}-${index}`" :class="{ removed: !image.keep }">
                  <div>
                    <button type="button" class="thumbnail-button image-manager-preview focal-preview" :disabled="!image.keep" @click="openLightbox(keptExisting.map(toLightboxItem), keptExisting.findIndex((item) => item.url === image.url), form.title)"><img :src="image.url" :alt="image.alt_text || image.title || `${form.title} existing image ${index + 1}`" :style="{ objectPosition: `${image.focal_x}% ${image.focal_y}%` }"></button>
                    <button type="button" class="focal-picker" :disabled="!image.keep" @click="setFocal($event, image)"><img :src="image.url" alt=""><i :style="{ left: `${image.focal_x}%`, top: `${image.focal_y}%` }"></i></button><small>focal {{ image.focal_x }} / {{ image.focal_y }}</small>
                  </div>
                  <div class="image-manager-fields"><label>image title<input v-model="image.title" :disabled="!image.keep" placeholder="optional"></label><div class="image-meta-row"><label>image date<input v-model="image.date" :disabled="!image.keep" placeholder="optional"></label><label class="thumbnail-radio"><input v-model="thumbnailChoice" type="radio" :value="`existing:${image.id}`" :disabled="!image.keep">use as thumbnail</label></div><label>alt text<input v-model="image.alt_text" :disabled="!image.keep" placeholder="describe the visible image"></label><label>image description<textarea v-model="image.description" :disabled="!image.keep" rows="3" placeholder="shown in the lightbox"></textarea></label><small>{{ image.processing_status }}<template v-if="image.width"> · {{ image.width }}×{{ image.height }}</template></small></div>
                  <div class="image-manager-actions"><button type="button" @click="toggleExisting(image)">{{ image.keep ? 'remove' : 'keep' }}</button></div>
                </article>
              </div>

              <fieldset v-if="libraryImages.length" class="image-subgroup"><legend>reused media</legend><div class="image-manager image-manager--vertical">
                <article v-for="(image, index) in libraryImages" :key="image.localID">
                  <div><button type="button" class="thumbnail-button image-manager-preview" @click="openLightbox([toLightboxItem(image)], 0, form.title)"><img :src="image.url" :alt="image.alt_text || image.title"></button><button type="button" class="focal-picker" @click="setFocal($event, image)"><img :src="image.url" alt=""><i :style="{ left: `${image.focal_x}%`, top: `${image.focal_y}%` }"></i></button></div>
                  <div class="image-manager-fields"><label>image title<input v-model="image.title" placeholder="optional"></label><div class="image-meta-row"><label>image date<input v-model="image.date" placeholder="optional"></label><label class="thumbnail-radio"><input v-model="thumbnailChoice" type="radio" :value="`library:${image.localID}`">use as thumbnail</label></div><label>alt text<input v-model="image.alt_text" placeholder="describe the visible image"></label><label>image description<textarea v-model="image.description" rows="3" placeholder="shown in the lightbox"></textarea></label></div>
                  <div class="image-manager-actions"><button type="button" @click="removeLibrary(index)">remove</button></div>
                </article>
              </div></fieldset>

              <fieldset v-if="newImages.length" class="image-subgroup"><legend>new uploads</legend><div class="image-manager image-manager--vertical new-image-manager">
                <article v-for="(image, index) in newImages" :key="image.localID">
                  <div><button type="button" class="thumbnail-button image-manager-preview" @click="openLightbox([toLightboxItem({ ...image, url: image.preview })], 0, form.title)"><img :src="image.preview" :alt="image.alt_text || image.title || `New upload ${image.file.name}`"></button><button type="button" class="focal-picker" @click="setFocal($event, image)"><img :src="image.preview" alt=""><i :style="{ left: `${image.focal_x}%`, top: `${image.focal_y}%` }"></i></button></div>
                  <div class="image-manager-fields"><small>{{ image.file.name }}</small><label>image title<input v-model="image.title" placeholder="optional"></label><div class="image-meta-row"><label>image date<input v-model="image.date" placeholder="optional"></label><label class="thumbnail-radio"><input v-model="thumbnailChoice" type="radio" :value="`new:${image.localID}`">use as thumbnail</label></div><label>alt text<input v-model="image.alt_text" placeholder="describe the visible image"></label><label>image description<textarea v-model="image.description" rows="3" placeholder="shown in the lightbox"></textarea></label><progress v-if="loading" max="100" :value="fileProgress(index)"></progress></div>
                  <div class="image-manager-actions"><button type="button" @click="removeNew(index)">remove</button></div>
                </article>
              </div></fieldset>
            </div>
          </section>

          <div class="image-source-actions">
            <label class="image-upload-control" :class="{ disabled: form.type === 'Artifact' && artifactHasAsset }">add image files<input type="file" accept="image/jpeg,image/png,image/gif,image/webp" multiple :disabled="form.type === 'Artifact' && artifactHasAsset" @change="selectImages"><small>{{ form.type === 'Artifact' ? (artifactHasAsset ? 'Remove the attached file to create an image artifact.' : 'Up to three images.') : 'No collection image-count limit is applied.' }}</small></label>
            <label class="image-upload-control" :class="{ disabled: form.type === 'Artifact' && artifactHasAsset }">add image folder<input type="file" accept="image/jpeg,image/png,image/gif,image/webp" multiple webkitdirectory directory :disabled="form.type === 'Artifact' && artifactHasAsset" @change="selectImages"><small>{{ form.type === 'Artifact' ? 'Up to three images; folder structure is flattened.' : 'Folder structure is flattened and filename order is preserved.' }}</small></label>
            <button type="button" :disabled="form.type === 'Artifact' && artifactHasAsset" @click="mediaOpen = !mediaOpen">{{ mediaOpen ? 'close media library' : 'reuse from media library' }}</button>
          </div>
          <fieldset class="image-metadata-options"><legend>embedded metadata</legend><label class="image-metadata-option"><input v-model="form.use_exif_dates" type="checkbox"><span><strong>capture date</strong><small>Use the embedded capture date only when the image date is empty.</small></span></label><label class="image-metadata-option"><input v-model="form.publish_exif" type="checkbox"><span><strong>camera / lens</strong><small>Publish camera and lens metadata with the image.</small></span></label><p>GPS metadata is never copied into responsive derivatives.</p></fieldset>
          <div v-if="mediaOpen" class="media-picker">
            <article v-for="asset in media" :key="asset.id">
              <img :src="asset.url" :alt="asset.alt_text || asset.title || asset.original_name">
              <span>{{ asset.title || asset.original_name || asset.path }}</span>
              <small>{{ asset.usage_count }} use{{ asset.usage_count === 1 ? '' : 's' }} · {{ asset.processing_status }}</small>
              <button type="button" :disabled="mediaIsAdded(asset)" @click="addMedia(asset)">{{ mediaIsAdded(asset) ? 'added' : 'add' }}</button>
            </article>
          </div>


          </div>
        </section>

        <section v-if="form.type !== 'Artifact' || form.artifact_subtype !== 'image'" class="editor-panel editor-panel--wide asset-editor-panel">
          <header><span>06</span><div><h2>files & audio</h2><p>{{ form.type === 'Artifact' ? 'Attach one audio or file object. Use a dedicated thumbnail as its cover or icon; otherwise favicon.ico is used.' : 'Host ZIP, MP3, WAV, FLAC, PDF, ODT, and UTF-8 TXT resources. ODT and ZIP remain download-only.' }}</p></div><button type="button" class="section-collapse-arrow" :aria-expanded="!collapsed.assets" :aria-label="collapsed.assets ? 'expand files' : 'collapse files'" @click="toggleSection('assets')">{{ collapsed.assets ? '▸' : '▾' }}</button></header>
          <div v-show="!collapsed.assets" class="editor-panel-body">
          <div class="asset-source-actions">
            <label class="asset-upload-control">{{ form.type !== 'Artifact' ? 'add files' : (form.artifact_subtype === 'audio' ? 'add audio' : 'add file') }}<input type="file" :accept="assetUploadAccept" :multiple="form.type !== 'Artifact'" :disabled="form.type === 'Artifact' && artifactHasImages" @change="selectAssets"></label>
            <button type="button" :disabled="form.type === 'Artifact' && artifactHasImages" @click="assetLibraryOpen = !assetLibraryOpen">{{ assetLibraryOpen ? 'close existing media' : 'select existing media' }}</button>
          </div>
          <div v-if="assetLibraryOpen" class="asset-library-picker">
            <label>file type<select v-model="assetLibraryFilter"><option value="all">all files</option><option v-for="type in assetLibraryTypes" :key="type" :value="type">{{ type.toUpperCase() }}</option></select></label>
            <div class="asset-library-list">
              <article v-for="asset in filteredAssetLibrary" :key="assetLibraryKey(asset)">
                <div><strong>{{ asset.title || asset.original_name || 'untitled' }}</strong><small>{{ (asset.format || asset.kind).toUpperCase() }} · {{ humanBytes(asset.size_bytes) }} · {{ asset.project_title || 'project' }}</small></div>
                <button type="button" :disabled="assetLibraryIsAdded(asset)" @click="addLibraryAsset(asset)">{{ assetLibraryIsAdded(asset) ? 'added' : 'add' }}</button>
              </article>
              <p v-if="!filteredAssetLibrary.length">No matching files.</p>
            </div>
          </div>
          <div v-if="existingAssets.length || libraryAssets.length || newAssets.length" class="asset-manager">
            <article v-for="(asset, index) in existingAssets" :key="asset.id" :class="{ removed: asset.keep === false }">
              <div class="asset-summary"><strong>{{ asset.title || asset.original_name || 'untitled' }}</strong><small>{{ (asset.format || asset.kind).toUpperCase() }} · {{ humanBytes(asset.size_bytes) }} · {{ asset.processing_state }}<template v-if="asset.version_count"> · {{ asset.version_count }} prior version{{ asset.version_count === 1 ? '' : 's' }}</template></small><small v-if="asset.replacementFile">replacement queued: {{ asset.replacementFile.name }}</small></div>
              <div class="asset-fields"><label>title<input v-model="asset.title" :disabled="asset.keep === false"></label><label>date<input v-model="asset.date" :disabled="asset.keep === false"></label><label>creator / credit<input v-model="asset.creator" :disabled="asset.keep === false"></label><label>presentation<select v-model="asset.display_mode" :disabled="asset.keep === false"><option v-for="mode in assetPresentationOptions(asset)" :key="mode.value" :value="mode.value">{{ mode.label }}</option></select></label><label class="span-two">description<textarea v-model="asset.description" rows="3" :disabled="asset.keep === false"></textarea></label><label><input v-model="asset.download_enabled" type="checkbox" :disabled="asset.keep === false">allow original download</label></div>
              <div class="asset-actions"><label class="asset-replace-button" :class="{ disabled: asset.keep === false }">replace<input class="visually-hidden" type="file" :accept="assetUploadAccept" :disabled="asset.keep === false" @change="selectAssetReplacement(asset, $event)"></label><button v-if="asset.replacementFile" type="button" @click="clearAssetReplacement(asset)">cancel replacement</button><button type="button" :disabled="index === 0 || asset.keep === false" aria-label="Move file up" @click="moveExistingAsset(index, -1)">↑</button><button type="button" :disabled="index === existingAssets.length - 1 || asset.keep === false" aria-label="Move file down" @click="moveExistingAsset(index, 1)">↓</button><button type="button" @click="toggleExistingAsset(asset)">{{ asset.keep === false ? 'keep' : 'remove' }}</button></div>
              <AudioPlayer v-if="asset.kind === 'audio'" class="asset-editor-audio-player" :src="asset.replacementPreview || asset.playback_url || ''" :title="asset.title || asset.original_name || 'audio'" :duration="asset.duration_seconds" :waveform="asset.waveform_url || ''" />
            </article>
            <article v-for="(asset, index) in libraryAssets" :key="asset.source_key">
              <div class="asset-summary"><strong>{{ asset.title || asset.original_name || 'untitled' }}</strong><small>reused · {{ (asset.format || asset.kind).toUpperCase() }} · {{ humanBytes(asset.size_bytes) }}</small></div>
              <div class="asset-fields"><label>title<input v-model="asset.title"></label><label>date<input v-model="asset.date"></label><label>creator / credit<input v-model="asset.creator"></label><label>presentation<select v-model="asset.display_mode"><option v-for="mode in assetPresentationOptions(asset)" :key="mode.value" :value="mode.value">{{ mode.label }}</option></select></label><label class="span-two">description<textarea v-model="asset.description" rows="3"></textarea></label><label><input v-model="asset.download_enabled" type="checkbox">allow original download</label></div>
              <div class="asset-actions"><button type="button" :disabled="index === 0" aria-label="Move reused file up" @click="moveLibraryAsset(index, -1)">↑</button><button type="button" :disabled="index === libraryAssets.length - 1" aria-label="Move reused file down" @click="moveLibraryAsset(index, 1)">↓</button><button type="button" @click="removeLibraryAsset(index)">remove</button></div>
              <AudioPlayer v-if="asset.kind === 'audio'" class="asset-editor-audio-player" :src="asset.playback_url || ''" :title="asset.title || asset.original_name || 'audio'" :duration="asset.duration_seconds" :waveform="asset.waveform_url || ''" />
            </article>
            <article v-for="(asset, index) in newAssets" :key="asset.localID">
              <div class="asset-summary"><strong>{{ asset.file.name }}</strong><small>{{ humanBytes(asset.file.size) }}</small></div>
              <div class="asset-fields"><label>title<input v-model="asset.title" placeholder="defaults to original filename"></label><label>date<input v-model="asset.date"></label><label>creator / credit<input v-model="asset.creator"></label><label>presentation<select v-model="asset.display_mode"><option v-for="mode in assetPresentationOptions(asset)" :key="mode.value" :value="mode.value">{{ mode.label }}</option></select></label><label class="span-two">description<textarea v-model="asset.description" rows="3"></textarea></label><label><input v-model="asset.download_enabled" type="checkbox">allow original download</label></div>
              <div class="asset-actions"><button type="button" :disabled="index === 0" aria-label="Move file up" @click="moveNewAsset(index, -1)">↑</button><button type="button" :disabled="index === newAssets.length - 1" aria-label="Move file down" @click="moveNewAsset(index, 1)">↓</button><button type="button" @click="removeNewAsset(index)">remove</button></div>
              <AudioPlayer v-if="asset.kind === 'audio'" class="asset-editor-audio-player" :src="asset.preview || ''" :title="asset.title || asset.original_name || 'audio'" />
            </article>
          </div>
          </div>
        </section>

        <section v-if="editing" class="editor-panel editor-panel--wide review-links-panel">
          <header><span>07</span><div><h2>private review links</h2><p>Create revocable, optionally expiring access to drafts or other non-public project states.</p></div><button type="button" class="section-collapse-arrow" :aria-expanded="!collapsed.reviewLinks" :aria-label="collapsed.reviewLinks ? 'expand private review links' : 'collapse private review links'" @click="toggleSection('reviewLinks')">{{ collapsed.reviewLinks ? '▸' : '▾' }}</button></header>
          <div v-show="!collapsed.reviewLinks" class="editor-panel-body">
          <div class="review-link-create">
            <label>label<input v-model="reviewLabel" placeholder="editor review"></label>
            <label>expires in<input v-model.number="reviewExpiresValue" type="number" min="1" max="365" :disabled="reviewExpiresUnit === 'never'"></label>
            <label>unit<select v-model="reviewExpiresUnit"><option value="hours">hours</option><option value="days">days</option><option value="weeks">weeks</option><option value="never">never</option></select></label>
            <button type="button" @click="createReviewLink">create private URL</button>
          </div>
          <div v-if="latestReviewURL" class="generated-review-url"><input :value="latestReviewURL" readonly><button type="button" @click="copyReviewURL">copy</button></div>
          <div class="review-link-list">
            <article v-for="link in reviewLinks" :key="link.id">
              <div>
                <strong>{{ link.label || `review ${link.id}` }}</strong>
                <small>created {{ formatReviewDate(link.created_at) }}<template v-if="validReviewDate(link.expires_at)"> · expires {{ formatReviewDate(link.expires_at) }}</template><template v-else> · no expiration</template></small>
                <small v-if="validReviewDate(link.last_used)">last used {{ formatReviewDate(link.last_used) }}</small>
              </div>
              <span>{{ reviewLinkState(link) }}</span>
              <button v-if="reviewLinkState(link) === 'active'" type="button" @click="revokeReviewLink(link)">revoke</button>
            </article>
            <p v-if="!reviewLinks.length">No private review links.</p>
          </div>
          </div>
        </section>

        <section class="editor-panel editor-panel--wide">
          <header><span>08</span><div><h2>relationships</h2><p>Connect this project to a sequence, parent, or related resources.</p></div><button type="button" class="section-collapse-arrow" :aria-expanded="!collapsed.relationships" :aria-label="collapsed.relationships ? 'expand relationships' : 'collapse relationships'" @click="toggleSection('relationships')">{{ collapsed.relationships ? '▸' : '▾' }}</button></header>
          <div v-show="!collapsed.relationships" class="editor-panel-body"><div class="form-grid relationship-grid">
            <label>parent project<select v-model="form.parent_project_id"><option value="">none</option><option v-for="project in relationOptions" :key="project.id" :value="project.id">{{ project.title }}</option></select></label>
            <label>previous project<select v-model="form.previous_project_id"><option value="">none</option><option v-for="project in relationOptions" :key="project.id" :value="project.id">{{ project.title }}</option></select></label>
            <label>next project<select v-model="form.next_project_id"><option value="">none</option><option v-for="project in relationOptions" :key="project.id" :value="project.id">{{ project.title }}</option></select></label>
            <label>related projects<select v-model="form.related_project_ids" multiple size="5"><option v-for="project in relationOptions" :key="project.id" :value="project.id">{{ project.title }}</option></select></label>
            <label class="relationship-visibility-toggle"><input v-model="form.show_backlinks" type="checkbox"><span><strong>show “referenced by”</strong><small>Allow visitors to see projects that reference this project. The owner always sees the list.</small></span></label>
          </div></div>
        </section>

        <section v-if="editing" class="editor-panel editor-panel--wide">
          <header><span>09</span><div><h2>revision history</h2><p>Each saved update preserves the previous project state.</p></div></header>
          <button type="button" @click="revisionsOpen = !revisionsOpen">{{ revisionsOpen ? 'hide revisions' : `show revisions (${revisions.length})` }}</button>
          <div v-if="revisionsOpen" class="revision-list">
            <article v-for="revision in revisions" :key="revision.id">
              <div><strong>{{ revision.project.title }}</strong><small>{{ revision.label }} · {{ new Date(revision.created_at).toLocaleString() }}</small><small>differs in: {{ revisionChanges(revision).join(', ') || 'no current fields' }}</small></div>
              <span>{{ revision.project.status }}</span>
              <button type="button" @click="restoreRevision(revision)">restore</button>
            </article>
            <p v-if="!revisions.length">No saved revisions yet.</p>
          </div>
        </section>

      </div>
    </form>
  </section>

  <div v-if="projectImagePickerOpen" class="article-image-picker-overlay" @click.self="projectImagePickerOpen = false">
    <section class="article-image-picker-dialog" role="dialog" aria-modal="true" aria-label="Insert image into project">
      <header class="article-image-picker-header"><div><span>insert image</span><strong>project media</strong></div><button type="button" @click="projectImagePickerOpen = false">close</button></header>
      <label class="article-image-upload-space"><strong>upload image</strong><span>Add images to this project, then insert one at the current cursor.</span><input type="file" multiple accept="image/jpeg,image/png,image/gif,image/webp" @change="selectImages"></label>
      <section v-if="projectInlineImageEntries.length" class="article-image-picker-section">
        <header><strong>attached to project</strong><small>{{ projectInlineImageEntries.length }}</small></header>
        <div class="article-image-picker-grid">
          <article v-for="entry in projectInlineImageEntries" :key="`project-picker-${entry.source}-${entry.image.id || entry.image.localID}`">
            <img :src="entry.source === 'new' ? entry.image.preview : (entry.image.poster_url || entry.image.url)" :alt="entry.image.alt_text || entry.image.title || entry.image.file?.name">
            <span>{{ entry.image.title || entry.image.file?.name || 'untitled image' }}</span>
            <button type="button" @click="insertProjectImage(entry.image)">insert</button>
          </article>
        </div>
      </section>
      <section class="article-image-picker-section">
        <header><strong>media library</strong><small>{{ media.length }}</small></header>
        <div v-if="media.length" class="article-image-picker-grid">
          <article v-for="asset in media" :key="`project-picker-media-${asset.id}`">
            <img :src="asset.poster_url || asset.url" :alt="asset.alt_text || asset.title || asset.original_name">
            <span>{{ asset.title || asset.original_name || asset.path }}</span>
            <button type="button" @click="addAndInsertMedia(asset)">{{ mediaIsAdded(asset) ? 'insert' : 'add + insert' }}</button>
          </article>
        </div>
        <p v-else class="compact-owner-empty">No uploaded media.</p>
      </section>
    </section>
  </div>

  <ImageOrganizer v-if="imageOrganizerOpen" :images="organizerImages" :selected-ids="organizerImages.map((image) => image.id)" :project-title="form.title" @apply="applyImageOrganization" @close="imageOrganizerOpen = false" />
  <ContactSheetWorkstation v-if="contactSheetWorkstationOpen && editing && form.type === 'Collection'" :project-slug="editSlug" :project-title="form.title" :project-images="keptExisting.map(toLightboxItem)" :selected-image-ids="selectedExistingImages" @close="contactSheetWorkstationOpen = false" />

  <PreviewDialog :open="sequencePreviewOpen" :label="`Sequence preview — ${form.title || 'untitled project'}`" @close="sequencePreviewOpen = false">
    <section class="sequence-preview-workspace">
      <figure v-for="(image, index) in previewImages" :key="image.id || image.localID || image.url"><span>{{ String(index + 1).padStart(2, '0') }}</span><img :src="image.url" :alt="image.alt_text || image.title || `Image ${index + 1}`"><figcaption><strong>{{ image.title || 'untitled' }}</strong><i v-if="image.date">{{ image.date }}</i></figcaption></figure>
    </section>
  </PreviewDialog>

  <PreviewDialog :open="previewOpen" :label="`Preview ${form.title || 'project'}`" @close="previewOpen = false">
    <template #header><span>{{ projectPath }}</span><span>{{ form.status }}</span></template>
    <article class="project-form-preview">
      <header class="reading-header"><u>{{ form.title || 'untitled project' }}</u><span class="project-type-mark" :class="`project-type-mark--${form.type.toLowerCase()}`">{{ form.type }}</span><i v-if="form.date_year">{{ form.date_year }}</i></header>
      <section v-if="form.type === 'Artifact'" class="artifact-reading artifact-preview-reading">
        <dl class="artifact-register artifact-register--identity"><div><dt>artifact</dt><dd>{{ form.artifact_subtype }}</dd></div><div><dt>title</dt><dd>{{ form.title || 'untitled' }}</dd></div><div><dt>date</dt><dd>{{ form.date_year || '—' }}</dd></div></dl>
        <div class="artifact-media-stage" :class="[`study-${Math.min(3, previewImages.length)}`, artifactLayoutClass, { 'has-audio': previewArtifactAsset?.kind === 'audio', 'has-document': previewArtifactAsset && previewArtifactAsset.kind !== 'audio' }]">
          <template v-if="previewArtifactAsset?.kind === 'audio'">
            <div class="artifact-audio-object">
              <img class="artifact-audio-cover" :src="previewThumbnail?.poster_url || previewThumbnail?.url || '/favicon.ico'" :alt="previewThumbnail?.alt_text || form.title || 'Flowerpress favicon'">
              <AudioPlayer :src="previewArtifactAsset.replacementPreview || previewArtifactAsset.preview || previewArtifactAsset.playback_url || ''" :title="previewArtifactAsset.title || previewArtifactAsset.original_name || form.title" :duration="previewArtifactAsset.duration_seconds" />
            </div>
          </template>
          <template v-else-if="previewArtifactAsset">
            <img class="artifact-document-icon" :src="previewThumbnail?.poster_url || previewThumbnail?.url || '/favicon.ico'" :alt="previewThumbnail?.alt_text || form.title || 'Flowerpress favicon'">
          </template>
          <figure v-else v-for="(image, index) in previewImages.slice(0, 3)" :key="`${image.url}-${index}`" class="artifact-study-image"><button type="button" @click="openLightbox(previewImages, index, form.title)"><img :src="image.poster_url || image.url" :alt="image.alt_text || image.title || `Image ${index + 1}`"></button><figcaption v-if="form.show_artifact_image_info && (image.title || image.date || image.description)"><strong v-if="image.title">{{ image.title }}</strong><i v-if="image.date">{{ image.date }}</i><p v-if="image.description">{{ image.description }}</p></figcaption></figure>
          <span v-if="!previewImages.length && !previewArtifactAsset" class="artifact-media-placeholder">media</span>
        </div>
        <div v-if="form.description.trim()" class="artifact-description-box"><span class="artifact-description-heading">description</span><div class="markdown-body" v-html="renderMarkdown(form.description)"></div></div>
        <a v-if="previewArtifactAsset?.download_url" class="artifact-download-link" :href="previewArtifactAsset.download_url">download link</a>
      </section>
      <section v-else-if="form.type === 'Application'" class="application-project application-project--preview">
        <div class="application-stage">
          <img :src="previewThumbnail?.poster_url || previewThumbnail?.url || DEFAULT_IMAGE_URL" :alt="previewThumbnail?.alt_text || form.title || 'Application preview'">
          <div class="application-launch-panel">
            <span class="application-runtime-state" :data-state="form.application_status">{{ form.application_status }}</span>
            <p v-if="form.description">{{ form.description }}</p>
            <a v-if="applicationPreviewURL" class="application-launch-button" :href="applicationPreviewURL" target="_blank" rel="noopener noreferrer">launch application ↗</a>
            <span v-else class="application-launch-button is-disabled">application URL not set</span>
          </div>
        </div>
        <div class="reading-copy application-copy"><div class="markdown-body" v-html="renderMarkdown(form.text, { images: previewImages })"></div></div>
      </section>
      <template v-else>
        <div class="reading-copy preview-reading-copy">
          <img v-if="previewThumbnail" class="preview-cover-float" :src="previewThumbnail.poster_url || previewThumbnail.url" :alt="previewThumbnail.alt_text || previewThumbnail.title || form.title" :style="{ objectPosition: `${previewThumbnail.focal_x || 50}% ${previewThumbnail.focal_y || 50}%` }">
          <div class="markdown-body" v-html="renderMarkdown(form.text, { images: previewImages })"></div>
        </div>
        <section v-if="form.type === 'Collection' && previewImages.length" class="preview-gallery">
          <figure v-for="(image, index) in previewImages" :key="`${image.url}-${index}`"><img :src="image.poster_url || image.url" :alt="image.alt_text || image.title || `Image ${index + 1}`"><figcaption><strong v-if="image.title">{{ image.title }}</strong><i v-if="image.date">{{ image.date }}</i><p v-if="image.description">{{ image.description }}</p></figcaption></figure>
        </section>
      </template>
    </article>
  </PreviewDialog>
</template>
