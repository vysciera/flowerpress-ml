<script setup>
import { onMounted, ref } from 'vue'
import { api } from '../lib/api.js'
import { navigate, route, routeClick } from '../state/router.js'

const error = ref('')
const id = route.path.match(/^\/project-id\/(\d+)\/?$/)?.[1] || ''

onMounted(async () => {
  try {
    const data = await api(`/api/projects/${id}`, { cache: 'no-store' })
    const hash = window.location.hash || ''
    await navigate(`${data.project.link_url}${route.search}${hash}`, { replace: true, bypassGuard: true })
  } catch (caught) {
    error.value = caught.status === 404 ? 'The referenced project no longer exists or is not public.' : caught.message
  }
})
</script>

<template>
  <section class="empty-state internal-link-resolver">
    <template v-if="error"><span class="info-icon">i</span><h1>Unresolved internal link</h1><p>{{ error }}</p><a href="/projects" @click="routeClick($event, '/projects')">open archive</a></template>
    <template v-else><span class="topology-pulse" aria-hidden="true">○</span><p>resolving internal reference…</p></template>
  </section>
</template>
