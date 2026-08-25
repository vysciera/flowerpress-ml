<script setup>
import { changedFieldLabels, humanBytes } from '../lib/format.js'
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import EditorPanel from '../components/forms/EditorPanel.vue'
import AssetMetadataFields from '../components/forms/AssetMetadataFields.vue'
import RelationshipsPanel from '../components/forms/RelationshipsPanel.vue'
import ReviewLinksPanel from '../components/forms/ReviewLinksPanel.vue'
import RevisionHistoryPanel from '../components/forms/RevisionHistoryPanel.vue'
import AudioPlayer from '../components/AudioPlayer.vue'
import ContactSheetWorkstation from '../components/ContactSheetWorkstation.vue'
import ImageOrganizer from '../components/ImageOrganizer.vue'
import MarkdownEditor from '../components/MarkdownEditor.vue'
import PreviewDialog from '../components/PreviewDialog.vue'
import ProjectLivePreview from '../components/ProjectLivePreview.vue'
import { api, apiUpload } from '../lib/api.js'
import { DEFAULT_IMAGE_URL } from '../lib/defaults.js'
import { APPLICATION_STATUS_VALUES, publicationLabel, PRESENTATION_PROFILES, PUBLICATION_LIFECYCLE_VALUES, PUBLICATION_VISIBILITY_VALUES, splitHTTPURL, joinHTTPURL } from '../lib/resources.js'
import { renderMarkdown, slugify } from '../lib/text.js'
import { useFormSections } from '../composables/useFormSections.js'
import { useProjectRevisions } from '../composables/useProjectRevisions.js'
import { useUnsavedGuard } from '../composables/useUnsavedGuard.js'
import { askConfirm } from '../state/confirm.js'
import { openLightbox } from '../state/lightbox.js'
import { navigate, projectEditSlug, route, routeClick } from '../state/router.js'

const editSlug = projectEditSlug(route.path)
const editing = Boolean(editSlug)
const projectAPIBase = editing ? `/api/projects/${encodeURIComponent(editSlug)}` : ''
const initializing = ref(editing)
const form = reactive({
  type: 'Document', title: '', slug: '', date_year: '', description: '', text: '', lifecycle: 'draft', visibility: 'private',
  publish_at: '', unpublish_at: '', sort_order: 0, presentation_profile: PRESENTATION_PROFILES.STANDARD, alternate_presentations: [], photographic_grid_columns: 2, reading_mode: 'Paged', artifact_layout: 'SideBySide', artifact_subtype: 'image', application_id: '', application_url: '', application_status: 'offline', show_artifact_image_info: true, show_backlinks: true, parent_project_id: '',
  previous_project_id: '', next_project_id: '', related_project_ids: [], password_hint: '', project_password: '', clear_project_password: false,
  working_copy: false, use_exif_dates: false, publish_exif: false,
  discovery_title: '', discovery_description: '', discovery_canonical_url: '', discovery_social_title: '', discovery_social_description: '', discovery_social_image_url: '', discovery_indexing: 'inherit',
})
const LIFECYCLE_VALUES = PUBLICATION_LIFECYCLE_VALUES
const VISIBILITY_VALUES = PUBLICATION_VISIBILITY_VALUES
const publicationStatusLabel = computed(() => publicationLabel(form.lifecycle, form.visibility, form.publish_at))
const projectID = ref(null)
const projectResourceID = ref('')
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
const wasPublished = ref(false)
const media = ref([])
const assetLibrary = ref([])
const libraryAssets = ref([])
const assetLibraryOpen = ref(false)
const assetLibraryFilter = ref('all')
const allProjects = ref([])
const photographs = ref([])
const resourceCollections = ref([])
const projectContents = ref([])
const contentPickerOpen = ref(false)
const contentCollectionID = ref('')
const { revisions, loadRevisions } = useProjectRevisions(projectAPIBase, editing)
const currentThumbnailURL = ref('')
const currentThumbnailImage = ref(null)
const thumbnailChoice = ref('')
const thumbnailFile = ref(null)
const thumbnailPreview = ref('')
const previewOpen = ref(false)
const previewMode = ref(false)
const previewView = ref('')
const mediaOpen = ref(false)
const thumbnailMediaOpen = ref(false)
const projectImagePickerOpen = ref(false)
const projectEditorRef = ref(null)
const revisionsOpen = ref(false)
const distractionFree = ref(false)
const { collapsed, toggleSection } = useFormSections({ identity: false, content: true, contents: true, relationships: true, images: true, assets: true, reviewLinks: true, discovery: true })
const contactSheetWorkstationOpen = ref(false)
const imageOrganizerOpen = ref(false)
const currentImagesCollapsed = ref(true)
const error = ref('')
const message = ref('')
const loading = ref(false)
const uploadProgress = ref(0)
const dirty = ref(false)
useUnsavedGuard(dirty, 'You have unsaved project changes that will be lost.')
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
const organizerImages = computed(() => orderedImageEntries.value.map(({ source, image, token }, index) => {
  const photograph = existingPhotographForImage(image)
  const content = photograph ? projectContents.value.find((item) => item.resource_id === photograph.resource_id) : null
  return {
    id: token,
    source,
    url: source === 'new' ? image.preview : image.url,
    poster_url: source === 'new' ? image.preview : (image.poster_url || image.url),
    srcset: source === 'new' ? '' : (image.srcset || ''),
    title: image.title || image.file?.name || 'untitled',
    date: image.date || '',
    alt_text: image.alt_text || '',
    description: image.description || '',
    focal_x: Number(image.focal_x) || 50,
    focal_y: Number(image.focal_y) || 50,
    authored: Boolean(content),
    author_as_photograph: Boolean(image.author_as_photograph),
    resource_id: content?.resource_id || photograph?.resource_id || '',
    display_width: content ? contentDisplayWidth(content) : (image.display_width || 'large'),
    spread_id: content ? contentSpreadID(content) : (image.spread_id || ''),
    spread_note: content ? contentSpreadNote(content) : (image.spread_note || ''),
    spread_prose_enabled: content ? Boolean(content.metadata?.spread_prose_enabled === 'true' || contentSpreadNote(content)) : Boolean(image.spread_prose_enabled || image.spread_note),
  }
}))
const totalAssets = computed(() => existingAssets.value.filter((asset) => asset.keep !== false).length + libraryAssets.value.length + newAssets.value.length)
const artifactHasImages = computed(() => form.type === 'Artifact' && totalImages.value > 0)
const artifactHasAsset = computed(() => form.type === 'Artifact' && totalAssets.value > 0)
const artifactAsset = computed(() => previewAssets.value[0] || null)
const artifactMediaType = computed(() => form.artifact_subtype || 'image')
const artifactLayoutClass = computed(() => form.artifact_layout === 'Stacked' ? 'artifact-layout-stacked' : 'artifact-layout-side-by-side')
const applicationURLScheme = ref('https://')
const applicationURLAddress = computed({
  get: () => splitHTTPURL(form.application_url, applicationURLScheme.value).address,
  set: (value) => { form.application_url = joinHTTPURL(applicationURLScheme.value, value) },
})
const applicationPreviewURL = computed(() => /^https?:\/\//i.test(form.application_url.trim()) ? form.application_url.trim() : '')
function updateApplicationURLScheme() {
  form.application_url = joinHTTPURL(applicationURLScheme.value, applicationURLAddress.value)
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
const artifactConnectionOptions = computed(() => relationOptions.value.filter((project) => project.type === 'Artifact'))
const artifactConnectionIDs = computed(() => new Set((form.related_project_ids || []).filter((id) => artifactConnectionOptions.value.some((artifact) => String(artifact.id) === String(id))).map((id) => String(id))))
function toggleArtifactConnection(artifact) {
  const current = new Set((form.related_project_ids || []).map((id) => String(id)))
  const key = String(artifact.id)
  if (current.has(key)) current.delete(key)
  else current.add(key)
  form.related_project_ids = [...current].map((id) => Number(id) || id)
  mark()
}
const photographicProject = computed(() => form.type === 'Photographic')
function presentationOptionsForType(type) {
  if (type === 'Photographic') return [
    PRESENTATION_PROFILES.SLIDESHOW, PRESENTATION_PROFILES.CONTACT_SHEET, PRESENTATION_PROFILES.VERTICAL,
    PRESENTATION_PROFILES.GRID, PRESENTATION_PROFILES.FIELD,
  ]
  if (type === 'Artifact') return [PRESENTATION_PROFILES.ARTIFACT]
  if (type === 'Application') return [PRESENTATION_PROFILES.APPLICATION]
  return [PRESENTATION_PROFILES.STANDARD, PRESENTATION_PROFILES.READER]
}
const presentationOptions = computed(() => presentationOptionsForType(form.type))
function presentationLabel(value) { return String(value || '').replaceAll('_', ' ') }
function defaultPresentationForType(type) {
  if (type === 'Photographic') return PRESENTATION_PROFILES.SLIDESHOW
  if (type === 'Artifact') return PRESENTATION_PROFILES.ARTIFACT
  if (type === 'Application') return PRESENTATION_PROFILES.APPLICATION
  return PRESENTATION_PROFILES.STANDARD
}
function requiredPresentationForForm(type, profile) {
  const value = String(profile || '').trim().toLowerCase()
  if (!presentationOptionsForType(type).includes(value)) throw new Error(`Project has invalid canonical presentation: ${profile || '(empty)'}`)
  return value
}
function toggleAlternatePresentation(profile) {
  const current = new Set(form.alternate_presentations || [])
  if (current.has(profile)) current.delete(profile)
  else current.add(profile)
  form.alternate_presentations = [...current].filter((value) => value !== form.presentation_profile)
  mark()
}
const previewAvailableViews = computed(() => photographicProject.value
  ? [form.presentation_profile, ...(form.alternate_presentations || [])].filter((value, index, values) => value && values.indexOf(value) === index)
  : [form.presentation_profile])
function openLivePreview() { previewView.value = form.presentation_profile; previewMode.value = true }
watch(() => form.presentation_profile, (value) => { if (!previewAvailableViews.value.includes(previewView.value)) previewView.value = value })
const contentCandidates = computed(() => {
  const selected = new Set(projectContents.value.map((item) => item.resource_id))
  const photoItems = photographs.value.map((photograph) => ({
    resource_id: photograph.resource_id, kind: 'photograph', title: photograph.title || 'untitled',
    caption: photograph.caption || '', date: photograph.date || '', alt_text: photograph.alt_text || '', media: media.value.find((asset) => Number(asset.id) === Number(photograph.media_id)) || null,
  }))
  return photoItems.filter((item) => !selected.has(item.resource_id))
})
const photographContentCount = computed(() => projectContents.value.filter((item) => item.kind === 'photograph').length)
const selectedContentCollection = computed(() => resourceCollections.value.find((item) => String(item.collection?.id) === String(contentCollectionID.value)) || null)
const collectionContentCandidates = computed(() => {
  const selected = new Set(projectContents.value.map((item) => item.resource_id))
  return (selectedContentCollection.value?.members || []).filter((item) => item.resource_id && item.resource_id !== projectResourceID.value && !selected.has(item.resource_id) && item.kind === 'photograph')
})

const projectCollectionMemberships = computed(() => new Set(resourceCollections.value
  .filter((item) => (item.members || []).some((member) => member.resource_id === projectResourceID.value))
  .map((item) => Number(item.collection?.id))))

async function toggleProjectCollection(item) {
  if (!editing || !projectResourceID.value || !item?.collection?.id) {
    message.value = 'Save the project once before assigning it to Collections.'
    return
  }
  error.value = ''
  try {
    const isMember = (item.members || []).some((member) => member.resource_id === projectResourceID.value)
    const members = isMember
      ? item.members.filter((member) => member.resource_id !== projectResourceID.value)
      : [...(item.members || []), { resource_id: projectResourceID.value, position: (item.members || []).length + 1, metadata: {} }]
    const result = await api(`/api/account/collections/${item.collection.id}`, {
      method: 'PUT', body: JSON.stringify({
        title: item.collection.title, description: item.collection.description || '', purpose: item.collection.purpose || '', archived: Boolean(item.collection.archived_at),
        members: members.map((member, index) => ({ resource_id: member.resource_id, position: index + 1, metadata: member.metadata || {} })),
      }),
    })
    item.collection = result.collection
    item.members = result.members
    message.value = isMember ? `Removed from ${item.collection.title}.` : `Added to ${item.collection.title}.`
  } catch (caught) { error.value = caught.message }
}

function normalizeProjectContent(item = {}) {
  return {
    membership_id: Number(item.membership_id) || 0, resource_id: item.resource_id || item.member_resource_id || '',
    kind: item.kind || 'resource', role: item.role || 'project_content', position: Number(item.position) || 0,
    metadata: { ...(item.metadata || {}) }, title: item.title || item.project?.title || 'untitled', caption: item.caption || '',
    date: item.date || '', alt_text: item.alt_text || '', thumbnail_url: item.thumbnail_url || '', media: item.media || null, project: item.project || null,
  }
}
function contentDisplayWidth(item) { return item.metadata?.display_width || 'large' }
function contentSpreadID(item) { return item.metadata?.spread_id || '' }
function contentSpreadNote(item) { return item.metadata?.spread_note || '' }
function addProjectContent(item, closePicker = true) {
  if (!item?.resource_id || projectContents.value.some((current) => current.resource_id === item.resource_id)) return
  projectContents.value.push(normalizeProjectContent({ ...item, position: projectContents.value.length + 1 }))
  if (closePicker) contentPickerOpen.value = false
  mark()
}
function addCollectionContents() {
  const items = [...collectionContentCandidates.value]
  for (const item of items) addProjectContent(item, false)
  renumberProjectContents()
  if (items.length) message.value = `${items.length} resource${items.length === 1 ? '' : 's'} added from ${selectedContentCollection.value?.collection?.title || 'Collection'}.`
}
function removeProjectContent(index) { projectContents.value.splice(index, 1); renumberProjectContents(); mark() }
function moveProjectContent(index, delta) {
  const target = index + delta
  if (target < 0 || target >= projectContents.value.length) return
  const copy = [...projectContents.value]
  ;[copy[index], copy[target]] = [copy[target], copy[index]]
  projectContents.value = copy
  renumberProjectContents()
  mark()
}
function renumberProjectContents() { projectContents.value.forEach((item, index) => { item.position = index + 1 }) }
function projectContentsPayload() {
  renumberProjectContents()
  return projectContents.value.map((item) => ({ member_resource_id: item.resource_id, position: item.position, metadata: item.metadata || {} }))
}
function projectContentPreview(item) {
  if (item.kind === 'photograph') return item.media?.poster_url || item.media?.url || item.thumbnail_url || DEFAULT_IMAGE_URL
  return item.project?.thumbnail_url || item.project?.image_url || item.thumbnail_url || DEFAULT_IMAGE_URL
}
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
const authoredPhotographPreviewImages = computed(() => projectContents.value
  .filter((item) => item.kind === 'photograph' && item.media?.url)
  .map((item) => toLightboxItem({
    id: `photograph-${item.membership_id || item.position}`, url: item.media.url, poster_url: item.media.poster_url || '',
    title: item.title || '', description: item.caption || '', date: item.date || '', alt_text: item.alt_text || item.media.alt_text || item.title || '',
    width: item.media.width || 0, height: item.media.height || 0, size_bytes: item.media.size_bytes || 0, processing_status: item.media.processing_status || '',
    srcset: item.media.srcset || '', sources: item.media.sources || [], animated: Boolean(item.media.animated), frame_count: Number(item.media.frame_count) || 0, duration_ms: Number(item.media.duration_ms) || 0,
    display_width: contentDisplayWidth(item), spread_id: contentSpreadID(item), spread_note: contentSpreadNote(item),
  })))
const photographicPreviewImages = computed(() => authoredPhotographPreviewImages.value.length ? authoredPhotographPreviewImages.value : previewImages.value)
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
    display_width: image.display_width || 'large', spread_id: image.spread_id || '', spread_note: image.spread_note || '',
  }
}
function mark() { dirty.value = true }
watch(() => form.presentation_profile, (profile) => {
  form.alternate_presentations = (form.alternate_presentations || []).filter((value) => value !== profile && presentationOptions.value.includes(value))
})
watch(form, mark, { deep: true })
watch(() => form.application_url, (url) => {
  applicationURLScheme.value = splitHTTPURL(url, applicationURLScheme.value).scheme
})
watch([existing, libraryImages, newImages], () => { syncImageSequence(); mark() }, { deep: true })
watch([existingAssets, newAssets, thumbnailChoice, thumbnailFile], mark, { deep: true })
watch(projectContents, mark, { deep: true })

function normalizeImage(image, extra = {}) {
  return {
    id: image.id || '', localID: extra.localID || image.localID || crypto.randomUUID?.() || `${Date.now()}-${Math.random()}`,
    url: image.url || '', title: image.title || '', description: image.description || '', date: image.date || '',
    alt_text: image.alt_text || '', focal_x: Number(image.focal_x) || 50, focal_y: Number(image.focal_y) || 50, article_layout: image.article_layout || 'center',
    processing_status: image.processing_status || 'ready', width: image.width || 0, height: image.height || 0,
    size_bytes: image.size_bytes || 0, deep_link: image.deep_link || '', srcset: image.srcset || '', sources: image.sources || [], color_profile: image.color_profile || '', sha256: image.sha256 || '',
    captured_at: image.captured_at || '', camera: image.camera || '', lens: image.lens || '', exposure: image.exposure || '', iso: image.iso || '',
    animated: Boolean(image.animated), frame_count: Number(image.frame_count) || 0, duration_ms: Number(image.duration_ms) || 0, poster_url: image.poster_url || '', author_as_photograph: image.author_as_photograph === false ? false : (Boolean(image.author_as_photograph) || form.type !== 'Artifact'), ...extra,
  }
}

function backingMediaForImage(image) {
  if (!image?.url) return null
  return media.value.find((asset) => asset.url === image.url || asset.poster_url === image.url) || null
}
function existingPhotographForImage(image) {
  const asset = backingMediaForImage(image)
  if (!asset) return null
  return photographs.value.find((photograph) => Number(photograph.media_id) === Number(asset.id)) || null
}
function imageAuthoredInProject(image) {
  const photograph = existingPhotographForImage(image)
  return Boolean(photograph && projectContents.value.some((item) => item.resource_id === photograph.resource_id))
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

async function loadSupportingData() {
  const [projectData, mediaData, assetData, photographData, collectionData] = await Promise.all([
    api('/api/projects?admin=1&limit=100'),
    api('/api/media'),
    api('/api/account/assets'),
    api('/api/photographs'),
    api('/api/account/collections?include_members=1'),
  ])
  allProjects.value = projectData.projects || []
  media.value = mediaData.media || []
  assetLibrary.value = assetData.assets || []
  photographs.value = photographData.photographs || []
  resourceCollections.value = collectionData.collections || []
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
    projectContents.value = Array.isArray(stored.projectContents) ? stored.projectContents.map(normalizeProjectContent) : projectContents.value
    renumberProjectContents()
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
        description: project.description, text: project.text,
        lifecycle: project.publication?.lifecycle || 'draft', visibility: project.publication?.visibility || 'private',
        publish_at: project.publication?.publish_at ? new Date(project.publication.publish_at).toISOString().slice(0, 16) : '',
        unpublish_at: project.publication?.unpublish_at ? new Date(project.publication.unpublish_at).toISOString().slice(0, 16) : '',
        sort_order: project.sort_order || 0, presentation_profile: requiredPresentationForForm(project.type, project.presentation_profile), alternate_presentations: (project.alternate_presentations || []).map((value) => requiredPresentationForForm(project.type, value)).filter((value, index, values) => value !== requiredPresentationForForm(project.type, project.presentation_profile) && values.indexOf(value) === index), photographic_grid_columns: project.photographic_grid_columns || 2, reading_mode: project.reading_mode || 'Paged', artifact_layout: project.artifact_layout || 'SideBySide', artifact_subtype: project.artifact_subtype || (project.assets?.[0]?.kind === 'audio' ? 'audio' : (project.assets?.length ? 'file' : 'image')), application_id: project.application_id || '', application_url: project.application_url || '', application_status: project.application_status || 'offline', show_artifact_image_info: project.show_artifact_image_info !== false, show_backlinks: project.show_backlinks !== false,
        parent_project_id: project.parent_project_id || '', previous_project_id: project.previous_project_id || '',
        next_project_id: project.next_project_id || '', related_project_ids: project.related_project_ids || [], password_hint: project.password_hint || '', project_password: '', clear_project_password: false,
        working_copy: Boolean(project.working_changes), use_exif_dates: false, publish_exif: false,
        discovery_title: project.discovery?.title || '', discovery_description: project.discovery?.description || '', discovery_canonical_url: project.discovery?.canonical_url || '', discovery_social_title: project.discovery?.social_title || '', discovery_social_description: project.discovery?.social_description || '', discovery_social_image_url: project.discovery?.social_image_url || '', discovery_indexing: project.discovery?.indexing || 'inherit',
      })
      projectID.value = project.id
      projectResourceID.value = project.resource_id || ''
      resourceName.value = project.resource_name || ''
      originalSlug.value = project.slug || ''
      originalTitle.value = project.title
      originalPath.value = project.link_url
      projectUpdatedAt.value = project.updated_at
      projectPasswordProtected.value = Boolean(project.password_protected)
      wasPublished.value = project.publication?.lifecycle === 'published' || Boolean(project.working_changes)
      projectContents.value = (data.contents || []).map(normalizeProjectContent)
      renumberProjectContents()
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
      await loadRevisions()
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
    projectContents: projectContents.value.map((item) => ({ ...item, media: item.media ? { ...item.media } : null, project: item.project ? { ...item.project } : null })),
    thumbnailChoice: thumbnailChoice.value, imageSequence: imageSequence.value,
  }
  localStorage.setItem(autosaveKey.value, JSON.stringify(saved))
  autosavedAt.value = saved.saved_at
}

onMounted(async () => {
  await load()
  autosaveTimer = window.setInterval(saveAutosave, 2500)
})
onBeforeUnmount(() => {
  window.clearInterval(autosaveTimer)
  newImages.value.forEach((item) => URL.revokeObjectURL(item.preview))
  newAssets.value.forEach((item) => item.preview && URL.revokeObjectURL(item.preview))
  existingAssets.value.forEach((item) => item.replacementPreview && URL.revokeObjectURL(item.replacementPreview))
  if (thumbnailPreview.value) URL.revokeObjectURL(thumbnailPreview.value)
})

async function selectProjectType(next) {
  if (next === form.type) return
  const needsWarning = form.type === 'Photographic' && next === 'Document' && totalImages.value > 1
  if (needsWarning) {
    const confirmed = await askConfirm({
      title: 'Change project type?',
      message: 'The photographic images and authored Photograph resources will remain attached, but the document presentation will no longer use the photographic presentation tools.',
      confirmLabel: 'change type',
    })
    if (!confirmed) return
  }
  form.type = next
  form.presentation_profile = defaultPresentationForType(next)
  form.alternate_presentations = []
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
  const image = normalizeImage({}, {
    file, preview: URL.createObjectURL(file), title: '', description: '', date: '', alt_text: '', focal_x: 50, focal_y: 50,
  })
  if (globalThis.createImageBitmap) {
    globalThis.createImageBitmap(file).then((bitmap) => { image.width = bitmap.width; image.height = bitmap.height; bitmap.close?.() }).catch(() => {})
  }
  return image
}
async function selectImages(event) {
  let files = [...(event.target.files || [])]
  event.target.value = ''
  if (files.some((file) => file.webkitRelativePath)) files.sort((left, right) => (left.webkitRelativePath || left.name).localeCompare(right.webkitRelativePath || right.name, undefined, { numeric: true, sensitivity: 'base' }))
  if (form.type === 'Artifact') {
    if (form.artifact_subtype !== 'image') { error.value = 'only image artifacts can contain project images'; return }
    if (artifactHasAsset.value) { error.value = 'remove the artifact file before adding images'; return }
    const remaining = Math.max(0, 3 - totalImages.value)
    if (files.length > remaining) error.value = 'artifacts support up to three images'
    files = files.slice(0, remaining)
  }
  if (!files.length) return

  // Folder/file imports reuse the canonical MediaAsset when the bytes are
  // already known. This keeps one hash identity and prevents a duplicate
  // project-image record from being rewritten as a new upload on save.
  const mediaByHash = new Map(media.value.filter((asset) => asset.sha256).map((asset) => [String(asset.sha256).toLowerCase(), asset]))
  syncImageSequence()
  const appendedTokens = []
  let reusedCount = 0
  for (const file of files) {
    let reused = null
    try {
      const hash = await sha256File(file)
      if (hash) reused = mediaByHash.get(hash.toLowerCase()) || null
    } catch { /* hashing is an optimization; upload remains a safe fallback */ }
    if (reused) {
      const token = addMedia(reused)
      if (token && !imageSequence.value.includes(token) && !appendedTokens.includes(token)) appendedTokens.push(token)
      reusedCount += 1
      continue
    }
    const image = makeNewImage(file)
    newImages.value.push(image)
    appendedTokens.push(imageSequenceToken('new', image))
  }
  syncImageSequence()
  // Preserve the selection/folder order for newly introduced items rather than
  // regrouping reused Media ahead of fresh uploads by source type.
  const appended = new Set(appendedTokens)
  imageSequence.value = [...imageSequence.value.filter((token) => !appended.has(token)), ...appendedTokens]
  ensureThumbnailChoice()
  if (reusedCount) message.value = `${reusedCount} existing image${reusedCount === 1 ? '' : 's'} reused from the Media Library.`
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
  if (form.type === 'Artifact' && artifactHasAsset.value) { error.value = 'remove the artifact file before adding images'; return '' }
  if (form.type === 'Artifact' && totalImages.value >= 3) { error.value = 'artifacts support up to three images'; return '' }
  const retained = existing.value.find((image) => image.url === asset.url)
  if (retained) {
    retained.keep = true
    ensureThumbnailChoice()
    mark()
    return imageSequenceToken('existing', retained)
  }
  const reused = libraryImages.value.find((image) => image.url === asset.url)
  if (reused) return imageSequenceToken('library', reused)
  const image = normalizeImage({
    url: asset.url, title: asset.title || '', alt_text: asset.alt_text || '', width: asset.width,
    height: asset.height, size_bytes: asset.size_bytes, processing_status: asset.processing_status, sha256: asset.sha256 || '',
    srcset: asset.srcset || '', sources: asset.sources || [], animated: Boolean(asset.animated),
    frame_count: Number(asset.frame_count) || 0, duration_ms: Number(asset.duration_ms) || 0, poster_url: asset.poster_url || '',
  }, { mediaAssetID: asset.id })
  libraryImages.value.push(image)
  ensureThumbnailChoice()
  mark()
  return imageSequenceToken('library', image)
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
function applyImageOrganization({ order, selectedIds, thumbnailToken, items = [] }) {
  recordSequenceState()
  const updates = new Map(items.map((item) => [String(item.id), item]))
  for (const entry of currentImageSequenceEntries()) {
    const update = updates.get(entry.token)
    if (!update) continue
    Object.assign(entry.image, {
      title: update.title || '', date: update.date || '', alt_text: update.alt_text || '', description: update.description || '',
      focal_x: Number(update.focal_x) || 50, focal_y: Number(update.focal_y) || 50,
      author_as_photograph: Boolean(update.author_as_photograph), display_width: update.display_width || 'large',
      spread_id: String(update.spread_id || ''), spread_note: update.spread_note || '', spread_prose_enabled: Boolean(update.spread_prose_enabled),
    })
    if (update.resource_id) {
      const content = projectContents.value.find((item) => item.resource_id === update.resource_id)
      if (content) {
        const metadata = { ...(content.metadata || {}), display_width: update.display_width || 'large', spread_id: String(update.spread_id || ''), spread_note: update.spread_note || '', spread_prose_enabled: update.spread_prose_enabled ? 'true' : '' }
        delete metadata.note
        content.metadata = metadata
      }
    }
  }
  const selected = new Set((selectedIds || []).map(String))
  existing.value.forEach((image) => { image.keep = selected.has(imageSequenceToken('existing', image)) })
  const removedNew = newImages.value.filter((image) => !selected.has(imageSequenceToken('new', image)))
  removedNew.forEach((image) => { if (image.preview) URL.revokeObjectURL(image.preview) })
  libraryImages.value = libraryImages.value.filter((image) => selected.has(imageSequenceToken('library', image)))
  newImages.value = newImages.value.filter((image) => selected.has(imageSequenceToken('new', image)))
  imageSequence.value = (order || []).map(String).filter((token) => selected.has(token))
  const positions = new Map(imageSequence.value.map((token, index) => [token, index]))
  existing.value = [...existing.value].sort((left, right) => (positions.get(imageSequenceToken('existing', left)) ?? 999999) - (positions.get(imageSequenceToken('existing', right)) ?? 999999))
  libraryImages.value = [...libraryImages.value].sort((left, right) => (positions.get(imageSequenceToken('library', left)) ?? 999999) - (positions.get(imageSequenceToken('library', right)) ?? 999999))
  newImages.value = [...newImages.value].sort((left, right) => (positions.get(imageSequenceToken('new', left)) ?? 999999) - (positions.get(imageSequenceToken('new', right)) ?? 999999))
  selectedExistingImages.value = [...selected].filter((id) => id.startsWith('existing:')).map((id) => id.slice('existing:'.length))
  if (thumbnailToken && selected.has(String(thumbnailToken))) thumbnailChoice.value = String(thumbnailToken)
  ensureThumbnailChoice()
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
function centerFocal(image) { image.focal_x = 50; image.focal_y = 50; mark() }
function titleToAlt(image) { if (image.title?.trim()) { image.alt_text = image.title.trim(); mark() } }
function filenameToTitle(image) {
  const name = image.file?.name || ''
  if (!name) return
  image.title = name.replace(/\.[^.]+$/, '').replace(/[_-]+/g, ' ').trim()
  mark()
}
async function sha256File(file) {
  if (!file || !globalThis.crypto?.subtle) return ''
  const buffer = await file.arrayBuffer()
  const digest = await globalThis.crypto.subtle.digest('SHA-256', buffer)
  return [...new Uint8Array(digest)].map((value) => value.toString(16).padStart(2, '0')).join('')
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
function appendProjectFields(data, mode = 'normal', workingCopy = false) {
  const payload = { ...form }
  let lifecycle = form.lifecycle
  let visibility = form.visibility
  let publishAt = form.publish_at
  if (mode === 'draft' && !workingCopy) {
    lifecycle = 'draft'
    visibility = 'private'
    publishAt = ''
  } else if (mode === 'draft' && workingCopy) {
    // A working-copy save does not remove an already-published resource from
    // the public archive; it only leaves the new edits unpublished.
    lifecycle = 'published'
  }
  payload.lifecycle = lifecycle
  payload.visibility = visibility
  payload.publish_at = publishAt
  payload.working_copy = workingCopy
  Object.entries(payload).forEach(([key, value]) => {
    if (key === 'show_backlinks') data.append('hide_backlinks', value ? 'false' : 'true')
    else if (key === 'show_artifact_image_info') data.append('hide_artifact_image_info', value ? 'false' : 'true')
    else if (key === 'related_project_ids') data.append(key, JSON.stringify(value || []))
    else if (key === 'alternate_presentations') data.append(key, JSON.stringify(value || []))
    else data.append(key, value ?? '')
  })
}

function imagePayload(image) {
  return {
    id: image.id || '', url: image.url || '', title: image.title || '', description: image.description || '', date: image.date || '',
    alt_text: image.alt_text || '', focal_x: Number(image.focal_x) || 50, focal_y: Number(image.focal_y) || 50, article_layout: image.article_layout || 'center',
  }
}

async function submit(mode = 'normal', workingCopy = false) {
  error.value = ''
  message.value = ''
  const effectiveLifecycle = mode === 'draft' && !workingCopy ? 'draft' : form.lifecycle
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
  if (!workingCopy && effectiveLifecycle === 'published') {
    if (form.type === 'Artifact' && form.artifact_subtype === 'image' && !totalImages.value) { error.value = 'add at least one image before publishing'; return }
    if (form.type === 'Artifact' && form.artifact_subtype !== 'image' && !totalAssets.value) { error.value = `add a ${form.artifact_subtype} asset before publishing`; return }
    if (!['Artifact', 'Photographic'].includes(form.type) && !form.text.trim()) { error.value = 'content is required before publishing'; return }
    if (form.type === 'Photographic' && !totalImages.value && !photographContentCount.value) { error.value = 'photographic projects require at least one image or Photograph resource before publishing'; return }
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
    appendProjectFields(data, mode, workingCopy)
    data.append('resource_contents', JSON.stringify(projectContentsPayload()))
    data.append('preserve_redirect', preserveRedirect ? 'true' : 'false')
    data.append('existing_images', JSON.stringify(keptExisting.value.map(imagePayload)))
    data.append('library_images', JSON.stringify(libraryImages.value.map(imagePayload)))
    data.append('new_image_metadata', JSON.stringify(newImages.value.map(imagePayload)))
    data.append('image_sequence', JSON.stringify(serverImageSequence()))
    const authorPositions = orderedImageEntries.value.flatMap((entry, index) => entry.image.author_as_photograph ? [index + 1] : [])
    data.append('author_image_positions', JSON.stringify(authorPositions))
    data.append('author_image_metadata', JSON.stringify(Object.fromEntries(orderedImageEntries.value.flatMap((entry, index) => {
      if (!entry.image.author_as_photograph) return []
      return [[String(index + 1), {
        display_width: entry.image.display_width || 'large',
        spread_id: String(entry.image.spread_id || ''),
        spread_note: entry.image.spread_note || '',
        spread_prose_enabled: entry.image.spread_prose_enabled ? 'true' : '',
      }]]
    }))))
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
    const result = await apiUpload(endpoint, { method: editing ? 'PUT' : 'POST', body: data, onProgress: (value) => { uploadProgress.value = value }, busyMessage: 'saving project...', successMessage: editing ? 'project saved' : 'project created' })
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
    ['content', snapshot.text || '', form.text || ''], ['lifecycle', snapshot.publication?.lifecycle || 'draft', form.lifecycle], ['visibility', snapshot.publication?.visibility || 'private', form.visibility],
    ['sort order', Number(snapshot.sort_order) || 0, Number(form.sort_order) || 0],
    ['presentation', snapshot.presentation_profile || defaultPresentationForType(snapshot.type), form.presentation_profile], ['reading mode', snapshot.reading_mode || 'Paged', form.reading_mode || 'Paged'], ['artifact layout', snapshot.artifact_layout || 'SideBySide', form.artifact_layout || 'SideBySide'], ['artifact subtype', snapshot.artifact_subtype || 'image', form.artifact_subtype || 'image'], ['artifact image information', snapshot.show_artifact_image_info !== false, form.show_artifact_image_info !== false], ['backlinks visibility', snapshot.show_backlinks !== false, form.show_backlinks !== false],
    ['relationships', JSON.stringify([snapshot.parent_project_id || 0, snapshot.previous_project_id || 0, snapshot.next_project_id || 0, snapshot.related_project_ids || []]), JSON.stringify([Number(form.parent_project_id) || 0, Number(form.previous_project_id) || 0, Number(form.next_project_id) || 0, form.related_project_ids || []])],
    ['contents', JSON.stringify((revision.content_memberships || []).map((item) => item.member_resource_id)), JSON.stringify(projectContents.value.map((item) => item.resource_id))],
    ['images', JSON.stringify((snapshot.images || []).map((image) => [image.url, image.title, image.date, image.description, image.alt_text, image.focal_x, image.focal_y])), JSON.stringify(previewImages.value.map((image) => [image.url, image.title, image.date, image.description, image.alt_text, image.focal_x, image.focal_y]))],
    ['thumbnail', snapshot.thumbnail_url || snapshot.image_url || '', previewThumbnail.value?.url || ''],
    ['files', JSON.stringify((snapshot.assets || []).map((asset) => [asset.id, asset.title, asset.display_mode, asset.download_enabled])), JSON.stringify([...existingAssets.value.filter((asset) => asset.keep !== false), ...libraryAssets.value, ...newAssets.value].map((asset) => [asset.id || asset.source_key || asset.localID, asset.title, asset.display_mode, asset.download_enabled]))],
  ]
  return changedFieldLabels(fields)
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

      <section v-if="previewMode" class="project-preview-studio">
        <div class="project-preview-visitor-page">
          <div class="page-tools project-preview-tools"><span>← projects</span><span>visitor preview · {{ previewView || form.presentation_profile }}</span></div>
          <ProjectLivePreview :form="form" :images="photographicProject ? photographicPreviewImages : previewImages" :thumbnail="previewThumbnail" :view="previewView || form.presentation_profile" />
        </div>
        <aside class="project-preview-editor-dock" aria-label="Live project preview controls">
          <header><strong>project preview</strong><small>form changes appear in the visitor mockup immediately</small></header>
          <label>title<input v-model="form.title"></label>
          <label v-if="photographicProject">preview view<select v-model="previewView"><option v-for="profile in previewAvailableViews" :key="`preview-${profile}`" :value="profile">{{ presentationLabel(profile) }}</option></select></label>
          <label v-else>presentation<select v-model="form.presentation_profile"><option v-for="profile in presentationOptions" :key="`preview-primary-${profile}`" :value="profile">{{ presentationLabel(profile) }}</option></select></label>
          <label>description<textarea v-model="form.description" rows="5" placeholder="optional"></textarea></label>
          <MarkdownEditor v-model="form.text" :rows="12" aria-label="Live preview project editor" :internal-links="relationOptions" :allow-page-break="form.type === 'Document'" allow-image-insert @insert-image="projectImagePickerOpen = true" />
          <div class="editor-actions"><button type="button" @click="projectImagePickerOpen = true">insert image</button><button type="button" @click="previewMode = false">back to full form</button></div>
        </aside>
      </section>

      <div v-else class="project-editor-grid">
        <section class="editor-panel editor-panel--wide editor-panel--actions publishing-routing-panel">
          <header><span>01</span><div><h2>project setup</h2><p>Choose the project form, visitor presentation, publication state, and route.</p></div></header>
          <div class="project-setup-grid">
            <section class="project-setup-block project-setup-type">
              <h3>type / view</h3>
              <div class="segmented project-type-selector" role="group" aria-label="Project type">
                <button type="button" :class="{ active: form.type === 'Document' }" :aria-pressed="form.type === 'Document'" @click="selectProjectType('Document')">document</button>
                <button type="button" :class="{ active: form.type === 'Photographic' }" :aria-pressed="form.type === 'Photographic'" @click="selectProjectType('Photographic')">photographic</button>
                <button type="button" :class="{ active: form.type === 'Artifact' }" :aria-pressed="form.type === 'Artifact'" @click="selectProjectType('Artifact')">artifact</button>
                <button type="button" :class="{ active: form.type === 'Application' }" :aria-pressed="form.type === 'Application'" @click="selectProjectType('Application')">application</button>
              </div>
              <div class="project-view-setting">
                <label>primary presentation
                  <select v-model="form.presentation_profile"><option v-for="profile in presentationOptions" :key="profile" :value="profile">{{ presentationLabel(profile) }}</option></select>
                </label>
                <label v-if="form.type === 'Document'">document flow
                  <select v-model="form.reading_mode"><option>Paged</option><option>Continuous</option></select>
                </label>
                <label v-if="form.type === 'Artifact'">artifact subtype
                  <select v-model="form.artifact_subtype" aria-label="Artifact subtype" @change="artifactSubtypeChange"><option value="image">image</option><option value="audio">audio</option><option value="file">file</option></select>
                </label>
                <template v-if="form.type === 'Application'">
                  <span class="application-view-summary">Flowerpress presents the project record; the application launches on its Microgarden-hosted address.</span>
                </template>
                <fieldset v-if="photographicProject" class="photographic-alternate-presentations"><legend>alternate views</legend><label v-for="profile in presentationOptions.filter((value) => value !== form.presentation_profile)" :key="`alternate-${profile}`"><input type="checkbox" :checked="form.alternate_presentations.includes(profile)" @change="toggleAlternatePresentation(profile)">{{ presentationLabel(profile) }}</label></fieldset>
                <label v-if="photographicProject">grid columns<select v-model.number="form.photographic_grid_columns"><option :value="2">2</option><option :value="3">3</option><option :value="4">4</option></select></label>
                <small v-if="photographicProject">The primary view defines the intended reading. Enabled alternates remain available as restrained visitor navigation. Spread grouping and optional prose are composed directly inside Images → Organize alongside sequence ordering.</small><small v-else>Presentation choices are constrained by project type.</small>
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
              <label>runtime state<select v-model="form.application_status"><option v-for="status in APPLICATION_STATUS_VALUES" :key="status" :value="status">{{ status }}</option></select></label>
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
              <label>lifecycle
                <select v-model="form.lifecycle"><option v-for="value in LIFECYCLE_VALUES" :key="value" :value="value">{{ value }}</option></select>
              </label>
              <label>visibility
                <select v-model="form.visibility"><option v-for="value in VISIBILITY_VALUES" :key="value" :value="value">{{ value }}</option></select>
              </label>
              <label v-if="form.lifecycle === 'draft'">publish at<input v-model="form.publish_at" type="datetime-local"></label>
              <label v-if="form.lifecycle === 'published'">unpublish at<input v-model="form.unpublish_at" type="datetime-local"></label>
              <small>{{ publicationStatusLabel }} · public is listed, unlisted is direct-link only, and private is owner/review access only.</small>
              <div class="editor-actions project-action-stack publication-actions">
                <button type="submit" :disabled="loading">{{ loading ? 'saving...' : (editing ? 'update project' : 'create project') }}</button>
                <button type="button" :disabled="loading" @click="submit('draft')">save as draft</button>
                <button v-if="editing && wasPublished" type="button" :disabled="loading" @click="submit('draft', true)">save working copy</button>
                <button type="button" :disabled="loading" @click="openLivePreview">live preview</button>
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

        <EditorPanel class="editor-panel--wide identity-description-panel" number="02" title="identity / description" description="Title, date, archive placement, and optional descriptive text." :collapsed="collapsed.identity" collapse-label="identity and description" body-class="identity-description-body" @toggle="toggleSection('identity')">
          <div v-if="form.type === 'Artifact'" class="artifact-editor-card">
            <div class="artifact-editor-register">
              <div class="artifact-editor-register-value"><span>artifact</span><strong>{{ form.artifact_subtype }}</strong></div>
              <label><span>title</span><input v-model="form.title" placeholder="untitled"></label>
              <label><span>date</span><input v-model="form.date_year" placeholder="optional"></label>
            </div>
            <div class="artifact-editor-placement"><label>sort order<input v-model.number="form.sort_order" type="number" min="0" placeholder="0"></label></div>
            <label v-if="form.artifact_subtype === 'image' && totalImages === 2" class="artifact-layout-control">diptych layout<select v-model="form.artifact_layout"><option value="SideBySide">side by side</option><option value="Stacked">stacked</option></select></label>
            <p v-else-if="form.artifact_subtype === 'image' && totalImages === 3" class="artifact-layout-note">triptych layout · three vertical panels</p>
            <label v-if="form.artifact_subtype === 'image'" class="artifact-image-info-toggle"><input v-model="form.show_artifact_image_info" type="checkbox"><span><strong>show image information</strong><small>Titles and metadata stay available in the lightbox when omitted here.</small></span></label>
            <div class="editor-field artifact-editor-description compact-description-editor"><span class="editor-field-label">description</span><MarkdownEditor v-model="form.description" :rows="3" aria-label="Artifact description" :internal-links="relationOptions" /><small>Optional. Appears beneath the artifact media.</small></div>
          </div>
          <div v-else class="form-grid project-details-grid">
            <label>title *<input v-model="form.title" required></label>
            <label>date<input v-model="form.date_year" placeholder="optional"></label>

            <label>sort order<input v-model.number="form.sort_order" type="number" min="0" placeholder="0"></label>
            <div class="span-two editor-field compact-description-editor"><span class="editor-field-label">description</span><MarkdownEditor v-model="form.description" :rows="3" aria-label="Project description" :internal-links="relationOptions" /><small>Optional. Displayed on the archive page when present.</small></div>
          </div>
          <div v-if="editing && form.type === 'Photographic' && (existing.length || photographContentCount)" class="project-details-workstation">
            <div><strong>contact sheet</strong><small>Preview and export the saved photograph order from the workstation.</small></div>
            <button type="button" @click="contactSheetWorkstationOpen = true">workstation</button>
          </div>
        </EditorPanel>

        <section v-if="form.type !== 'Artifact'" class="editor-panel editor-panel--wide content-editor-panel" :class="{ 'distraction-free-editor': distractionFree }">
          <header><span>03</span><div><h2>content</h2><p>Expanded archive Markdown, stable internal links, alignment blocks, and authored page breaks are rendered in the reading view.</p></div><div class="panel-header-actions"><button type="button" @click="distractionFree = !distractionFree">{{ distractionFree ? 'exit focus' : 'focus editor' }}</button><button type="button" class="section-collapse-arrow" :aria-expanded="!collapsed.content" :aria-label="collapsed.content ? 'expand content' : 'collapse content'" @click="toggleSection('content')">{{ collapsed.content ? '▸' : '▾' }}</button></div></header>
          <div v-show="!collapsed.content || distractionFree" class="editor-panel-body"><div class="editor-field"><span class="editor-field-label">content</span><MarkdownEditor ref="projectEditorRef" v-model="form.text" :rows="distractionFree ? 38 : 24" aria-label="Project text" :internal-links="relationOptions" :allow-page-break="form.type === 'Document'" allow-image-insert @insert-image="projectImagePickerOpen = true" /></div></div>
        </section>

        <EditorPanel v-if="form.type !== 'Artifact'" class="editor-panel--wide project-contents-panel" number="04" title="authored resources" description="Compose the canonical Photograph resources that constitute this project. Supporting images remain media until authored." :collapsed="collapsed.contents" collapse-label="authored resources" @toggle="toggleSection('contents')">
          <div class="project-contents-summary">
            <div><strong>{{ projectContents.length }} authored Photograph{{ projectContents.length === 1 ? '' : 's' }}</strong><small v-if="photographContentCount">These resources preserve canonical Photograph identity while Images → Organize controls their order and spread composition.</small><small v-else>Images are authored as Photographs by default when the Project is saved.</small></div>
            <button type="button" @click="contentPickerOpen = !contentPickerOpen">{{ contentPickerOpen ? 'close photograph picker' : 'add photograph' }}</button>
          </div>
          <div v-if="projectContents.length" class="project-content-list">
            <article v-for="(item, index) in projectContents" :key="item.resource_id" class="project-content-row">
              <img :src="projectContentPreview(item)" :alt="item.alt_text || item.title || 'Project content preview'">
              <div class="project-content-copy"><strong>{{ String(index + 1).padStart(2, '0') }} · {{ item.title || 'untitled' }}</strong><small>{{ item.kind }} · canonical resource</small><small v-if="item.caption">{{ item.caption }}</small>
              </div>
              <div class="project-content-actions"><button type="button" :disabled="index === 0" aria-label="Move content up" @click="moveProjectContent(index, -1)">↑</button><button type="button" :disabled="index === projectContents.length - 1" aria-label="Move content down" @click="moveProjectContent(index, 1)">↓</button><button type="button" @click="removeProjectContent(index)">remove</button></div>
            </article>
          </div>
          <div v-if="contentPickerOpen" class="project-content-picker">
            <div v-if="resourceCollections.length" class="project-content-collection-picker">
              <label>add from collection<select v-model="contentCollectionID"><option value="">select working set</option><option v-for="item in resourceCollections" :key="item.collection.id" :value="item.collection.id">{{ item.collection.title }} [{{ item.members.length }}]</option></select></label>
              <button type="button" :disabled="!collectionContentCandidates.length" @click="addCollectionContents">add available members</button>
              <small v-if="selectedContentCollection">{{ collectionContentCandidates.length }} Photograph{{ collectionContentCandidates.length === 1 ? '' : 's' }} available from this Collection.</small>
            </div>
            <article v-for="item in contentCandidates" :key="item.resource_id">
              <img :src="projectContentPreview(item)" :alt="item.alt_text || item.title || 'Resource preview'">
              <div><strong>{{ item.title || 'untitled' }}</strong><small>{{ item.kind }}</small></div>
              <button type="button" @click="addProjectContent(item)">add</button>
            </article>
            <p v-if="!contentCandidates.length">No additional Photograph resources are available. Author an image below or promote one from the Media Library.</p>
          </div>
          <p class="project-contents-note"><strong>Supporting media remains separate.</strong> Images below can illustrate a project without becoming authored works. Artifacts and Collections are managed under Connections rather than as constitutive contents.</p>
        </EditorPanel>

        <EditorPanel v-if="form.type !== 'Artifact' || form.artifact_subtype === 'image'" class="editor-panel--wide image-editor-panel" number="05" title="images" :description="form.type === 'Artifact' ? 'Attach up to three images for a single, diptych, or triptych study.' : 'Order images, edit metadata and focal points, reuse media, and select the project thumbnail.'" :collapsed="collapsed.images" @toggle="toggleSection('images')">

          <section v-if="totalImages" class="image-fieldset current-images-section">
            <header class="current-images-header"><strong>current images</strong><div><button type="button" @click="imageOrganizerOpen = true">organize images</button><button type="button" class="section-collapse-arrow" :aria-expanded="!currentImagesCollapsed" :aria-label="currentImagesCollapsed ? 'expand current images' : 'collapse current images'" @click="currentImagesCollapsed = !currentImagesCollapsed">{{ currentImagesCollapsed ? '▸' : '▾' }}</button></div></header>
            <div v-show="!currentImagesCollapsed" class="current-images-body">
              <div v-if="existing.length" class="image-manager image-manager--vertical">
                <article v-for="(image, index) in existing" :key="image.id || `${image.url}-${index}`" :class="{ removed: !image.keep }">
                  <div class="image-visual-tools">
                    <button type="button" class="focal-image-stage" :disabled="!image.keep" :style="{ aspectRatio: image.width && image.height ? `${image.width} / ${image.height}` : undefined }" title="Click the photograph to set its focal point" @click="setFocal($event, image)"><img :src="image.url" :alt="image.alt_text || image.title || `${form.title} existing image ${index + 1}`"><i :style="{ left: `${image.focal_x}%`, top: `${image.focal_y}%` }"></i></button>
                    <div class="image-quick-tools"><button type="button" :disabled="!image.keep" @click="openLightbox(keptExisting.map(toLightboxItem), keptExisting.findIndex((item) => item.id === image.id), form.title)">view full</button><button type="button" :disabled="!image.keep" @click="centerFocal(image)">center focal</button><button type="button" :disabled="!image.keep || !image.title" @click="titleToAlt(image)">title → alt</button><small>focal {{ image.focal_x }} / {{ image.focal_y }}</small></div>
                  </div>
                  <div class="image-manager-fields"><label>image title<input v-model="image.title" :disabled="!image.keep" placeholder="optional"></label><div class="image-meta-row"><label>image date<input v-model="image.date" :disabled="!image.keep" placeholder="optional"></label><label class="thumbnail-radio"><input v-model="thumbnailChoice" type="radio" :value="`existing:${image.id}`" :disabled="!image.keep">use as thumbnail</label></div><label>alt text<input v-model="image.alt_text" :disabled="!image.keep" placeholder="describe the visible image"></label><label>image description<textarea v-model="image.description" :disabled="!image.keep" rows="3" placeholder="shown in the lightbox"></textarea></label><label v-if="imageAuthoredInProject(image)" class="image-author-toggle authored"><input type="checkbox" checked disabled><span><strong>authored Photograph included</strong><small>This image already participates as a canonical authored resource. Remove it from Authored Resources above to detach it from this Project.</small></span></label><label v-else class="image-author-toggle"><input v-model="image.author_as_photograph" type="checkbox" :disabled="!image.keep"><span><strong>{{ existingPhotographForImage(image) ? 'add existing Photograph to authored resources' : 'author as Photograph' }}</strong><small>On save, preserve this image as Media, create/reuse its Photograph identity, and add it to Authored Resources.</small></span></label><small>{{ image.processing_status }}<template v-if="image.width"> · {{ image.width }}×{{ image.height }}</template></small></div>
                  <div class="image-manager-actions"><button type="button" @click="toggleExisting(image)">{{ image.keep ? 'remove' : 'keep' }}</button></div>
                </article>
              </div>

              <fieldset v-if="libraryImages.length" class="image-subgroup"><legend>reused media</legend><div class="image-manager image-manager--vertical">
                <article v-for="(image, index) in libraryImages" :key="image.localID">
                  <div class="image-visual-tools"><button type="button" class="focal-image-stage" :style="{ aspectRatio: image.width && image.height ? `${image.width} / ${image.height}` : undefined }" title="Click the photograph to set its focal point" @click="setFocal($event, image)"><img :src="image.url" :alt="image.alt_text || image.title"><i :style="{ left: `${image.focal_x}%`, top: `${image.focal_y}%` }"></i></button><div class="image-quick-tools"><button type="button" @click="openLightbox([toLightboxItem(image)], 0, form.title)">view full</button><button type="button" @click="centerFocal(image)">center focal</button><button type="button" :disabled="!image.title" @click="titleToAlt(image)">title → alt</button><small>focal {{ image.focal_x }} / {{ image.focal_y }}</small></div></div>
                  <div class="image-manager-fields"><label>image title<input v-model="image.title" placeholder="optional"></label><div class="image-meta-row"><label>image date<input v-model="image.date" placeholder="optional"></label><label class="thumbnail-radio"><input v-model="thumbnailChoice" type="radio" :value="`library:${image.localID}`">use as thumbnail</label></div><label>alt text<input v-model="image.alt_text" placeholder="describe the visible image"></label><label>image description<textarea v-model="image.description" rows="3" placeholder="shown in the lightbox"></textarea></label><label v-if="imageAuthoredInProject(image)" class="image-author-toggle authored"><input type="checkbox" checked disabled><span><strong>authored Photograph included</strong><small>Remove it from Authored Resources above to detach it from this Project.</small></span></label><label v-else class="image-author-toggle"><input v-model="image.author_as_photograph" type="checkbox"><span><strong>{{ existingPhotographForImage(image) ? 'add existing Photograph to authored resources' : 'author as Photograph' }}</strong><small>On save, create/reuse the canonical Photograph and include it in Authored Resources.</small></span></label></div>
                  <div class="image-manager-actions"><button type="button" @click="removeLibrary(index)">remove</button></div>
                </article>
              </div></fieldset>

              <fieldset v-if="newImages.length" class="image-subgroup"><legend>new uploads</legend><div class="image-manager image-manager--vertical new-image-manager">
                <article v-for="(image, index) in newImages" :key="image.localID">
                  <div class="image-visual-tools"><button type="button" class="focal-image-stage" :style="{ aspectRatio: image.width && image.height ? `${image.width} / ${image.height}` : undefined }" title="Click the photograph to set its focal point" @click="setFocal($event, image)"><img :src="image.preview" :alt="image.alt_text || image.title || `New upload ${image.file.name}`"><i :style="{ left: `${image.focal_x}%`, top: `${image.focal_y}%` }"></i></button><div class="image-quick-tools"><button type="button" @click="openLightbox([toLightboxItem({ ...image, url: image.preview })], 0, form.title)">view full</button><button type="button" @click="centerFocal(image)">center focal</button><button type="button" @click="filenameToTitle(image)">filename → title</button><button type="button" :disabled="!image.title" @click="titleToAlt(image)">title → alt</button><small>focal {{ image.focal_x }} / {{ image.focal_y }}</small></div></div>
                  <div class="image-manager-fields"><small>{{ image.file.name }}</small><label>image title<input v-model="image.title" placeholder="optional"></label><div class="image-meta-row"><label>image date<input v-model="image.date" placeholder="optional"></label><label class="thumbnail-radio"><input v-model="thumbnailChoice" type="radio" :value="`new:${image.localID}`">use as thumbnail</label></div><label>alt text<input v-model="image.alt_text" placeholder="describe the visible image"></label><label>image description<textarea v-model="image.description" rows="3" placeholder="shown in the lightbox"></textarea></label><label class="image-author-toggle"><input v-model="image.author_as_photograph" type="checkbox"><span><strong>author as Photograph</strong><small>The uploaded image will remain supporting Media and gain a canonical Photograph resource on save.</small></span></label><progress v-if="loading" max="100" :value="fileProgress(index)"></progress></div>
                  <div class="image-manager-actions"><button type="button" @click="removeNew(index)">remove</button></div>
                </article>
              </div></fieldset>
            </div>
          </section>

          <div class="image-source-actions">
            <label class="image-upload-control" :class="{ disabled: form.type === 'Artifact' && artifactHasAsset }">add image files<input type="file" accept="image/jpeg,image/png,image/gif,image/webp" multiple :disabled="form.type === 'Artifact' && artifactHasAsset" @change="selectImages"><small>{{ form.type === 'Artifact' ? (artifactHasAsset ? 'Remove the attached file to create an image artifact.' : 'Up to three images.') : 'Images are authored as Photograph resources by default and remain reusable Media.' }}</small></label>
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


        </EditorPanel>

        <EditorPanel v-if="form.type !== 'Artifact' || form.artifact_subtype !== 'image'" class="editor-panel--wide asset-editor-panel" number="06" title="files & audio" :description="form.type === 'Artifact' ? 'Attach one audio or file object. Use a dedicated thumbnail as its cover or icon; otherwise favicon.ico is used.' : 'Host ZIP, MP3, WAV, FLAC, PDF, ODT, and UTF-8 TXT resources. ODT and ZIP remain download-only.'" :collapsed="collapsed.assets" collapse-label="files" @toggle="toggleSection('assets')">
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
              <AssetMetadataFields :asset="asset" :disabled="asset.keep === false" :presentation-options="assetPresentationOptions(asset)" />
              <div class="asset-actions"><label class="asset-replace-button" :class="{ disabled: asset.keep === false }">replace<input class="visually-hidden" type="file" :accept="assetUploadAccept" :disabled="asset.keep === false" @change="selectAssetReplacement(asset, $event)"></label><button v-if="asset.replacementFile" type="button" @click="clearAssetReplacement(asset)">cancel replacement</button><button type="button" :disabled="index === 0 || asset.keep === false" aria-label="Move file up" @click="moveExistingAsset(index, -1)">↑</button><button type="button" :disabled="index === existingAssets.length - 1 || asset.keep === false" aria-label="Move file down" @click="moveExistingAsset(index, 1)">↓</button><button type="button" @click="toggleExistingAsset(asset)">{{ asset.keep === false ? 'keep' : 'remove' }}</button></div>
              <AudioPlayer v-if="asset.kind === 'audio'" class="asset-editor-audio-player" :src="asset.replacementPreview || asset.playback_url || ''" :title="asset.title || asset.original_name || 'audio'" :duration="asset.duration_seconds" :waveform="asset.waveform_url || ''" />
            </article>
            <article v-for="(asset, index) in libraryAssets" :key="asset.source_key">
              <div class="asset-summary"><strong>{{ asset.title || asset.original_name || 'untitled' }}</strong><small>reused · {{ (asset.format || asset.kind).toUpperCase() }} · {{ humanBytes(asset.size_bytes) }}</small></div>
              <AssetMetadataFields :asset="asset" :presentation-options="assetPresentationOptions(asset)" />
              <div class="asset-actions"><button type="button" :disabled="index === 0" aria-label="Move reused file up" @click="moveLibraryAsset(index, -1)">↑</button><button type="button" :disabled="index === libraryAssets.length - 1" aria-label="Move reused file down" @click="moveLibraryAsset(index, 1)">↓</button><button type="button" @click="removeLibraryAsset(index)">remove</button></div>
              <AudioPlayer v-if="asset.kind === 'audio'" class="asset-editor-audio-player" :src="asset.playback_url || ''" :title="asset.title || asset.original_name || 'audio'" :duration="asset.duration_seconds" :waveform="asset.waveform_url || ''" />
            </article>
            <article v-for="(asset, index) in newAssets" :key="asset.localID">
              <div class="asset-summary"><strong>{{ asset.file.name }}</strong><small>{{ humanBytes(asset.file.size) }}</small></div>
              <AssetMetadataFields :asset="asset" title-placeholder="defaults to original filename" :presentation-options="assetPresentationOptions(asset)" />
              <div class="asset-actions"><button type="button" :disabled="index === 0" aria-label="Move file up" @click="moveNewAsset(index, -1)">↑</button><button type="button" :disabled="index === newAssets.length - 1" aria-label="Move file down" @click="moveNewAsset(index, 1)">↓</button><button type="button" @click="removeNewAsset(index)">remove</button></div>
              <AudioPlayer v-if="asset.kind === 'audio'" class="asset-editor-audio-player" :src="asset.preview || ''" :title="asset.title || asset.original_name || 'audio'" />
            </article>
          </div>
        </EditorPanel>

        <EditorPanel class="editor-panel--wide discovery-resource-panel" number="07" title="discovery / sharing" description="Optional overrides for search results, canonical identity, and link previews. Blank fields inherit Flowerpress defaults." :collapsed="collapsed.discovery" collapse-label="discovery and sharing" @toggle="toggleSection('discovery')">
          <div class="form-grid">
            <label>search title<input v-model="form.discovery_title" maxlength="180" :placeholder="form.title || 'inherits project title'"></label>
            <label>indexing<select v-model="form.discovery_indexing"><option value="inherit">inherit publication state</option><option value="index">index public publication</option><option value="noindex">noindex</option></select><small>Unlisted, private, draft, and password-gated resources remain noindex regardless.</small></label>
            <label class="span-two">search description<textarea v-model="form.discovery_description" rows="3" maxlength="1000" :placeholder="form.description || 'inherits project description'"></textarea></label>
            <label class="span-two">canonical URL<input v-model="form.discovery_canonical_url" placeholder="blank = current Flowerpress URL"></label>
            <label>share title<input v-model="form.discovery_social_title" maxlength="180" placeholder="blank = search/project title"></label>
            <label>share image URL<input v-model="form.discovery_social_image_url" placeholder="blank = project thumbnail"></label>
            <label class="span-two">share description<textarea v-model="form.discovery_social_description" rows="3" maxlength="1000" placeholder="blank = search/project description"></textarea></label>
          </div>
        </EditorPanel>

        <ReviewLinksPanel
          v-if="editing"
          class="editor-panel--wide"
          :api-base="projectAPIBase"
          number="08"
          description="Create revocable, optionally expiring access to drafts or other non-public project states."
          :collapsed="collapsed.reviewLinks"
          @toggle="toggleSection('reviewLinks')"
          @error="error = $event"
          @message="message = $event"
        />

        <RelationshipsPanel
          class="editor-panel--wide"
          :form="form"
          :options="relationOptions"
          number="09"
          title="connections"
          description="Associate this project with sequences, related work, Artifacts, and owner-side Collections without making them constitutive contents."
          :collapsed="collapsed.relationships"
          noun="resource"
          option-types
          :related-size="5"
          :related-exclude-types="['Artifact']"
          show-backlinks-toggle
          @toggle="toggleSection('relationships')"
        >
          <section class="project-connections-artifacts">
            <header><div><strong>artifacts</strong><small>Artifact resources accompany, document, or otherwise connect to this Project; they do not become authored contents.</small></div></header>
            <div v-if="artifactConnectionOptions.length" class="project-artifact-connection-grid">
              <button v-for="artifact in artifactConnectionOptions" :key="`connection-artifact-${artifact.id}`" type="button" :class="{ active: artifactConnectionIDs.has(String(artifact.id)) }" @click="toggleArtifactConnection(artifact)"><span><strong>{{ artifact.title || 'untitled artifact' }}</strong><small>{{ artifact.artifact_subtype || 'artifact' }}<template v-if="artifact.date_year"> · {{ artifact.date_year }}</template></small></span><em>{{ artifactConnectionIDs.has(String(artifact.id)) ? 'connected' : 'connect' }}</em></button>
            </div>
            <p v-else>No Artifact resources exist yet.</p>
          </section>
          <section class="project-connections-collections">
            <header><div><strong>collections</strong><small>Associative working sets only. Collection membership does not alter project authorship or presentation.</small></div><a href="/account/collections" @click="routeClick($event, '/account/collections')">manage collections →</a></header>
            <div v-if="resourceCollections.length" class="project-collection-membership-grid">
              <button v-for="item in resourceCollections" :key="`connection-collection-${item.collection.id}`" type="button" :class="{ active: projectCollectionMemberships.has(Number(item.collection.id)) }" @click="toggleProjectCollection(item)">
                <span><strong>{{ item.collection.title }}</strong><small>{{ item.collection.purpose || 'general' }} · {{ item.members.length }} resource{{ item.members.length === 1 ? '' : 's' }}</small></span><em>{{ projectCollectionMemberships.has(Number(item.collection.id)) ? 'member' : 'add' }}</em>
              </button>
            </div>
            <p v-else>No resource Collections exist yet.</p>
            <small v-if="!editing">Save this project once before assigning it to Collections.</small>
          </section>
        </RelationshipsPanel>

        <RevisionHistoryPanel
          v-if="editing"
          class="editor-panel--wide"
          :revisions="revisions"
          :changes="revisionChanges"
          number="10"
          description="Each saved update preserves the previous project state."
          mode="button"
          :open="revisionsOpen"
          @toggle="revisionsOpen = !revisionsOpen"
          @restore="restoreRevision"
        />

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

  <ImageOrganizer v-if="imageOrganizerOpen" :images="organizerImages" :selected-ids="organizerImages.map((image) => image.id)" :project-title="form.title" :thumbnail-token="thumbnailChoice" :photographic="photographicProject" allow-compositions @apply="applyImageOrganization" @close="imageOrganizerOpen = false" />
  <ContactSheetWorkstation v-if="contactSheetWorkstationOpen && editing && form.type === 'Photographic'" :project-slug="editSlug" :project-title="form.title" :project-images="authoredPhotographPreviewImages.length ? authoredPhotographPreviewImages : keptExisting.map(toLightboxItem)" :selected-image-ids="selectedExistingImages" @close="contactSheetWorkstationOpen = false" />

  <PreviewDialog :open="previewOpen" :label="`Preview ${form.title || 'project'}`" @close="previewOpen = false">
    <template #header><span>{{ projectPath }}</span><span>{{ publicationStatusLabel }}</span></template>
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
        <a v-if="previewArtifactAsset?.download_url" class="artifact-download-link" :href="previewArtifactAsset.download_url">download link</a>
      </section>
      <section v-else-if="form.type === 'Application'" class="application-project application-project--preview">
        <div class="application-stage">
          <img :src="previewThumbnail?.poster_url || previewThumbnail?.url || DEFAULT_IMAGE_URL" :alt="previewThumbnail?.alt_text || form.title || 'Application preview'">
          <div class="application-launch-panel">
            <span class="application-runtime-state" :data-state="form.application_status">{{ form.application_status }}</span>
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
        <section v-if="form.type === 'Photographic' && photographicPreviewImages.length" class="preview-gallery">
          <figure v-for="(image, index) in photographicPreviewImages" :key="`${image.url}-${index}`"><img :src="image.poster_url || image.url" :alt="image.alt_text || image.title || `Image ${index + 1}`"><figcaption><strong v-if="image.title">{{ image.title }}</strong><i v-if="image.date">{{ image.date }}</i><p v-if="image.description">{{ image.description }}</p></figcaption></figure>
        </section>
      </template>
    </article>
  </PreviewDialog>
</template>
