<script setup>
import { onMounted, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { owner, ownerProject } from '../lib/flowerpress.js'
import { DEFAULT_IMAGE_URL } from '../lib/defaults.js'
import { routeClick } from '../state/router.js'

const drafts = ref([])
const loading = ref(true)
const error = ref('')

onMounted(async () => {
  try {
    drafts.value = (await owner.list({ lifecycle: 'draft' })).filter((n) => n.kind !== 'photograph' && !n.scheduled).map(ownerProject)
  } catch (caught) {
    error.value = caught.message
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <section class="dashboard drafts-view">
    <template v-if="!loading">
      <header class="account-page-header">
        <div><h1>account / drafts</h1><p>projects not currently published.</p></div>
        <div class="page-link-group"><a href="/account" @click="routeClick($event, '/account')">dashboard</a><a href="/projects" @click="routeClick($event, '/projects')">projects</a></div>
      </header>
      <FlashMessage :message="error" kind="error" />
      <section v-if="!error && !drafts.length" class="empty-state compact-empty">
        <span class="info-icon">i</span>
        <h2>no drafts</h2>
        <a class="primary-button" href="/projects/new" @click="routeClick($event, '/projects/new')">new project</a>
      </section>
      <section v-else class="draft-list" aria-label="Draft projects">
        <article v-for="project in drafts" :key="project.id" class="draft-row">
          <img :src="project.thumbnail_url || project.image_url || DEFAULT_IMAGE_URL" alt="">
          <div><a :href="project.link_url" @click="routeClick($event, project.link_url)"><u>{{ project.title }}</u></a><small>{{ project.type }} · {{ project.date_year }}</small></div>
          <p>{{ project.description }}</p>
          <div class="draft-actions"><a :href="project.link_url" @click="routeClick($event, project.link_url)">preview</a><a :href="project.edit_url" @click="routeClick($event, project.edit_url)">edit</a></div>
        </article>
      </section>
    </template>
  </section>
</template>
