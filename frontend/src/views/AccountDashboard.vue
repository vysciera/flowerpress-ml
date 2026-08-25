<script setup>
import { onMounted, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api, apiUpload } from '../lib/api.js'
import { DEFAULT_IMAGE_URL } from '../lib/defaults.js'
import { projectPublicationLabel } from '../lib/resources.js'
import { askConfirm } from '../state/confirm.js'
import { navigate, query, routeClick } from '../state/router.js'
import { setUser } from '../state/session.js'

const data = ref(null)
const loading = ref(true)
const photoUploading = ref(false)
const photoProgress = ref(0)
const error = ref(query('error'))
const message = ref('')

async function load() {
  loading.value = true
  try { data.value = await api('/api/account') }
  catch (caught) { error.value = caught.message }
  finally { loading.value = false }
}
onMounted(load)



async function logout() {
  await api('/api/logout', { method: 'POST' })
  setUser(null)
  await navigate('/login?loggedout=1', { bypassGuard: true })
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
    message.value = 'Avatar updated.'
  } catch (caught) { error.value = caught.message }
  finally { photoUploading.value = false }
}
async function removeUserPhoto() {
  if (!data.value?.user?.avatar_url) return
  const confirmed = await askConfirm({ title: 'Remove avatar?', message: 'The bundled Flowerpress image will remain the About-page default.', confirmLabel: 'remove avatar', danger: true })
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
function recentEditedDate(value) {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '—'
  const day = String(date.getDate()).padStart(2, '0')
  const month = String(date.getMonth() + 1).padStart(2, '0')
  return `${day}-${month}-${date.getFullYear()}`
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

      <div class="account-dashboard-grid account-dashboard-grid--reworked">
        <section class="dashboard-panel dashboard-panel--actions">
          <header><span>01</span><div><h2>site administration</h2><p>Create work and manage published content.</p></div></header>
          <nav class="dashboard-action-list dashboard-action-list--administration">
            <a href="/account/projects" @click="routeClick($event, '/account/projects')"><strong>manage projects</strong><span>review documents, photographic projects, artifacts, and applications, publication state, routes, and edit controls</span></a>
            <a href="/projects/new" @click="routeClick($event, '/projects/new')"><strong>new project</strong><span>create a document, photographic project, artifact, or application</span></a>
            <a href="/account/articles" @click="routeClick($event, '/account/articles')"><strong>manage articles</strong><span>review writing, publication state, routes, and edit controls</span></a>
            <a href="/articles/new" @click="routeClick($event, '/articles/new')"><strong>new article</strong><span>create a new writing entry</span></a>
            <a href="/account/exhibitions" @click="routeClick($event, '/account/exhibitions')"><strong>manage exhibitions</strong><span>arrange projects, articles, and individual photographs</span></a>
            <a href="/account/exhibitions?new=1" @click="routeClick($event, '/account/exhibitions?new=1')"><strong>new exhibition</strong><span>create a new exhibition sequence</span></a>
            <a href="/account/collections" @click="routeClick($event, '/account/collections')"><strong>manage collections</strong><span>build internal working sets without changing project authorship or publication</span></a>
            <a href="/account/about" @click="routeClick($event, '/account/about')"><strong>about page</strong><span>edit copy, image, display size, and contact links</span></a>
            <a href="/account/media" @click="routeClick($event, '/account/media')"><strong>media library</strong><span>reuse images and inspect processing status</span></a>
            <a href="/account/health" @click="routeClick($event, '/account/health')"><strong>archive operations</strong><span>backups, export / restore, site identity and discovery, health checks, deployment state, and audit log</span></a>
            <a href="/account/bulk" @click="routeClick($event, '/account/bulk')"><strong>bulk editing</strong><span>update projects and media in bounded batches</span></a>
            <a href="/account/settings" @click="routeClick($event, '/account/settings')"><strong>account settings</strong><span>profile, credentials, and data controls</span></a>
          </nav>
        </section>

        <section class="dashboard-panel dashboard-panel--index dashboard-panel--project-index">
          <header><span>02</span><div><h2>project index</h2><p>Documents, photographic projects, artifacts, and applications kept separate from writings.</p></div></header>
          <dl class="dashboard-stats-grid">
            <div><dt>projects</dt><dd>{{ data.stats.project_total }}</dd></div><div><dt>documents</dt><dd>{{ data.stats.documents }}</dd></div><div><dt>photographic</dt><dd>{{ data.stats.photographic ?? data.stats.collections }}</dd></div><div><dt>artifacts</dt><dd>{{ data.stats.artifacts }}</dd></div><div><dt>applications</dt><dd>{{ data.stats.applications }}</dd></div>
            <div><dt>drafts</dt><dd>{{ data.stats.project_drafts }}</dd></div><div><dt>published</dt><dd>{{ data.stats.project_published }}</dd></div><div><dt>scheduled</dt><dd>{{ data.stats.project_scheduled }}</dd></div><div><dt>unlisted</dt><dd>{{ data.stats.project_unlisted }}</dd></div><div><dt>private</dt><dd>{{ data.stats.project_private }}</dd></div><div><dt>archived</dt><dd>{{ data.stats.project_archived }}</dd></div>
          </dl>
        </section>

        <section class="dashboard-panel dashboard-panel--index dashboard-panel--article-index">
          <header><span>03</span><div><h2>article index</h2><p>Writing resources and their publication state.</p></div></header>
          <dl class="dashboard-stats-grid">
            <div><dt>articles</dt><dd>{{ data.stats.articles }}</dd></div><div><dt>drafts</dt><dd>{{ data.stats.article_drafts }}</dd></div><div><dt>published</dt><dd>{{ data.stats.article_published }}</dd></div><div><dt>scheduled</dt><dd>{{ data.stats.article_scheduled }}</dd></div><div><dt>unlisted</dt><dd>{{ data.stats.article_unlisted }}</dd></div><div><dt>private</dt><dd>{{ data.stats.article_private }}</dd></div><div><dt>archived</dt><dd>{{ data.stats.article_archived }}</dd></div>
          </dl>
        </section>

        <section class="dashboard-panel dashboard-panel--index dashboard-panel--exhibition-index">
          <header><span>04</span><div><h2>exhibition index</h2><p>Curated public arrangements.</p></div></header>
          <dl class="dashboard-stats-grid">
            <div><dt>exhibitions</dt><dd>{{ data.stats.exhibitions }}</dd></div><div><dt>resource collections</dt><dd>{{ data.stats.resource_collections }}</dd></div><div><dt>media library</dt><dd>{{ data.stats.media_assets }}</dd></div><div><dt>uploaded ZIPs</dt><dd>{{ data.stats.uploaded_zips }}</dd></div><div><dt>uploaded audio</dt><dd>{{ data.stats.uploaded_audio }}</dd></div><div><dt>uploaded documents</dt><dd>{{ data.stats.uploaded_documents }}</dd></div><div><dt>listening posts</dt><dd>{{ data.stats.listening_publications }}</dd></div>
          </dl>
        </section>

        <section class="dashboard-panel dashboard-panel--user-photo dashboard-panel--avatar">
          <header><span>05</span><div><h2>avatar</h2><p>Account profile image. The About page now uses the bundled Flowerpress image unless a dedicated image is set.</p></div></header>
          <div class="avatar-panel-body" :class="{ empty: !data.user.avatar_url }">
            <img v-if="data.user.avatar_url" :src="data.user.avatar_url" :alt="`${data.user.username} avatar`">
            <label v-else class="avatar-upload-control" aria-label="Upload avatar">+<input class="visually-hidden" type="file" accept="image/jpeg,image/png,image/gif,image/webp" :disabled="photoUploading" @change="uploadUserPhoto"></label>
            <button v-if="data.user.avatar_url" type="button" @click="removeUserPhoto">remove</button><progress v-if="photoUploading" max="100" :value="photoProgress"></progress>
          </div>
        </section>

        <section class="dashboard-panel dashboard-panel--listening dashboard-transmission-board">
          <header><span>06</span><div><h2>transmission</h2><p>Broadcast state, current signal, and saved material at a glance.</p></div></header>
          <div class="dashboard-transmission-console">
            <section class="dashboard-transmission-source">
              <span>source</span>
              <strong>{{ data.listening.username || 'no Last.fm user' }}</strong>
              <small>Last.fm API · {{ data.listening.api_configured ? 'connected' : 'not configured' }}</small>
            </section>

            <section class="dashboard-transmission-signal" :class="{ active: data.listening.visible }">
              <header><span>{{ data.listening.visible ? 'on air' : 'off air' }}</span><strong>{{ data.listening.visible ? data.listening.mode : 'hidden' }}</strong></header>
              <div v-if="data.listening.mode === 'recent' && data.listening.published" class="dashboard-transmission-now">
                <small>current public transmission</small>
                <strong>{{ listeningLine(data.listening.published) }}</strong>
                <a :href="data.listening.published.lastfm_url" target="_blank" rel="noopener noreferrer">𖧷 last.fm</a>
              </div>
              <div v-else class="dashboard-transmission-idle">
                <img :src="DEFAULT_IMAGE_URL" alt="">
                <div><small>current public transmission</small><strong>{{ data.listening.mode === 'weekly' ? 'weekly showcase' : (data.listening.mode === 'motd' ? 'message of the day' : 'no recent signal') }}</strong><span>{{ data.listening.mode === 'weekly' ? `${data.listening.weekly_count || 0} saved tracks in rotation.` : (data.listening.mode === 'motd' ? `${data.listening.motd_count || 0} saved messages available.` : 'The broadcast strip has no selected recent scrobble.') }}</span></div>
              </div>
            </section>

            <dl class="dashboard-transmission-inventory">
              <div><dt>weekly</dt><dd>{{ data.listening.weekly_count || 0 }}</dd></div>
              <div><dt>MOTDs</dt><dd>{{ data.listening.motd_count || 0 }}</dd></div>
              <div><dt>publications</dt><dd>{{ data.listening.publication_count }}</dd></div>
            </dl>
            <a class="dashboard-transmission-manage" href="/account/transmissions" @click="routeClick($event, '/account/transmissions')">manage transmission →</a>
          </div>
        </section>

        <section class="dashboard-panel dashboard-panel--recent">
          <header><span>07</span><div><h2>recent resources</h2><p>Most recently ordered projects and articles.</p></div></header>
          <div v-if="data.recent_projects.length" class="dashboard-project-list">
            <article v-for="project in data.recent_projects" :key="project.id">
              <img :src="project.thumbnail_url || project.image_url || DEFAULT_IMAGE_URL" :alt="project.thumbnail_image?.alt_text || project.title || ''" :style="{ objectPosition: `${project.thumbnail_image?.focal_x || 50}% ${project.thumbnail_image?.focal_y || 50}%` }">
              <div class="dashboard-resource-copy">
                <a :href="project.link_url" @click="routeClick($event, project.link_url)">{{ project.title }}</a>
                <span>{{ project.type }} · {{ projectPublicationLabel(project) }}</span>
                <small v-if="project.type !== 'Article'">last edited {{ recentEditedDate(project.updated_at) }}</small>
              </div>
              <div class="dashboard-resource-actions">
                <button type="button" @click="navigate(project.link_url)">view</button>
                <button type="button" @click="navigate(project.edit_url)">edit</button>
              </div>
            </article>
          </div>
          <p v-else class="dashboard-empty">No resources have been created.</p>
        </section>

        <section class="dashboard-panel dashboard-panel--diagnostics">
          <header><span>08</span><div><h2>diagnostics</h2><p>Maintenance conditions that may require attention.</p></div></header>
          <dl class="diagnostic-grid"><div v-for="(value, key) in data.diagnostics" :key="key" :class="{ warning: value > 0 }"><dt>{{ diagnosticLabel(key) }}</dt><dd>{{ value }}</dd></div></dl>
        </section>
      </div>
    </template>

  </section>
</template>
