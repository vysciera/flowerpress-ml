<script setup>
import { reactive, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api } from '../lib/api.js'
import { navigate, routeClick } from '../state/router.js'
import { setUser } from '../state/session.js'

const step = ref(1)
const form = reactive({ username: '', recovery_key: '', password: '', password_confirmation: '' })
const error = ref('')
const loading = ref(false)
const newKey = ref('')
const savedRecovery = ref(false)

async function verify() {
  loading.value = true
  error.value = ''
  try {
    // The key is checked together with the new password, in one step.
    if (!form.username || !form.recovery_key) throw new Error('enter your username and recovery key')
    step.value = 2
  } catch (caught) {
    error.value = caught.message
  } finally {
    loading.value = false
  }
}
async function reset() {
  loading.value = true
  error.value = ''
  try {
    const data = await api('/api/recover', { method: 'POST', body: JSON.stringify({ username: form.username, recovery_key: form.recovery_key, password: form.password, password_confirmation: form.password_confirmation }) })
    newKey.value = data.recovery_key
    step.value = 3
    setUser(data.owner)
  } catch (caught) {
    error.value = caught.message
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <section class="auth-single">
    <form v-if="step === 1" @submit.prevent="verify">
      <h1>reset password</h1><p>Enter your username and recovery key.</p><FlashMessage :message="error" kind="error" />
      <label>username<input v-model="form.username" autocomplete="username" required></label>
      <label>recovery key<input v-model="form.recovery_key" placeholder="FP-7KQ9-M2DX-R8VL" autocomplete="off" required></label>
      <button :disabled="loading">continue</button><p><a href="/login" @click="routeClick($event, '/login')">← back to login</a></p>
    </form>
    <form v-else-if="step === 2" @submit.prevent="reset">
      <h2>set new password</h2><FlashMessage :message="error" kind="error" />
      <label>new password<input v-model="form.password" type="password" minlength="12" autocomplete="new-password" required></label>
      <label>confirm new password<input v-model="form.password_confirmation" type="password" minlength="12" autocomplete="new-password" required></label>
      <button :disabled="loading">reset password</button>
    </form>
    <section v-else class="recovery-screen">
      <h1>password updated</h1><div class="success-icon">†</div><p>your new recovery key is below.</p><output>{{ newKey }}</output>
      <p class="warning-box">your previous key is invalid.<br>store this key somewhere safe.</p>
      <label class="checkbox"><input v-model="savedRecovery" type="checkbox"> I have stored my new recovery key.</label>
      <button :disabled="!savedRecovery" @click="navigate('/login', { replace: true, bypassGuard: true })">return to login</button>
    </section>
  </section>
</template>
