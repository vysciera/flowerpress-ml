<script setup>
// The listening strip: Last.fm scrobbles published by hand, a weekly
// top-tracks showcase, and messages of the day. Visitors only ever read
// what is published here.
import { computed, onMounted, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api } from '../lib/api.js'
import { routeClick } from '../state/router.js'

const data = ref(null)
const settings = ref({ username: '', mode: 'latest', visible: false, motds: [], laboratory: {} })
const selectedKey = ref('')
const motdText = ref('')
const loading = ref(true)
const working = ref('')
const error = ref('')
const message = ref('')

const state = computed(() => data.value?.state || { recent: [], weekly: [] })
const line = (t) => (t ? `${t.track} — ${t.artist}${t.album ? ` · ${t.album}` : ''}` : '')

function apply(result) {
  data.value = result
  settings.value = { ...result.settings, motds: (result.settings.motds || []).map((m) => ({ ...m })), laboratory: result.settings.laboratory || {} }
  window.dispatchEvent(new CustomEvent('listening-updated'))
}

async function run(name, fn, success = '') {
  working.value = name
  error.value = ''
  message.value = ''
  try { apply(await fn()); if (success) message.value = success }
  catch (caught) { error.value = caught.message }
  finally { working.value = '' }
}

const save = (success = 'saved') => run('save', () => api('/api/settings/listening', { method: 'PUT', body: JSON.stringify(settings.value) }), success)
const refresh = (weekly = false) => run(weekly ? 'weekly' : 'refresh', () => api('/api/listening/refresh', { method: 'POST', body: JSON.stringify({ weekly }) }), weekly ? 'recent and weekly tracks retrieved' : 'recent tracks retrieved')
const publish = (key = '') => run('publish', () => api('/api/listening/publish', { method: 'POST', body: JSON.stringify({ key }) }), 'published')

function setMode(mode) { settings.value.mode = mode; void save(`showing ${mode === 'latest' ? 'the published track' : mode === 'weekly' ? 'the weekly showcase' : 'messages only'}`) }
function setVisible(visible) { settings.value.visible = visible; void save(visible ? 'the strip is visible' : 'the strip is hidden') }
function addMotd() {
  if (!motdText.value.trim()) return
  settings.value.motds.push({ text: motdText.value.trim(), enabled: true })
  motdText.value = ''
  void save('message added')
}
function removeMotd(index) { settings.value.motds.splice(index, 1); void save('message removed') }

onMounted(async () => {
  try { apply(await api('/api/settings/listening')) }
  catch (caught) { error.value = caught.message }
  finally { loading.value = false }
})
</script>

<template>
  <section class="account-workspace transmissions-page">
    <div class="page-tools"><a href="/account" @click="routeClick($event, '/account')">← account</a><a href="/account/scroll-laboratory" @click="routeClick($event, '/account/scroll-laboratory')">scroll laboratory →</a></div>
    <header class="section-heading"><h1>transmissions/</h1><p>What the strip above the footer says. Nothing reaches visitors until you publish it.</p></header>
    <FlashMessage :message="error" kind="error" /><FlashMessage :message="message" />
    <p v-if="loading" class="page-loading">loading…</p>
    <template v-else>
      <p v-if="!data?.configured" class="settings-note">Set <code>LASTFM_API_KEY</code> in the environment to retrieve scrobbles. Messages of the day work without it.</p>

      <section class="editor-panel">
        <header><span>01</span><div><h2>strip</h2><p>{{ settings.visible ? 'visible' : 'hidden' }} · {{ settings.mode }}</p></div></header>
        <div class="segmented" role="group" aria-label="Mode"><button v-for="m in ['latest', 'weekly', 'motd']" :key="m" type="button" :class="{ active: settings.mode === m }" @click="setMode(m)">{{ m === 'latest' ? 'published track' : m === 'weekly' ? 'weekly showcase' : 'messages only' }}</button></div>
        <div class="editor-actions"><button type="button" @click="setVisible(!settings.visible)">{{ settings.visible ? 'hide the strip' : 'show the strip' }}</button></div>
        <p v-if="state.published">published: <strong>{{ line(state.published) }}</strong> <a :href="state.published.url" target="_blank" rel="noopener noreferrer">𖧷 last.fm</a></p>
      </section>

      <section class="editor-panel">
        <header><span>02</span><div><h2>last.fm</h2><p>{{ state.checked_at ? `checked ${new Date(state.checked_at).toLocaleString()}` : 'not checked yet' }}<template v-if="state.last_error"> · {{ state.last_error }}</template></p></div></header>
        <form class="editor-actions" @submit.prevent="save('username saved')"><label>username<input v-model.trim="settings.username" maxlength="64"></label><button type="submit">save</button></form>
        <div class="editor-actions">
          <button type="button" :disabled="!!working" @click="refresh(false)">retrieve recent</button>
          <button type="button" :disabled="!!working" @click="refresh(true)">retrieve recent + weekly top</button>
          <button type="button" :disabled="!state.recent.length || !!working" @click="publish('')">publish the latest</button>
        </div>
        <ol class="transmission-recent">
          <li v-for="t in state.recent" :key="t.key"><label><input v-model="selectedKey" type="radio" :value="t.key"> {{ line(t) }}</label> <small>{{ t.now_playing ? 'now playing' : (t.played_at ? new Date(t.played_at).toLocaleString() : '') }}</small></li>
        </ol>
        <div class="editor-actions"><button type="button" :disabled="!selectedKey" @click="publish(selectedKey)">publish the selected track</button></div>
        <details v-if="state.weekly.length"><summary>weekly showcase ({{ state.weekly.length }})</summary><ol><li v-for="t in state.weekly" :key="t.key">{{ t.rank }}. {{ line(t) }}</li></ol></details>
      </section>

      <section class="editor-panel">
        <header><span>03</span><div><h2>messages of the day</h2><p>Mixed into the strip; with "messages only" they stand alone.</p></div></header>
        <ol class="transmission-motds">
          <li v-for="(m, index) in settings.motds" :key="index"><label><input v-model="m.enabled" type="checkbox" @change="save('message updated')"> {{ m.text }}</label> <button type="button" @click="removeMotd(index)">remove</button></li>
        </ol>
        <form class="editor-actions" @submit.prevent="addMotd"><input v-model="motdText" maxlength="280" placeholder="a message"><button type="submit">add</button></form>
      </section>

      <section v-if="data?.history?.length" class="editor-panel">
        <header><span>04</span><div><h2>history</h2><p>Tracks published before.</p></div></header>
        <ol><li v-for="item in data.history" :key="item.id">{{ line(item.payload) }} <small>{{ new Date(item.published_at).toLocaleString() }}</small></li></ol>
      </section>
    </template>
  </section>
</template>
