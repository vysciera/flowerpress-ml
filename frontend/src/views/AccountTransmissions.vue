<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api } from '../lib/api.js'
import { DEFAULT_IMAGE_URL } from '../lib/defaults.js'
import { normalizeLaboratory } from '../lib/transmission.js'
import { askConfirm } from '../state/confirm.js'
import { routeClick } from '../state/router.js'

const workspace = ref(null)
const recent = ref([])
const recentExpanded = ref(true)
const weeklyPreview = ref([])
const diagnostics = ref(null)
const motdText = ref('')
const selectedKey = ref('')
const form = reactive({ username: '' })
const loading = ref(true)
const working = ref('')
const error = ref('')
const message = ref('')

function normalizeState(value = {}) {
  const source = value && typeof value === 'object' ? value : {}
  return {
    ...source,
    settings: source.settings && typeof source.settings === 'object' ? source.settings : {},
    history: Array.isArray(source.history) ? source.history : [],
    weekly: Array.isArray(source.weekly) ? source.weekly : [],
    motds: Array.isArray(source.motds) ? source.motds : [],
    published: source.published ?? null,
    mode: typeof source.mode === 'string' && source.mode ? source.mode : 'hidden',
    visible: Boolean(source.visible),
    laboratory: normalizeLaboratory(source.laboratory),
  }
}

function applyState(value) {
  if (!workspace.value) workspace.value = {}
  workspace.value.state = normalizeState(value)
}

const state = computed(() => normalizeState(workspace.value?.state))
const publicLine = computed(() => trackLine(state.value.published))

function trackLine(track) {
  if (!track) return ''
  return [track.track_name, track.artist ? `— ${track.artist}` : '', track.album ? `· ${track.album}` : ''].filter(Boolean).join(' ')
}

function dateLabel(value) {
  if (!value) return '—'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '—' : date.toLocaleString()
}

function announceUpdate() {
  window.dispatchEvent(new Event('listening-updated'))
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const result = await api('/api/account/listening')
    workspace.value = { ...result, state: normalizeState(result?.state) }
    form.username = workspace.value.state.settings.username || ''
    if (workspace.value.api_configured && form.username.trim()) {
      try {
        const recentResult = await api('/api/account/listening/refresh', { method: 'POST' })
        recent.value = Array.isArray(recentResult.tracks) ? recentResult.tracks : []
        selectedKey.value = recent.value[0]?.key || ''
        if (recentResult.checked_at) workspace.value.state.settings.last_checked_at = recentResult.checked_at
      } catch {
        recent.value = []
        selectedKey.value = ''
      }
    }
  } catch (caught) {
    error.value = caught.message
  } finally {
    loading.value = false
  }
}

async function run(name, action) {
  working.value = name
  error.value = ''
  message.value = ''
  try {
    await action()
  } catch (caught) {
    error.value = caught.message
  } finally {
    working.value = ''
  }
}

async function saveUsername() {
  await run('settings', async () => {
    const result = await api('/api/account/listening/settings', {
      method: 'PUT', body: JSON.stringify({ username: form.username }),
    })
    workspace.value.state.settings = result.settings
    recent.value = []
    selectedKey.value = ''
    message.value = result.message
  })
}

async function refreshRecent() {
  await run('refresh', async () => {
    const result = await api('/api/account/listening/refresh', { method: 'POST' })
    recent.value = Array.isArray(result.tracks) ? result.tracks : []
    recentExpanded.value = true
    selectedKey.value = recent.value[0]?.key || ''
    workspace.value.state.settings.last_checked_at = result.checked_at
    workspace.value.state.settings.last_error = ''
    message.value = result.message
  })
}

async function publishLatest() {
  await run('publish-latest', async () => {
    const result = await api('/api/account/listening/publish-latest', { method: 'POST' })
    message.value = result.message
    announceUpdate()
    await load()
  })
}

async function publishSelected() {
  if (!selectedKey.value) return
  await run('publish-selected', async () => {
    const result = await api('/api/account/listening/publish', {
      method: 'POST', body: JSON.stringify({ key: selectedKey.value }),
    })
    message.value = result.message
    announceUpdate()
    await load()
  })
}

async function setVisibility(visible) {
  await run('visibility', async () => {
    const result = await api('/api/account/listening/visibility', {
      method: 'PUT', body: JSON.stringify({ visible }),
    })
    applyState(result.state)
    message.value = result.message
    announceUpdate()
  })
}

async function clearPublished() {
  const confirmed = await askConfirm({
    title: 'Clear public listening song?',
    message: 'The strip will disappear. Publication history remains available for republishing.',
    confirmLabel: 'clear public song', danger: true,
  })
  if (!confirmed) return
  await run('clear', async () => {
    const result = await api('/api/account/listening', { method: 'DELETE' })
    message.value = result.message
    announceUpdate()
    await load()
  })
}

async function republish(item) {
  await run(`republish-${item.id}`, async () => {
    const result = await api(`/api/account/listening/history/${item.id}/publish`, { method: 'POST' })
    message.value = result.message
    announceUpdate()
    await load()
  })
}

async function deleteHistory(item) {
  const confirmed = await askConfirm({
    title: 'Delete listening history entry?',
    message: trackLine(item), confirmLabel: 'delete entry', danger: true,
  })
  if (!confirmed) return
  await run(`delete-${item.id}`, async () => {
    const result = await api(`/api/account/listening/history/${item.id}`, { method: 'DELETE' })
    message.value = result.message
    workspace.value.state.history = state.value.history.filter((entry) => entry.id !== item.id)
  })
}

async function runDiagnostics() { await run('diagnostics', async () => { diagnostics.value = (await api('/api/account/transmissions/diagnostics', { method: 'POST' })).diagnostics }) }
async function previewWeekly() { await run('weekly-preview', async () => { const r = await api('/api/account/transmissions/weekly/preview', { method: 'POST' }); weeklyPreview.value = r.tracks || []; message.value = `Retrieved ${weeklyPreview.value.length} weekly tracks.` }) }
async function replaceWeekly() { await run('weekly-replace', async () => { const r = await api('/api/account/transmissions/weekly/replace', { method: 'POST' }); applyState(r.state); weeklyPreview.value = []; message.value = r.message; announceUpdate() }) }
async function clearWeekly() { await run('weekly-clear', async () => { const r = await api('/api/account/transmissions/weekly', { method: 'DELETE' }); message.value = r.message; await load(); announceUpdate() }) }
async function setMode(mode) { await run('mode', async () => { const r = await api('/api/account/transmissions/mode', { method: 'PUT', body: JSON.stringify({ mode }) }); applyState(r.state); message.value = r.message; announceUpdate() }) }
async function addMotd() { if (!motdText.value.trim()) return; await run('motd-add', async () => { const r = await api('/api/account/transmissions/motds', { method: 'POST', body: JSON.stringify({ text: motdText.value }) }); workspace.value.state.motds = [...state.value.motds, r.motd]; motdText.value = ''; message.value = r.message; announceUpdate() }) }
async function saveMotd(item) { await run(`motd-${item.id}`, async () => { await api(`/api/account/transmissions/motds/${item.id}`, { method: 'PUT', body: JSON.stringify({ text: item.text, enabled: item.enabled }) }); announceUpdate() }) }
async function deleteMotd(item) { await run(`motd-delete-${item.id}`, async () => { await api(`/api/account/transmissions/motds/${item.id}`, { method: 'DELETE' }); workspace.value.state.motds = state.value.motds.filter((entry) => entry.id !== item.id); announceUpdate() }) }
async function clearMotds() { await run('motd-clear', async () => { await api('/api/account/transmissions/motds', { method: 'DELETE' }); workspace.value.state.motds = []; announceUpdate() }) }

onMounted(load)
</script>

<template>
  <section class="account-workspace listening-workspace">
    <div class="page-tools">
      <a href="/account" @click="routeClick($event, '/account')">← account</a>
    </div>
    <header class="section-heading">
      <h1>transmissions/</h1>
      <p>Last.fm diagnostics, weekly showcases, MOTDs, recent scrobbles, and public transmission modes.</p>
    </header>
    <FlashMessage :message="error" kind="error" />
    <FlashMessage :message="message" />

    <div v-if="workspace && !loading" class="listening-dashboard-grid">
      <section class="editor-panel listening-source-panel">
        <header><span>01</span><div><h2>source</h2><p>The API key stays on the server. Only the Last.fm username is stored here.</p></div></header>
        <dl class="listening-status-list">
          <div><dt>service</dt><dd>last.fm</dd></div>
          <div><dt>API key</dt><dd>{{ workspace.api_configured ? 'configured' : 'missing' }}</dd></div>
          <div><dt>last checked</dt><dd>{{ dateLabel(state.settings.last_checked_at) }}</dd></div>
          <div><dt>last result</dt><dd>{{ state.settings.last_error || 'no recorded error' }}</dd></div>
        </dl>
        <form class="listening-source-form" @submit.prevent="saveUsername">
          <label>Last.fm username<input v-model="form.username" autocomplete="off" placeholder="username"></label>
          <div class="editor-actions">
            <button type="submit" :disabled="Boolean(working)">save username</button>
            <button type="button" :disabled="Boolean(working) || !workspace.api_configured || !form.username.trim()" @click="refreshRecent">check and retrieve scrobbles</button>
          </div>
        </form>
        <p v-if="!workspace.api_configured" class="form-hint">Set <code>LASTFM_API_KEY</code> in the server environment, then restart the application.</p>
      </section>

      <section class="editor-panel listening-public-panel">
        <header><span>02</span><div><h2>public strip</h2><p>A stored transmission snapshot; visitor requests never contact Last.fm.</p></div></header>
        <div v-if="state.published" class="listening-admin-preview" :class="{ hidden: !state.visible }">
          <div class="listening-preview-marquee"><span>{{ publicLine }}</span></div>
          <a :href="state.published.lastfm_url" target="_blank" rel="noopener noreferrer" :aria-label="`Open ${publicLine} on Last.fm`"><b>𖧷</b><small>last.fm</small></a>
        </div>
        <p v-else-if="state.mode === 'weekly' && state.weekly.length" class="dashboard-empty">The weekly showcase is active with {{ state.weekly.length }} tracks.</p>
        <p v-else-if="state.mode === 'motd'" class="dashboard-empty">MOTD-only transmission is active.</p>
        <p v-else class="dashboard-empty">No recent scrobble has been published.</p>
        <dl v-if="state.published" class="listening-status-list listening-public-meta">
          <div><dt>visibility</dt><dd>{{ state.visible ? 'shown' : 'hidden' }}</dd></div>
          <div><dt>published</dt><dd>{{ dateLabel(state.published.published_at) }}</dd></div>
          <div><dt>source play</dt><dd>{{ dateLabel(state.published.played_at) }}</dd></div>
        </dl>
        <div class="listening-public-actions">
          <button type="button" :disabled="Boolean(working) || !workspace.api_configured || !state.settings.username" @click="publishLatest">publish newest scrobble</button>
          <button v-if="state.visible" type="button" :disabled="Boolean(working)" @click="setVisibility(false)">hide strip</button>
          <button v-if="!state.visible && (state.published || state.weekly.length || state.motds.some((item) => item.enabled))" type="button" :disabled="Boolean(working)" @click="setVisibility(true)">show strip</button>
          <button v-if="state.published" type="button" class="danger-action" :disabled="Boolean(working)" @click="clearPublished">clear public song</button>
        </div>
      </section>

      <section class="editor-panel">
        <header><span>03</span><div><h2>operational diagnostics</h2><p>Test the complete Last.fm request path and stored public state.</p></div></header>
        <button type="button" :disabled="Boolean(working)" @click="runDiagnostics">run diagnostic</button>
        <dl v-if="diagnostics" class="listening-status-list"><div v-for="(value,key) in diagnostics" :key="key"><dt>{{ key.replaceAll('_',' ') }}</dt><dd>{{ value }}</dd></div></dl>
      </section>

      <section class="editor-panel">
        <header><span>04</span><div><h2>public mode</h2><p>Only one listening source is public at a time.</p></div></header>
        <div class="editor-actions"><button type="button" @click="setMode('recent')">recent scrobble</button><button type="button" @click="setMode('weekly')">weekly showcase</button><button type="button" :disabled="!state.motds.some((item) => item.enabled)" @click="setMode('motd')">MOTD only</button><button type="button" @click="setMode('hidden')">hidden</button></div>
        <p>current: <strong>{{ state.mode }}</strong></p>
      </section>

      <section class="editor-panel editor-panel--wide">
        <header><span>05</span><div><h2>weekly showcase</h2><p>Retrieve the rolling seven-day top 17 and atomically replace the saved showcase. No previous weekly sets are retained.</p></div></header>
        <div class="editor-actions"><button type="button" :disabled="Boolean(working) || !workspace.api_configured || !state.settings.username" @click="previewWeekly">retrieve latest top 17</button><button type="button" :disabled="Boolean(working) || !weeklyPreview.length" @click="replaceWeekly">replace showcase</button><button type="button" :disabled="Boolean(working) || !state.weekly.length" @click="clearWeekly">clear showcase</button></div>
        <ol v-if="weeklyPreview.length" class="listening-recent-list"><li v-for="track in weeklyPreview" :key="track.key"><span>{{ track.rank }} / {{ trackLine(track) }}</span><small>{{ track.play_count }} plays</small></li></ol>
        <ol v-else-if="state.weekly.length" class="listening-recent-list"><li v-for="track in state.weekly" :key="track.key"><span>{{ track.rank }} / {{ trackLine(track) }}</span><small v-if="track.play_count">{{ track.play_count }} plays</small></li></ol>
        <p v-else class="dashboard-empty">No weekly showcase has been saved.</p>
      </section>

      <section class="editor-panel editor-panel--wide">
        <header><span>06</span><div><h2>MOTD</h2><p>Random messages can accompany tracks, separated by 𖧷.</p></div></header>
        <form class="listening-source-form" @submit.prevent="addMotd"><label>new message<input v-model="motdText" maxlength="160" placeholder="a small sign of life"></label><button type="submit">add MOTD</button></form>
        <div v-for="item in state.motds" :key="item.id" class="motd-editor-row"><input v-model="item.text" maxlength="160"><label><input v-model="item.enabled" type="checkbox"> enabled</label><button type="button" @click="saveMotd(item)">save</button><button type="button" @click="deleteMotd(item)">delete</button></div>
        <button v-if="state.motds.length" type="button" @click="clearMotds">clear all MOTDs</button>
        <p v-else class="dashboard-empty">No MOTDs have been added.</p>
      </section>

      <section class="editor-panel listening-recent-panel editor-panel--wide">
        <header>
          <span>07</span>
          <div><h2>recent scrobbles</h2><p>Refresh deliberately, then publish any one of the returned tracks.</p></div>
          <div class="panel-header-actions">
            <button v-if="recent.length" type="button" :aria-expanded="recentExpanded" aria-controls="recent-scrobbles-results" @click="recentExpanded = !recentExpanded">{{ recentExpanded ? 'collapse' : `expand [${recent.length}]` }}</button>
            <button type="button" :disabled="Boolean(working) || !workspace.api_configured || !state.settings.username" @click="refreshRecent">refresh</button>
          </div>
        </header>
        <div id="recent-scrobbles-results" v-show="recentExpanded || !recent.length">
          <div v-if="recent.length" class="listening-track-list">
            <label v-for="track in recent" :key="track.key" :class="{ selected: selectedKey === track.key }">
              <input v-model="selectedKey" type="radio" name="recent-track" :value="track.key">
              <span><strong>{{ track.track_name }}</strong><span>{{ track.artist }}<template v-if="track.album"> · {{ track.album }}</template></span></span>
              <i>{{ track.now_playing ? 'now playing' : dateLabel(track.played_at) }}</i>
              <a :href="track.lastfm_url" target="_blank" rel="noopener noreferrer" @click.stop>𖧷</a>
            </label>
          </div>
          <div v-else class="transmission-empty-image"><img :src="DEFAULT_IMAGE_URL" alt=""><p>Recent scrobbles are not available.</p></div>
          <div v-if="recent.length" class="editor-actions"><button type="button" :disabled="Boolean(working) || !selectedKey" @click="publishSelected">publish selected scrobble</button></div>
        </div>
      </section>

      <section class="editor-panel listening-history-panel editor-panel--wide">
        <header><span>08</span><div><h2>publication history</h2><p>The fifty most recent owner-approved snapshots, independent of the Last.fm feed.</p></div><em>{{ state.history.length }}</em></header>
        <div v-if="state.history.length" class="listening-history-list">
          <article v-for="item in state.history" :key="item.id">
            <span class="listening-history-id">{{ String(item.id).padStart(2, '0') }}</span>
            <div><strong>{{ trackLine(item) }}</strong><small>{{ dateLabel(item.published_at) }}</small></div>
            <div><button type="button" :disabled="Boolean(working)" @click="republish(item)">republish</button><button type="button" class="link-button danger" :disabled="Boolean(working)" @click="deleteHistory(item)">delete</button></div>
          </article>
        </div>
        <p v-else class="dashboard-empty">No listening publications have been recorded.</p>
      </section>
    </div>
  </section>
</template>
