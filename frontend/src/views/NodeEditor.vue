<script setup>
// One editor for every kind. A node's content is its fields, its ordered
// items (photographs and other resources it contains) and its media links.
// Graph edges, review links and revisions act immediately; everything else
// is saved together.
import { computed, onMounted, reactive, ref, watch } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import MarkdownEditor from '../components/MarkdownEditor.vue'
import EditorPanel from '../components/forms/EditorPanel.vue'
import ReviewLinksPanel from '../components/forms/ReviewLinksPanel.vue'
import { api, apiUpload } from '../lib/api.js'
import { materialThumb, owner, typeOf } from '../lib/flowerpress.js'
import { humanBytes } from '../lib/format.js'
import { useUnsavedGuard } from '../composables/useUnsavedGuard.js'
import { askConfirm } from '../state/confirm.js'
import { navigate, query, route, routeClick } from '../state/router.js'

const FORMS = { project: ['document', 'photographic'], article: ['paged', 'continuous'], artifact: ['image', 'audio', 'file'], exhibition: [''], application: [''] }
const VIEWS = ['slideshow', 'contact-sheet', 'vertical', 'grid', 'field']
const LAYOUTS = ['single', 'diptych', 'diptych-stacked', 'triptych']
const EDGE_KINDS = [
  { value: 'relates', label: 'relates to' },
  { value: 'precedes', label: 'comes before' },
  { value: 'derives', label: 'derives from' },
]

const match = route.path.match(/^\/(projects|articles|exhibitions)\/([^/]+)\/edit\/?$/)
const section = (match?.[1] || route.path.split('/')[1] || 'projects')
const editKey = match ? decodeURIComponent(match[2]) : ''
const editing = Boolean(editKey)

function defaultKind() {
  if (section === 'articles') return 'article'
  if (section === 'exhibitions') return 'exhibition'
  const requested = query('kind')
  return ['project', 'artifact', 'application'].includes(requested) ? requested : 'project'
}

const node = ref(null)
const form = reactive({
  kind: defaultKind(), form: query('form') || '', title: '', summary: '', body: '', date: '', slug: '', cover: '',
  visibility: 'public', password: '', password_hint: '', removePassword: false, publish_at: '', unpublish_at: '', sort_order: 0,
  attributes: { views: { default: 'slideshow', alternates: [] }, grid_columns: 0, layout: 'single', hide_image_info: false, hide_backlinks: false, starts_at: '', ends_at: '', venue: '', url: '', deployment: '', discovery: {} },
})
const items = ref([])
const links = ref([])
const relations = ref([])
const loading = ref(editing)
const saving = ref(false)
const uploadProgress = ref(0)
const error = ref('')
const message = ref('')
const dirty = ref(false)
const photographs = ref([])
const resources = ref([])
const pickerOpen = ref('')
const pickerFilter = ref('')
const materials = ref([])
const revisions = ref([])
const newEdge = reactive({ kind: 'relates', target: '', label: '', directed: false, visibility: 'public' })
const collapsed = reactive({ items: false, media: false, presentation: false, publication: false, relations: true, discovery: true, review: true, revisions: true })

useUnsavedGuard(dirty, 'This resource has unsaved changes.')
watch([form, items, links], () => { if (!loading.value) dirty.value = true }, { deep: true })
if (!form.form) form.form = FORMS[form.kind][0]

const kindLabel = computed(() => typeOf(form.kind, form.form).toLowerCase())
const photographic = computed(() => form.kind === 'project' && form.form === 'photographic')
const containsPhotographs = computed(() => ['project', 'article', 'exhibition'].includes(form.kind))
const containsResources = computed(() => (form.kind === 'project' && form.form === 'document') || form.kind === 'exhibition')
const linkRoles = computed(() => {
  if (form.kind === 'artifact') return [{ image: 'subject', audio: 'audio', file: 'file' }[form.form]]
  if (form.kind === 'project' || form.kind === 'article') return ['file', 'audio']
  return []
})
const maxLinks = computed(() => (form.kind === 'artifact' ? (form.form === 'image' ? 3 : 1) : 50))
const publicPath = computed(() => node.value ? (node.value.url || '') : '')
const photoChoices = computed(() => photographs.value.filter((p) => !pickerFilter.value || p.title.toLowerCase().includes(pickerFilter.value.toLowerCase())))
const resourceChoices = computed(() => resources.value.filter((n) => n.id !== node.value?.id && n.kind !== 'photograph' && (form.kind !== 'project' || n.kind !== 'exhibition') && (!pickerFilter.value || n.title.toLowerCase().includes(pickerFilter.value.toLowerCase()))))
const edgeTargets = computed(() => resources.value.filter((n) => n.id !== node.value?.id && n.kind !== 'photograph'))
const internalLinks = computed(() => resources.value.filter((n) => n.kind !== 'photograph').map((n) => ({ id: n.key, title: n.title || n.key, type: typeOf(n.kind, n.form) })))
const articleImages = computed(() => items.value.filter((item) => item.node?.kind === 'photograph').map((item) => ({ id: item.node.key, title: item.node.title, url: item.image?.url || '' })))
const statusLine = computed(() => {
  const n = node.value
  if (!n) return 'not saved yet'
  const parts = [n.lifecycle]
  if (n.lifecycle === 'published' && n.visibility !== 'public') parts.push(n.visibility)
  if (n.protected) parts.push('password')
  if (n.working_changes) parts.push('unpublished changes')
  if (n.lifecycle === 'draft' && n.publish_at) parts.push(`scheduled ${new Date(n.publish_at).toLocaleString()}`)
  return parts.join(' · ')
})

function localInput(value) {
  if (!value) return ''
  const date = new Date(value)
  const pad = (n) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}
function toISO(value) { return value ? new Date(value).toISOString().replace(/\.\d{3}Z$/, 'Z') : null }

function itemFromEditor(item) {
  const ctx = item.context || {}
  return { target: item.target, node: item.node, image: item.image || null, joined: Boolean(item.joined), visibility: item.visibility || 'public',
    context: { caption: ctx.caption || '', note: ctx.note || '', width: ctx.width || '', layout: ctx.layout || '', focal_x: ctx.focal_x || 0, focal_y: ctx.focal_y || 0, title: ctx.title || '', alt: ctx.alt || '' } }
}

function ingest(view) {
  loading.value = true
  const n = view.node
  node.value = n
  Object.assign(form, {
    kind: n.kind, form: n.form, title: n.title, summary: n.summary, body: n.body, date: n.date, slug: n.slug || '', cover: n.cover || '',
    visibility: n.visibility, password: '', removePassword: false, password_hint: n.password_hint || '',
    publish_at: localInput(n.publish_at), unpublish_at: localInput(n.unpublish_at), sort_order: n.sort_order || 0,
  })
  const a = n.attributes || {}
  form.attributes = {
    views: { default: a.views?.default || 'slideshow', alternates: [...(a.views?.alternates || [])] }, grid_columns: a.grid_columns || 0,
    layout: a.layout || 'single', hide_image_info: Boolean(a.hide_image_info), hide_backlinks: Boolean(a.hide_backlinks),
    starts_at: a.starts_at || '', ends_at: a.ends_at || '', venue: a.venue || '', url: a.url || '', deployment: a.deployment || '',
    discovery: { ...(a.discovery || {}) },
  }
  items.value = (view.items || []).map((item) => itemFromEditor(item))
  links.value = (view.links || []).map((l) => ({ role: l.role, sha: l.sha, material: l.material, image: l.image, context: { title: l.context?.title || '', caption: l.context?.caption || '' } }))
  relations.value = view.relations || []
  queueMicrotask(() => { loading.value = false; dirty.value = false })
}

function attributesPayload() {
  const a = form.attributes
  const out = { hide_backlinks: a.hide_backlinks }
  const d = Object.fromEntries(Object.entries(a.discovery || {}).filter(([, v]) => v))
  if (Object.keys(d).length) out.discovery = d
  if (photographic.value) { out.views = { default: a.views.default, alternates: a.views.alternates.filter((v) => v !== a.views.default) }; out.grid_columns = Number(a.grid_columns) || 0 }
  if (form.kind === 'artifact') { if (form.form === 'image') out.layout = a.layout; out.hide_image_info = a.hide_image_info }
  if (form.kind === 'exhibition') Object.assign(out, { starts_at: a.starts_at, ends_at: a.ends_at, venue: a.venue })
  if (form.kind === 'application') Object.assign(out, { url: a.url, deployment: a.deployment })
  return out
}

function payload() {
  const body = {
    form: form.form, title: form.title, summary: form.summary, body: form.body, date: form.date, slug: form.slug, cover: form.cover,
    visibility: form.visibility, password_hint: form.password_hint, sort_order: Number(form.sort_order) || 0,
    publish_at: toISO(form.publish_at), unpublish_at: toISO(form.unpublish_at), attributes: attributesPayload(),
    set_contents: true, contents: items.value.map((item, index) => ({ target: item.target, joined: index > 0 && photographic.value && item.joined, visibility: item.visibility, context: Object.fromEntries(Object.entries(item.context).filter(([, v]) => v)) })),
    set_links: true, links: links.value.map((l) => ({ role: l.role, sha: l.sha, context: Object.fromEntries(Object.entries(l.context).filter(([, v]) => v)) })),
  }
  if (form.password) body.password = form.password
  else if (form.removePassword) body.password = ''
  return body
}

async function load() {
  error.value = ''
  try {
    if (editing) ingest(await owner.get(editKey))
    const [photos, all] = await Promise.all([owner.list({ kind: 'photograph' }), owner.list()])
    photographs.value = photos
    resources.value = all
    if (editing) revisions.value = await owner.revisions(node.value.id)
  } catch (caught) {
    error.value = caught.status === 404 ? 'not found' : caught.message
  } finally {
    loading.value = false
  }
}

async function save({ quiet = false } = {}) {
  saving.value = true
  error.value = ''
  message.value = ''
  try {
    let view
    if (!node.value) {
      view = await owner.create({ kind: form.kind, ...payload() })
      ingest(view)
      dirty.value = false
      await navigate(`/${section}/${view.node.key}/edit`, { replace: true, bypassGuard: true })
    } else {
      view = await owner.update(node.value.id, { ...payload(), revision: node.value.revision }, { busyMessage: 'saving...' })
      ingest(view)
    }
    revisions.value = await owner.revisions(node.value.id)
    if (!quiet) message.value = node.value.lifecycle === 'published' && node.value.working_changes ? 'saved — publish to show these changes to visitors' : 'saved'
    return true
  } catch (caught) {
    error.value = caught.message
    return false
  } finally {
    saving.value = false
  }
}

async function lifecycle(action) {
  if (dirty.value || !node.value) {
    if (!(await save({ quiet: true }))) return
  }
  try {
    ingest(await owner[action](node.value.id))
    message.value = { publish: 'published', unpublish: 'withdrawn to draft', archive: 'archived' }[action]
  } catch (caught) { error.value = caught.message }
}

async function removeNode() {
  if (!node.value) return
  const ok = await askConfirm({ title: `Delete ${kindLabel.value}?`, message: 'Its items, links, edges, review links and revisions go with it. Media stays in the library.', confirmLabel: 'delete', danger: true })
  if (!ok) return
  try {
    await owner.remove(node.value.id)
    dirty.value = false
    await navigate(section === 'articles' ? '/account/articles' : section === 'exhibitions' ? '/account/exhibitions' : '/account/projects', { bypassGuard: true })
  } catch (caught) { error.value = caught.message }
}

// Items.
function addItem(target) {
  if (items.value.some((item) => item.target === target.id) && form.kind !== 'project') return
  items.value.push(itemFromEditor({ target: target.id, node: target, image: target.cover || null, context: {} }))
}
function moveItem(index, delta) {
  const to = index + delta
  if (to < 0 || to >= items.value.length) return
  const [item] = items.value.splice(index, 1)
  items.value.splice(to, 0, item)
  if (items.value[0]) items.value[0].joined = false
}
function removeItem(index) { items.value.splice(index, 1); if (items.value[0]) items.value[0].joined = false }
function spreadRun(index) {
  let start = index
  while (start > 0 && items.value[start].joined) start -= 1
  let end = start
  while (end + 1 < items.value.length && items.value[end + 1].joined) end += 1
  return end - start + 1
}
function toggleJoin(index) {
  const item = items.value[index]
  if (!item.joined && spreadRun(index - 1) >= 3) { error.value = 'a spread holds at most three photographs'; return }
  item.joined = !item.joined
}

async function uploadFiles(event, asPhotographs) {
  const files = [...(event.target.files || [])]
  event.target.value = ''
  if (!files.length) return
  const body = new FormData()
  files.forEach((file) => body.append('files', file))
  uploadProgress.value = 0
  try {
    const data = await apiUpload(`/api/materials${asPhotographs ? '?photograph=1' : ''}`, { body, onProgress: (v) => { uploadProgress.value = v } })
    for (const upload of data.uploads || []) {
      if (asPhotographs && upload.photograph) {
        const photo = { ...upload.photograph, cover: null }
        photographs.value.unshift(photo)
        addItem(photo)
        items.value[items.value.length - 1].image = { url: materialThumb(upload.material) }
      } else if (!asPhotographs) {
        addLink(upload.material)
      }
    }
  } catch (caught) { error.value = caught.message }
  finally { uploadProgress.value = 0 }
}

// Links.
function addLink(material) {
  const role = form.kind === 'artifact' ? linkRoles.value[0] : (material.mime?.startsWith('audio/') ? 'audio' : 'file')
  if (links.value.length >= maxLinks.value) { error.value = `a ${kindLabel.value} takes at most ${maxLinks.value} media item(s)`; return }
  links.value.push({ role, sha: material.sha, material, image: material.mime?.startsWith('image/') ? { url: materialThumb(material) } : null, context: { title: '', caption: '' } })
}
async function openMaterialPicker() {
  pickerOpen.value = 'materials'
  try { materials.value = await owner.materials() } catch (caught) { error.value = caught.message }
}
const materialChoices = computed(() => materials.value.filter((m) => {
  const role = linkRoles.value[0]
  if (role === 'subject') return m.mime.startsWith('image/')
  if (role === 'audio') return m.mime.startsWith('audio/')
  if (form.kind === 'artifact') return !m.mime.startsWith('image/')
  return !m.mime.startsWith('image/')
}).filter((m) => !pickerFilter.value || `${m.title} ${m.original_name}`.toLowerCase().includes(pickerFilter.value.toLowerCase())))

// Graph edges act immediately.
async function addEdge() {
  if (!node.value || !newEdge.target) return
  try {
    await owner.createEdge({ source: node.value.id, target: newEdge.target, kind: newEdge.kind, label: newEdge.label, directed: newEdge.directed, visibility: newEdge.visibility })
    Object.assign(newEdge, { target: '', label: '', directed: false })
    relations.value = (await owner.get(node.value.id)).relations || []
  } catch (caught) { error.value = caught.message }
}
async function toggleEdgeVisibility(edge) {
  try {
    await owner.updateEdge(edge.id, { label: edge.label, directed: edge.directed, visibility: edge.visibility === 'public' ? 'private' : 'public' })
    relations.value = (await owner.get(node.value.id)).relations || []
  } catch (caught) { error.value = caught.message }
}
async function deleteEdge(edge) {
  try { await owner.deleteEdge(edge.id); relations.value = relations.value.filter((e) => e.id !== edge.id) }
  catch (caught) { error.value = caught.message }
}
function edgeSentence(edge) {
  const outgoing = edge.source === node.value?.id
  const names = { contains: outgoing ? 'contains' : 'is part of', precedes: outgoing ? 'comes before' : 'comes after', derives: outgoing ? 'derives from' : 'is the source of', references: outgoing ? 'references' : 'is referenced by', relates: edge.directed && !outgoing ? 'is related from' : 'relates to' }
  return `${names[edge.kind] || edge.kind}${edge.label ? ` (${edge.label})` : ''}`
}

async function restoreRevision(revision) {
  const ok = await askConfirm({ title: `Restore revision ${revision.number}?`, message: 'It becomes the working copy as a new revision; the published version is unchanged until you publish.', confirmLabel: 'restore' })
  if (!ok) return
  try { ingest(await owner.restore(node.value.id, revision.number)); revisions.value = await owner.revisions(node.value.id); message.value = 'revision restored' }
  catch (caught) { error.value = caught.message }
}

function insertArticleImage(editor) {
  pickerOpen.value = 'article-image'
  articleEditor.value = editor
}
const articleEditor = ref(null)
const bodyEditor = ref(null)
function chooseArticleImage(image) {
  bodyEditor.value?.insertBlock?.(`::: image ${image.id}`)
  pickerOpen.value = ''
}

function previewURL() {
  if (!node.value) return ''
  return `${node.value.url || ''}?preview=1`
}

onMounted(load)
</script>

<template>
  <section class="numbered-page project-editor project-editor--refreshed node-editor">
    <p v-if="loading" class="page-loading">loading…</p>
    <form v-else @submit.prevent="save()">
      <header class="project-editor-header">
        <div><h1>account / {{ editing ? 'edit' : 'new' }} {{ kindLabel }}</h1><p>{{ publicPath || 'not saved yet' }} · {{ statusLine }}</p></div>
        <a href="/account" @click="routeClick($event, '/account')">← back to dashboard</a>
      </header>
      <FlashMessage :message="error" kind="error" />
      <FlashMessage :message="message" />

      <div class="project-editor-grid">
        <section class="editor-panel editor-panel--wide editor-panel--actions publishing-routing-panel">
          <header><span>01</span><div><h2>{{ kindLabel }} setup</h2><p>What it is, what it's called, and where it lives.</p></div></header>
          <div class="project-setup-grid">
            <section class="project-setup-block project-setup-type">
              <h3>kind / form</h3>
              <div v-if="!node && section === 'projects'" class="segmented project-type-selector" role="group" aria-label="Kind">
                <button v-for="k in ['project', 'artifact', 'application']" :key="k" type="button" :class="{ active: form.kind === k }" @click="form.kind = k; form.form = FORMS[k][0]">{{ k }}</button>
              </div>
              <div v-if="FORMS[form.kind].length > 1" class="segmented" role="group" aria-label="Form">
                <button v-for="f in FORMS[form.kind]" :key="f" type="button" :class="{ active: form.form === f }" @click="form.form = f">{{ f }}</button>
              </div>
            </section>
            <section class="project-setup-block">
              <label>title<input v-model="form.title" maxlength="200" :required="form.kind !== 'artifact'"></label>
              <label>date<input v-model="form.date" maxlength="40" placeholder="2026, or spring 2026"></label>
              <label>custom slug<input v-model.trim="form.slug" maxlength="80" pattern="[a-z0-9]+(-[a-z0-9]+)*" :placeholder="node?.key || 'generated from the title'"></label>
              <small v-if="node?.aliases?.length">earlier addresses still work: {{ node.aliases.join(', ') }}</small>
            </section>
          </div>
          <label>summary<textarea v-model="form.summary" rows="3" maxlength="2000" placeholder="optional"></textarea></label>
        </section>

        <section class="editor-panel editor-panel--wide">
          <header><span>02</span><div><h2>text</h2><p>Markdown, with <code>[[project:key]]</code> references{{ form.kind === 'article' ? ', ::: image and ::: pagebreak' : '' }}.</p></div></header>
          <MarkdownEditor ref="bodyEditor" v-model="form.body" :rows="18" :internal-links="internalLinks" :allow-page-break="['article', 'project'].includes(form.kind)" :allow-image-insert="form.kind === 'article'" @insert-image="insertArticleImage" />
        </section>

        <EditorPanel v-if="containsPhotographs || containsResources" number="03" :title="photographic ? 'sequence' : form.kind === 'exhibition' ? 'exhibited items' : 'items'" :description="photographic ? 'Photographs in reading order. Join a photograph to the one before to make a spread of up to three; the first photograph of a spread carries its note.' : 'Photographs and resources this holds, in order.'" :collapsed="collapsed.items" @toggle="collapsed.items = !collapsed.items">
          <div class="editor-actions">
            <label v-if="containsPhotographs" class="button-like">upload photographs<input type="file" accept="image/*" multiple hidden @change="uploadFiles($event, true)"></label>
            <button v-if="containsPhotographs" type="button" @click="pickerOpen = 'photographs'">add from photographs</button>
            <button v-if="containsResources" type="button" @click="pickerOpen = 'resources'">add a resource</button>
            <small v-if="uploadProgress">uploading {{ uploadProgress }}%</small>
          </div>
          <ol class="node-items">
            <li v-for="(item, index) in items" :key="`${item.target}-${index}`" :class="{ joined: item.joined, private: item.visibility === 'private' }">
              <img v-if="item.image?.url" :src="item.image.url" alt="" loading="lazy">
              <div class="node-item-fields">
                <strong>{{ item.node?.title || item.node?.key || 'untitled' }} <small>{{ item.node?.kind }}</small></strong>
                <label>caption<input v-model="item.context.caption" maxlength="4000"></label>
                <label v-if="photographic && !item.joined">spread note<input v-model="item.context.note" maxlength="4000" placeholder="on the spread's first photograph"></label>
                <label v-if="photographic">width<select v-model="item.context.width"><option value="">default</option><option>small</option><option>medium</option><option>large</option><option>full</option></select></label>
                <label v-if="form.kind === 'article' && item.node?.kind === 'photograph'">layout<select v-model="item.context.layout"><option value="">center</option><option>left</option><option>right</option><option>wide</option><option>full</option></select></label>
              </div>
              <div class="node-item-actions">
                <button type="button" :disabled="index === 0" @click="moveItem(index, -1)">↑</button>
                <button type="button" :disabled="index === items.length - 1" @click="moveItem(index, 1)">↓</button>
                <button v-if="photographic && index > 0" type="button" :aria-pressed="item.joined" @click="toggleJoin(index)">{{ item.joined ? 'unjoin' : 'join ↖' }}</button>
                <button type="button" @click="item.visibility = item.visibility === 'public' ? 'private' : 'public'">{{ item.visibility === 'public' ? 'shown' : 'hidden' }}</button>
                <button type="button" @click="removeItem(index)">remove</button>
              </div>
            </li>
          </ol>
          <p v-if="!items.length" class="muted">nothing here yet</p>
        </EditorPanel>

        <EditorPanel v-if="linkRoles.length" number="04" :title="form.kind === 'artifact' ? `${form.form} media` : 'files and audio'" :description="form.kind === 'artifact' ? (form.form === 'image' ? 'One to three images.' : `One ${form.form}.`) : 'Protected downloads, viewers and players; they follow this resource\'s publication, password and review links.'" :collapsed="collapsed.media" @toggle="collapsed.media = !collapsed.media">
          <div class="editor-actions">
            <label class="button-like">upload<input type="file" :accept="linkRoles[0] === 'subject' ? 'image/*' : linkRoles[0] === 'audio' ? 'audio/*' : '.pdf,.txt,.zip,.odt,.mp3,.wav,.flac'" :multiple="maxLinks > 1" hidden @change="uploadFiles($event, false)"></label>
            <button type="button" @click="openMaterialPicker">add from library</button>
          </div>
          <ol class="node-items">
            <li v-for="(link, index) in links" :key="`${link.sha}-${index}`">
              <img v-if="link.image?.url" :src="link.image.url" alt="" loading="lazy">
              <div class="node-item-fields">
                <strong>{{ link.material?.title || link.material?.original_name || link.sha.slice(0, 12) }} <small>{{ link.role }} · {{ link.material?.mime }} · {{ humanBytes(link.material?.size || 0) }}</small></strong>
                <label>title<input v-model="link.context.title" maxlength="200"></label>
                <label>caption<input v-model="link.context.caption" maxlength="4000"></label>
              </div>
              <div class="node-item-actions"><button type="button" @click="links.splice(index, 1)">remove</button></div>
            </li>
          </ol>
        </EditorPanel>

        <EditorPanel number="05" title="presentation" description="How visitors see it. Choosing the view is yours, not theirs." :collapsed="collapsed.presentation" @toggle="collapsed.presentation = !collapsed.presentation">
          <template v-if="photographic">
            <label>primary view<select v-model="form.attributes.views.default"><option v-for="v in VIEWS" :key="v" :value="v">{{ v.replace('-', ' ') }}</option></select></label>
            <fieldset><legend>views a visitor may switch to</legend>
              <label v-for="v in VIEWS.filter((v) => v !== form.attributes.views.default)" :key="`alt-${v}`"><input v-model="form.attributes.views.alternates" type="checkbox" :value="v"> {{ v.replace('-', ' ') }}</label>
            </fieldset>
            <label>grid columns<select v-model.number="form.attributes.grid_columns"><option :value="0">automatic</option><option v-for="n in [2, 3, 4, 5, 6]" :key="n" :value="n">{{ n }}</option></select></label>
          </template>
          <template v-if="form.kind === 'artifact'">
            <label v-if="form.form === 'image'">layout<select v-model="form.attributes.layout"><option v-for="l in LAYOUTS" :key="l" :value="l">{{ l.replace('-', ' ') }}</option></select></label>
            <label><input v-model="form.attributes.hide_image_info" type="checkbox"> hide image information on the page</label>
          </template>
          <template v-if="form.kind === 'exhibition'">
            <label>opens<input v-model="form.attributes.starts_at" type="date"></label>
            <label>closes<input v-model="form.attributes.ends_at" type="date"></label>
            <label>venue<input v-model="form.attributes.venue" maxlength="200"></label>
          </template>
          <template v-if="form.kind === 'application'">
            <label>application URL<input v-model.trim="form.attributes.url" type="url" placeholder="https://flowers.example.com"></label>
            <label>deployment reference<input v-model.trim="form.attributes.deployment" maxlength="160" placeholder="the Cypress application"></label>
            <small>Status comes from the deployment and reads "unknown" until it reports one.</small>
          </template>
          <label>cover photograph<select v-model="form.cover"><option value="">first image</option><option v-for="p in photographs" :key="p.id" :value="p.id">{{ p.title || p.key }}</option></select></label>
          <label><input v-model="form.attributes.hide_backlinks" type="checkbox"> hide "referenced by"</label>
          <label>sort order<input v-model.number="form.sort_order" type="number"></label>
        </EditorPanel>

        <EditorPanel number="06" title="publication" description="Visitors see the published version; later edits wait until you publish again." :collapsed="collapsed.publication" @toggle="collapsed.publication = !collapsed.publication">
          <div class="segmented" role="group" aria-label="Visibility">
            <button v-for="v in ['public', 'unlisted', 'private']" :key="v" type="button" :class="{ active: form.visibility === v }" @click="form.visibility = v">{{ v }}</button>
          </div>
          <label>password<input v-model="form.password" type="password" autocomplete="new-password" :placeholder="node?.protected ? 'set — type to change' : 'none'"></label>
          <label v-if="node?.protected"><input v-model="form.removePassword" type="checkbox"> remove the password</label>
          <label>password hint<input v-model="form.password_hint" maxlength="200"></label>
          <label>publish at<input v-model="form.publish_at" type="datetime-local"></label>
          <label>unpublish at<input v-model="form.unpublish_at" type="datetime-local"></label>
        </EditorPanel>

        <EditorPanel v-if="node" number="07" title="relationships" description="Edges to other resources. The kind sets the behaviour; the label carries the meaning." :collapsed="collapsed.relations" @toggle="collapsed.relations = !collapsed.relations">
          <ul class="node-relations">
            <li v-for="edge in relations" :key="edge.id">
              <span>{{ edgeSentence(edge) }}</span> <a :href="`/${edge.other.kind === 'article' ? 'articles' : edge.other.kind === 'exhibition' ? 'exhibitions' : 'projects'}/${edge.other.key}/edit`" @click="routeClick($event, `/${edge.other.kind === 'article' ? 'articles' : edge.other.kind === 'exhibition' ? 'exhibitions' : 'projects'}/${edge.other.key}/edit`)">{{ edge.other.title || edge.other.key }}</a>
              <small v-if="edge.derived"> · from the text</small>
              <button v-if="edge.kind !== 'contains'" type="button" @click="toggleEdgeVisibility(edge)">{{ edge.visibility === 'public' ? 'public' : 'private' }}</button>
              <button v-if="!edge.derived && edge.kind !== 'contains'" type="button" @click="deleteEdge(edge)">remove</button>
            </li>
          </ul>
          <div class="node-edge-form">
            <select v-model="newEdge.kind"><option v-for="k in EDGE_KINDS" :key="k.value" :value="k.value">{{ k.label }}</option></select>
            <select v-model="newEdge.target"><option value="">choose a resource</option><option v-for="n in edgeTargets" :key="n.id" :value="n.id">{{ n.title || n.key }} · {{ typeOf(n.kind, n.form).toLowerCase() }}</option></select>
            <input v-model="newEdge.label" maxlength="80" placeholder="label (optional)">
            <label v-if="newEdge.kind === 'relates'"><input v-model="newEdge.directed" type="checkbox"> one way</label>
            <button type="button" :disabled="!newEdge.target" @click="addEdge">add edge</button>
          </div>
        </EditorPanel>

        <EditorPanel number="08" title="discovery" description="Search and sharing metadata." :collapsed="collapsed.discovery" @toggle="collapsed.discovery = !collapsed.discovery">
          <label>search title<input v-model="form.attributes.discovery.title" maxlength="200"></label>
          <label>search description<textarea v-model="form.attributes.discovery.description" rows="2" maxlength="500"></textarea></label>
          <label>social title<input v-model="form.attributes.discovery.social_title" maxlength="200"></label>
          <label>social description<textarea v-model="form.attributes.discovery.social_description" rows="2" maxlength="500"></textarea></label>
          <label>canonical URL<input v-model="form.attributes.discovery.canonical_url" type="url"></label>
          <label>indexing<select v-model="form.attributes.discovery.indexing"><option value="">site default</option><option value="index">index</option><option value="noindex">noindex</option></select></label>
        </EditorPanel>

        <ReviewLinksPanel v-if="node" :api-base="`/api/nodes/${node.id}`" number="09" description="Private links that open this resource as it stands now, published or not." :collapsed="collapsed.review" @toggle="collapsed.review = !collapsed.review" @error="error = $event" @message="message = $event" />

        <EditorPanel v-if="node" number="10" title="revisions" description="Every save is a revision; the published one is marked." :collapsed="collapsed.revisions" @toggle="collapsed.revisions = !collapsed.revisions">
          <ol class="node-revisions">
            <li v-for="revision in revisions" :key="revision.number">
              <span>#{{ revision.number }}</span> <time>{{ new Date(revision.created_at).toLocaleString() }}</time>
              <small v-if="revision.note"> · {{ revision.note }}</small><strong v-if="revision.published"> · published</strong>
              <button v-if="revision.number !== node.revision" type="button" @click="restoreRevision(revision)">restore</button>
            </li>
          </ol>
        </EditorPanel>
      </div>

      <footer class="editor-actions editor-actions--sticky">
        <button type="submit" :disabled="saving">{{ saving ? 'saving…' : (node ? 'save' : 'create draft') }}</button>
        <button type="button" :disabled="saving" @click="lifecycle('publish')">{{ node?.lifecycle === 'published' ? 'publish changes' : 'publish' }}</button>
        <button v-if="node && node.lifecycle === 'published'" type="button" @click="lifecycle('unpublish')">unpublish</button>
        <button v-if="node && node.lifecycle !== 'archived'" type="button" @click="lifecycle('archive')">archive</button>
        <a v-if="node" :href="previewURL()" target="_blank" rel="noopener">preview</a>
        <a v-if="node?.lifecycle === 'published'" :href="node.url" @click="routeClick($event, node.url)">view</a>
        <button v-if="node" type="button" class="danger" @click="removeNode">delete</button>
      </footer>
    </form>

    <div v-if="pickerOpen" class="picker-overlay" role="dialog" aria-modal="true" @click.self="pickerOpen = ''">
      <section class="picker-panel">
        <header><strong>{{ { photographs: 'photographs', resources: 'resources', materials: 'media library', 'article-image': 'insert an image' }[pickerOpen] }}</strong><input v-model="pickerFilter" placeholder="filter"><button type="button" @click="pickerOpen = ''">X</button></header>
        <div v-if="pickerOpen === 'photographs'" class="picker-grid">
          <button v-for="p in photoChoices" :key="p.id" type="button" @click="addItem(p)"><img v-if="p.cover?.url" :src="p.cover.url" alt="" loading="lazy"><span>{{ p.title || p.key }}</span></button>
        </div>
        <div v-else-if="pickerOpen === 'resources'" class="picker-list">
          <button v-for="n in resourceChoices" :key="n.id" type="button" @click="addItem(n); pickerOpen = ''">{{ n.title || n.key }} <small>{{ typeOf(n.kind, n.form).toLowerCase() }} · {{ n.lifecycle }}</small></button>
        </div>
        <div v-else-if="pickerOpen === 'materials'" class="picker-grid">
          <button v-for="m in materialChoices" :key="m.sha" type="button" @click="addLink(m); pickerOpen = ''"><img v-if="m.mime.startsWith('image/')" :src="materialThumb(m)" alt="" loading="lazy"><span>{{ m.title || m.original_name || m.sha.slice(0, 12) }} <small>{{ m.mime }}</small></span></button>
        </div>
        <div v-else-if="pickerOpen === 'article-image'" class="picker-grid">
          <p v-if="!articleImages.length">Add photographs to the article's items first.</p>
          <button v-for="image in articleImages" :key="image.id" type="button" @click="chooseArticleImage(image)"><img v-if="image.url" :src="image.url" alt="" loading="lazy"><span>{{ image.title || image.id }}</span></button>
        </div>
      </section>
    </div>
  </section>
</template>

<style scoped>
.node-items { list-style: none; padding: 0; display: grid; gap: .75rem; }
.node-items li { display: grid; grid-template-columns: 96px 1fr auto; gap: .75rem; align-items: start; border-top: 1px solid var(--rule, #ddd); padding-top: .75rem; }
.node-items li.joined { margin-left: 2rem; border-top-style: dashed; }
.node-items li.private { opacity: .55; }
.node-items img { width: 96px; height: 72px; object-fit: cover; }
.node-item-fields { display: grid; gap: .35rem; }
.node-item-actions { display: flex; flex-wrap: wrap; gap: .25rem; max-width: 12rem; }
.node-relations, .node-revisions { list-style: none; padding: 0; display: grid; gap: .35rem; }
.node-edge-form { display: flex; flex-wrap: wrap; gap: .5rem; margin-top: .75rem; }
.editor-actions--sticky { position: sticky; bottom: 0; background: var(--paper, #fff); padding: .75rem 0; display: flex; flex-wrap: wrap; gap: .5rem; align-items: center; }
.picker-overlay { position: fixed; inset: 0; background: rgb(0 0 0 / .35); display: grid; place-items: center; z-index: 50; }
.picker-panel { background: var(--paper, #fff); width: min(960px, 92vw); max-height: 82vh; overflow: auto; padding: 1rem; }
.picker-panel header { display: flex; gap: .75rem; align-items: center; margin-bottom: .75rem; }
.picker-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(140px, 1fr)); gap: .5rem; }
.picker-grid button, .picker-list button { display: grid; gap: .25rem; text-align: left; }
.picker-grid img { width: 100%; aspect-ratio: 4 / 3; object-fit: cover; }
.picker-list { display: grid; gap: .25rem; }
.button-like { cursor: pointer; text-decoration: underline; }
.muted { opacity: .6; }
</style>
