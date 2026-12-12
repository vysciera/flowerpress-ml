<script setup>
import { computed, reactive, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api } from '../lib/api.js'
import { navigate, query, routeClick } from '../state/router.js'
import { setUser } from '../state/session.js'

const form = reactive({ username: '', password: '' })
const error = ref('')
const loading = ref(false)
const notice = computed(() => query('expired')
  ? 'your session has expired. please sign in again.'
  : query('loggedout') ? "you've been logged out." : '')

async function submit() {
  loading.value = true
  error.value = ''
  try {
    const data = await api('/api/login', { method: 'POST', body: JSON.stringify(form) })
    setUser(data.owner)
    await navigate(decodeURIComponent(query('redirect', '/account')), { replace: true, bypassGuard: true })
  } catch (caught) {
    error.value = caught.message
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <section class="auth-page">
    <div><h2>login/</h2><p>access the application<br>and manage your projects.</p></div>
    <form @submit.prevent="submit">
      <FlashMessage :message="notice" /><FlashMessage :message="error" kind="error" />
      <label>username<input v-model="form.username" autocomplete="username" required></label>
      <label>password<input v-model="form.password" type="password" autocomplete="current-password" required></label>
      <button type="submit" :disabled="loading">{{ loading ? 'signing in...' : 'login' }}</button>
      <p><a href="/reset-password" @click="routeClick($event, '/reset-password')">forgot password?</a></p>
    </form>
  </section>
</template>
