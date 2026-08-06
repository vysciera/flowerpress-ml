<script setup>
import { nextTick, onMounted, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api, apiUpload } from '../lib/api.js'
import { askConfirm } from '../state/confirm.js'
import { navigate, query, routeClick } from '../state/router.js'
import { setUser } from '../state/session.js'

const data = ref(null)
const loading = ref(true)
const restoring = ref(false)
const archivePromptOpen = ref(false)
const archivePromptName = ref('')
const archivePromptInput = ref(null)
const restoreProgress = ref(0)
const photoUploading = ref(false)
const photoProgress = ref(0)
const error = ref(query('error'))
const message = ref('')
const localBackup = ref({ exists: false })
const backupWorking = ref(false)

async function load() {
  loading.value = true
  try { const [accountData, backupData] = await Promise.all([api('/api/account'), api('/api/account/local-backup')]); data.value = accountData; localBackup.value = backupData.backup || { exists: false } }
  catch (caught) { error.value = caught.message }
  finally { loading.value = false }
}
onMounted(load)



function padArchivePart(value) {
  return String(value).padStart(2, '0')
}
function defaultArchiveFilename(date = new Date()) {
  const time = [date.getHours(), date.getMinutes(), date.getSeconds()].map(padArchivePart).join('-')
  const day = [date.getDate(), date.getMonth() + 1, date.getFullYear()].map(padArchivePart).join('')
  return `flowerpress-${time}-${day}`
}
async function openArchivePrompt() {
  archivePromptName.value = ''
  archivePromptOpen.value = true
  await nextTick()
  archivePromptInput.value?.focus()
}
function closeArchivePrompt() {
  archivePromptOpen.value = false
  archivePromptName.value = ''
}
function downloadSiteArchive() {
  const filename = archivePromptName.value.trim() || defaultArchiveFilename()
  const link = document.createElement('a')
  link.href = `/api/account/export?filename=${encodeURIComponent(filename)}`
  link.download = `${filename.replace(/\.zip$/i, '')}.zip`
  document.body.appendChild(link)
  link.click()
  link.remove()
  closeArchivePrompt()
}

function humanBytes(value) {
  const size = Number(value) || 0
  if (!size) return '0 B'
  if (size >= 1024 ** 3) return `${(size / (1024 ** 3)).toFixed(1)} GB`
  if (size >= 1024 ** 2) return `${(size / (1024 ** 2)).toFixed(1)} MB`
  if (size >= 1024) return `${(size / 1024).toFixed(1)} KB`
  return `${size} B`
}
async function createLocalBackup() {
  backupWorking.value = true; error.value = ''; message.value = ''
  try { const result = await api('/api/account/local-backup', { method: 'POST' }); localBackup.value = result.backup; message.value = result.message || 'Local backup created.' }
  catch (caught) { error.value = caught.message }
  finally { backupWorking.value = false }
}
async function restoreLocalBackup() {
  if (!localBackup.value?.exists) return
  const confirmed = await askConfirm({ title: 'Restore local backup?', message: 'The current site content will be replaced by the saved local backup, then verified and repaired.', confirmLabel: 'restore local backup', danger: true })
  if (!confirmed) return
  backupWorking.value = true; error.value = ''; message.value = ''
  try { const result = await api('/api/account/local-backup/restore', { method: 'POST' }); message.value = result.message || 'Local backup restored, verified, and repaired.'; await load() }
  catch (caught) { error.value = caught.message }
  finally { backupWorking.value = false }
}
async function logout() {
  await api('/api/logout', { method: 'POST' })
  setUser(null)
  await navigate('/login?loggedout=1', { bypassGuard: true })
}
async function restoreArchive(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  const confirmed = await askConfirm({
    title: 'Restore site archive?',
    message: 'Current projects, About content, revisions, and media records will be replaced by the archive. Account credentials are not changed.',
    confirmLabel: 'restore archive', danger: true,
  })
  if (!confirmed) return
  const body = new FormData()
  body.append('archive', file)
  restoring.value = true
  restoreProgress.value = 0
  error.value = ''
  try {
    const result = await apiUpload('/api/account/restore', { body, onProgress: (value) => { restoreProgress.value = value } })
    message.value = result.message || 'Site archive restored, verified, and repaired.'
    await load()
  } catch (caught) { error.value = caught.message }
  finally { restoring.value = false }
}
async function uploadUserPhoto(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  const body = new FormData()
  body.append('photo', file)
  photoUploading.value = true
  photoProgress.value = 0
  error.value = ''
  try {
    const result = await apiUpload('/api/account/photo', { body, onProgress: (value) => { photoProgress.value = value } })
    data.value.user = result.user
    message.value = 'Avatar updated. It is now the default About image when no dedicated About image is set.'
  } catch (caught) { error.value = caught.message }
  finally { photoUploading.value = false }
}
async function removeUserPhoto() {
  if (!data.value?.user?.avatar_url) return
  const confirmed = await askConfirm({ title: 'Remove avatar?', message: 'The About page will have no fallback image unless a dedicated About image is set.', confirmLabel: 'remove avatar', danger: true })
  if (!confirmed) return
  try {
    const result = await api('/api/account/photo', { method: 'DELETE' })
    data.value.user = result.user
    message.value = 'Avatar removed.'
  } catch (caught) { error.value = caught.message }
}
function diagnosticLabel(key) {
  return key.replaceAll('_', ' ')
}
function listeningLine(track) {
  if (!track) return ''
  return [track.track_name, track.artist ? `— ${track.artist}` : '', track.album ? `· ${track.album}` : ''].filter(Boolean).join(' ')
}
</script>

<template>
  <section class="account-dashboard">
    
    <template v-if="data">
      <header class="account-dashboard-header">
        <div><h1>account/</h1><p>{{ data.user.username }}</p></div>
        <button type="button" @click="logout">log out</button>
      </header>
      <FlashMessage :message="error" kind="error" />
      <FlashMessage :message="message" />

      <div class="account-dashboard-grid">
        <section class="dashboard-panel dashboard-panel--actions">
          <header><span>01</span><div><h2>site administration</h2><p>Create work and manage published content.</p></div></header>
          <nav class="dashboard-action-list">
            <a href="/account/drafts" @click="routeClick($event, '/account/drafts')"><strong>drafts [{{ data.stats.drafts }}]</strong><span>review projects still in progress</span></a>
            <a href="/projects/new" @click="routeClick($event, '/projects/new')"><strong>new project</strong><span>create an article or collection</span></a>
            <a href="/account/unlisted" @click="routeClick($event, '/account/unlisted')"><strong>unlisted [{{ data.stats.unlisted }}]</strong><span>manage direct-link projects omitted from the archive</span></a>
            <a href="/account/archived" @click="routeClick($event, '/account/archived')"><strong>archived [{{ data.stats.archived }}]</strong><span>review projects removed from the active project index</span></a>
            <a href="/account/about" @click="routeClick($event, '/account/about')"><strong>about</strong><span>edit copy, image, and contact links</span></a>
            <a href="/account/exhibitions" @click="routeClick($event, '/account/exhibitions')"><strong>exhibitions [{{ data.stats.exhibitions }}]</strong><span>arrange projects and individual photographs</span></a>
            <a href="/account/projects" @click="routeClick($event, '/account/projects')"><strong>view projects</strong><span>review every active project with direct edit controls</span></a>
            <a href="/account/media" @click="routeClick($event, '/account/media')"><strong>media library</strong><span>reuse images and inspect processing status</span></a>
            <a href="/account/site" @click="routeClick($event, '/account/site')"><strong>featured archive</strong><span>curate the archive landing arrangement</span></a>
            <a href="/account/health" @click="routeClick($event, '/account/health')"><strong>archive operations</strong><span>health checks, deployment state, and audit log</span></a>
            <a href="/account/transmissions" @click="routeClick($event, '/account/transmissions')"><strong>transmissions</strong><span>Last.fm sources, weekly showcases, MOTDs, and public modes</span></a>
            <a href="/account/scroll-laboratory" @click="routeClick($event, '/account/scroll-laboratory')"><strong>scroll laboratory</strong><span>compose the strip’s text, motion, timing, rules, and interaction</span></a>
            <a href="/account/bulk" @click="routeClick($event, '/account/bulk')"><strong>bulk editing</strong><span>update projects and media in bounded batches</span></a>
            <a href="/account/settings" @click="routeClick($event, '/account/settings')"><strong>account settings</strong><span>profile, credentials, and data controls</span></a>
          </nav>
        </section>

        <section class="dashboard-panel dashboard-panel--stats">
          <header><span>02</span><div><h2>project index</h2><p>Current resource totals.</p></div></header>
          <dl class="dashboard-stats-grid">
            <div><dt>projects</dt><dd>{{ data.stats.projects }}</dd></div>
            <div><dt>articles</dt><dd>{{ data.stats.articles }}</dd></div>
            <div><dt>collections</dt><dd>{{ data.stats.collections }}</dd></div>
            <div><dt>drafts</dt><dd>{{ data.stats.drafts }}</dd></div>
            <div><dt>published</dt><dd>{{ data.stats.published }}</dd></div>
            <div><dt>scheduled</dt><dd>{{ data.stats.scheduled }}</dd></div>
            <div><dt>unlisted</dt><dd>{{ data.stats.unlisted }}</dd></div>
            <div><dt>archived</dt><dd>{{ data.stats.archived }}</dd></div>
            <div><dt>exhibitions</dt><dd>{{ data.stats.exhibitions }}</dd></div>
            <div><dt>media library</dt><dd>{{ data.stats.media_assets }}</dd></div>
            <div><dt>uploaded ZIPs</dt><dd>{{ data.stats.uploaded_zips }}</dd></div>
            <div><dt>uploaded audio</dt><dd>{{ data.stats.uploaded_audio }}</dd></div>
            <div><dt>uploaded documents</dt><dd>{{ data.stats.uploaded_documents }}</dd></div>
            <div><dt>listening posts</dt><dd>{{ data.stats.listening_publications }}</dd></div>
            <div><dt style="color: #89cff0">houses</dt><dd>{{ data.stats.houses }}</dd></div>
          </dl>
        </section>

        <section class="dashboard-panel dashboard-panel--backups">
          <header><span>03</span><div><h2>backups</h2><p>One local, server-side recovery point for this installation.</p></div></header>
          <dl class="backup-summary">
            <div><dt>status</dt><dd>{{ localBackup.exists ? 'available' : 'not created' }}</dd></div>
            <div><dt>last updated</dt><dd>{{ localBackup.exists ? new Date(localBackup.updated_at).toLocaleString() : '—' }}</dd></div>
            <div><dt>size</dt><dd>{{ localBackup.exists ? humanBytes(localBackup.size_bytes) : '—' }}</dd></div>
          </dl>
          <div class="backup-actions"><button type="button" :disabled="backupWorking" @click="createLocalBackup">{{ localBackup.exists ? 'update local backup' : 'create local backup' }}</button><button type="button" :disabled="backupWorking || !localBackup.exists" @click="restoreLocalBackup">restore local backup</button></div>
        </section>

        <section class="dashboard-panel dashboard-panel--diagnostics">
          <header><span>04</span><div><h2>diagnostics</h2><p>Maintenance conditions that may require attention.</p></div></header>
          <dl class="diagnostic-grid">
            <div v-for="(value, key) in data.diagnostics" :key="key" :class="{ warning: value > 0 }"><dt>{{ diagnosticLabel(key) }}</dt><dd>{{ value }}</dd></div>
          </dl>
        </section>

        <section class="dashboard-panel dashboard-panel--portability">
          <header><span>05</span><div><h2>export / restore</h2><p>Portable JSON manifest and original media files.</p></div></header>
          <div class="portability-actions">
            <button type="button" class="html-button" @click="openArchivePrompt">download site archive</button>
            <a class="html-button" href="/api/account/static-export">download static site</a>
            <a class="html-button" href="/api/account/manifest">download archive manifest</a>
            <label class="html-button">restore site archive<input class="visually-hidden" type="file" accept="application/zip,.zip" :disabled="restoring" @change="restoreArchive"></label>
          </div>
          <progress v-if="restoring" max="100" :value="restoreProgress"></progress>
          <small>Garden seasons are browser-local and are exported from the flowers view.</small>
        </section>

        <section class="dashboard-panel dashboard-panel--user-photo dashboard-panel--avatar">
          <header><span>06</span><div><h2>avatar</h2><p>Profile image and default About-page image.</p></div></header>
          <div class="avatar-panel-body" :class="{ empty: !data.user.avatar_url }">
            <img v-if="data.user.avatar_url" :src="data.user.avatar_url" :alt="`${data.user.username} avatar`">
            <label v-else class="avatar-upload-control" aria-label="Upload avatar">+<input class="visually-hidden" type="file" accept="image/jpeg,image/png,image/gif,image/webp" :disabled="photoUploading" @change="uploadUserPhoto"></label>
            <button v-if="data.user.avatar_url" type="button" @click="removeUserPhoto">remove</button>
            <progress v-if="photoUploading" max="100" :value="photoProgress"></progress>
          </div>
        </section>

        <section class="dashboard-panel dashboard-panel--listening">
          <header><span>07</span><div><h2>transmission</h2><p>Last.fm source status and the currently published public snapshot.</p></div></header>
          <div class="dashboard-listening-summary">
            <dl>
              <div><dt>API key</dt><dd>{{ data.listening.api_configured ? 'configured' : 'missing' }}</dd></div>
              <div><dt>username</dt><dd>{{ data.listening.username || 'not set' }}</dd></div>
              <div><dt>public strip</dt><dd>{{ data.listening.visible ? data.listening.mode : 'hidden' }}</dd></div>
              <div><dt>weekly tracks</dt><dd>{{ data.listening.weekly_count || 0 }}</dd></div>
              <div><dt>MOTDs</dt><dd>{{ data.listening.motd_count || 0 }}</dd></div>
              <div><dt>publications</dt><dd>{{ data.listening.publication_count }}</dd></div>
            </dl>
            <div v-if="data.listening.mode === 'recent' && data.listening.published" class="dashboard-listening-line">
              <span>{{ listeningLine(data.listening.published) }}</span>
              <a :href="data.listening.published.lastfm_url" target="_blank" rel="noopener noreferrer">𖧷 <small>last.fm</small></a>
            </div>
            <p v-else-if="data.listening.mode === 'weekly'" class="dashboard-empty">{{ data.listening.weekly_count || 0 }} tracks are saved in the weekly showcase.</p>
            <p v-else-if="data.listening.mode === 'motd'" class="dashboard-empty">MOTD-only transmission is active.</p>
            <p v-else-if="data.listening.published" class="dashboard-empty">A recent scrobble is stored but the public strip is hidden.</p>
            <p v-else class="dashboard-empty">No public transmission source is active.</p>
            <a class="html-button" href="/account/transmissions" @click="routeClick($event, '/account/transmissions')">manage transmissions</a>
          </div>
        </section>

        <section class="dashboard-panel dashboard-panel--recent">
          <header><span>08</span><div><h2>recent projects</h2><p>Most recently ordered resources.</p></div></header>
          <div v-if="data.recent_projects.length" class="dashboard-project-list">
            <article v-for="project in data.recent_projects" :key="project.id">
              <img :src="project.thumbnail_url || project.image_url" :alt="project.thumbnail_image?.alt_text || ''" :style="{ objectPosition: `${project.thumbnail_image?.focal_x || 50}% ${project.thumbnail_image?.focal_y || 50}%` }">
              <div><a :href="project.link_url" @click="routeClick($event, project.link_url)">{{ project.title }}</a><span>{{ project.type }} · {{ project.status }}</span></div>
              <i v-if="project.date_year">{{ project.date_year }}</i>
              <a :href="project.edit_url" @click="routeClick($event, project.edit_url)">edit</a>
            </article>
          </div>
          <p v-else class="dashboard-empty">No projects have been created.</p>
        </section>
      </div>
    </template>

    <div v-if="archivePromptOpen" class="archive-name-overlay" @click.self="closeArchivePrompt" @keydown.esc="closeArchivePrompt">
      <form class="archive-name-dialog" role="dialog" aria-modal="true" aria-labelledby="archive-name-title" @submit.prevent="downloadSiteArchive">
        <button class="dialog-x" type="button" aria-label="Close archive filename prompt" @click="closeArchivePrompt">X</button>
        <h2 id="archive-name-title">site archive filename</h2>
        <p>Choose a filename or leave this empty to use <code>{{ defaultArchiveFilename() }}</code>.</p>
        <input ref="archivePromptInput" v-model="archivePromptName" maxlength="80" :placeholder="defaultArchiveFilename()" autocomplete="off">
        <div class="dialog-actions"><button type="button" @click="closeArchivePrompt">cancel</button><button type="submit">download archive</button></div>
      </form>
    </div>
  </section>
</template>
