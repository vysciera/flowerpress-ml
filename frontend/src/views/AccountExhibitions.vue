<script setup>
import { onMounted, reactive, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import MarkdownEditor from '../components/MarkdownEditor.vue'
import { api } from '../lib/api.js'
import { slugify } from '../lib/text.js'
import { askConfirm } from '../state/confirm.js'
import { navigate, query, routeClick } from '../state/router.js'

const loading = ref(true)
const exhibitions = ref([])
const projects = ref([])
const error = ref('')
const message = ref('')
const editingSlug = ref(query('edit'))
const draggedItemIndex = ref(-1)
const form = reactive({ id: 0, title: '', slug: '', text: '', status: 'Draft', starts_at: '', ends_at: '', items: [] })

function reset() {
  Object.assign(form, { id: 0, title: '', slug: '', text: '', status: 'Draft', starts_at: '', ends_at: '', items: [] })
  editingSlug.value = ''
  error.value = ''
  message.value = ''
}

function edit(item) {
  editingSlug.value = item.slug
  Object.assign(form, {
    id: item.id,
    title: item.title,
    slug: item.slug,
    text: item.text || '',
    status: item.status,
    starts_at: item.starts_at ? item.starts_at.slice(0, 16) : '',
    ends_at: item.ends_at ? item.ends_at.slice(0, 16) : '',
    items: (item.items || []).map((entry) => ({
      project_id: entry.project.id,
      image_id: entry.image?.id || '',
      caption: entry.caption || '',
    })),
  })
}

function addItem() {
  form.items.push({ project_id: projects.value[0]?.id || '', image_id: '', caption: '' })
}

function selectedProject(item) {
  return projects.value.find((project) => project.id === Number(item.project_id))
}

function selectedImage(item) {
  const project = selectedProject(item)
  if (!project) return null
  if (item.image_id) {
    return (project.images || []).find((image) => String(image.id) === String(item.image_id)) || project.thumbnail_image || null
  }
  return project.thumbnail_image || project.images?.[0] || null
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

function reverseItems() {
  form.items.reverse()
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

async function load() {
  try {
    const [exhibitionData, projectData] = await Promise.all([
      api('/api/exhibitions?admin=1'),
      api('/api/projects?admin=1&limit=100'),
    ])
    exhibitions.value = exhibitionData.exhibitions || []
    projects.value = projectData.projects || []
    if (editingSlug.value) {
      const found = exhibitions.value.find((item) => item.slug === editingSlug.value)
      if (found) edit(found)
    }
  } catch (caught) {
    error.value = caught.message
  } finally {
    loading.value = false
  }
}

async function save() {
  error.value = ''
  message.value = ''
  const payload = {
    ...form,
    slug: form.slug || slugify(form.title),
    items: form.items.map((item) => ({
      project_id: Number(item.project_id),
      image_id: item.image_id,
      caption: item.caption,
    })),
  }
  try {
    const endpoint = form.id ? `/api/exhibitions/${encodeURIComponent(editingSlug.value)}` : '/api/exhibitions'
    const result = await api(endpoint, {
      method: form.id ? 'PUT' : 'POST',
      body: JSON.stringify(payload),
      busy: true,
    })
    message.value = result.message
    if (result.exhibition.status === 'Published') {
      await navigate(result.exhibition.link_url, { bypassGuard: true })
      return
    }
    await load()
    edit(result.exhibition)
  } catch (caught) {
    error.value = caught.message
  }
}

async function remove() {
  if (!form.id || !await askConfirm({
    title: 'Delete exhibition?',
    message: 'The arrangement will be removed. Projects and media remain intact.',
    confirmLabel: 'delete exhibition',
    danger: true,
  })) return

  try {
    await api(`/api/exhibitions/${encodeURIComponent(editingSlug.value)}`, { method: 'DELETE' })
    reset()
    await load()
    message.value = 'Exhibition deleted.'
  } catch (caught) {
    error.value = caught.message
  }
}

onMounted(load)
</script>

<template>
  <section class="account-workspace exhibition-studio-page">
    <div class="page-tools">
      <a href="/account" @click="routeClick($event, '/account')">← account</a>
      <a href="/exhibitions" @click="routeClick($event, '/exhibitions')">view exhibitions</a>
    </div>

    <header class="section-heading exhibition-page-heading">
      <div>
        <h1>exhibitions/</h1>
        <p>Temporary arrangements assembled from existing projects and images.</p>
      </div>
      <button type="button" @click="reset">+ new exhibition</button>
    </header>

    <template v-if="!loading">
      <FlashMessage :message="error" kind="error" />
      <FlashMessage :message="message" />

      <div class="exhibition-studio-layout">
        <aside class="exhibition-index-panel">
          <header>
            <strong>arrangements</strong>
            <small>{{ exhibitions.length }} total</small>
          </header>
          <div class="exhibition-index-list">
            <button
              v-for="item in exhibitions"
              :key="item.id"
              type="button"
              :class="{ active: editingSlug === item.slug }"
              @click="edit(item)"
            >
              <span>
                <strong>{{ item.title }}</strong>
                <small>/exhibitions/{{ item.slug }}</small>
              </span>
              <span class="exhibition-index-meta">
                <em>{{ item.status }}</em>
                <small>{{ item.items?.length || 0 }} works</small>
              </span>
            </button>
            <p v-if="!exhibitions.length" class="compact-owner-empty">No exhibitions.</p>
          </div>
        </aside>

        <form class="exhibition-editor-studio" @submit.prevent="save">
          <section class="exhibition-publish-strip">
            <div>
              <span>{{ form.id ? 'editing' : 'creating' }}</span>
              <strong>{{ form.title || 'untitled exhibition' }}</strong>
              <small>{{ form.status }} · {{ form.items.length }} works</small>
            </div>
            <div class="exhibition-publish-actions">
              <button type="submit">save exhibition</button>
              <button v-if="form.id" type="button" class="danger-action" @click="remove">delete</button>
            </div>
          </section>

          <section class="exhibition-editor-panel">
            <header class="editor-panel-heading">
              <span>01</span>
              <div>
                <h2>exhibition details</h2>
                <p>Name, route, publication state, and optional display window.</p>
              </div>
            </header>
            <div class="form-grid exhibition-details-grid">
              <label>title<input v-model="form.title" required></label>
              <label>slug<input v-model="form.slug" :placeholder="slugify(form.title)"></label>
              <label>status<select v-model="form.status"><option>Draft</option><option>Published</option><option>Archived</option></select></label>
              <label>starts<input v-model="form.starts_at" type="datetime-local"></label>
              <label>ends<input v-model="form.ends_at" type="datetime-local"></label>
            </div>
          </section>

          <section class="exhibition-editor-panel">
            <header class="editor-panel-heading">
              <span>02</span>
              <div>
                <h2>introduction</h2>
                <p>Optional text shown before the exhibition sequence.</p>
              </div>
            </header>
            <MarkdownEditor v-model="form.text" label="introductory text" />
          </section>

          <section class="exhibition-editor-panel exhibition-sequence-panel">
            <header class="editor-panel-heading exhibition-sequence-heading">
              <span>03</span>
              <div>
                <h2>sequence</h2>
                <p>Select complete projects or individual images, then arrange their order.</p>
              </div>
              <div class="exhibition-sequence-tools">
                <button type="button" :disabled="form.items.length < 2" @click="reverseItems">reverse</button>
                <button type="button" @click="addItem">+ add work</button>
              </div>
            </header>

            <div v-if="form.items.length" class="exhibition-sequence-list">
              <article
                v-for="(item, index) in form.items"
                :key="index"
                class="exhibition-sequence-card"
                :class="{ dragging: draggedItemIndex === index }"
                @dragover.prevent
                @drop="dropItem(index)"
              >
                <figure class="exhibition-sequence-preview">
                  <img
                    v-if="selectedImage(item)?.url"
                    :src="selectedImage(item).url"
                    :srcset="selectedImage(item).srcset || undefined"
                    :alt="selectedImage(item).alt_text || selectedImage(item).title || selectedProject(item)?.title || 'Selected exhibition image'"
                  >
                  <span v-else>no image</span>
                  <figcaption>
                    <span>{{ String(index + 1).padStart(2, '0') }}</span>
                    <strong>{{ selectedImage(item)?.title || 'untitled' }}</strong>
                    <i v-if="selectedImage(item)?.date">{{ selectedImage(item).date }}</i>
                    <p v-if="selectedImage(item)?.description">{{ selectedImage(item).description }}</p>
                  </figcaption>
                </figure>

                <div class="exhibition-sequence-fields">
                  <label>project<select v-model="item.project_id" @change="item.image_id = ''"><option v-for="project in projects" :key="project.id" :value="project.id">{{ project.title }}</option></select></label>
                  <label>image<select v-model="item.image_id"><option value="">project thumbnail</option><option v-for="image in selectedProject(item)?.images || []" :key="image.id" :value="image.id">{{ image.title || 'untitled' }}</option></select></label>
                  <label class="span-two">caption<input v-model="item.caption"></label>
                </div>

                <div class="exhibition-sequence-actions">
                  <span
                    class="sequence-drag-handle"
                    draggable="true"
                    title="Drag to reorder"
                    @dragstart="dragItemStart(index, $event)"
                    @dragend="draggedItemIndex = -1"
                  >drag</span>
                  <label class="position-picker">position<input :value="index + 1" type="number" min="1" :max="form.items.length" @change="moveItemTo(index, $event.target.value)"></label>
                  <div>
                    <button type="button" :disabled="index === 0" @click="moveItem(index, -1)">↑</button>
                    <button type="button" :disabled="index === form.items.length - 1" @click="moveItem(index, 1)">↓</button>
                  </div>
                  <button type="button" @click="form.items.splice(index, 1)">remove</button>
                </div>
              </article>
            </div>
            <div v-else class="exhibition-sequence-empty">
              <p>No works have been added.</p>
              <button type="button" @click="addItem">add the first work</button>
            </div>
          </section>

          <footer class="exhibition-editor-footer">
            <span>{{ form.status === 'Published' ? 'Saving will open the public exhibition.' : 'The exhibition remains private until published.' }}</span>
            <button type="submit">save exhibition</button>
          </footer>
        </form>
      </div>
    </template>
  </section>
</template>
