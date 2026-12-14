<script setup>
import { computed, onBeforeUnmount, reactive, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api, apiUpload } from '../lib/api.js'
import { navigate } from '../state/router.js'
import { askConfirm } from '../state/confirm.js'
import { setUser } from '../state/session.js'

const stage = ref('account')
const form = reactive({ setup_token: '', username: '', password: '', password_confirmation: '', license_accepted: false })
const profile = reactive({ site_title: 'new origami.', intro: '' })
const avatar = ref(null)
const favicon = ref(null)
const faviconPreview = ref(`/favicon.ico?v=${Date.now()}`)
const faviconObjectURL = ref('')
const avatarPreview = ref('')
const error = ref('')
const loading = ref(false)
const recovery = ref('')
const savedRecovery = ref(false)
const readiness = ref(null)
const deployment = ref(null)
const restoring = ref(false)
const restoreProgress = ref(0)
const restoreMessage = ref('')
const readyCount = computed(() => readiness.value?.checks?.filter((check) => check.status === 'ready').length || 0)


function humanBytes(value) {
  const size = Number(value) || 0
  if (!size) return '0 B'
  if (size >= 1024 ** 3) return `${(size / (1024 ** 3)).toFixed(1)} GB`
  if (size >= 1024 ** 2) return `${(size / (1024 ** 2)).toFixed(1)} MB`
  return `${(size / 1024).toFixed(1)} KB`
}
async function submit() {
  error.value = ''; loading.value = true
  if (!form.license_accepted) { error.value = 'accept the license to continue'; loading.value = false; return }
  const body = JSON.stringify({ setup_token: form.setup_token, username: form.username, password: form.password, password_confirmation: form.password_confirmation, site_title: profile.site_title })
  try { const data = await api('/api/setup', { method: 'POST', body }); setUser(data.owner); recovery.value = data.recovery_key; stage.value = 'recovery' }
  catch (caught) { error.value = caught.message }
  finally { loading.value = false }
}

function chooseFavicon(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (faviconObjectURL.value) URL.revokeObjectURL(faviconObjectURL.value)
  favicon.value = file || null
  faviconObjectURL.value = file ? URL.createObjectURL(file) : ''
  faviconPreview.value = faviconObjectURL.value || `/favicon.ico?v=${Date.now()}`
}
function chooseAvatar(event) {
  const file = event.target.files?.[0]; event.target.value = ''
  if (avatarPreview.value) URL.revokeObjectURL(avatarPreview.value)
  avatar.value = file || null; avatarPreview.value = file ? URL.createObjectURL(file) : ''
}
async function saveProfile() {
  error.value = ''; loading.value = true
  try {
    const site = await api('/api/settings/site')
    const upload = async (file) => { const body = new FormData(); body.append('file', file); return (await apiUpload('/api/materials', { body })).uploads[0].material.sha }
    const next = { ...site, title: profile.site_title || site.title, intro: profile.intro }
    if (favicon.value) next.favicon = await upload(favicon.value)
    await api('/api/settings/site', { method: 'PUT', body: JSON.stringify(next), busy: true })
    if (avatar.value) await api('/api/account', { method: 'PUT', body: JSON.stringify({ avatar: await upload(avatar.value) }) })
    await refreshEnvironment(); stage.value = 'environment'
  } catch (caught) { error.value = caught.message }
  finally { loading.value = false }
}
async function refreshEnvironment() {
  try {
    const health = await api('/api/health/archive')
    deployment.value = { database_integrity: health.database, image_processor: health.tools?.imagemagick ? 'go + imagemagick' : 'go (jpeg, png, gif)', audio_processor: health.tools?.ffmpeg ? 'ffmpeg' : 'none (wav/flac playback copies unavailable)', available_disk_bytes: 0 }
    const checks = [
      { name: 'database', status: health.database === 'ok' ? 'ready' : 'attention', detail: health.database },
      { name: 'images', status: 'ready', detail: health.tools?.imagemagick ? 'JPEG, PNG and GIF in Go; WebP through ImageMagick' : 'JPEG, PNG and GIF in Go; install ImageMagick for WebP' },
      { name: 'audio', status: health.tools?.ffmpeg ? 'ready' : 'attention', detail: health.tools?.ffmpeg ? 'WAV and FLAC get MP3 playback copies' : 'install ffmpeg for WAV and FLAC playback copies' },
    ]
    readiness.value = { status: checks.every((check) => check.status === 'ready') ? 'ready' : 'attention', checks }
  } catch (caught) { error.value = caught.message }
}

// importArchive restores a site from a Flowerpress export instead of
// creating an account: the owner, with their password, comes from the
// export. Large exports upload with progress, then unpack and check on the
// server while this page polls.
const importStatus = ref(null)
async function importArchive(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  error.value = ''
  if (!form.setup_token.trim()) { error.value = 'enter the setup token first'; return }
  const confirmed = await askConfirm({
    title: 'Restore from this export?',
    message: `${file.name} (${humanBytes(file.size)}) becomes this site: its pages, media and owner account. You'll sign in with the export's username and password.`,
    confirmLabel: 'restore',
  })
  if (!confirmed) return
  const headers = { 'X-Setup-Token': form.setup_token.trim() }
  const body = new FormData()
  body.append('archive', file)
  restoring.value = true
  restoreProgress.value = 0
  importStatus.value = null
  try {
    await apiUpload('/api/setup/import', { body, headers, busyMessage: 'uploading the export...', onProgress: (value) => { restoreProgress.value = value } })
    for (;;) {
      await new Promise((resolve) => setTimeout(resolve, 800))
      const data = await api('/api/setup/import', { headers, busy: false })
      importStatus.value = data.operation
      if (data.operation && data.operation.status !== 'running') break
    }
    if (importStatus.value.status === 'ok') stage.value = 'imported'
    else error.value = importStatus.value.error || 'the import failed'
  } catch (caught) {
    error.value = caught.message
  } finally {
    restoring.value = false
  }
}

onBeforeUnmount(() => {
  if (avatarPreview.value) URL.revokeObjectURL(avatarPreview.value)
  if (faviconObjectURL.value) URL.revokeObjectURL(faviconObjectURL.value)
})
</script>

<template>
  <section class="numbered-page registration first-run-setup">
    <template v-if="stage === 'account'">
      <header><h1>first-run setup</h1><p>Create the sole owner account for this installation.</p></header>
      <form @submit.prevent="submit"><FlashMessage :message="error" kind="error" />
        <section><h2>1. setup token</h2><label>setup token *<input v-model="form.setup_token" autocomplete="off" required></label></section>
        <section><h2>2. account details</h2><label>username *<input v-model="form.username" autocomplete="username" required></label><label>password *<input v-model="form.password" type="password" autocomplete="new-password" minlength="12" required></label><label>confirm password *<input v-model="form.password_confirmation" type="password" autocomplete="new-password" minlength="12" required></label><p class="form-hint">At least 12 characters with letters and numbers.</p></section>
        <section><h2>3. review</h2><label class="checkbox"><input v-model="form.license_accepted" type="checkbox" required> I have read and agree to the <a href="https://git.sr.ht/~boringcactus/fafol" target="_blank" rel="noopener">Fuck Around and Find Out License v0.1</a>.</label></section>
        <section><h2>4. create account</h2><button type="submit" :disabled="loading || restoring">{{ loading ? 'creating...' : 'create owner account' }}</button></section>
      </form>
      <section class="setup-import">
        <h2>or restore a site from an export</h2>
        <p>Moving an archive or rebuilding after a lost disk: choose an export ZIP made from archive health. It needs the setup token above; the owner and their password come from the export. v81 site archives can't be imported.</p>
        <label class="html-button" :class="{ disabled: restoring }">{{ restoring ? 'restoring…' : 'choose export ZIP' }}<input class="visually-hidden" type="file" accept="application/zip,.zip" :disabled="restoring" @change="importArchive"></label>
        <template v-if="restoring">
          <progress max="100" :value="restoreProgress"></progress>
          <p class="form-hint">{{ restoreProgress < 100 ? `uploading… ${restoreProgress}%` : (importStatus?.step || 'unpacking and checking…') }}</p>
        </template>
        <ul v-if="importStatus?.status === 'failed' && importStatus.result?.problems?.length" class="field-error"><li v-for="p in importStatus.result.problems" :key="p">{{ p }}</li></ul>
      </section>
    </template>

    <section v-else-if="stage === 'imported'" class="setup-stage">
      <h1>restored</h1><div class="success-icon">❦</div>
      <p>{{ importStatus?.label }} is now this site<template v-if="importStatus?.result?.summary">: {{ Object.values(importStatus.result.summary.nodes || {}).reduce((a, b) => a + b, 0) }} nodes, {{ importStatus.result.summary.published }} published, {{ importStatus.result.summary.materials }} media files</template>. Renditions are being rebuilt in the background.</p>
      <p>Sign in as <strong>{{ importStatus?.result?.summary?.owner }}</strong> with that account's password, then remove <code>SETUP_TOKEN</code> from the environment.</p>
      <button type="button" @click="navigate('/login', { bypassGuard: true })">sign in</button>
    </section>

    <section v-else-if="stage === 'recovery'" class="recovery-screen setup-stage">
      <p class="setup-progress">account / <strong>recovery</strong> / profile / environment</p><h1>recovery key</h1><div class="success-icon">❦</div><p>Store this key outside the installation. It will not be shown again.</p><output>{{ recovery }}</output>
      <label class="checkbox recovery-confirmation"><input v-model="savedRecovery" type="checkbox"><span>I have stored my recovery key.</span></label><button type="button" :disabled="!savedRecovery" @click="stage = 'profile'">continue</button>
    </section>

    <section v-else-if="stage === 'profile'" class="setup-stage"><p class="setup-progress">account / recovery / <strong>profile</strong> / environment</p><h1>site profile</h1><FlashMessage :message="error" kind="error" />
      <div class="setup-profile-grid">
        <div class="setup-profile-fields"><label>site title<input v-model="profile.site_title" required></label><label>introductory fragment<textarea v-model="profile.intro" rows="8" placeholder="optional"></textarea></label></div>
        <div class="setup-profile-media">
          <label class="setup-avatar"><span>avatar</span><img v-if="avatarPreview" :src="avatarPreview" alt="Avatar preview"><i v-else>+</i><input class="visually-hidden" type="file" accept="image/jpeg,image/png,image/gif,image/webp" @change="chooseAvatar"></label>
          <label class="setup-favicon"><span>favicon.ico</span><img :src="faviconPreview" alt="Current favicon preview"><small>{{ favicon?.name || 'current site favicon' }}</small><input class="visually-hidden" type="file" accept=".ico,image/x-icon" @change="chooseFavicon"></label>
        </div>
      </div>
      <div class="editor-actions"><button type="button" :disabled="loading" @click="saveProfile">{{ loading ? 'saving...' : 'save and check environment' }}</button></div>
    </section>

    <section v-else class="setup-stage setup-environment"><p class="setup-progress">account / recovery / profile / <strong>environment</strong></p><h1>installation readiness</h1><FlashMessage :message="error" kind="error" /><FlashMessage :message="restoreMessage" />
      <p v-if="readiness"><strong>{{ readiness.status }}</strong> · {{ readyCount }} of {{ readiness.checks.length }} checks ready.</p><div v-if="readiness" class="readiness-checks"><article v-for="check in readiness.checks" :key="check.name" :class="check.status"><span>{{ check.status === 'ready' ? '✓' : check.status === 'blocked' ? '×' : '!' }}</span><div><strong>{{ check.name }}</strong><small>{{ check.detail }}</small></div></article></div>
      <dl v-if="deployment" class="deployment-grid"><div><dt>database</dt><dd>{{ deployment.database_integrity }}</dd></div><div><dt>available disk</dt><dd>{{ humanBytes(deployment.available_disk_bytes) }}</dd></div><div><dt>ImageMagick</dt><dd>{{ deployment.image_processor ? 'available' : 'unavailable' }}</dd></div><div><dt>FFmpeg</dt><dd>{{ deployment.audio_processor ? 'available' : 'unavailable' }}</dd></div></dl>
      <div class="editor-actions setup-environment-actions"><button type="button" @click="refreshEnvironment">run checks again</button><button type="button" @click="navigate('/projects/new', { bypassGuard: true })">create first project</button><button type="button" @click="navigate('/account', { bypassGuard: true })">open account</button></div>
    </section>
  </section>
</template>
