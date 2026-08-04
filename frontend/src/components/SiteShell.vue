<script setup>
import { onMounted, reactive, ref, watch } from 'vue'
import { api } from '../lib/api.js'
import { route, routeClick } from '../state/router.js'
import { session } from '../state/session.js'

const greetings = [
  "hello from flowerpress!!! (˶˃ ᵕ ˂˶) .ᐟ.ᐟ",
  "flowerpress. we press flowers.",
  "contrary to popular belief, there is no known scienti-",
  "im eat buges",
  "© 2026 flowerpress",
  "i'm in your walls.",
  "i've seen footage.",
  "(ㆆ_ㆆ)",
  "¯\\_(ツ)_/¯",
]

const hasPublishedExhibitions = ref(false)
const ownerStats = reactive({ drafts: 0, unlisted: 0, archived: 0 })
let navigationRequest = 0

async function refreshNavigation() {
  const request = ++navigationRequest
  try {
    const data = await api('/api/exhibitions')
    if (request === navigationRequest) hasPublishedExhibitions.value = Boolean(data.exhibitions?.length)
  } catch {
    if (request === navigationRequest) hasPublishedExhibitions.value = false
  }

  if (!session.authenticated) {
    ownerStats.drafts = 0
    ownerStats.unlisted = 0
    ownerStats.archived = 0
    return
  }
  try {
    const data = await api('/api/account')
    if (request !== navigationRequest) return
    ownerStats.drafts = Number(data.stats?.drafts) || 0
    ownerStats.unlisted = Number(data.stats?.unlisted) || 0
    ownerStats.archived = Number(data.stats?.archived) || 0
  } catch {
    // The utility rail remains usable without counts.
  }
}

onMounted(refreshNavigation)
watch(() => route.path, refreshNavigation)
watch(() => session.authenticated, refreshNavigation)
</script>

<template>
  <div class="site desktop-site" :class="{ 'site--owner': session.authenticated }">
    <a class="skip-link" href="#main-content">skip to main content</a>
    <header class="site-header">
      <a class="site-name" href="/projects" @click="routeClick($event, '/projects')">flowerpress</a>
      <nav class="site-nav" aria-label="Primary">
        <a href="/projects" @click="routeClick($event, '/projects')">archive</a>
        <a v-if="hasPublishedExhibitions" href="/exhibitions" @click="routeClick($event, '/exhibitions')">exhibitions</a>
        <a href="/about/" @click="routeClick($event, '/about/')">about</a>
        <a class="html-button" href="/flowers/" @click="routeClick($event, '/flowers/')">flowers</a>
      </nav>
    </header>

    <nav v-if="session.authenticated" class="owner-utility-rail" aria-label="Owner utilities">
      <div class="owner-create-links">
        <a href="/projects/new" @click="routeClick($event, '/projects/new')">+ project</a>
        <span aria-hidden="true">|</span>
        <a href="/account/exhibitions?new=1" @click="routeClick($event, '/account/exhibitions?new=1')">+ exhibition</a>
      </div>
      <div class="owner-index-links">
        <a href="/account/projects" @click="routeClick($event, '/account/projects')">projects</a>
        <a href="/account/drafts" @click="routeClick($event, '/account/drafts')">drafts [{{ ownerStats.drafts }}]</a>
        <a href="/account/unlisted" @click="routeClick($event, '/account/unlisted')">unlisted [{{ ownerStats.unlisted }}]</a>
        <a href="/account/archived" @click="routeClick($event, '/account/archived')">archived [{{ ownerStats.archived }}]</a>
        <a href="/account/exhibitions" @click="routeClick($event, '/account/exhibitions')">exhibitions</a>
        <span aria-hidden="true">/</span>
        <a class="owner-account-link" href="/account" @click="routeClick($event, '/account')">[{{ session.user?.username || 'account' }}]</a>
      </div>
    </nav>

    <main id="main-content"><slot /></main>
    <footer class="site-footer">
      <span>{{ greetings[Math.floor(Math.random() * greetings.length)] }}</span>
      <span><a v-if="!session.authenticated" href="/login" @click="routeClick($event, '/login')">login</a></span>
    </footer>
  </div>
</template>
