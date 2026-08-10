<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import ImageOrganizer from '../components/ImageOrganizer.vue'
import MarkdownEditor from '../components/MarkdownEditor.vue'
import { api } from '../lib/api.js'
import { DEFAULT_IMAGE_URL } from '../lib/defaults.js'
import { slugify } from '../lib/text.js'
import { askConfirm } from '../state/confirm.js'
import { navigate, query, route, routeClick } from '../state/router.js'

const loading = ref(true)
const exhibitions = ref([])
const projects = ref([])
const error = ref('')
const message = ref('')
const editingSlug = ref(query('edit'))
const originalSlug = ref('')
const originalTitle = ref('')
const statusFilter = computed(() => new URLSearchParams(route.search).get('status') || '')
const visibleExhibitions = computed(() => statusFilter.value ? exhibitions.value.filter((item) => item.status === statusFilter.value) : exhibitions.value)
const draggedItemIndex = ref(-1)
const sequenceOrganizerOpen = ref(false)
const projectPickerOpen = ref(false)
const projectSearch = ref('')
const collapsed = reactive({ details: false, introduction: true, curate: false, sequence: false, reviewLinks: true })
const reviewLinks = ref([])
const reviewLabel = ref('')
const reviewExpiresValue = ref(1)
const reviewExpiresUnit = ref('days')
const latestReviewURL = ref('')

const form = reactive({ id: 0, title: '', slug: '', text: '', status: 'Draft', starts_at: '', ends_at: '', curated_project_ids: [], items: [] })
const visibleProjects = computed(() => {
  const needle = projectSearch.value.trim().toLowerCase()
  const available = projects.value.filter((project) => !form.curated_project_ids.includes(Number(project.id)))
  return needle ? available.filter((project) => `${project.title} ${project.type} ${project.group || ''}`.toLowerCase().includes(needle)) : available
})
const curatedProjects = computed(() => form.curated_project_ids.map((id) => projects.value.find((project) => Number(project.id) === Number(id))).filter(Boolean))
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

function toggleSection(name) { collapsed[name] = !collapsed[name] }
function sequenceItemKey(item, index = 0) {
  const projectID = String(item?.project_id || '')
  const imageID = String(item?.image_id || `project-${index}`)
  return `${projectID}:${imageID}`
}
function reset() {
  Object.assign(form, { id: 0, title: '', slug: '', text: '', status: 'Draft', starts_at: '', ends_at: '', curated_project_ids: [], items: [] })
  editingSlug.value = ''
  originalSlug.value = ''
  originalTitle.value = ''
  projectPickerOpen.value = false
  sequenceOrganizerOpen.value = false
  projectSearch.value = ''
  reviewLinks.value = []
  latestReviewURL.value = ''
  reviewLabel.value = ''
  reviewExpiresValue.value = 1
  reviewExpiresUnit.value = 'days'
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
    status: item.status,
    starts_at: item.starts_at ? item.starts_at.slice(0, 16) : '',
    ends_at: item.ends_at ? item.ends_at.slice(0, 16) : '',
    curated_project_ids: (item.curated_project_ids?.length ? item.curated_project_ids : itemProjectIDs).map(Number),
    items: (item.items || []).map((entry) => ({ project_id: entry.project.id, image_id: entry.image?.id || '', caption: entry.caption || '' })),
  })
  latestReviewURL.value = ''
  void loadReviewLinks()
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
function moveItem(index, delta) {
  const target = index + delta
  if (target < 0 || target >= form.items.length) return
  ;[form.items[index], form.items[target]] = [form.items[target], form.items[index]]
}
function moveItemTo(index, rawTarget) {
  const target = Math.max(0, Math.min(form.items.length - 1, Number(rawTarget) - 1))
  if (!Number.isFinite(target) || target === index) return
  const [item] = form.items.splice(index, 1)
  form.items.splice(target, 0, item)
}
function reverseItems() { form.items.reverse() }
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
function dragItemStart(index, event) {
  draggedItemIndex.value = index
  event.dataTransfer.effectAllowed = 'move'
  event.dataTransfer.setData('text/plain', String(index))
}
function dropItem(target) {
  const source = draggedItemIndex.value
  draggedItemIndex.value = -1
  if (source < 0 || source >= form.items.length || source === target) return
  const [item] = form.items.splice(source, 1)
  form.items.splice(target, 0, item)
}
async function loadReviewLinks() {
  if (!form.id || !editingSlug.value) { reviewLinks.value = []; return }
  try { reviewLinks.value = (await api(`/api/exhibitions/${encodeURIComponent(editingSlug.value)}/review-links`)).review_links || [] }
  catch { reviewLinks.value = [] }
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
async function createReviewLink() {
  if (!form.id || !editingSlug.value) return
  error.value = ''
  latestReviewURL.value = ''
  try {
    const payload = { label: reviewLabel.value, expires_in: reviewExpiresUnit.value === 'never' ? 0 : Number(reviewExpiresValue.value) || 1, expires_unit: reviewExpiresUnit.value }
    const data = await api(`/api/exhibitions/${encodeURIComponent(editingSlug.value)}/review-links`, { method: 'POST', body: JSON.stringify(payload) })
    latestReviewURL.value = new URL(data.url, window.location.origin).href
    reviewLabel.value = ''
    reviewExpiresValue.value = 1
    reviewExpiresUnit.value = 'days'
    await loadReviewLinks()
  } catch (caught) { error.value = caught.message }
}
async function revokeReviewLink(link) {
  if (!await askConfirm({ title: 'Revoke review link?', message: 'Anyone using this private exhibition URL will lose access immediately.', confirmLabel: 'revoke link', danger: true })) return
  try { await api(`/api/exhibitions/${encodeURIComponent(editingSlug.value)}/review-links/${link.id}`, { method: 'DELETE' }); await loadReviewLinks() }
  catch (caught) { error.value = caught.message }
}
async function copyReviewURL() {
  if (!latestReviewURL.value) return
  try { await navigator.clipboard.writeText(latestReviewURL.value); message.value = 'Review URL copied.' } catch { /* URL remains visible. */ }
}
async function load() {
  try {
    const [exhibitionData, projectData] = await Promise.all([api('/api/exhibitions?admin=1'), api('/api/projects?admin=1&limit=100')])
    exhibitions.value = exhibitionData.exhibitions || []
    projects.value = (projectData.projects || []).filter((project) => project.type !== 'Article')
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
    const result = await api(endpoint, { method: form.id ? 'PUT' : 'POST', body: JSON.stringify(payload), busy: true })
    message.value = result.message
    if (result.exhibition.status === 'Published') { await navigate(result.exhibition.link_url, { bypassGuard: true }); return }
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
          <header><strong>arrangements</strong><small>{{ visibleExhibitions.length }}{{ statusFilter ? ` ${statusFilter.toLowerCase()}` : '' }} / {{ exhibitions.length }} total</small></header>
          <div class="exhibition-index-list">
            <button v-for="item in visibleExhibitions" :key="item.id" type="button" :class="{ active: editingSlug === item.slug }" @click="edit(item)"><span><strong>{{ item.title }}</strong><small>/exhibitions/{{ item.slug }}</small></span><span class="exhibition-index-meta"><em>{{ item.status }}</em><small>{{ item.items?.length || 0 }} works</small></span></button>
            <p v-if="!visibleExhibitions.length" class="compact-owner-empty">No {{ statusFilter ? statusFilter.toLowerCase() : '' }} exhibitions.</p>
          </div>
        </aside>

        <form class="exhibition-editor-studio" @submit.prevent="save">
          <section class="exhibition-publish-strip"><div><span>{{ form.id ? 'editing' : 'creating' }}</span><strong>{{ form.title || 'untitled exhibition' }}</strong><small>{{ form.status }} · {{ form.items.length }} selected images</small></div><div class="exhibition-publish-actions"><button type="submit">save exhibition</button><button v-if="form.id" type="button" class="danger-action" @click="remove">delete</button></div></section>

          <section class="exhibition-editor-panel">
            <header class="editor-panel-heading"><span>01</span><div><h2>exhibition details</h2><p>Name, route, publication state, and optional display window.</p></div><button type="button" class="section-collapse-arrow" :aria-expanded="!collapsed.details" @click="toggleSection('details')">{{ collapsed.details ? '▸' : '▾' }}</button></header>
            <div v-show="!collapsed.details" class="editor-panel-body form-grid exhibition-details-grid"><label>title<input v-model="form.title" required></label><label>slug<input v-model="form.slug" :placeholder="slugify(form.title)"></label><label>status<select v-model="form.status"><option>Draft</option><option>Published</option><option>Archived</option></select></label><label>starts<input v-model="form.starts_at" type="datetime-local"></label><label>ends<input v-model="form.ends_at" type="datetime-local"></label></div>
          </section>

          <section class="exhibition-editor-panel">
            <header class="editor-panel-heading"><span>02</span><div><h2>introduction</h2><p>Optional text shown before the exhibition sequence.</p></div><button type="button" class="section-collapse-arrow" :aria-expanded="!collapsed.introduction" @click="toggleSection('introduction')">{{ collapsed.introduction ? '▸' : '▾' }}</button></header>
            <div v-show="!collapsed.introduction" class="editor-panel-body"><MarkdownEditor v-model="form.text" label="introductory text" /></div>
          </section>

          <section class="exhibition-editor-panel exhibition-curate-panel">
            <header class="editor-panel-heading"><span>03</span><div><h2>curate</h2><p>Choose projects, then select the individual images that belong in this exhibition.</p></div><div class="exhibition-sequence-tools"><button type="button" @click="openProjectPicker">+ select project</button><button type="button" class="section-collapse-arrow" :aria-expanded="!collapsed.curate" @click="toggleSection('curate')">{{ collapsed.curate ? '▸' : '▾' }}</button></div></header>
            <div v-show="!collapsed.curate" class="editor-panel-body exhibition-curate-list">
              <article v-for="project in curatedProjects" :key="project.id" class="exhibition-curate-project">
                <header><img :src="projectThumbnail(project)" :alt="project.thumbnail_image?.alt_text || project.title"><div><strong>{{ project.title }}</strong><small>{{ project.type }}<template v-if="project.group"> · {{ project.group }}</template></small><small>{{ project.images?.length || 0 }} associated images</small></div><button type="button" @click="removeCuratedProject(project)">remove project</button></header>
                <div v-if="project.images?.length" class="exhibition-project-image-tray exhibition-curate-images">
                  <article v-for="image in project.images" :key="image.id" :class="{ used: imageIsSequenced(project.id, image.id) }"><img :src="image.poster_url || image.url" :alt="image.alt_text || image.title || ''"><span><strong>{{ image.title || 'untitled' }}</strong><small v-if="image.date">{{ image.date }}</small></span><button type="button" :disabled="imageIsSequenced(project.id, image.id)" @click="addProjectImage(project, image)">{{ imageIsSequenced(project.id, image.id) ? 'selected' : 'select image' }}</button></article>
                </div>
                <p v-else class="compact-owner-empty">This project has no associated images.</p>
              </article>
              <div v-if="!curatedProjects.length" class="exhibition-sequence-empty"><p>No projects selected for curation.</p><button type="button" @click="openProjectPicker">select a project</button></div>
            </div>
          </section>

          <section class="exhibition-editor-panel exhibition-sequence-panel">
            <header class="editor-panel-heading exhibition-sequence-heading"><span>04</span><div><h2>sequence</h2><p>Arrange the curated images with the same organizer used by Collection images.</p></div><div class="exhibition-sequence-tools"><button type="button" :disabled="!form.items.length" @click="sequenceOrganizerOpen = true">organize</button><button type="button" class="section-collapse-arrow" :aria-expanded="!collapsed.sequence" @click="toggleSection('sequence')">{{ collapsed.sequence ? '▸' : '▾' }}</button></div></header>
            <div v-show="!collapsed.sequence" class="editor-panel-body">
              <div v-if="form.items.length" class="exhibition-sequence-list exhibition-sequence-list--curated">
                <article v-for="(item, index) in form.items" :key="`${item.project_id}-${item.image_id || 'project'}-${index}`" class="exhibition-sequence-card exhibition-sequence-card--compact">
                  <figure class="exhibition-sequence-preview"><img v-if="selectedImage(item)?.url" :src="selectedImage(item).url" :srcset="selectedImage(item).srcset || undefined" :alt="selectedImage(item).alt_text || selectedImage(item).title || selectedProject(item)?.title || 'Selected exhibition image'"><span v-else>no image</span><figcaption><span>{{ String(index + 1).padStart(2, '0') }}</span><strong>{{ item.image_id ? (selectedImage(item)?.title || 'untitled') : selectedProject(item)?.title }}</strong><i>{{ item.image_id ? selectedProject(item)?.title : 'legacy project cover' }}</i></figcaption></figure>
                  <div class="exhibition-sequence-project exhibition-sequence-project--compact"><header><div><strong>{{ selectedImage(item)?.title || selectedProject(item)?.title || 'missing image' }}</strong><small>{{ selectedProject(item)?.title }} · {{ selectedProject(item)?.type }}</small></div></header><label>caption<input v-model="item.caption" placeholder="optional caption"></label></div>
                  <div class="exhibition-sequence-actions exhibition-sequence-actions--organized"><span>{{ String(index + 1).padStart(2, '0') }}</span><button type="button" @click="form.items.splice(index, 1)">remove</button></div>
                </article>
              </div>
              <div v-else class="exhibition-sequence-empty"><p>No images selected yet.</p><span>Use curate above to select project images.</span></div>
            </div>
          </section>

          <section v-if="form.id" class="exhibition-editor-panel review-links-panel">
            <header class="editor-panel-heading"><span>05</span><div><h2>private review links</h2><p>Create revocable, optionally expiring access to this exhibition before public release.</p></div><button type="button" class="section-collapse-arrow" :aria-expanded="!collapsed.reviewLinks" @click="toggleSection('reviewLinks')">{{ collapsed.reviewLinks ? '▸' : '▾' }}</button></header>
            <div v-show="!collapsed.reviewLinks" class="editor-panel-body"><div class="review-link-create"><label>label<input v-model="reviewLabel" placeholder="curatorial review"></label><label>expires in<input v-model.number="reviewExpiresValue" type="number" min="1" max="365" :disabled="reviewExpiresUnit === 'never'"></label><label>unit<select v-model="reviewExpiresUnit"><option value="hours">hours</option><option value="days">days</option><option value="weeks">weeks</option><option value="never">never</option></select></label><button type="button" @click="createReviewLink">create private URL</button></div><div v-if="latestReviewURL" class="generated-review-url"><input :value="latestReviewURL" readonly><button type="button" @click="copyReviewURL">copy</button></div><div class="review-link-list"><article v-for="link in reviewLinks" :key="link.id"><div><strong>{{ link.label || `review ${link.id}` }}</strong><small>created {{ formatReviewDate(link.created_at) }}<template v-if="validReviewDate(link.expires_at)"> · expires {{ formatReviewDate(link.expires_at) }}</template><template v-else> · no expiration</template></small><small v-if="validReviewDate(link.last_used)">last used {{ formatReviewDate(link.last_used) }}</small></div><span>{{ reviewLinkState(link) }}</span><button v-if="reviewLinkState(link) === 'active'" type="button" @click="revokeReviewLink(link)">revoke</button></article><p v-if="!reviewLinks.length">No private review links.</p></div></div>
          </section>

          <footer class="exhibition-editor-footer"><span>{{ form.status === 'Published' ? 'Saving will open the public exhibition.' : 'The exhibition remains private until published.' }}</span><button type="submit">save exhibition</button></footer>
        </form>
      </div>
    </template>

    <ImageOrganizer v-if="sequenceOrganizerOpen" :images="sequenceOrganizerImages" :selected-ids="sequenceOrganizerImages.map((image) => image.id)" :project-title="form.title || 'exhibition'" @apply="applySequenceOrganization" @close="sequenceOrganizerOpen = false" />

    <div v-if="projectPickerOpen" class="exhibition-project-picker-overlay" @click.self="projectPickerOpen = false">
      <section class="exhibition-project-picker" role="dialog" aria-modal="true" aria-label="Select project for exhibition curation"><header><div><strong>select project</strong><small>Add a project to the curate section, then choose its images.</small></div><button type="button" aria-label="Close project picker" @click="projectPickerOpen = false">X</button></header><label class="exhibition-project-search">filter projects<input v-model="projectSearch" autofocus placeholder="title, type, or group"></label><div class="exhibition-project-picker-grid"><article v-for="project in visibleProjects" :key="project.id"><img :src="projectThumbnail(project)" :alt="project.thumbnail_image?.alt_text || project.title"><div><strong>{{ project.title }}</strong><small>{{ project.type }} · {{ project.status }}</small><small>{{ project.images?.length || 0 }} associated images</small></div><button type="button" @click="addProjectToCurate(project)">add to curate</button></article><p v-if="!visibleProjects.length" class="compact-owner-empty">No matching projects.</p></div></section>
    </div>
  </section>
</template>
