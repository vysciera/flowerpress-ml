<script setup>
import { onMounted, reactive, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api } from '../lib/api.js'
import { askConfirm } from '../state/confirm.js'
import { navigate, routeClick } from '../state/router.js'
import { session, setUser } from '../state/session.js'

const username = ref(session.user?.username || '')
const forms = reactive({
  usernamePassword: '',
  currentPassword: '',
  password: '',
  confirmation: '',
  recoveryPassword: '',
  dangerPassword: '',
})
const message = ref('')
const error = ref('')
const recovery = ref('')
const revisionRetentionDays = ref(0)
const revisionMaxPerResource = ref(50)

function resetMessages() {
  message.value = ''
  error.value = ''
}
async function loadRevisionRetention() {
  try {
    // Each resource keeps its newest 100 revisions and the published one.
    revisionRetentionDays.value = 0
    revisionMaxPerResource.value = 100
  } catch (caught) {
    error.value = caught.message
  }
}
async function saveRevisionRetention() {
  resetMessages()
  try {
    message.value = 'revisions are kept by count (the newest 100 and the published one), not by age'
    revisionRetentionDays.value = 0
  } catch (caught) {
    error.value = caught.message
  }
}
onMounted(loadRevisionRetention)
async function updateUsername() {
  resetMessages()
  try {
    const data = await api('/api/account', {
      method: 'PUT',
      body: JSON.stringify({ username: username.value, current_password: forms.usernamePassword }),
      successMessage: 'username saved',
    })
    setUser(data.owner)
    forms.usernamePassword = ''
  } catch (caught) {
    error.value = caught.message
  }
}
async function updatePassword() {
  resetMessages()
  try {
    if (forms.password !== forms.confirmation) throw new Error("the passwords don't match")
    await api('/api/account', {
      method: 'PUT',
      body: JSON.stringify({ current_password: forms.currentPassword, new_password: forms.password }),
      successMessage: 'password saved; other browsers were signed out',
    })
    forms.currentPassword = ''
    forms.password = ''
    forms.confirmation = ''
  } catch (caught) {
    error.value = caught.message
  }
}
async function regenerateRecoveryKey() {
  resetMessages()
  const confirmed = await askConfirm({
    title: 'regenerate recovery key?',
    message: 'your current recovery key will stop working immediately.',
    confirmLabel: 'regenerate key',
    danger: true,
  })
  if (!confirmed) return
  try {
    const data = await api('/api/account', {
      method: 'PUT',
      body: JSON.stringify({ current_password: forms.recoveryPassword, rotate_recovery_key: true }),
    })
    recovery.value = data.recovery_key
    forms.recoveryPassword = ''
  } catch (caught) {
    error.value = caught.message
  }
}

async function signOutEverywhere() {
  resetMessages()
  try {
    await api('/api/account', { method: 'PUT', body: JSON.stringify({ sign_out_everywhere: true }), successMessage: 'every other browser was signed out' })
  } catch (caught) {
    error.value = caught.message
  }
}
</script>

<template>
  <section class="account-settings-page">
    <header class="account-page-header">
      <div><h1>account / settings</h1><p>identity, access, recovery, and account data.</p></div>
      <a href="/account" @click="routeClick($event, '/account')">← dashboard</a>
    </header>
    <FlashMessage :message="message" /><FlashMessage :message="error" kind="error" />

    <div class="settings-grid">
      <section class="settings-panel">
        <header><span>01</span><div><h2>identity</h2><p>change the username shown for this account.</p></div></header>
        <form @submit.prevent="updateUsername">
          <label>username<input v-model="username" autocomplete="username"></label>
          <label>current password<input v-model="forms.usernamePassword" type="password" autocomplete="current-password"></label>
          <button type="submit">save username</button>
        </form>
      </section>

      <section class="settings-panel">
        <header><span>02</span><div><h2>password</h2><p>replace the password used to sign in.</p></div></header>
        <form @submit.prevent="updatePassword">
          <label>current password<input v-model="forms.currentPassword" type="password" autocomplete="current-password"></label>
          <label>new password<input v-model="forms.password" type="password" autocomplete="new-password"></label>
          <label>confirm new password<input v-model="forms.confirmation" type="password" autocomplete="new-password"></label>
          <button type="submit">change password</button>
        </form>
      </section>

      <section class="settings-panel settings-panel--wide">
        <header><span>03</span><div><h2>recovery key</h2><p>generate a replacement key. The previous key stops working immediately.</p></div></header>
        <form class="settings-inline-form" @submit.prevent="regenerateRecoveryKey">
          <label>current password<input v-model="forms.recoveryPassword" type="password" autocomplete="current-password"></label>
          <button type="submit">regenerate key</button>
        </form>
        <div v-if="recovery" class="recovery-screen compact"><output>{{ recovery }}</output><p>store this key somewhere safe. it will <u>not</u> be shown again.</p></div>
      </section>

      <section class="settings-panel settings-panel--wide">
        <header><span>04</span><div><h2>revision retention</h2><p>control how long saved revision snapshots remain available.</p></div></header>
        <form class="settings-inline-form" @submit.prevent="saveRevisionRetention">
          <label>retention in days<input v-model.number="revisionRetentionDays" type="number" min="0" max="3650" step="1" inputmode="numeric"></label>
          <button type="submit">save retention</button>
        </form>
        <p class="settings-note"><strong>0</strong> disables age-based deletion. Flowerpress still keeps at most the newest {{ revisionMaxPerResource }} revisions for each resource.</p>
      </section>

      <section class="settings-panel settings-panel--wide">
        <header><span>05</span><div><h2>sessions</h2><p>sign out every other browser.</p></div></header>
        <div class="editor-actions"><button type="button" @click="signOutEverywhere">sign out everywhere else</button></div>
      </section>
    </div>
  </section>
</template>
