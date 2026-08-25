<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import EditorPanel from '../components/forms/EditorPanel.vue'
import ReviewLinksPanel from '../components/forms/ReviewLinksPanel.vue'
import ImageOrganizer from '../components/ImageOrganizer.vue'
import MarkdownEditor from '../components/MarkdownEditor.vue'
import { api } from '../lib/api.js'
import { DEFAULT_IMAGE_URL } from '../lib/defaults.js'
import { publicationLabel, projectPublicationLabel } from '../lib/resources.js'
import { slugify } from '../lib/text.js'
import { useFormSections } from '../composables/useFormSections.js'
import { askConfirm } from '../state/confirm.js'
import { navigate, query, route, routeClick } from '../state/router.js'

const loading = ref(true)
const exhibitions = ref([])
const projects = ref([])
const resourceCollections = ref([])
const curateCollectionID = ref('')
const error = ref('')
const message = ref('')
const editingSlug = ref(query('edit'))
const originalSlug = ref('')
const originalTitle = ref('')
function exhibitionFilter() {
  const params = new URLSearchParams(route.search)
  let lifecycle = params.get('lifecycle') || ''
  let visibility = params.get('visibility') || ''
  let scheduled = params.get('scheduled') || ''
  let label = ''
  if (lifecycle === 'archived') label = 'archived'
  else if (lifecycle === 'draft' && scheduled === 'true') label = 'scheduled'
  else if (lifecycle === 'draft') label = 'draft'
  else if (lifecycle === 'published' && visibility === 'unlisted') label = 'unlisted'
  else if (lifecycle === 'published' && visibility === 'private') label = 'private'
  else if (lifecycle === 'published' && visibility === 'public') label = 'published'
  return { lifecycle, visibility, scheduled, label }
}
const publicationFilter = computed(exhibitionFilter)
function exhibitionScheduled(item) {
  const state = exhibitionPublication(item)
  return state.lifecycle === 'draft' && Boolean(state.publish_at) && new Date(state.publish_at).getTime() > Date.now()
}
const visibleExhibitions = computed(() => exhibitions.value.filter((item) => {
  const filter = publicationFilter.value
  if (!filter.lifecycle && !filter.visibility && !filter.scheduled) return true
  const state = exhibitionPublication(item)
  if (filter.lifecycle && state.lifecycle !== filter.lifecycle) return false
  if (filter.visibility && state.visibility !== filter.visibility) return false
  if (filter.scheduled === 'true' && !exhibitionScheduled(item)) return false
  if (filter.scheduled === 'false' && exhibitionScheduled(item)) return false
  return true
}))
const sequenceOrganizerOpen = ref(false)
const projectPickerOpen = ref(false)
const projectSearch = ref('')
const { collapsed, toggleSection } = useFormSections({ details: false, introduction: true, curate: false, sequence: false, reviewLinks: true })
const exhibitionAPIBase = computed(() => editingSlug.value ? `/api/exhibitions/${encodeURIComponent(editingSlug.value)}` : '')

const LIFECYCLE_VALUES = Object.freeze(['draft', 'published', 'archived'])
const VISIBILITY_VALUES = Object.freeze(['public', 'unlisted', 'private'])
function exhibitionPublication(item) {
  return item?.publication || { lifecycle: 'draft', visibility: 'private' }
}
function exhibitionPublicationLabel(item) {
  const state = exhibitionPublication(item)
  return publicationLabel(state.lifecycle, state.visibility, state.publish_at)
}
const publicationStatus = computed(() => publicationLabel(form.lifecycle, form.visibility, form.publish_at))

const form = reactive({ id: 0, title: '', slug: '', text: '', lifecycle: 'draft', visibility: 'private', publish_at: '', unpublish_at: '', starts_at: '', ends_at: '', curated_project_ids: [], items: [] })
const visibleProjects = computed(() => {
  const needle = projectSearch.value.trim().toLowerCase()
  const available = projects.value.filter((project) => !form.curated_project_ids.includes(Number(project.id)))
  return needle ? available.filter((project) => `${project.title} ${project.type}`.toLowerCase().includes(needle)) : available
})
const curatedProjects = computed(() => form.curated_project_ids.map((id) => projects.value.find((project) => Number(project.id) === Number(id))).filter(Boolean))
const selectedCurateCollection = computed(() => resourceCollections.value.find((item) => String(item.collection?.id) === String(curateCollectionID.value)) || null)
const collectionCurateProjects = computed(() => {
  const resourceIDs = new Set((selectedCurateCollection.value?.members || []).map((item) => item.resource_id))
  return projects.value.filter((project) => project.resource_id && resourceIDs.has(project.resource_id) && !form.curated_project_ids.includes(Number(project.id)))
})
const sequenceOrganizerImages = computed(() => form.items.map((item, index) => {
  const project = selectedProject(item)
  const image = selectedImage(item)
  return {
    id: sequenceItemKey(item, index),
    url: image?.poster_url || image?.url || projectThumbnail(project),
    title: image?.title || project?.title || 'untitled',
    subtitle: project?.title || '',
    date: image?.date || '',
  }
}))

function sequenceItemKey(item, index = 0) {
  const projectID = String(item?.project_id || '')
  const imageID = String(item?.image_id || `project-${index}`)
  return `${projectID}:${imageID}`
}
function reset() {
  Object.assign(form, { id: 0, title: '', slug: '', text: '', lifecycle: 'draft', visibility: 'private', publish_at: '', unpublish_at: '', starts_at: '', ends_at: '', curated_project_ids: [], items: [] })
  editingSlug.value = ''
  originalSlug.value = ''
  originalTitle.value = ''
  projectPickerOpen.value = false
  sequenceOrganizerOpen.value = false
  projectSearch.value = ''
  error.value = ''
  message.value = ''
}
function edit(item) {
  editingSlug.value = item.slug
  originalSlug.value = item.slug
  originalTitle.value = item.title
  const itemProjectIDs = [...new Set((item.items || []).map((entry) => Number(entry.project?.id)).filter(Boolean))]
  Object.assign(form, {
    id: item.id,
    title: item.title,
    slug: item.slug,
    text: item.text || '',
    lifecycle: exhibitionPublication(item).lifecycle,
    visibility: exhibitionPublication(item).visibility,
    publish_at: item.publication?.publish_at ? item.publication.publish_at.slice(0, 16) : '',
    unpublish_at: item.publication?.unpublish_at ? item.publication.unpublish_at.slice(0, 16) : '',
    starts_at: item.starts_at ? item.starts_at.slice(0, 16) : '',
    ends_at: item.ends_at ? item.ends_at.slice(0, 16) : '',
    curated_project_ids: (item.curated_project_ids?.length ? item.curated_project_ids : itemProjectIDs).map(Number),
    items: (item.items || []).map((entry) => ({ project_id: entry.project.id, image_id: entry.image?.id || '', caption: entry.caption || '' })),
  })
}
function openProjectPicker() {
  projectSearch.value = ''
  projectPickerOpen.value = true
}
function addProjectToCurate(project) {
  const id = Number(project.id)
  if (!form.curated_project_ids.includes(id)) form.curated_project_ids.push(id)
  projectPickerOpen.value = false
  projectSearch.value = ''
}
function addCollectionToCurate() {
  const additions = collectionCurateProjects.value
  for (const project of additions) {
    const id = Number(project.id)
    if (!form.curated_project_ids.includes(id)) form.curated_project_ids.push(id)
  }
  if (additions.length) message.value = `${additions.length} project${additions.length === 1 ? '' : 's'} added from ${selectedCurateCollection.value?.collection?.title || 'Collection'}.`
}
async function removeCuratedProject(project) {
  const used = form.items.some((item) => Number(item.project_id) === Number(project.id))
  if (used) {
    const confirmed = await askConfirm({ title: 'Remove curated project?', message: `Remove ${project.title} and its selected images from this exhibition?`, confirmLabel: 'remove project', danger: true })
    if (!confirmed) return
    form.items = form.items.filter((item) => Number(item.project_id) !== Number(project.id))
  }
  form.curated_project_ids = form.curated_project_ids.filter((id) => Number(id) !== Number(project.id))
}
function selectedProject(item) { return projects.value.find((project) => project.id === Number(item.project_id)) }
function selectedImage(item) {
  const project = selectedProject(item)
  if (!project) return null
  if (item.image_id) return (project.images || []).find((image) => String(image.id) === String(item.image_id)) || project.thumbnail_image || null
  return project.thumbnail_image || project.images?.[0] || null
}
function projectThumbnail(project) { return project?.thumbnail_image?.poster_url || project?.thumbnail_image?.url || project?.thumbnail_url || project?.image_url || DEFAULT_IMAGE_URL }
function imageIsSequenced(projectID, imageID) { return form.items.some((item) => Number(item.project_id) === Number(projectID) && String(item.image_id || '') === String(imageID || '')) }
function addProjectImage(project, image) {
  if (!project || !image || imageIsSequenced(project.id, image.id)) return
  form.items.push({ project_id: project.id, image_id: image.id, caption: '' })
}
function applySequenceOrganization({ order = [], selectedIds = [] }) {
  const byID = new Map(form.items.map((item, index) => [sequenceItemKey(item, index), item]))
  const selected = new Set(selectedIds.map(String))
  const ordered = order.map(String).map((id) => byID.get(id)).filter(Boolean)
  const orderedIDs = new Set(order.map(String))
  const trailing = form.items.filter((item, index) => !orderedIDs.has(sequenceItemKey(item, index)))
  form.items = [...ordered, ...trailing].filter((item, index) => {
    const key = sequenceItemKey(item, index)
    return selected.size ? selected.has(key) : false
  })
  sequenceOrganizerOpen.value = false
}
async function load() {
  try {
    const [exhibitionData, projectData, collectionData] = await Promise.all([api('/api/exhibitions?admin=1'), api('/api/projects?admin=1&limit=100'), api('/api/account/collections?include_members=1')])
    exhibitions.value = exhibitionData.exhibitions || []
    projects.value = (projectData.projects || []).filter((project) => project.type !== 'Article')
    resourceCollections.value = collectionData.collections || []
    if (editingSlug.value) {
      const found = exhibitions.value.find((item) => item.slug === editingSlug.value)
      if (found) edit(found)
    }
  } catch (caught) { error.value = caught.message }
  finally { loading.value = false }
}
async function save() {
  error.value = ''
  message.value = ''
  const autoRenameSlug = form.id && originalSlug.value && form.slug === originalSlug.value && originalSlug.value === slugify(originalTitle.value) && form.title !== originalTitle.value
  const payload = {
    ...form,
    slug: autoRenameSlug ? slugify(form.title) : (form.slug || slugify(form.title)),
    curated_project_ids: form.curated_project_ids.map(Number),
    items: form.items.map((item) => ({ project_id: Number(item.project_id), image_id: item.image_id, caption: item.caption })),
  }
  let preserveRedirect = true
  if (form.id && originalSlug.value && payload.slug !== originalSlug.value) {
    const choice = await askConfirm({ title: 'Change exhibition URL?', message: `The exhibition will be available at /exhibitions/${payload.slug}. Choose whether the previous address should continue redirecting here.`, confirmLabel: 'preserve redirect', confirmValue: 'preserve', alternateLabel: 'no redirect', alternateValue: 'discard' })
    if (!choice) return
    preserveRedirect = choice === 'preserve'
  }
  payload.preserve_redirect = preserveRedirect
  try {
    const endpoint = form.id ? `/api/exhibitions/${encodeURIComponent(editingSlug.value)}` : '/api/exhibitions'
    const result = await api(endpoint, { method: form.id ? 'PUT' : 'POST', body: JSON.stringify(payload), busy: true, successMessage: form.id ? 'exhibition saved' : 'exhibition created' })
    message.value = result.message
    if (result.exhibition.publication?.lifecycle === 'published' && result.exhibition.publication?.visibility !== 'private') { await navigate(result.exhibition.link_url, { bypassGuard: true }); return }
    await load()
    edit(result.exhibition)
  } catch (caught) { error.value = caught.message }
}
async function remove() {
  if (!form.id || !await askConfirm({ title: 'Delete exhibition?', message: 'The arrangement will be removed. Projects and media remain intact.', confirmLabel: 'delete exhibition', danger: true })) return
  try {
    await api(`/api/exhibitions/${encodeURIComponent(editingSlug.value)}`, { method: 'DELETE' })
    reset()
    await load()
    message.value = 'Exhibition deleted.'
  } catch (caught) { error.value = caught.message }
}
onMounted(load)
</script>

<template>
  <section class="account-workspace exhibition-studio-page">
    <div class="page-tools"><a href="/account" @click="routeClick($event, '/account')">← account</a><a href="/exhibitions" @click="routeClick($event, '/exhibitions')">view exhibitions</a></div>
    <header class="section-heading exhibition-page-heading"><div><h1>exhibitions/</h1><p>Temporary arrangements assembled from existing projects and images.</p></div><button type="button" @click="reset">+ new exhibition</button></header>

    <template v-if="!loading">
      <FlashMessage :message="error" kind="error" /><FlashMessage :message="message" />
      <div class="exhibition-studio-layout">
        <aside class="exhibition-index-panel">
          <header><strong>arrangements</strong><small>{{ visibleExhibitions.length }}{{ publicationFilter.label ? ` ${publicationFilter.label}` : '' }} / {{ exhibitions.length }} total</small></header>
          <div class="exhibition-index-list">
            <button v-for="item in visibleExhibitions" :key="item.id" type="button" :class="{ active: editingSlug === item.slug }" @click="edit(item)"><span><strong>{{ item.title }}</strong><small>/exhibitions/{{ item.slug }}</small></span><span class="exhibition-index-meta"><em>{{ exhibitionPublicationLabel(item) }}</em><small>{{ item.items?.length || 0 }} works</small></span></button>
            <p v-if="!visibleExhibitions.length" class="compact-owner-empty">No {{ publicationFilter.label || '' }} exhibitions.</p>
          </div>
        </aside>

        <form class="exhibition-editor-studio" @submit.prevent="save">
          <section class="exhibition-publish-strip"><div><span>{{ form.id ? 'editing' : 'creating' }}</span><strong>{{ form.title || 'untitled exhibition' }}</strong><small>{{ publicationStatus }} · {{ form.items.length }} selected images</small></div><div class="exhibition-publish-actions"><button type="submit">save exhibition</button><button v-if="form.id" type="button" class="danger-action" @click="remove">delete</button></div></section>

          <EditorPanel class="exhibition-editor-panel" header-class="editor-panel-heading" number="01" title="exhibition details" description="Name, route, publication state, and optional display window." :collapsed="collapsed.details" body-class="form-grid exhibition-details-grid" @toggle="toggleSection('details')">
            <label>title<input v-model="form.title" required></label><label>slug<input v-model="form.slug" :placeholder="slugify(form.title)"></label><label>lifecycle<select v-model="form.lifecycle"><option v-for="value in LIFECYCLE_VALUES" :key="value" :value="value">{{ value }}</option></select></label><label>visibility<select v-model="form.visibility"><option v-for="value in VISIBILITY_VALUES" :key="value" :value="value">{{ value }}</option></select></label><label v-if="form.lifecycle === 'draft'">publish at<input v-model="form.publish_at" type="datetime-local"></label><label v-if="form.lifecycle === 'published'">unpublish at<input v-model="form.unpublish_at" type="datetime-local"></label><label>starts<input v-model="form.starts_at" type="datetime-local"></label><label>ends<input v-model="form.ends_at" type="datetime-local"></label>
          </EditorPanel>

          <EditorPanel class="exhibition-editor-panel" header-class="editor-panel-heading" number="02" title="introduction" description="Optional text shown before the exhibition sequence." :collapsed="collapsed.introduction" @toggle="toggleSection('introduction')">
            <MarkdownEditor v-model="form.text" label="introductory text" />
          </EditorPanel>

          <EditorPanel class="exhibition-editor-panel exhibition-curate-panel" header-class="editor-panel-heading" number="03" title="curate" description="Choose projects, then select the individual images that belong in this exhibition." :collapsed="collapsed.curate" actions-class="exhibition-sequence-tools" body-class="exhibition-curate-list" @toggle="toggleSection('curate')">
            <template #actions><button type="button" @click="openProjectPicker">+ select project</button></template>
            <div v-if="resourceCollections.length" class="exhibition-collection-curate">
              <label>working set<select v-model="curateCollectionID"><option value="">add from Collection</option><option v-for="item in resourceCollections" :key="item.collection.id" :value="item.collection.id">{{ item.collection.title }} [{{ item.members.length }}]</option></select></label>
              <button type="button" :disabled="!collectionCurateProjects.length" @click="addCollectionToCurate">add available projects</button>
              <small v-if="selectedCurateCollection">{{ collectionCurateProjects.length }} project{{ collectionCurateProjects.length === 1 ? '' : 's' }} available for curation.</small>
            </div>
            <article v-for="project in curatedProjects" :key="project.id" class="exhibition-curate-project">
              <header><img :src="projectThumbnail(project)" :alt="project.thumbnail_image?.alt_text || project.title"><div><strong>{{ project.title }}</strong><small>{{ project.type }}</small><small>{{ project.images?.length || 0 }} associated images</small></div><button type="button" @click="removeCuratedProject(project)">remove project</button></header>
              <div v-if="project.images?.length" class="exhibition-project-image-tray exhibition-curate-images">
                <article v-for="image in project.images" :key="image.id" :class="{ used: imageIsSequenced(project.id, image.id) }"><img :src="image.poster_url || image.url" :alt="image.alt_text || image.title || ''"><span><strong>{{ image.title || 'untitled' }}</strong><small v-if="image.date">{{ image.date }}</small></span><button type="button" :disabled="imageIsSequenced(project.id, image.id)" @click="addProjectImage(project, image)">{{ imageIsSequenced(project.id, image.id) ? 'selected' : 'select image' }}</button></article>
              </div>
              <p v-else class="compact-owner-empty">This project has no associated images.</p>
            </article>
            <div v-if="!curatedProjects.length" class="exhibition-sequence-empty"><p>No projects selected for curation.</p><button type="button" @click="openProjectPicker">select a project</button></div>
          </EditorPanel>

          <EditorPanel class="exhibition-editor-panel exhibition-sequence-panel" header-class="editor-panel-heading exhibition-sequence-heading" number="04" title="sequence" description="Arrange the curated images with the same organizer used by Collection images." :collapsed="collapsed.sequence" actions-class="exhibition-sequence-tools" @toggle="toggleSection('sequence')">
            <template #actions><button type="button" :disabled="!form.items.length" @click="sequenceOrganizerOpen = true">organize</button></template>
            <div v-if="form.items.length" class="exhibition-sequence-list exhibition-sequence-list--curated">
              <article v-for="(item, index) in form.items" :key="`${item.project_id}-${item.image_id || 'project'}-${index}`" class="exhibition-sequence-card exhibition-sequence-card--compact">
                <figure class="exhibition-sequence-preview"><img v-if="selectedImage(item)?.url" :src="selectedImage(item).url" :srcset="selectedImage(item).srcset || undefined" :alt="selectedImage(item).alt_text || selectedImage(item).title || selectedProject(item)?.title || 'Selected exhibition image'"><span v-else>no image</span><figcaption><span>{{ String(index + 1).padStart(2, '0') }}</span><strong>{{ item.image_id ? (selectedImage(item)?.title || 'untitled') : selectedProject(item)?.title }}</strong><i>{{ item.image_id ? selectedProject(item)?.title : 'project cover' }}</i></figcaption></figure>
                <div class="exhibition-sequence-project exhibition-sequence-project--compact"><header><div><strong>{{ selectedImage(item)?.title || selectedProject(item)?.title || 'missing image' }}</strong><small>{{ selectedProject(item)?.title }} · {{ selectedProject(item)?.type }}</small></div></header><label>caption<input v-model="item.caption" placeholder="optional caption"></label></div>
                <div class="exhibition-sequence-actions exhibition-sequence-actions--organized"><span>{{ String(index + 1).padStart(2, '0') }}</span><button type="button" @click="form.items.splice(index, 1)">remove</button></div>
              </article>
            </div>
            <div v-else class="exhibition-sequence-empty"><p>No images selected yet.</p><span>Use curate above to select project images.</span></div>
          </EditorPanel>

          <ReviewLinksPanel
            v-if="form.id"
            class="exhibition-editor-panel"
            header-class="editor-panel-heading"
            :api-base="exhibitionAPIBase"
            number="05"
            description="Create revocable, optionally expiring access to this exhibition before public release."
            label-placeholder="curatorial review"
            :collapsed="collapsed.reviewLinks"
            @toggle="toggleSection('reviewLinks')"
            @error="error = $event"
            @message="message = $event"
          />

          <footer class="exhibition-editor-footer"><span>{{ form.lifecycle === 'published' && form.visibility !== 'private' ? 'Saving will make this exhibition directly viewable.' : 'The exhibition remains outside ordinary public access.' }}</span><button type="submit">save exhibition</button></footer>
        </form>
      </div>
    </template>

    <ImageOrganizer v-if="sequenceOrganizerOpen" :images="sequenceOrganizerImages" :selected-ids="sequenceOrganizerImages.map((image) => image.id)" :project-title="form.title || 'exhibition'" @apply="applySequenceOrganization" @close="sequenceOrganizerOpen = false" />

    <div v-if="projectPickerOpen" class="exhibition-project-picker-overlay" @click.self="projectPickerOpen = false">
      <section class="exhibition-project-picker" role="dialog" aria-modal="true" aria-label="Select project for exhibition curation"><header><div><strong>select project</strong><small>Add a project to the curate section, then choose its images.</small></div><button type="button" aria-label="Close project picker" @click="projectPickerOpen = false">X</button></header><label class="exhibition-project-search">filter projects<input v-model="projectSearch" autofocus placeholder="title or type"></label><div class="exhibition-project-picker-grid"><article v-for="project in visibleProjects" :key="project.id"><img :src="projectThumbnail(project)" :alt="project.thumbnail_image?.alt_text || project.title"><div><strong>{{ project.title }}</strong><small>{{ project.type }} · {{ projectPublicationLabel(project) }}</small><small>{{ project.images?.length || 0 }} associated images</small></div><button type="button" @click="addProjectToCurate(project)">add to curate</button></article><p v-if="!visibleProjects.length" class="compact-owner-empty">No matching projects.</p></div></section>
    </div>
  </section>
</template>
