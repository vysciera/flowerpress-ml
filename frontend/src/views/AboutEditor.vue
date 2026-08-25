<script setup>
import { nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import MarkdownEditor from '../components/MarkdownEditor.vue'
import PreviewDialog from '../components/PreviewDialog.vue'
import { api, apiUpload } from '../lib/api.js'
import { DEFAULT_IMAGE_URL } from '../lib/defaults.js'
import { renderMarkdown } from '../lib/text.js'
import { askConfirm } from '../state/confirm.js'
import { navigate, navigationGuard, routeClick } from '../state/router.js'

const loading = ref(true)
const saving = ref(false)
const form = reactive({ text: '', visibility: 'public', links: [], image: null, imageURL: '', imageTitle: '', imageDate: '', imageDescription: '', imageAltText: '', imageSize: 'large', removeImage: false, usingUserPhoto: false, userPhotoURL: '' })
const error = ref('')
const message = ref('')
const dirty = ref(false)
const previewOpen = ref(false)
const revisionsOpen = ref(false)
const revisions = ref([])
const projects = ref([])
const autosavedAt = ref('')
let autosaveTimer
const autosaveKey = 'neworigami-about-autosave'

async function load() {
  try {
    const [data, revisionData, projectData] = await Promise.all([api('/api/admin/about'), api('/api/admin/about/revisions'), api('/api/projects?admin=1&limit=100')])
    form.text = data.about.draft_text || data.about.text || ''
    form.visibility = data.about.draft_visibility || data.about.visibility || 'public'
    form.links = (data.about.draft_links?.length ? data.about.draft_links : data.about.contact_links) || []
    form.imageURL = data.draft_image_url || data.public.image_url || ''
    form.usingUserPhoto = Boolean(data.using_user_photo)
    form.userPhotoURL = data.user_photo_url || form.userPhotoURL
    const metadata = data.about.draft_image_metadata || data.about.image_metadata || {}
    form.imageTitle = metadata.title || ''
    form.imageDate = metadata.date || ''
    form.imageDescription = metadata.description || ''
    form.imageAltText = metadata.alt_text || ''
    form.imageSize = data.about.draft_image_display_size || data.about.image_display_size || data.public.image_display_size || 'large'
    revisions.value = revisionData.revisions || []
    projects.value = projectData.projects || []
    const stored = JSON.parse(localStorage.getItem(autosaveKey) || 'null')
    const updatedAt = data.about.updated_at || data.public.updated_at
    if (stored?.saved_at && (!updatedAt || new Date(stored.saved_at) > new Date(updatedAt))) {
      const restore = await askConfirm({ title: 'Restore autosaved About changes?', message: `Unsaved text and links from ${new Date(stored.saved_at).toLocaleString()} are available.`, confirmLabel: 'restore autosave' })
      if (restore) {
        form.text = stored.text || ''
        form.visibility = stored.visibility || form.visibility || 'public'
        form.links = stored.links || []
        form.removeImage = Boolean(stored.removeImage)
        form.imageTitle = stored.imageTitle || ''
        form.imageDate = stored.imageDate || ''
        form.imageDescription = stored.imageDescription || ''
        form.imageAltText = stored.imageAltText || ''
        form.imageSize = stored.imageSize || 'large'
        autosavedAt.value = stored.saved_at
        dirty.value = true
      }
    }
    await nextTick()
    if (!autosavedAt.value) dirty.value = false
  } catch (caught) { error.value = caught.message }
  finally { loading.value = false }
}
function autosave() {
  if (!dirty.value) return
  const payload = {
    saved_at: new Date().toISOString(), text: form.text, visibility: form.visibility, links: form.links, removeImage: form.removeImage,
    imageTitle: form.imageTitle, imageDate: form.imageDate, imageDescription: form.imageDescription, imageAltText: form.imageAltText, imageSize: form.imageSize,
  }
  localStorage.setItem(autosaveKey, JSON.stringify(payload))
  autosavedAt.value = payload.saved_at
}
onMounted(async () => {
  await load()
  autosaveTimer = window.setInterval(autosave, 2500)
  navigationGuard.value = () => dirty.value ? 'You have unsaved About page changes.' : ''
})
watch(form, () => { dirty.value = true }, { deep: true })
onBeforeUnmount(() => {
  navigationGuard.value = null
  window.clearInterval(autosaveTimer)
  if (form.imageURL.startsWith('blob:')) URL.revokeObjectURL(form.imageURL)
})

function addLink() { form.links.push({ label: 'website', url: 'https://', new_tab: true }) }
function move(index, delta) {
  const target = index + delta
  if (target < 0 || target >= form.links.length) return
  ;[form.links[index], form.links[target]] = [form.links[target], form.links[index]]
}
function selectImage(event) {
  const file = event.target.files?.[0]
  if (!file) return
  if (form.imageURL.startsWith('blob:')) URL.revokeObjectURL(form.imageURL)
  form.image = file
  form.imageURL = URL.createObjectURL(file)
  form.removeImage = false
  form.usingUserPhoto = false
  event.target.value = ''
}
async function removeImage() {
  if (!form.imageURL) return
  const confirmed = await askConfirm({ title: 'Remove About image?', message: 'The image will be removed when you save or publish these changes.', confirmLabel: 'remove image' })
  if (!confirmed) return
  if (form.imageURL.startsWith('blob:')) URL.revokeObjectURL(form.imageURL)
  form.image = null
  form.imageURL = DEFAULT_IMAGE_URL
  form.imageTitle = 'untitled'
  form.imageDate = ''
  form.imageDescription = ''
  form.imageAltText = 'Flowerpress default image'
  form.removeImage = true
  form.usingUserPhoto = false
}
async function save(action) {
  saving.value = true
  error.value = ''
  message.value = ''
  const body = new FormData()
  body.append('text', form.text)
  body.append('visibility', form.visibility)
  body.append('contact_links', JSON.stringify(form.links))
  body.append('action', action)
  body.append('remove_image', form.removeImage ? '1' : '0')
  body.append('image_title', form.imageTitle)
  body.append('image_date', form.imageDate)
  body.append('image_description', form.imageDescription)
  body.append('image_alt_text', form.imageAltText)
  body.append('image_display_size', form.imageSize)
  if (form.image) body.append('image', form.image)
  try {
    const data = await apiUpload('/api/admin/about', { method: 'PUT', body, successMessage: action === 'publish' ? 'about page published' : 'draft saved' })
    form.image = null
    form.visibility = data.about.draft_visibility || data.about.visibility || form.visibility || 'public'
    form.removeImage = false
    form.imageURL = data.draft_image_url || data.public.image_url || ''
    form.usingUserPhoto = Boolean(data.using_user_photo)
    form.userPhotoURL = data.user_photo_url || form.userPhotoURL
    const savedMetadata = data.about.draft_image_metadata || data.about.image_metadata || {}
    form.imageTitle = savedMetadata.title || (form.imageURL ? 'untitled' : '')
    form.imageDate = savedMetadata.date || ''
    form.imageDescription = savedMetadata.description || ''
    form.imageAltText = savedMetadata.alt_text || ''
    form.imageSize = data.about.draft_image_display_size || data.about.image_display_size || data.public.image_display_size || 'large'
    localStorage.removeItem(autosaveKey)
    autosavedAt.value = ''
    dirty.value = false
    message.value = action === 'publish' ? 'about page published' : 'draft saved'
    const revisionData = await api('/api/admin/about/revisions')
    revisions.value = revisionData.revisions || []
    if (action === 'publish') await navigate('/about/', { bypassGuard: true })
  } catch (caught) { error.value = caught.message }
  finally { saving.value = false }
}
function aboutRevisionChanges(revision) {
  const snapshot = revision.snapshot || {}
  const currentLinks = JSON.stringify(form.links || [])
  const snapshotLinks = JSON.stringify((snapshot.draft_links?.length ? snapshot.draft_links : snapshot.contact_links) || [])
  const changes = []
  if ((snapshot.draft_text || snapshot.text || '') !== form.text) changes.push('text')
  if ((snapshot.draft_visibility || snapshot.visibility || 'public') !== form.visibility) changes.push('visibility')
  if (snapshotLinks !== currentLinks) changes.push('contact links')
  const snapshotImage = snapshot.draft_image_path || snapshot.image_path || ''
  if ((snapshotImage ? `/uploads/${snapshotImage}` : '') !== (form.imageURL.startsWith('blob:') ? '__local_upload__' : form.imageURL || '')) changes.push('image')
  const snapshotMetadata = snapshot.draft_image_metadata || snapshot.image_metadata || {}
  if (JSON.stringify(snapshotMetadata) !== JSON.stringify({ title: form.imageTitle || 'untitled', date: form.imageDate, description: form.imageDescription, alt_text: form.imageAltText })) changes.push('image metadata')
  const snapshotSize = snapshot.draft_image_display_size || snapshot.image_display_size || 'large'
  if (snapshotSize !== form.imageSize) changes.push('image size')
  return changes
}

async function restoreRevision(revision) {
  const confirmed = await askConfirm({ title: 'Restore About revision?', message: `Restore the state from ${new Date(revision.created_at).toLocaleString()}?`, confirmLabel: 'restore' })
  if (!confirmed) return
  try {
    await api(`/api/admin/about/revisions/${revision.id}`, { method: 'POST' })
    localStorage.removeItem(autosaveKey)
    window.location.reload()
  } catch (caught) { error.value = caught.message }
}
</script>

<template>
  <section class="numbered-page about-editor">
    <template v-if="!loading">
      <h1>account / about editor</h1><a href="/account" @click="routeClick($event, '/account')">← back to dashboard</a>
      <FlashMessage :message="message" /><FlashMessage :message="error" kind="error" />
      <p class="autosave-status">{{ autosavedAt ? `local autosave: ${new Date(autosavedAt).toLocaleTimeString()}` : 'local autosave begins after the first change' }}</p>
      <section><h2>1. about text</h2><MarkdownEditor v-model="form.text" :rows="24" aria-label="About page text" :internal-links="projects" /></section>
      <section class="about-image-editor-section">
        <h2>2. about image</h2><p class="about-image-source-note">{{ form.imageURL === DEFAULT_IMAGE_URL ? 'Using the bundled Flowerpress default image. Upload an image here to use a dedicated About image.' : 'Using a dedicated About image.' }}</p>
        <div class="about-image-editor-grid">
          <div>
            <img v-if="form.imageURL" class="about-editor-image" :src="form.imageURL" :alt="form.imageAltText || form.imageTitle || 'Current About image'">
            <div class="editor-actions"><input type="file" accept="image/jpeg,image/png,image/gif,image/webp" @change="selectImage"><button v-if="form.imageURL !== DEFAULT_IMAGE_URL" type="button" @click="removeImage">use default image</button></div>
          </div>
          <div class="about-image-metadata-fields">
            <label>image title<input v-model="form.imageTitle" :disabled="!form.imageURL" placeholder="untitled when blank"></label>
            <label>image date<input v-model="form.imageDate" :disabled="!form.imageURL" placeholder="optional"></label>
            <label>display size<select v-model="form.imageSize" :disabled="!form.imageURL"><option value="small">small</option><option value="medium">medium</option><option value="large">large</option><option value="full">full width</option></select></label>
            <label>alt text<input v-model="form.imageAltText" :disabled="!form.imageURL" placeholder="describe the visible image"></label>
            <label>image description<textarea v-model="form.imageDescription" :disabled="!form.imageURL" rows="5" placeholder="shown in the lightbox metadata panel"></textarea></label>
          </div>
        </div>
      </section>
      <section><h2>3. contact links</h2><div v-for="(link, index) in form.links" :key="index" class="contact-editor"><input v-model="link.label" aria-label="Link label"><input v-model="link.url" aria-label="Link URL"><label><input v-model="link.new_tab" type="checkbox">new tab</label><button type="button" :disabled="index === 0" @click="move(index, -1)">↑</button><button type="button" :disabled="index === form.links.length - 1" @click="move(index, 1)">↓</button><button type="button" @click="form.links.splice(index, 1)">X</button></div><button type="button" @click="addLink">add link</button></section>
      <section><h2>4. visibility / publishing</h2><div class="form-grid"><label>visibility<select v-model="form.visibility"><option value="public">public — shown in navigation and discovery</option><option value="unlisted">unlisted — direct URL only, excluded from navigation/discovery</option><option value="private">private — owner only</option></select></label></div><div class="editor-actions"><button type="button" :disabled="saving" @click="save('draft')">{{ saving ? 'saving...' : 'save draft' }}</button><button type="button" :disabled="saving" @click="save('publish')">publish</button><button type="button" :disabled="saving" @click="previewOpen = true">preview</button></div></section>
      <section><h2>5. revision history</h2><button type="button" @click="revisionsOpen = !revisionsOpen">{{ revisionsOpen ? 'hide revisions' : `show revisions (${revisions.length})` }}</button><div v-if="revisionsOpen" class="revision-list"><article v-for="revision in revisions" :key="revision.id"><div><strong>{{ revision.label }}</strong><small>{{ new Date(revision.created_at).toLocaleString() }}</small><small>differs in: {{ aboutRevisionChanges(revision).join(', ') || 'no current fields' }}</small></div><button type="button" @click="restoreRevision(revision)">restore</button></article><p v-if="!revisions.length">No saved revisions yet.</p></div></section>
    </template>
  </section>

  <PreviewDialog :open="previewOpen" label="Preview About page" @close="previewOpen = false">
    <template #header><span>about/</span></template>
    <article class="about-preview">
      <h1>about/</h1>
      <img v-if="form.imageURL" :class="`about-preview-image about-preview-image--${form.imageSize}`" :src="form.imageURL" :alt="form.imageAltText || form.imageTitle || 'About preview image'">
      <div v-if="form.imageTitle || form.imageDate || form.imageDescription" class="about-preview-image-caption"><strong v-if="form.imageTitle">{{ form.imageTitle }}</strong><i v-if="form.imageDate">{{ form.imageDate }}</i><p v-if="form.imageDescription">{{ form.imageDescription }}</p></div>
      <div class="markdown-body" v-html="renderMarkdown(form.text)"></div>
      <section v-if="form.links.length" class="contacts"><h2>contact</h2><p v-for="(link, index) in form.links" :key="index"><a :href="link.url">{{ link.label || link.url }}</a></p></section>
    </article>
  </PreviewDialog>
</template>
