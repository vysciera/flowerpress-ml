<script setup>
import { reactive, ref } from 'vue'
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

function resetMessages() {
  message.value = ''
  error.value = ''
}
async function updateUsername() {
  resetMessages()
  try {
    const data = await api('/api/account/username', {
      method: 'PUT',
      body: JSON.stringify({ username: username.value, current_password: forms.usernamePassword }),
    })
    setUser(data.user)
    message.value = 'username updated'
    forms.usernamePassword = ''
  } catch (caught) {
    error.value = caught.message
  }
}
async function updatePassword() {
  resetMessages()
  try {
    await api('/api/account/password', {
      method: 'PUT',
      body: JSON.stringify({ current_password: forms.currentPassword, password: forms.password, password_confirmation: forms.confirmation }),
    })
    message.value = 'password updated'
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
    const data = await api('/api/account/recovery-key', {
      method: 'POST',
      body: JSON.stringify({ current_password: forms.recoveryPassword }),
    })
    recovery.value = data.recovery_key
    forms.recoveryPassword = ''
  } catch (caught) {
    error.value = caught.message
  }
}

async function deleteProjects() {
  resetMessages()
  const confirmed = await askConfirm({
    title: 'Delete all projects?',
    message: 'Every project and uploaded project image will be permanently deleted.',
    confirmLabel: 'delete all',
    danger: true,
  })
  if (!confirmed) return
  try {
    await api('/api/account/projects', { method: 'DELETE', body: JSON.stringify({ current_password: forms.dangerPassword }) })
    await navigate('/account', { bypassGuard: true })
  } catch (caught) {
    error.value = caught.message
  }
}
async function deleteAccount() {
  resetMessages()
  const confirmed = await askConfirm({
    title: 'Delete account?',
    message: 'Your account and all associated projects will be permanently deleted.',
    confirmLabel: 'delete account',
    danger: true,
  })
  if (!confirmed) return
  try {
    await api('/api/account', { method: 'DELETE', body: JSON.stringify({ current_password: forms.dangerPassword }) })
    setUser(null)
    await navigate('/', { bypassGuard: true })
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

      <section class="settings-panel settings-panel--wide danger-zone">
        <header><span>04</span><div><h2>account data</h2><p>permanent deletion controls.</p></div></header>
        <label>current password<input v-model="forms.dangerPassword" type="password" autocomplete="current-password"></label>
        <div class="danger-actions">
          <div><strong>projects</strong><p>delete every project and uploaded project image.</p><button class="danger-button" type="button" @click="deleteProjects">delete all projects</button></div>
          <div><strong>account</strong><p>delete the account and all associated content.</p><button class="danger-button" type="button" @click="deleteAccount">delete account</button></div>
        </div>
      </section>
    </div>
  </section>
</template>
