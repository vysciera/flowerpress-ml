<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { api } from '../lib/api.js'
import { alternatingSegments, composeLine, formattedTrack, normalizeLaboratory, trainLine, transmissionStyle } from '../lib/transmission.js'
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
    const data = await api('/api/listening')
    const raw = data.transmission || (data.listening ? { tracks: [data.listening], motds: [], laboratory: {} } : null)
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

function refreshShell() {
  void refreshNavigation()
  void refreshListening()
}

function handleVisibilityChange() {
  restartTimers()
}


onMounted(() => {
  refreshShell()
  window.addEventListener('listening-updated', refreshListening)
  document.addEventListener('visibilitychange', handleVisibilityChange)
})
onBeforeUnmount(() => {
  window.removeEventListener('listening-updated', refreshListening)
  document.removeEventListener('visibilitychange', handleVisibilityChange)
  clearTimers()
})
watch(() => route.path, refreshShell)
watch(() => session.authenticated, refreshNavigation)
watch(() => laboratory.value.motion, restartTimers)
</script>

<template>
  <div class="site desktop-site" :class="{ 'site--owner': session.authenticated, 'site--house': route.path === '/house' }">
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
        <a href="/account/transmissions" @click="routeClick($event, '/account/transmissions')">transmissions</a>
        <span aria-hidden="true">/</span>
        <a class="owner-account-link" href="/account" @click="routeClick($event, '/account')">[{{ session.user?.username || 'account' }}]</a>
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
