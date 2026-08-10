<script setup>
import { nextTick, onMounted, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api, apiUpload } from '../lib/api.js'
import { askConfirm } from '../state/confirm.js'
import { routeClick } from '../state/router.js'

const loading = ref(true)
const repairing = ref(false)
const rehearsing = ref(false)
const rehearsal = ref(null)
const health = ref(null)
const deployment = ref(null)
const readiness = ref(null)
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
async function load() {
  loading.value = true
  try {
    const [healthData, deploymentData, auditData, backupData] = await Promise.all([api('/api/account/health'), api('/api/account/deployment'), api('/api/account/audit?limit=150'), api('/api/account/local-backup')])
    health.value = healthData; deployment.value = deploymentData.deployment; readiness.value = deploymentData.readiness; rehearsal.value = deploymentData.rehearsal?.status ? deploymentData.rehearsal : null; audit.value = auditData.audit || []; localBackup.value = backupData.backup || { exists: false }
  } catch (caught) { error.value = caught.message }
  finally { loading.value = false }
}
async function repair() {
  if (!await askConfirm({ title: 'Repair archive?', message: 'Responsive derivatives and technical image metadata will be regenerated. Originals are not rewritten.', confirmLabel: 'run repair' })) return
  repairing.value = true; error.value = ''; message.value = ''
  try { const data = await api('/api/account/health/repair', { method: 'POST' }); health.value = data; message.value = `${data.repaired} media records repaired; ${data.failed} failed.`; await load() }
  catch (caught) { error.value = caught.message }
  finally { repairing.value = false }
}
async function rehearse() { rehearsing.value = true; error.value=''; message.value=''; try { const data=await api('/api/account/restore-rehearsal',{method:'POST'}); rehearsal.value=data.rehearsal; message.value=`Restore rehearsal: ${data.rehearsal.status}.` } catch(caught){ error.value=caught.message } finally { rehearsing.value=false } }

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
      <section v-if="readiness" class="editor-panel readiness-panel" :class="`readiness-${readiness.status}`"><header><span>03</span><div><h2>deployment readiness</h2><p>One-screen status for publishing and maintaining this installation.</p></div><strong class="readiness-overall">{{ readiness.status }}</strong></header><div class="readiness-checks"><article v-for="check in readiness.checks" :key="check.name" :class="check.status"><span>{{ check.status === 'ready' ? '✓' : check.status === 'blocked' ? '×' : '!' }}</span><div><strong>{{ check.name }}</strong><small>{{ check.detail }}</small></div></article></div></section>
      <section v-if="health" class="editor-panel"><header><span>04</span><div><h2>archive health</h2><p>File integrity, derivatives, relationships, and deduplication state.</p></div></header>
        <dl class="health-summary"><div><dt>errors</dt><dd>{{ health.health?.errors || 0 }}</dd></div><div><dt>warnings</dt><dd>{{ health.health?.warnings || 0 }}</dd></div><div><dt>repairable</dt><dd>{{ health.health?.repairable || 0 }}</dd></div></dl>
        <div class="health-issues"><article v-for="issue in health.issues" :key="`${issue.code}-${issue.entity_id}`" :class="issue.severity"><strong>{{ issue.code }}</strong><span>{{ issue.entity }} {{ issue.entity_id }}</span><p>{{ issue.message }}</p><small v-if="issue.repairable">automatic repair available</small></article><p v-if="!health.issues?.length">No archive health issues detected.</p></div>
      </section>
      <section v-if="rehearsal" class="editor-panel"><header><span>05</span><div><h2>restore rehearsal</h2><p>{{ rehearsal.message }}</p></div></header><dl class="deployment-grid"><div><dt>status</dt><dd>{{ rehearsal.status }}</dd></div><div><dt>ran at</dt><dd>{{ new Date(rehearsal.ran_at).toLocaleString() }}</dd></div><div><dt>database</dt><dd>{{ rehearsal.database_ok ? 'verified' : 'failed' }}</dd></div><div><dt>files checked</dt><dd>{{ rehearsal.files_checked || 0 }}</dd></div><div><dt>bytes checked</dt><dd>{{ humanBytes(rehearsal.bytes_checked) }}</dd></div><div><dt>duration</dt><dd>{{ rehearsal.duration_ms || 0 }} ms</dd></div></dl><p v-if="rehearsal.missing_files?.length" class="field-error">missing: {{ rehearsal.missing_files.join(', ') }}</p><p v-if="rehearsal.checksum_failures?.length" class="field-error">checksum failures: {{ rehearsal.checksum_failures.join(', ') }}</p></section>
      <section v-if="deployment" class="editor-panel"><header><span>06</span><div><h2>deployment status</h2><p>Runtime and storage conditions for this installation.</p></div></header>
        <dl class="deployment-grid"><div v-for="(value, key) in deployment" :key="key"><dt>{{ key.replaceAll('_', ' ') }}</dt><dd>{{ displayDeploymentValue(key, value) }}</dd></div></dl>
      </section>
      <section class="editor-panel"><header><span>07</span><div><h2>audit log</h2><p>Owner-only record of consequential archive changes.</p></div></header>
        <div class="audit-list"><article v-for="entry in audit" :key="entry.id"><time>{{ new Date(entry.created_at).toLocaleString() }}</time><strong>{{ entry.action }} {{ entry.entity }}</strong><span>{{ entry.actor }}<template v-if="entry.entity_id"> · {{ entry.entity_id }}</template></span><small>{{ detail(entry) }}</small></article><p v-if="!audit.length">No audit entries.</p></div>
      </section>
    </template>
    <div v-if="archivePromptOpen" class="archive-name-overlay" @click.self="closeArchivePrompt" @keydown.esc="closeArchivePrompt"><form class="archive-name-dialog" role="dialog" aria-modal="true" aria-labelledby="archive-name-title" @submit.prevent="downloadSiteArchive"><button class="dialog-x" type="button" aria-label="Close archive filename prompt" @click="closeArchivePrompt">X</button><h2 id="archive-name-title">site archive filename</h2><p>Choose a filename or leave this empty to use <code>{{ defaultArchiveFilename() }}</code>.</p><input ref="archivePromptInput" v-model="archivePromptName" maxlength="80" :placeholder="defaultArchiveFilename()" autocomplete="off"><div class="dialog-actions"><button type="button" @click="closeArchivePrompt">cancel</button><button type="submit">download archive</button></div></form></div>
  </section>
</template>
