<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api } from '../lib/api.js'
import { owner, ownerProject } from '../lib/flowerpress.js'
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

// One featured list holds both kinds; each showcase edits its own half.
async function load() {
  error.value = ''
  try {
    const [site, nodes] = await Promise.all([api('/api/settings/site'), owner.list()])
    baseSettings.value = site
    projects.value = nodes.filter((n) => n.kind !== 'photograph' && n.kind !== 'exhibition').map(ownerProject)
    const byKey = new Map(projects.value.map((p) => [p.key, p]))
    const featured = (site.featured || []).map((key) => byKey.get(key)).filter(Boolean)
    Object.assign(form, {
      site_title: site.title, intro: site.intro || '', article_intro: site.article_intro || '', project_index_layout: site.project_layout || 'classic',
      featured_project_ids: featured.filter((p) => p.type !== 'Article').map((p) => p.key),
      featured_article_ids: featured.filter((p) => p.type === 'Article').map((p) => p.key),
    })
  } catch (caught) {
    error.value = caught.message
  }
}

async function save() {
  error.value = ''
  message.value = ''
  const payload = { ...baseSettings.value, title: form.site_title, intro: form.intro, article_intro: form.article_intro,
    featured: [...form.featured_project_ids, ...form.featured_article_ids] }
  try {
    baseSettings.value = await api('/api/settings/site', { method: 'PUT', body: JSON.stringify(payload), busy: true,
      successMessage: showcase.value === 'article' ? 'article showcase saved' : 'project showcase saved' })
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
      <label>featured projects<select v-model="form.featured_project_ids" multiple size="12"><option v-for="project in projectOptions" :key="project.key" :value="project.key">{{ project.title }} · {{ projectPublicationLabel(project) }}</option></select><small>Only Project resources are available here. Only published/listed selections appear publicly.</small></label>
    </template>
    <template v-else>
      <header><span>01</span><div><h2>article showcase</h2><p>Curate writing above the Article index without changing Article publication or ordering.</p></div></header>
      <label>site title<input v-model="form.site_title" required></label>
      <label>article showcase introduction<textarea v-model="form.article_intro" rows="5" placeholder="optional"></textarea></label>
      <label>featured articles<select v-model="form.featured_article_ids" multiple size="12"><option v-for="article in articleOptions" :key="article.key" :value="article.key">{{ article.title }} · {{ projectPublicationLabel(article) }}</option></select><small>Only Article resources are available here. Only published/listed selections appear publicly.</small></label>
    </template>
    <div class="editor-actions"><button type="submit">save {{ showcase === 'article' ? 'article showcase' : 'project showcase' }}</button></div>
  </form>
</section>
</template>
