<script setup>
// Exhibitions are nodes that contain photographs and resources in a curated
// order; they are edited in the shared editor.
import { onMounted, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { owner, ownerProject } from '../lib/flowerpress.js'
import { navigate, query, routeClick } from '../state/router.js'

const exhibitions = ref([])
const loading = ref(true)
const error = ref('')

onMounted(async () => {
  if (query('new')) { await navigate('/exhibitions/new', { replace: true, bypassGuard: true }); return }
  try { exhibitions.value = (await owner.list({ kind: 'exhibition' })).map(ownerProject) }
  catch (caught) { error.value = caught.message }
  finally { loading.value = false }
})
</script>

<template>
  <section class="account-workspace exhibition-studio-page">
    <div class="page-tools"><a href="/account" @click="routeClick($event, '/account')">← account</a><a href="/exhibitions" @click="routeClick($event, '/exhibitions')">view exhibitions</a></div>
    <header class="section-heading exhibition-page-heading"><div><h1>exhibitions/</h1><p>Curated, dated arrangements of photographs and resources.</p></div><a class="button" href="/exhibitions/new" @click="routeClick($event, '/exhibitions/new')">+ exhibition</a></header>
    <FlashMessage :message="error" kind="error" />
    <p v-if="loading" class="page-loading">loading…</p>
    <ol v-else class="account-resource-list">
      <li v-for="item in exhibitions" :key="item.id">
        <img v-if="item.thumbnail_url" :src="item.thumbnail_url" alt="" loading="lazy">
        <a :href="item.edit_url" @click="routeClick($event, item.edit_url)">{{ item.title }}</a>
        <small>{{ item.lifecycle }}<template v-if="item.lifecycle === 'published' && item.visibility !== 'public'"> · {{ item.visibility }}</template><template v-if="item.working_changes"> · unpublished changes</template></small>
        <a v-if="item.lifecycle === 'published'" :href="item.link_url" @click="routeClick($event, item.link_url)">view</a>
      </li>
      <li v-if="!exhibitions.length">no exhibitions yet</li>
    </ol>
  </section>
</template>
