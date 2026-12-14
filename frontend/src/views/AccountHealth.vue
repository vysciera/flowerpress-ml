<script setup>
// Archive health and operations: integrity, media garbage, snapshots,
// export, discovery settings and the audit log.
import { computed, onMounted, reactive, ref } from 'vue'
import ArchiveOperations from '../components/ArchiveOperations.vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api, apiUpload } from '../lib/api.js'
import { owner, uploadMaterial } from '../lib/flowerpress.js'
import { humanBytes } from '../lib/format.js'
import { askConfirm } from '../state/confirm.js'
import { routeClick } from '../state/router.js'

const health = ref(null)
const backups = ref([])
const audit = ref([])
const photographs = ref([])
const site = ref({})
const discovery = reactive({ search_visibility: 'index', robots_extra: '', share_image: '', feed_mode: 'summary', show_exif: false })
const loading = ref(true)
const faviconSrc = computed(() => `/favicon.ico?v=${site.value.favicon || 'default'}`)
const working = ref('')
const error = ref('')
const message = ref('')

const problems = computed(() => {
  const h = health.value
  if (!h) return []
  const out = []
  if (h.database !== 'ok') out.push(`database: ${h.database}`)
  if (h.missing_originals.length) out.push(`${h.missing_originals.length} original(s) missing on disk`)
  if (h.stray_objects.length) out.push(`${h.stray_objects.length} stray file(s) nothing records`)
  if (h.unrendered.length) out.push(`${h.unrendered.length} material(s) with failed or pending renditions`)
  return out
})

async function load() {
  error.value = ''
  try {
    const [h, b, a, s, photos] = await Promise.all([api('/api/health/archive'), api('/api/backups'), api('/api/audit'), api('/api/settings/site'), owner.list({ kind: 'photograph' })])
    health.value = h
    backups.value = b.backups || []
    audit.value = (a.entries || []).slice(0, 100)
    site.value = s
    photographs.value = photos
    Object.assign(discovery, { search_visibility: s.search_visibility, robots_extra: s.robots_extra || '', share_image: s.share_image || '', feed_mode: s.feed_mode, show_exif: Boolean(s.show_exif) })
  } catch (caught) { error.value = caught.message }
  finally { loading.value = false }
}

async function run(label, fn) {
  working.value = label
  error.value = ''
  message.value = ''
  try { await fn(); await load() }
  catch (caught) { error.value = caught.message }
  finally { working.value = '' }
}

const backup = () => run('backup', async () => {
  const b = await api('/api/backups', { method: 'POST', busyMessage: 'making a snapshot...' })
  message.value = `snapshot ${b.name}: ${b.objects} originals, ${humanBytes(b.bytes)}`
})

async function collectGarbage() {
  const n = health.value?.unused_materials?.length || 0
  const ok = await askConfirm({ title: 'Clean up media?', message: `${n} unused material(s) and any stray files will be removed for good.`, confirmLabel: 'clean up', danger: true })
  if (!ok) return
  await run('gc', async () => {
    const r = await api('/api/health/gc', { method: 'POST' })
    message.value = `${r.removed} unused material(s) and ${r.stray_removed} stray file(s) removed`
  })
}

const saveDiscovery = () => run('discovery', async () => {
  site.value = await api('/api/settings/site', { method: 'PUT', body: JSON.stringify({ ...site.value, ...discovery }), successMessage: 'discovery settings saved' })
})

async function uploadFavicon(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  await run('favicon', async () => {
    const material = await uploadMaterial(file, apiUpload)
    site.value = await api('/api/settings/site', { method: 'PUT', body: JSON.stringify({ ...site.value, favicon: material.sha }), successMessage: 'favicon updated' })
  })
}

onMounted(load)
</script>

<template>
  <section class="account-workspace account-health-page">
    <div class="page-tools"><a href="/account" @click="routeClick($event, '/account')">← account</a><a href="/account/media" @click="routeClick($event, '/account/media')">media</a></div>
    <header class="section-heading"><h1>archive health/</h1><p>Integrity, media, snapshots and what the site tells search engines.</p></header>
    <FlashMessage :message="error" kind="error" /><FlashMessage :message="message" />
    <p v-if="loading" class="page-loading">loading…</p>
    <template v-else-if="health">
      <section class="editor-panel">
        <header><span>01</span><div><h2>integrity</h2><p>{{ problems.length ? 'needs attention' : 'everything checks out' }}</p></div></header>
        <dl class="health-facts">
          <dt>database</dt><dd>{{ health.database }} · schema {{ health.schema }}</dd>
          <dt>materials</dt><dd>{{ health.materials }} · {{ humanBytes(health.bytes) }}</dd>
          <dt>renditions queued</dt><dd>{{ health.pending_jobs }}</dd>
          <dt>unused media</dt><dd>{{ health.unused_materials.length }}</dd>
          <dt>image tools</dt><dd>Go (JPEG, PNG, GIF){{ health.tools.imagemagick ? ' + ImageMagick' : ' — install ImageMagick for WebP' }}</dd>
          <dt>audio tools</dt><dd>{{ health.tools.ffmpeg ? 'ffmpeg' : 'none — install ffmpeg for WAV/FLAC playback copies' }}</dd>
        </dl>
        <ul v-if="problems.length" class="health-problems"><li v-for="p in problems" :key="p">{{ p }}</li></ul>
        <div class="editor-actions"><button type="button" :disabled="working === 'gc'" @click="collectGarbage">clean up unused media</button></div>
      </section>

      <section class="editor-panel">
        <header><span>02</span><div><h2>snapshots and export</h2><p>Snapshots copy the database and hard-link the originals on this disk; keep an off-host copy too. The export is everything needed to rebuild the archive.</p></div></header>
        <div class="editor-actions"><button type="button" :disabled="working === 'backup'" @click="backup">make a snapshot now</button><a href="/api/export" download>download export (ZIP)</a><a href="/api/export/static" download>download static site (ZIP)</a></div>
        <small>The static site is plain HTML of what a visitor sees now: published pages and renditions, nothing private, locked or unpublished. It opens from a folder or any web server.</small>
        <ol class="health-backups"><li v-for="b in backups" :key="b.name"><code>{{ b.name }}</code> · {{ new Date(b.created_at).toLocaleString() }} · {{ b.objects }} originals</li><li v-if="!backups.length">no snapshots yet</li></ol>
        <small>To restore, stop the server and run <code>neworigami restore-backup &lt;path&gt;</code>.</small>
      </section>

      <ArchiveOperations :backups="backups" @finished="load" />

      <section class="editor-panel">
        <header><span>06</span><div><h2>discovery</h2><p>Search engines, the feed, image information and the favicon.</p></div></header>
        <form @submit.prevent="saveDiscovery">
          <label>search engines<select v-model="discovery.search_visibility"><option value="index">may index the site</option><option value="noindex">asked not to index</option></select></label>
          <label>extra robots.txt lines<textarea v-model="discovery.robots_extra" rows="3"></textarea></label>
          <label>share image<select v-model="discovery.share_image"><option value="">none</option><option v-for="p in photographs" :key="p.id" :value="p.key">{{ p.title || p.key }}</option></select></label>
          <label>feed<select v-model="discovery.feed_mode"><option value="summary">summaries</option><option value="full">full text</option></select></label>
          <label><input v-model="discovery.show_exif" type="checkbox"> show camera information in the lightbox</label>
          <div class="editor-actions"><button type="submit" :disabled="working === 'discovery'">save</button></div>
        </form>
        <label>favicon<input type="file" accept=".ico,image/png" @change="uploadFavicon"></label>
        <img :src="faviconSrc" alt="current favicon" width="32" height="32">
      </section>

      <section class="editor-panel editor-panel--wide">
        <header><span>07</span><div><h2>audit log</h2><p>The latest owner actions.</p></div></header>
        <ol class="health-audit"><li v-for="e in audit" :key="e.id"><time>{{ new Date(e.at).toLocaleString() }}</time> {{ e.action }} <small v-if="e.detail">{{ e.detail }}</small> <small v-if="e.ip">· {{ e.ip }}</small></li></ol>
      </section>
    </template>
  </section>
</template>
