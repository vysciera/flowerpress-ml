<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { api } from '../lib/api.js'
import { alternatingSegments, composeLine, formattedTrack, normalizeLaboratory, trainLine, transmissionStyle } from '../lib/transmission.js'
import { navigate, route, routeClick } from '../state/router.js'
import { session, setUser } from '../state/session.js'
import { owner, witness } from '../lib/flowerpress.js'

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
const aboutVisibility = ref('public')
const ownerStats = ref(null)
const transmission = ref(null)
const activeIndex = ref(0)
const activeMOTDIndex = ref(0)
const segmentIndex = ref(0)
const cycleKey = ref(0)
const includeMOTD = ref(true)
let rotationTimer = 0
let segmentTimer = 0
let navigationRequest = 0
let trackBag = []
let motdBag = []

const laboratory = computed(() => normalizeLaboratory(transmission.value?.laboratory))
const activeTrack = computed(() => transmission.value?.tracks?.[activeIndex.value] || null)
const activeMOTD = computed(() => includeMOTD.value ? (transmission.value?.motds?.[activeMOTDIndex.value] || '') : '')
const segments = computed(() => alternatingSegments(activeTrack.value, activeMOTD.value, laboratory.value))
const isTrain = computed(() => laboratory.value.motion === 'train' || laboratory.value.preset === 'weekly-train')
const primaryLine = computed(() => {
  if (!activeTrack.value && transmission.value?.mode === 'motd') return activeMOTD.value
  if (isTrain.value) return trainLine(transmission.value?.tracks || [], transmission.value?.motds || [], laboratory.value)
  if (laboratory.value.motion === 'alternating') return segments.value[segmentIndex.value % Math.max(1, segments.value.length)] || ''
  if (laboratory.value.motion === 'bidirectional') return formattedTrack(activeTrack.value, laboratory.value) || activeMOTD.value
  return composeLine(activeTrack.value, activeMOTD.value, laboratory.value)
})
const secondaryLine = computed(() => {
  if (laboratory.value.motion !== 'bidirectional') return ''
  return activeMOTD.value || [activeTrack.value?.album, laboratory.value.label_text].filter(Boolean).join(` ${laboratory.value.separator} `)
})
const listeningLine = computed(() => [primaryLine.value, secondaryLine.value].filter(Boolean).join(` ${laboratory.value.separator} `))
const stripClasses = computed(() => {
  const lab = laboratory.value
  const direction = lab.direction === 'alternate' ? (cycleKey.value % 2 ? 'right' : 'left') : lab.direction
  return [
    `rules-${lab.rules}`,
    `motion-${lab.motion}`,
    `speed-${lab.speed}`,
    `direction-${direction}`,
    `hover-${lab.hover_effect}`,
    `link-${lab.link_style}`,
  ]
})
const stripStyle = computed(() => transmissionStyle(laboratory.value))
const duplicateLine = computed(() => ['continuous', 'train', 'bidirectional'].includes(laboratory.value.motion))
const articleAuthoring = computed(() => route.path === '/articles/new' || /^\/articles\/[^/]+\/edit\/?$/.test(route.path))
const articleReadingRoute = computed(() => route.path.startsWith('/articles/') && !articleAuthoring.value)
const showAboutNavigation = computed(() => session.authenticated || aboutVisibility.value === 'public')
const ownerContext = computed(() => {
  if (route.path.startsWith('/articles') || route.path === '/account/articles') return 'article'
  if (route.path.startsWith('/exhibitions') || route.path === '/account/exhibitions') return 'exhibition'
  if (route.path.startsWith('/projects') || route.path === '/account/projects') return 'project'
  return ''
})
const ownerCreate = computed(() => ownerContext.value ? ({
  project: { label: '+ project', path: '/projects/new' },
  article: { label: '+ article', path: '/articles/new' },
  exhibition: { label: '+ exhibition', path: '/account/exhibitions?new=1' },
})[ownerContext.value] : null)
const ownerShowcase = computed(() => ({
  project: { label: 'project showcase', path: '/account/site?showcase=project' },
  article: { label: 'article showcase', path: '/account/site?showcase=article' },
})[ownerContext.value] || null)
const ownerStatusLinks = computed(() => {
  if (!ownerContext.value) return []
  const stats = ownerStats.value || {}
  const prefix = ownerContext.value === 'article' ? 'article_' : ownerContext.value === 'exhibition' ? 'exhibition_' : 'project_'
  const read = (name) => Number(stats[`${prefix}${name}`] ?? 0)
  const base = ownerContext.value === 'article' ? '/account/articles' : ownerContext.value === 'exhibition' ? '/account/exhibitions' : '/account/projects'
  return [
    { label: 'drafts', count: read('drafts'), path: `${base}?lifecycle=draft&scheduled=false` },
    { label: 'archived', count: read('archived'), path: `${base}?lifecycle=archived` },
    { label: 'unlisted', count: read('unlisted'), path: `${base}?lifecycle=published&visibility=unlisted` },
    { label: 'private', count: read('private'), path: `${base}?lifecycle=published&visibility=private` },
    { label: 'scheduled', count: read('scheduled'), path: `${base}?lifecycle=draft&scheduled=true` },
  ]
})
const quickNavigateValue = computed(() => {
  if (route.path.startsWith('/articles') || route.path === '/account/articles') return '/articles'
  if (route.path.startsWith('/exhibitions') || route.path === '/account/exhibitions') return '/exhibitions'
  if (route.path === '/house') return '/house'
  return '/projects'
})
const userMenu = ref(null)
const navigateMenu = ref(null)
function closeUtilityMenus() {
  if (userMenu.value) userMenu.value.open = false
  if (navigateMenu.value) navigateMenu.value.open = false
}
function handleUtilityPointerDown(event) {
  if (userMenu.value?.open && !userMenu.value.contains(event.target)) userMenu.value.open = false
  if (navigateMenu.value?.open && !navigateMenu.value.contains(event.target)) navigateMenu.value.open = false
}

function shuffledIndexes(length, current) {
  const indexes = Array.from({ length }, (_, index) => index)
  for (let index = indexes.length - 1; index > 0; index -= 1) {
    const swap = Math.floor(Math.random() * (index + 1))
    ;[indexes[index], indexes[swap]] = [indexes[swap], indexes[index]]
  }
  if (indexes.length > 1 && indexes[0] === current) indexes.push(indexes.shift())
  return indexes
}

function nextIndex(length, current, kind) {
  if (length <= 1) return 0
  const strategy = laboratory.value.rotation_strategy
  if (strategy === 'sequence') return (current + 1) % length
  if (strategy === 'random') {
    let next = current
    while (next === current) next = Math.floor(Math.random() * length)
    return next
  }
  const bag = kind === 'track' ? trackBag : motdBag
  if (!bag.length) bag.push(...shuffledIndexes(length, current))
  const next = bag.shift()
  return Number.isInteger(next) ? next : 0
}

function advanceTransmission() {
  const tracks = transmission.value?.tracks || []
  const motds = transmission.value?.motds || []
  activeIndex.value = nextIndex(tracks.length, activeIndex.value, 'track')
  activeMOTDIndex.value = nextIndex(motds.length, activeMOTDIndex.value, 'motd')
  includeMOTD.value = Math.random() * 100 < laboratory.value.motd_chance
  segmentIndex.value = 0
  cycleKey.value += 1
}

function advanceSegment() {
  if (segments.value.length > 1) {
    segmentIndex.value = (segmentIndex.value + 1) % segments.value.length
    cycleKey.value += 1
  }
}

function clearTimers() {
  if (rotationTimer) window.clearInterval(rotationTimer)
  if (segmentTimer) window.clearInterval(segmentTimer)
  rotationTimer = 0
  segmentTimer = 0
}

function restartTimers() {
  clearTimers()
  if (!transmission.value || document.hidden) return
  const minutes = Math.max(1, Number(laboratory.value.rotation_minutes) || 60)
  rotationTimer = window.setInterval(advanceTransmission, minutes * 60 * 1000)
  if (laboratory.value.motion === 'alternating') {
    const seconds = Math.max(2, Number(laboratory.value.segment_seconds) || 8)
    segmentTimer = window.setInterval(advanceSegment, seconds * 1000)
  }
}

function resetTransmissionPosition() {
  const trackCount = transmission.value?.tracks?.length || 0
  const motdCount = transmission.value?.motds?.length || 0
  trackBag = []
  motdBag = []
  activeIndex.value = trackCount > 1 ? Math.floor(Math.random() * trackCount) : 0
  activeMOTDIndex.value = motdCount > 1 ? Math.floor(Math.random() * motdCount) : 0
  includeMOTD.value = Math.random() * 100 < laboratory.value.motd_chance
  segmentIndex.value = 0
  cycleKey.value += 1
}

async function refreshListening() {
  try {
    const data = await witness.listening()
    const raw = data.visible ? {
      mode: data.mode,
      tracks: (data.tracks || []).map((t) => ({ track_name: t.track, artist: t.artist, album: t.album || '', lastfm_url: t.url, rank: t.rank || 0 })),
      motds: data.motds || [],
      laboratory: data.laboratory || {},
      profile_url: data.profile_url || '',
    } : null
    if (!raw) {
      transmission.value = null
      clearTimers()
      return
    }
    const tracks = Array.isArray(raw.tracks) ? raw.tracks.filter(Boolean) : []
    const motds = Array.isArray(raw.motds) ? raw.motds.filter((item) => typeof item === 'string' && item.trim()) : []
    transmission.value = { ...raw, tracks, motds, laboratory: normalizeLaboratory(raw.laboratory) }
    resetTransmissionPosition()
    restartTimers()
  } catch {
    transmission.value = null
    clearTimers()
  }
}

async function refreshNavigation() {
  const request = ++navigationRequest
  const [exhibitionsResult, aboutResult] = await Promise.allSettled([witness.nodes('exhibition'), witness.about()])
  if (request !== navigationRequest) return
  hasPublishedExhibitions.value = exhibitionsResult.status === 'fulfilled' && exhibitionsResult.value.length > 0
  aboutVisibility.value = aboutResult.status === 'fulfilled' ? 'public' : 'private'
}

async function refreshOwnerStats() {
  if (!session.authenticated) {
    ownerStats.value = null
    return
  }
  try {
    const nodes = await owner.list()
    const stats = {}
    const bump = (key) => { stats[key] = (stats[key] || 0) + 1 }
    for (const n of nodes) {
      const prefix = n.kind === 'article' ? 'article_' : n.kind === 'exhibition' ? 'exhibition_' : n.kind === 'photograph' ? null : 'project_'
      if (!prefix) continue
      if (n.lifecycle === 'draft') bump(n.scheduled ? `${prefix}scheduled` : `${prefix}drafts`)
      if (n.lifecycle === 'archived') bump(`${prefix}archived`)
      if (n.lifecycle === 'published' && n.visibility !== 'public') bump(`${prefix}${n.visibility}`)
    }
    ownerStats.value = stats
  } catch {
    ownerStats.value = null
  }
}

async function logout() {
  try { await api('/api/logout', { method: 'POST' }) } catch { /* session still clears locally */ }
  setUser(null)
  await navigate('/projects', { bypassGuard: true })
}

function refreshShell() {
  void refreshNavigation()
  void refreshListening()
  void refreshOwnerStats()
}

function handleVisibilityChange() {
  restartTimers()
}


onMounted(() => {
  refreshShell()
  window.addEventListener('listening-updated', refreshListening)
  document.addEventListener('visibilitychange', handleVisibilityChange)
  document.addEventListener('pointerdown', handleUtilityPointerDown)
})
onBeforeUnmount(() => {
  window.removeEventListener('listening-updated', refreshListening)
  document.removeEventListener('visibilitychange', handleVisibilityChange)
  document.removeEventListener('pointerdown', handleUtilityPointerDown)
  clearTimers()
})
watch(() => route.path, () => { closeUtilityMenus(); refreshShell() })
watch(() => route.search, closeUtilityMenus)
watch(() => session.authenticated, () => { refreshNavigation(); refreshOwnerStats() })
watch(() => laboratory.value.motion, restartTimers)
</script>

<template>
  <div class="site desktop-site" :class="{ 'site--owner': session.authenticated, 'site--house': route.path === '/house', 'site--article-authoring': articleAuthoring, 'site--article-reading': articleReadingRoute }">
    <a class="skip-link" href="#main-content">skip to main content</a>
    <header class="site-header">
      <a class="site-name" href="/projects" @click="routeClick($event, '/projects')">flowerpress</a>
      <nav class="site-nav" aria-label="Primary">
        <a href="/projects" @click="routeClick($event, '/projects')">projects</a>
        <a href="/articles" @click="routeClick($event, '/articles')">articles</a>
        <a v-if="hasPublishedExhibitions" href="/exhibitions" @click="routeClick($event, '/exhibitions')">exhibitions</a>
        <a v-if="showAboutNavigation" href="/about/" @click="routeClick($event, '/about/')">about</a>
        <a class="html-button" href="/flowers/" @click="routeClick($event, '/flowers/')">flowers</a>
      </nav>
    </header>

    <nav v-if="session.authenticated" class="owner-utility-rail" aria-label="Owner utilities">
      <div class="owner-create-links">
        <a v-if="ownerCreate" :href="ownerCreate.path" @click="routeClick($event, ownerCreate.path)">{{ ownerCreate.label }}</a>
        <a v-if="ownerShowcase" :href="ownerShowcase.path" @click="routeClick($event, ownerShowcase.path)">{{ ownerShowcase.label }}</a>
      </div>
      <div v-if="ownerStatusLinks.length" class="owner-status-links" aria-label="Current resource status indexes">
        <a v-for="item in ownerStatusLinks" :key="item.label" :href="item.path" @click="routeClick($event, item.path)">{{ item.label }} [{{ item.count }}]</a>
      </div>
      <div v-else class="owner-status-links owner-status-links--empty" aria-hidden="true"></div>
      <div class="owner-index-links">
        <details ref="navigateMenu" class="owner-user-menu owner-navigate-menu">
          <summary>navigate</summary>
          <div class="owner-user-menu-panel owner-navigate-menu-panel">
            <a href="/projects" :class="{ active: quickNavigateValue === '/projects' }" @click="routeClick($event, '/projects')">projects</a>
            <a href="/articles" :class="{ active: quickNavigateValue === '/articles' }" @click="routeClick($event, '/articles')">articles</a>
            <a href="/exhibitions" :class="{ active: quickNavigateValue === '/exhibitions' }" @click="routeClick($event, '/exhibitions')">exhibitions</a>
            <a href="/house" :class="{ active: quickNavigateValue === '/house' }" @click="routeClick($event, '/house')">house</a>
          </div>
        </details>
        <details ref="userMenu" class="owner-user-menu">
          <summary>[{{ session.user?.username || 'account' }}]</summary>
          <div class="owner-user-menu-panel">
            <a href="/account" @click="routeClick($event, '/account')">dashboard</a>
            <a href="/account/transmissions" @click="routeClick($event, '/account/transmissions')">transmissions</a>
            <a href="/account/scroll-laboratory" @click="routeClick($event, '/account/scroll-laboratory')">scroll laboratory</a>
            <button type="button" class="link-button" @click="logout">logout</button>
          </div>
        </details>
      </div>
    </nav>

    <main id="main-content"><slot /></main>
    <section
      v-if="transmission && listeningLine"
      class="listening-strip"
      :class="stripClasses"
      :style="stripStyle"
      :aria-label="`Listening: ${listeningLine}`"
    >
      <div class="listening-strip-content">
        <template v-if="laboratory.motion === 'bidirectional'">
          <div class="listening-strip-stack">
            <div class="listening-strip-viewport listening-strip-viewport--primary">
              <div :key="`primary-${cycleKey}`" class="listening-strip-track"><span>{{ primaryLine }}</span><span aria-hidden="true">{{ primaryLine }}</span></div>
            </div>
            <div v-if="secondaryLine" class="listening-strip-viewport listening-strip-viewport--secondary">
              <div :key="`secondary-${cycleKey}`" class="listening-strip-track"><span>{{ secondaryLine }}</span><span aria-hidden="true">{{ secondaryLine }}</span></div>
            </div>
          </div>
        </template>
        <div v-else class="listening-strip-viewport">
          <div :key="cycleKey" class="listening-strip-track">
            <span>{{ primaryLine }}</span>
            <span v-if="duplicateLine" aria-hidden="true">{{ primaryLine }}</span>
          </div>
        </div>
      </div>
      <a class="listening-strip-link" :href="activeTrack?.lastfm_url || 'https://www.last.fm'" target="_blank" rel="noopener noreferrer" :aria-label="activeTrack ? `Open ${formattedTrack(activeTrack, laboratory)} on Last.fm` : 'Open Last.fm'">
        <b v-if="laboratory.link_style !== 'label'" aria-hidden="true">𖧷</b><small v-if="laboratory.link_style !== 'flower'">last.fm</small>
      </a>
    </section>
    <footer class="site-footer" :class="{ 'site-footer--after-listening': transmission }">
      <span>{{ greetings[Math.floor(Math.random() * greetings.length)] }}</span>
      <span><a v-if="!session.authenticated" href="/login" @click="routeClick($event, '/login')">login</a></span>
    </footer>
  </div>
</template>
