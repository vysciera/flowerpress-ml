<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api } from '../lib/api.js'
import { projectPublicationLabel } from '../lib/resources.js'
import { query, routeClick } from '../state/router.js'

const showcase = computed(() => query('showcase', 'project') === 'article' ? 'article' : 'project')
const form = reactive({ site_title: 'new origami.', intro: '', article_intro: '', featured_project_ids: [], featured_article_ids: [], project_index_layout: 'classic' })
const baseSettings = ref({})
const projects = ref([])
const projectOptions = computed(() => projects.value.filter((project) => project.type !== 'Article'))
const articleOptions = computed(() => projects.value.filter((project) => project.type === 'Article'))
const error = ref('')
const message = ref('')
const heading = computed(() => showcase.value === 'article' ? 'article showcase/' : 'project showcase/')
const archivePath = computed(() => showcase.value === 'article' ? '/articles' : '/projects')

async function load() {
  error.value = ''
  try {
    const data = await api('/api/account/settings/site')
    baseSettings.value = { ...(data.settings || {}) }
    Object.assign(form, data.settings || {})
    projects.value = data.projects || []
  } catch (caught) {
    error.value = caught.message
  }
}

async function save() {
  error.value = ''
  message.value = ''
  const payload = {
    ...baseSettings.value,
    site_title: form.site_title,
    intro: baseSettings.value.intro || '',
    article_intro: baseSettings.value.article_intro || '',
    featured_project_ids: [...(baseSettings.value.featured_project_ids || [])],
    featured_article_ids: [...(baseSettings.value.featured_article_ids || [])],
    project_index_layout: baseSettings.value.project_index_layout || 'classic',
  }
  if (showcase.value === 'article') {
    payload.article_intro = form.article_intro
    payload.featured_article_ids = form.featured_article_ids.map(Number)
  } else {
    payload.intro = form.intro
    payload.featured_project_ids = form.featured_project_ids.map(Number)
  }
  try {
    const data = await api('/api/account/settings/site', {
      method: 'PUT',
      body: JSON.stringify(payload),
      busy: true,
      successMessage: showcase.value === 'article' ? 'article showcase saved' : 'project showcase saved',
    })
    baseSettings.value = { ...(data.settings || {}) }
    Object.assign(form, data.settings || {})
  } catch (caught) {
    error.value = caught.message
  }
}

onMounted(load)
</script>

<template>
<section class="account-workspace">
  <div class="page-tools"><a href="/account" @click="routeClick($event, '/account')">← account</a><a :href="archivePath" @click="routeClick($event, archivePath)">view archive</a></div>
  <header class="section-heading"><h1>{{ heading }}</h1></header>
  <FlashMessage :message="error" kind="error"/><FlashMessage :message="message"/>
  <form class="editor-panel" @submit.prevent="save">
    <template v-if="showcase === 'project'">
      <header><span>01</span><div><h2>project showcase</h2><p>Curate the optional Project-index showcase without changing Project publication or ordering.</p></div></header>
      <label>site title<input v-model="form.site_title" required></label>
      <label>project showcase introduction<textarea v-model="form.intro" rows="5" placeholder="optional"></textarea></label>
      <label>featured projects<select v-model="form.featured_project_ids" multiple size="12"><option v-for="project in projectOptions" :key="project.id" :value="project.id">{{ project.title }} · {{ projectPublicationLabel(project) }}</option></select><small>Only Project resources are available here. Only published/listed selections appear publicly.</small></label>
    </template>
    <template v-else>
      <header><span>01</span><div><h2>article showcase</h2><p>Curate writing above the Article index without changing Article publication or ordering.</p></div></header>
      <label>site title<input v-model="form.site_title" required></label>
      <label>article showcase introduction<textarea v-model="form.article_intro" rows="5" placeholder="optional"></textarea></label>
      <label>featured articles<select v-model="form.featured_article_ids" multiple size="12"><option v-for="article in articleOptions" :key="article.id" :value="article.id">{{ article.title }} · {{ projectPublicationLabel(article) }}</option></select><small>Only Article resources are available here. Only published/listed selections appear publicly.</small></label>
    </template>
    <div class="editor-actions"><button type="submit">save {{ showcase === 'article' ? 'article showcase' : 'project showcase' }}</button></div>
  </form>
</section>
</template>
