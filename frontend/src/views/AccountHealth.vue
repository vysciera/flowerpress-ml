<script setup>
import { nextTick, onMounted, reactive, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api, apiUpload } from '../lib/api.js'
import { askConfirm } from '../state/confirm.js'
import { showNotice } from '../state/notice.js'
import { routeClick } from '../state/router.js'

const loading = ref(true)
const repairing = ref(false)
const rehearsing = ref(false)
const rehearsal = ref(null)
const health = ref(null)
const deployment = ref(null)
const readiness = ref(null)
const databaseStatus = ref(null)
const databaseWorking = ref(false)
const mediaGC = ref(null)
const mediaGCWorking = ref(false)
const audit = ref([])
const error = ref('')
const message = ref('')
const localBackup = ref({ exists: false })
const backupWorking = ref(false)
const restoring = ref(false)
const restoreProgress = ref(0)
const archivePromptOpen = ref(false)
const archivePromptName = ref('')
const archivePromptInput = ref(null)
const siteSettingsBase = ref({})
const discoveryForm = reactive({
  site_title: 'new origami.',
  site_description: '',
  search_visibility: 'public',
  robots_extra: '',
  default_share_image_url: '',
  feed_mode: 'enabled',
})
const discoveryDiagnostics = ref(null)
const discoveryAvailable = ref(true)
const faviconFile = ref(null)
const faviconVersion = ref(Date.now())
function applyDiscoverySettings(settings = {}) {
  discoveryForm.site_title = settings.site_title || 'new origami.'
  discoveryForm.site_description = settings.site_description || ''
  discoveryForm.search_visibility = settings.search_visibility || 'public'
  discoveryForm.robots_extra = settings.robots_extra || ''
  discoveryForm.default_share_image_url = settings.default_share_image_url || ''
  discoveryForm.feed_mode = settings.feed_mode || 'enabled'
}
async function load() {
  loading.value = true
  error.value = ''
  const failures = []
  const tasks = [
    ['health', '/api/account/health', (data) => { health.value = data }],
    ['deployment', '/api/account/deployment', (data) => { deployment.value = data.deployment; readiness.value = data.readiness; rehearsal.value = data.rehearsal?.status ? data.rehearsal : null }],
    ['audit', '/api/account/audit?limit=150', (data) => { audit.value = data.audit || [] }],
    ['backup', '/api/account/local-backup', (data) => { localBackup.value = data.backup || { exists: false } }],
    ['database', '/api/account/database-status', (data) => { databaseStatus.value = data.database || null }],
    ['media garbage', '/api/account/media-gc', (data) => { mediaGC.value = data.media_gc || null }],
    ['site settings', '/api/account/settings/site', (data) => { siteSettingsBase.value = { ...(data.settings || {}) }; applyDiscoverySettings(data.settings || {}) }],
  ]
  await Promise.all(tasks.map(async ([label, endpoint, apply]) => {
    try { apply(await api(endpoint)) }
    catch (caught) { failures.push(`${label}: ${caught.message}`) }
  }))
  try {
    discoveryDiagnostics.value = await api('/api/account/discovery-diagnostics')
    discoveryAvailable.value = true
  } catch (caught) {
    discoveryDiagnostics.value = null
    discoveryAvailable.value = false
    failures.push(caught.status === 404
      ? 'site discovery backend routes are unavailable. restart or rebuild the Flowerpress backend from this archive.'
      : `site discovery: ${caught.message}`)
  }
  error.value = failures.join(' · ')
  loading.value = false
}

async function repair() {
  if (!await askConfirm({ title: 'Repair archive?', message: 'Responsive derivatives and technical image metadata will be regenerated. Originals are not rewritten.', confirmLabel: 'run repair' })) return
  repairing.value = true; error.value = ''; message.value = ''
  try { const data = await api('/api/account/health/repair', { method: 'POST' }); health.value = data; message.value = `${data.repaired} media records repaired; ${data.failed} failed.`; await load() }
  catch (caught) { error.value = caught.message }
  finally { repairing.value = false }
}
async function rehearse() { rehearsing.value = true; error.value=''; message.value=''; try { const data=await api('/api/account/restore-rehearsal',{method:'POST'}); rehearsal.value=data.rehearsal; message.value=`Restore rehearsal: ${data.rehearsal.status}.` } catch(caught){ error.value=caught.message } finally { rehearsing.value=false } }

async function saveDiscoverySettings() {
  error.value = ''; message.value = ''
  if (!discoveryAvailable.value) {
    error.value = 'site discovery cannot be saved until the Flowerpress backend is restarted or rebuilt from this archive.'
    showNotice(error.value, 'error')
    return
  }
  try {
    const data = await api('/api/account/settings/site', {
      method: 'PUT',
      body: JSON.stringify({ ...siteSettingsBase.value, ...discoveryForm }),
      busy: true,
      successMessage: 'setting saved',
    })
    siteSettingsBase.value = { ...(data.settings || {}) }
    applyDiscoverySettings(data.settings || {})
    discoveryDiagnostics.value = await api('/api/account/discovery-diagnostics')
  } catch (caught) { error.value = caught.message }
}
function chooseFavicon(event) { faviconFile.value = event.target.files?.[0] || null }
async function uploadFavicon() {
  if (!faviconFile.value) return
  error.value = ''; message.value = ''
  try {
    const body = new FormData(); body.append('favicon', faviconFile.value)
    await apiUpload('/api/account/favicon', { method: 'POST', body, busyMessage: 'updating favicon...', successMessage: 'favicon updated' })
    faviconVersion.value = Date.now(); faviconFile.value = null
  } catch (caught) { error.value = caught.message }
}


async function runDatabaseMaintenance(operation) {
  if (operation === 'vacuum' && !await askConfirm({ title: 'Vacuum database?', message: 'VACUUM rewrites the SQLite database file and can take time on a large archive. A WAL checkpoint runs first.', confirmLabel: 'vacuum database' })) return
  databaseWorking.value = true; error.value = ''; message.value = ''
  try {
    const result = await api('/api/account/database-maintenance', { method: 'POST', body: JSON.stringify({ operation }), busy: true, successMessage: 'database maintenance complete' })
    databaseStatus.value = result.database || result.maintenance?.status || databaseStatus.value
    message.value = `${operation} complete.`
  } catch (caught) { error.value = caught.message }
  finally { databaseWorking.value = false }
}

async function cleanMediaGarbage(kind) {
  const unused = kind === 'unused' || kind === 'all'
  const untracked = kind === 'untracked' || kind === 'all'
  const counts = `${unused ? mediaGC.value?.unused_assets?.length || 0 : 0} unused media record(s) and ${untracked ? mediaGC.value?.untracked_files?.length || 0 : 0} untracked file(s)`
  if (!await askConfirm({ title: 'Clean orphan media?', message: `Flowerpress will quarantine and remove ${counts}. Recently created untracked files are protected automatically.`, confirmLabel: 'clean media', danger: true })) return
  mediaGCWorking.value = true; error.value = ''; message.value = ''
  try {
    const result = await api('/api/account/media-gc', { method: 'POST', body: JSON.stringify({ unused_assets: unused, untracked_files: untracked }), busy: true, successMessage: 'media cleanup complete' })
    mediaGC.value = result.media_gc || mediaGC.value
    message.value = result.message || 'Media cleanup complete.'
  } catch (caught) { error.value = caught.message }
  finally { mediaGCWorking.value = false }
}

function humanBytes(value) {
  const size = Number(value) || 0
  if (!size) return '0 B'
  if (size >= 1024 ** 3) return `${(size / (1024 ** 3)).toFixed(1)} GB`
  if (size >= 1024 ** 2) return `${(size / (1024 ** 2)).toFixed(1)} MB`
  if (size >= 1024) return `${(size / 1024).toFixed(1)} KB`
  return `${size} B`
}
function displayDeploymentValue(key, value) {
  return key.endsWith('_bytes') ? humanBytes(value) : value
}
function detail(entry) { return entry.details ? Object.entries(entry.details).map(([key, value]) => `${key}: ${Array.isArray(value) ? value.join(', ') : value}`).join(' · ') : '' }

function padArchivePart(value) { return String(value).padStart(2, '0') }
function defaultArchiveFilename(date = new Date()) {
  const time = [date.getHours(), date.getMinutes(), date.getSeconds()].map(padArchivePart).join('-')
  const day = [date.getDate(), date.getMonth() + 1, date.getFullYear()].map(padArchivePart).join('')
  return `flowerpress-${time}-${day}`
}
async function openArchivePrompt() { archivePromptName.value = ''; archivePromptOpen.value = true; await nextTick(); archivePromptInput.value?.focus() }
function closeArchivePrompt() { archivePromptOpen.value = false; archivePromptName.value = '' }
function downloadSiteArchive() {
  const filename = archivePromptName.value.trim() || defaultArchiveFilename()
  const link = document.createElement('a')
  link.href = `/api/account/export?filename=${encodeURIComponent(filename)}`
  link.download = `${filename.replace(/\.zip$/i, '')}.zip`
  document.body.appendChild(link); link.click(); link.remove(); closeArchivePrompt()
}
async function createLocalBackup() {
  backupWorking.value = true; error.value = ''; message.value = ''
  try { const result = await api('/api/account/local-backup', { method: 'POST' }); localBackup.value = result.backup; message.value = result.message || 'Local backup created.' }
  catch (caught) { error.value = caught.message } finally { backupWorking.value = false }
}
async function restoreLocalBackup() {
  if (!localBackup.value?.exists) return
  if (!await askConfirm({ title: 'Restore local backup?', message: 'The current site content will be replaced by the saved local backup, then verified and repaired.', confirmLabel: 'restore local backup', danger: true })) return
  backupWorking.value = true; error.value = ''; message.value = ''
  try { const result = await api('/api/account/local-backup/restore', { method: 'POST' }); message.value = result.message || 'Local backup restored, verified, and repaired.'; await load() }
  catch (caught) { error.value = caught.message } finally { backupWorking.value = false }
}
async function restoreArchive(event) {
  const file = event.target.files?.[0]; event.target.value = ''; if (!file) return
  if (!await askConfirm({ title: 'Restore site archive?', message: 'Current projects, About content, revisions, and media records will be replaced by the archive. Account credentials are not changed.', confirmLabel: 'restore archive', danger: true })) return
  const body = new FormData(); body.append('archive', file); restoring.value = true; restoreProgress.value = 0; error.value = ''
  try { const result = await apiUpload('/api/account/restore', { body, onProgress: (value) => { restoreProgress.value = value } }); message.value = result.message || 'Site archive restored, verified, and repaired.'; await load() }
  catch (caught) { error.value = caught.message } finally { restoring.value = false }
}
onMounted(load)
</script>
<template>
  <section class="account-workspace health-workspace">
    <div class="page-tools"><a href="/account" @click="routeClick($event, '/account')">← account</a></div>
    <header class="section-heading"><h1>archive operations/</h1><div class="editor-actions"><button type="button" :disabled="rehearsing" @click="rehearse">{{ rehearsing ? 'verifying...' : 'verify restore' }}</button><button type="button" :disabled="repairing" @click="repair">{{ repairing ? 'repairing...' : 'repair archive' }}</button></div></header>
    <template v-if="!loading">
      <FlashMessage :message="error" kind="error"/><FlashMessage :message="message"/>
      <section class="editor-panel archive-operations-backup"><header><span>01</span><div><h2>backups</h2><p>One local, server-side recovery point for this installation.</p></div></header><dl class="backup-summary"><div><dt>status</dt><dd>{{ localBackup.exists ? 'available' : 'not created' }}</dd></div><div><dt>last updated</dt><dd>{{ localBackup.exists ? new Date(localBackup.updated_at).toLocaleString() : '—' }}</dd></div><div><dt>size</dt><dd>{{ localBackup.exists ? humanBytes(localBackup.size_bytes) : '—' }}</dd></div></dl><div class="backup-actions"><button type="button" :disabled="backupWorking" @click="createLocalBackup">{{ localBackup.exists ? 'update local backup' : 'create local backup' }}</button><button type="button" :disabled="backupWorking || !localBackup.exists" @click="restoreLocalBackup">restore local backup</button></div></section>
      <section class="editor-panel archive-operations-portability"><header><span>02</span><div><h2>export / restore</h2><p>Portable archive, static site, manifest, and restoration tools.</p></div></header><div class="portability-actions"><button type="button" class="html-button" @click="openArchivePrompt">download site archive</button><a class="html-button" href="/api/account/static-export">download static site</a><a class="html-button" href="/api/account/manifest">download archive manifest</a><label class="html-button">restore site archive<input class="visually-hidden" type="file" accept="application/zip,.zip" :disabled="restoring" @change="restoreArchive"></label></div><progress v-if="restoring" max="100" :value="restoreProgress"></progress><small>Garden seasons are browser-local and are exported from the flowers view.</small></section>
      <form class="site-discovery-form archive-discovery-form" @submit.prevent="saveDiscoverySettings">
        <p v-if="!discoveryAvailable" class="field-error discovery-version-skew">The running backend does not expose this build's discovery routes. Restart/rebuild the backend before changing these settings.</p>
        <fieldset class="site-discovery-fieldset" :disabled="!discoveryAvailable">
        <section class="editor-panel site-settings-panel">
          <header><span>03</span><div><h2>site identity / sharing</h2><p>Root-site (<code>/</code>) identity and fallback metadata used when a resource does not provide an override. About has its own visibility and derives its description from About content.</p></div></header>
          <div class="editor-panel-body form-grid">
            <label>site title<input v-model="discoveryForm.site_title" required maxlength="180"></label>
            <label>default share image URL<input v-model="discoveryForm.default_share_image_url" placeholder="/uploads/... or https://..."><small>Falls back to favicon.ico when blank.</small></label>
            <label class="span-two">root site description<textarea v-model="discoveryForm.site_description" rows="4" maxlength="1000" placeholder="Search and sharing description for / and fallback metadata"></textarea><small>Applied directly to <code>/</code>; resources may provide their own discovery metadata.</small></label>
            <div class="span-two site-favicon-control">
              <img :src="`/favicon.ico?v=${faviconVersion}`" alt="Current favicon">
              <label>favicon.ico<input type="file" accept=".ico,image/x-icon,image/vnd.microsoft.icon" @change="chooseFavicon"></label>
              <button type="button" :disabled="!faviconFile" @click="uploadFavicon">update favicon</button>
            </div>
          </div>
        </section>
        <section class="editor-panel site-settings-panel">
          <header><span>04</span><div><h2>search / machine discovery</h2><p>Flowerpress generates crawler rules, sitemap, RSS, manifest metadata, canonical tags, Open Graph, and structured data.</p></div></header>
          <div class="editor-panel-body form-grid">
            <label>search visibility<select v-model="discoveryForm.search_visibility"><option value="public">public — allow published public resources</option><option value="hidden">hidden — noindex site-wide</option></select></label>
            <label>RSS feed<select v-model="discoveryForm.feed_mode"><option value="enabled">enabled</option><option value="disabled">disabled</option></select></label>
            <label class="span-two">additional robots.txt rules<textarea v-model="discoveryForm.robots_extra" rows="6" maxlength="8000" placeholder="Optional advanced directives appended after Flowerpress defaults"></textarea><small>Account/API and gated asset routes remain disallowed automatically.</small></label>
            <nav class="span-two discovery-links" aria-label="Generated discovery files">
              <a href="/robots.txt" target="_blank" rel="noopener">robots.txt ↗</a>
              <a href="/sitemap.xml" target="_blank" rel="noopener">sitemap.xml ↗</a>
              <a href="/feed.xml" target="_blank" rel="noopener">feed.xml ↗</a>
              <a href="/site.webmanifest" target="_blank" rel="noopener">site.webmanifest ↗</a>
            </nav>
          </div>
        </section>
        <section v-if="discoveryDiagnostics" class="editor-panel site-settings-panel discovery-diagnostics">
          <header><span>05</span><div><h2>discovery diagnostics</h2><p>Warnings only; Flowerpress does not block publication for metadata completeness.</p></div></header>
          <div class="editor-panel-body diagnostic-grid">
            <div><strong>{{ discoveryDiagnostics.public_resources }}</strong><span>public resources</span></div>
            <div><strong>{{ discoveryDiagnostics.noindex_overrides }}</strong><span>explicit noindex</span></div>
            <div><strong>{{ discoveryDiagnostics.missing_descriptions }}</strong><span>missing descriptions</span></div>
            <div><strong>{{ discoveryDiagnostics.missing_thumbnails }}</strong><span>missing thumbnails</span></div>
            <div><strong>{{ discoveryDiagnostics.missing_alt_text }}</strong><span>images missing alt text</span></div>
          </div>
        </section>
        <div class="editor-actions site-settings-actions"><button type="submit">save site discovery</button></div>
        </fieldset>
      </form>
      <section v-if="readiness" class="editor-panel readiness-panel" :class="`readiness-${readiness.status}`"><header><span>06</span><div><h2>deployment readiness</h2><p>One-screen status for publishing and maintaining this installation.</p></div><strong class="readiness-overall">{{ readiness.status }}</strong></header><div class="readiness-checks"><article v-for="check in readiness.checks" :key="check.name" :class="check.status"><span>{{ check.status === 'ready' ? '✓' : check.status === 'blocked' ? '×' : '!' }}</span><div><strong>{{ check.name }}</strong><small>{{ check.detail }}</small></div></article></div></section>
      <section v-if="databaseStatus" class="editor-panel"><header><span>07</span><div><h2>database operations</h2><p>SQLite runtime policy, write behavior, WAL state, and explicit maintenance.</p></div></header>
        <dl class="deployment-grid"><div><dt>database</dt><dd>{{ humanBytes(databaseStatus.database_bytes) }}</dd></div><div><dt>WAL</dt><dd>{{ humanBytes(databaseStatus.wal_bytes) }}</dd></div><div><dt>journal</dt><dd>{{ databaseStatus.journal_mode }}</dd></div><div><dt>foreign keys</dt><dd>{{ databaseStatus.foreign_keys ? 'enforced' : 'disabled' }}</dd></div><div><dt>incremental writes</dt><dd>{{ databaseStatus.incremental_writes }}</dd></div><div><dt>full rebuilds</dt><dd>{{ databaseStatus.full_rebuilds }}</dd></div><div><dt>average write</dt><dd>{{ Number(databaseStatus.average_write_ms || 0).toFixed(2) }} ms</dd></div><div><dt>max write</dt><dd>{{ Number(databaseStatus.max_write_ms || 0).toFixed(2) }} ms</dd></div><div><dt>free pages</dt><dd>{{ databaseStatus.freelist_pages }}</dd></div></dl>
        <div class="editor-actions"><button type="button" :disabled="databaseWorking" @click="runDatabaseMaintenance('check')">integrity + FK check</button><button type="button" :disabled="databaseWorking" @click="runDatabaseMaintenance('checkpoint')">checkpoint WAL</button><button type="button" :disabled="databaseWorking" @click="runDatabaseMaintenance('analyze')">analyze + optimize</button><button type="button" :disabled="databaseWorking" @click="runDatabaseMaintenance('vacuum')">vacuum</button></div>
        <details><summary>relational table counts</summary><dl class="deployment-grid"><div v-for="(value, key) in databaseStatus.table_counts" :key="`db-${key}`"><dt>{{ key.replaceAll('_', ' ') }}</dt><dd>{{ value }}</dd></div></dl></details>
      </section>
      <section v-if="mediaGC" class="editor-panel"><header><span>08</span><div><h2>media garbage collection</h2><p>Detect unused MediaAsset records and physical image files with no canonical archive reference. Files newer than five minutes are protected from untracked-file collection.</p></div></header>
        <dl class="health-summary"><div><dt>unused records</dt><dd>{{ mediaGC.unused_assets?.length || 0 }}</dd></div><div><dt>untracked files</dt><dd>{{ mediaGC.untracked_files?.length || 0 }}</dd></div><div><dt>recoverable space</dt><dd>{{ humanBytes((mediaGC.unused_bytes || 0) + (mediaGC.untracked_bytes || 0)) }}</dd></div><div><dt>recent protected</dt><dd>{{ mediaGC.protected_recent_files || 0 }}</dd></div></dl>
        <div class="editor-actions"><button type="button" :disabled="mediaGCWorking || !mediaGC.unused_assets?.length" @click="cleanMediaGarbage('unused')">remove unused records/files</button><button type="button" :disabled="mediaGCWorking || !mediaGC.untracked_files?.length" @click="cleanMediaGarbage('untracked')">remove untracked files</button><button type="button" :disabled="mediaGCWorking || (!mediaGC.unused_assets?.length && !mediaGC.untracked_files?.length)" @click="cleanMediaGarbage('all')">clean all orphan media</button></div>
      </section>
      <section v-if="health" class="editor-panel"><header><span>09</span><div><h2>archive health</h2><p>File integrity, derivatives, relationships, and deduplication state.</p></div></header>
        <dl class="health-summary"><div><dt>errors</dt><dd>{{ health.health?.errors || 0 }}</dd></div><div><dt>warnings</dt><dd>{{ health.health?.warnings || 0 }}</dd></div><div><dt>repairable</dt><dd>{{ health.health?.repairable || 0 }}</dd></div></dl>
        <div class="health-issues"><article v-for="issue in health.issues" :key="`${issue.code}-${issue.entity_id}`" :class="issue.severity"><strong>{{ issue.code }}</strong><span>{{ issue.entity }} {{ issue.entity_id }}</span><p>{{ issue.message }}</p><small v-if="issue.repairable">automatic repair available</small></article><p v-if="!health.issues?.length">No archive health issues detected.</p></div>
      </section>
      <section v-if="health?.ontology" class="editor-panel"><header><span>10</span><div><h2>ontology integrity</h2><p>Canonical resource identities, graph edges, memberships, publication mappings, and relational constraints.</p></div><strong class="readiness-overall">{{ health.ontology.healthy ? 'healthy' : 'attention' }}</strong></header>
        <dl class="deployment-grid"><div v-for="(value, key) in health.ontology.counts" :key="key"><dt>{{ key.replaceAll('_', ' ') }}</dt><dd>{{ value }}</dd></div></dl>
        <div class="health-issues"><article v-for="issue in health.ontology.issues" :key="`ontology-${issue.code}-${issue.entity_id}`" :class="issue.severity"><strong>{{ issue.code }}</strong><span>{{ issue.entity }} {{ issue.entity_id }}</span><p>{{ issue.message }}</p></article><p v-if="!health.ontology.issues?.length">Canonical resource graph is internally consistent.</p></div>
      </section>
      <section v-if="rehearsal" class="editor-panel"><header><span>11</span><div><h2>restore rehearsal</h2><p>{{ rehearsal.message }}</p></div></header><dl class="deployment-grid"><div><dt>status</dt><dd>{{ rehearsal.status }}</dd></div><div><dt>ran at</dt><dd>{{ new Date(rehearsal.ran_at).toLocaleString() }}</dd></div><div><dt>database</dt><dd>{{ rehearsal.database_ok ? 'verified' : 'failed' }}</dd></div><div><dt>files checked</dt><dd>{{ rehearsal.files_checked || 0 }}</dd></div><div><dt>bytes checked</dt><dd>{{ humanBytes(rehearsal.bytes_checked) }}</dd></div><div><dt>duration</dt><dd>{{ rehearsal.duration_ms || 0 }} ms</dd></div></dl><p v-if="rehearsal.missing_files?.length" class="field-error">missing: {{ rehearsal.missing_files.join(', ') }}</p><p v-if="rehearsal.checksum_failures?.length" class="field-error">checksum failures: {{ rehearsal.checksum_failures.join(', ') }}</p></section>
      <section v-if="deployment" class="editor-panel"><header><span>12</span><div><h2>deployment status</h2><p>Runtime and storage conditions for this installation.</p></div></header>
        <dl class="deployment-grid"><div v-for="(value, key) in deployment" :key="key"><dt>{{ key.replaceAll('_', ' ') }}</dt><dd>{{ displayDeploymentValue(key, value) }}</dd></div></dl>
      </section>
      <section class="editor-panel"><header><span>13</span><div><h2>audit log</h2><p>Owner-only record of consequential archive changes.</p></div></header>
        <div class="audit-list"><article v-for="entry in audit" :key="entry.id"><time>{{ new Date(entry.created_at).toLocaleString() }}</time><strong>{{ entry.action }} {{ entry.entity }}</strong><span>{{ entry.actor }}<template v-if="entry.entity_id"> · {{ entry.entity_id }}</template></span><small>{{ detail(entry) }}</small></article><p v-if="!audit.length">No audit entries.</p></div>
      </section>
    </template>
    <div v-if="archivePromptOpen" class="archive-name-overlay" @click.self="closeArchivePrompt" @keydown.esc="closeArchivePrompt"><form class="archive-name-dialog" role="dialog" aria-modal="true" aria-labelledby="archive-name-title" @submit.prevent="downloadSiteArchive"><button class="dialog-x" type="button" aria-label="Close archive filename prompt" @click="closeArchivePrompt">X</button><h2 id="archive-name-title">site archive filename</h2><p>Choose a filename or leave this empty to use <code>{{ defaultArchiveFilename() }}</code>.</p><input ref="archivePromptInput" v-model="archivePromptName" maxlength="80" :placeholder="defaultArchiveFilename()" autocomplete="off"><div class="dialog-actions"><button type="button" @click="closeArchivePrompt">cancel</button><button type="submit">download archive</button></div></form></div>
  </section>
</template>
