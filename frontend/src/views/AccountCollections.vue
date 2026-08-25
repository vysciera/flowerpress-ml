<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api } from '../lib/api.js'
import { DEFAULT_IMAGE_URL } from '../lib/defaults.js'
import { askConfirm } from '../state/confirm.js'
import { routeClick } from '../state/router.js'

const collections = ref([])
const resources = ref([])
const purposes = ref([])
const selectedID = ref(0)
const members = ref([])
const filter = ref('')
const kindFilter = ref('all')
const showArchived = ref(false)
const loading = ref(true)
const saving = ref(false)
const error = ref('')
const message = ref('')
const form = reactive({ title: '', description: '', purpose: '', archived: false })

const selected = computed(() => collections.value.find((item) => item.id === selectedID.value) || null)
const selectedResourceIDs = computed(() => new Set(members.value.map((item) => item.resource_id)))
const resourceKinds = computed(() => [...new Set(resources.value.map((item) => item.kind).filter(Boolean))].sort())
const availableResources = computed(() => {
  const needle = filter.value.trim().toLowerCase()
  return resources.value.filter((item) => {
    if (selectedResourceIDs.value.has(item.resource_id)) return false
    if (kindFilter.value !== 'all' && item.kind !== kindFilter.value) return false
    if (!needle) return true
    return `${item.title || ''} ${item.subtitle || ''} ${item.kind || ''}`.toLowerCase().includes(needle)
  })
})
const visibleCollections = computed(() => collections.value.filter((item) => showArchived.value || !item.archived_at))

function clearForm() {
  selectedID.value = 0
  members.value = []
  Object.assign(form, { title: '', description: '', purpose: '', archived: false })
  error.value = ''
  message.value = ''
}
function applyCollection(collection, collectionMembers = []) {
  selectedID.value = collection.id
  Object.assign(form, {
    title: collection.title || '', description: collection.description || '', purpose: collection.purpose || '', archived: Boolean(collection.archived_at),
  })
  members.value = (collectionMembers || []).map((item, index) => ({ ...item, position: index + 1 }))
}
async function loadCollections() {
  const data = await api('/api/account/collections?archived=1')
  collections.value = data.collections || []
  purposes.value = data.purposes || []
}
async function load() {
  loading.value = true
  error.value = ''
  try {
    const [, catalog] = await Promise.all([loadCollections(), api('/api/account/resource-catalog')])
    resources.value = catalog.resources || []
    if (selectedID.value) await editCollection(selectedID.value)
  } catch (caught) { error.value = caught.message }
  finally { loading.value = false }
}
async function editCollection(id) {
  error.value = ''
  try {
    const data = await api(`/api/account/collections/${id}`)
    applyCollection(data.collection, data.members)
  } catch (caught) { error.value = caught.message }
}
function addMember(resource) {
  if (!resource?.resource_id || selectedResourceIDs.value.has(resource.resource_id)) return
  members.value.push({
    membership_id: 0, resource_id: resource.resource_id, kind: resource.kind, role: 'collection_member',
    position: members.value.length + 1, title: resource.title || 'untitled', subtitle: resource.subtitle || '',
    thumbnail_url: resource.thumbnail_url || '', edit_url: resource.edit_url || '', metadata: {},
  })
}
function removeMember(index) {
  members.value.splice(index, 1)
  renumber()
}
function moveMember(index, delta) {
  const target = index + delta
  if (target < 0 || target >= members.value.length) return
  const copy = [...members.value]
  ;[copy[index], copy[target]] = [copy[target], copy[index]]
  members.value = copy
  renumber()
}
function renumber() { members.value.forEach((item, index) => { item.position = index + 1 }) }
function payload() {
  renumber()
  return {
    title: form.title, description: form.description, purpose: form.purpose, archived: form.archived,
    members: members.value.map((item) => ({ resource_id: item.resource_id, position: item.position, metadata: item.metadata || {} })),
  }
}
async function save() {
  if (!form.title.trim()) { error.value = 'collection title is required'; return }
  saving.value = true
  error.value = ''
  try {
    const wasEditing = Boolean(selectedID.value)
    const result = await api(wasEditing ? `/api/account/collections/${selectedID.value}` : '/api/account/collections', {
      method: wasEditing ? 'PUT' : 'POST', body: JSON.stringify(payload()),
      successMessage: wasEditing ? 'collection saved' : 'collection created',
    })
    await loadCollections()
    applyCollection(result.collection, result.members)
    message.value = wasEditing ? 'Collection saved.' : 'Collection created.'
  } catch (caught) { error.value = caught.message }
  finally { saving.value = false }
}
async function toggleArchive() {
  if (!selectedID.value) return
  form.archived = !form.archived
  await save()
}
async function removeCollection() {
  if (!selectedID.value) return
  const confirmed = await askConfirm({ title: 'Delete collection?', message: 'This deletes only the organizational Collection. Member Projects, Photographs, Articles, Artifacts, and Exhibitions are not deleted.', confirmLabel: 'delete collection', danger: true })
  if (!confirmed) return
  try {
    await api(`/api/account/collections/${selectedID.value}`, { method: 'DELETE' })
    await loadCollections()
    clearForm()
    message.value = 'Collection deleted; member resources retained.'
  } catch (caught) { error.value = caught.message }
}
function resourcePreview(item) { return item.thumbnail_url || DEFAULT_IMAGE_URL }
function purposeLabel(value) { return value ? value.replaceAll('_', ' ') : 'general' }
function dateLabel(value) {
  if (!value) return ''
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '' : date.toLocaleDateString()
}

onMounted(load)
</script>

<template>
  <section class="account-collections-page">
    <header class="account-page-header">
      <div><h1>account / collections</h1><p>Internal working sets of canonical resources. Collections organize work; they do not publish or redefine it.</p></div>
      <nav><a href="/account/media" @click="routeClick($event, '/account/media')">media library</a><a href="/account" @click="routeClick($event, '/account')">← dashboard</a></nav>
    </header>
    <FlashMessage :message="error" kind="error" /><FlashMessage :message="message" />

    <div v-if="!loading" class="resource-collections-layout">
      <aside class="resource-collection-index">
        <header><div><strong>collections</strong><small>{{ collections.length }} total</small></div><button type="button" @click="clearForm">+ new</button></header>
        <label class="resource-collection-archive-filter"><input v-model="showArchived" type="checkbox"> show archived</label>
        <div class="resource-collection-index-list">
          <button v-for="item in visibleCollections" :key="item.id" type="button" :class="{ active: selectedID === item.id }" @click="editCollection(item.id)">
            <span><strong>{{ item.title }}</strong><small>{{ purposeLabel(item.purpose) }} · {{ item.member_count }} resource{{ item.member_count === 1 ? '' : 's' }}</small></span>
            <em>{{ item.archived_at ? 'archived' : dateLabel(item.updated_at) }}</em>
          </button>
          <p v-if="!visibleCollections.length">No {{ showArchived ? '' : 'active ' }}collections.</p>
        </div>
      </aside>

      <form class="resource-collection-editor" @submit.prevent="save">
        <section class="resource-collection-editor-header">
          <div><span>{{ selectedID ? 'editing collection' : 'new collection' }}</span><h2>{{ form.title || 'untitled collection' }}</h2><small>associative resource membership · owner only</small></div>
          <div class="editor-actions"><button type="submit" :disabled="saving">{{ saving ? 'saving…' : 'save collection' }}</button><button v-if="selectedID" type="button" @click="toggleArchive">{{ form.archived ? 'restore' : 'archive' }}</button><button v-if="selectedID" type="button" class="danger-action" @click="removeCollection">delete</button></div>
        </section>

        <section class="resource-collection-fields">
          <label>title<input v-model="form.title" required maxlength="160"></label>
          <label>purpose<select v-model="form.purpose"><option value="">general</option><option v-for="purpose in purposes" :key="purpose" :value="purpose">{{ purposeLabel(purpose) }}</option></select></label>
          <label class="resource-collection-description">description<textarea v-model="form.description" rows="4" placeholder="Internal context for this grouping."></textarea></label>
        </section>

        <section class="resource-collection-members">
          <header><div><span>members</span><strong>{{ members.length }} resource{{ members.length === 1 ? '' : 's' }}</strong></div><small>Ordering is retained even when a downstream tool chooses not to use it.</small></header>
          <div v-if="members.length" class="resource-collection-member-list">
            <article v-for="(item, index) in members" :key="item.resource_id">
              <img :src="resourcePreview(item)" :alt="item.title || ''">
              <div><strong>{{ String(index + 1).padStart(2, '0') }} · {{ item.title || 'untitled' }}</strong><small>{{ item.kind }}<template v-if="item.subtitle"> · {{ item.subtitle }}</template></small></div>
              <div class="resource-collection-member-actions"><a v-if="item.edit_url" :href="item.edit_url" @click="routeClick($event, item.edit_url)">open</a><button type="button" :disabled="index === 0" @click="moveMember(index, -1)">↑</button><button type="button" :disabled="index === members.length - 1" @click="moveMember(index, 1)">↓</button><button type="button" @click="removeMember(index)">remove</button></div>
            </article>
          </div>
          <p v-else class="resource-collection-empty">This Collection is empty. Add existing resources below; nothing is copied or moved.</p>
        </section>

        <section class="resource-collection-picker">
          <header><div><span>resource picker</span><strong>add existing work</strong></div><small>Projects, Articles, Artifacts, Photographs, and Exhibitions can share a Collection without changing their canonical identity.</small></header>
          <div class="resource-collection-picker-tools"><input v-model="filter" type="search" placeholder="filter resources"><select v-model="kindFilter"><option value="all">all kinds</option><option v-for="kind in resourceKinds" :key="kind" :value="kind">{{ kind }}</option></select></div>
          <div class="resource-collection-candidate-grid">
            <article v-for="item in availableResources" :key="item.resource_id">
              <img :src="resourcePreview(item)" :alt="item.title || ''">
              <div><strong>{{ item.title || 'untitled' }}</strong><small>{{ item.kind }}<template v-if="item.subtitle"> · {{ item.subtitle }}</template></small></div>
              <button type="button" @click="addMember(item)">add</button>
            </article>
            <p v-if="!availableResources.length">No matching resources are available.</p>
          </div>
        </section>
      </form>
    </div>
  </section>
</template>
