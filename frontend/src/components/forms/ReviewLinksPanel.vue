<script setup>
import { ref, watch } from 'vue'
import { api } from '../../lib/api.js'
import { askConfirm } from '../../state/confirm.js'
import EditorPanel from './EditorPanel.vue'

const props = defineProps({
  apiBase: { type: String, required: true },
  number: { type: String, required: true },
  description: { type: String, required: true },
  collapsed: { type: Boolean, default: true },
  labelPlaceholder: { type: String, default: 'editor review' },
  headerClass: { type: String, default: '' },
})
const emit = defineEmits(['toggle', 'error', 'message'])

const reviewLinks = ref([])
const reviewLabel = ref('')
const reviewExpiresValue = ref(1)
const reviewExpiresUnit = ref('days')
const latestReviewURL = ref('')

function validReviewDate(value) {
  if (!value) return false
  const date = new Date(value)
  return Number.isFinite(date.getTime()) && date.getUTCFullYear() > 1
}
function formatReviewDate(value) { return validReviewDate(value) ? new Date(value).toLocaleString() : '' }
function reviewLinkState(link) {
  if (validReviewDate(link.revoked_at)) return 'revoked'
  if (validReviewDate(link.expires_at) && new Date(link.expires_at).getTime() <= Date.now()) return 'expired'
  return 'active'
}
async function load() {
  try { reviewLinks.value = (await api(`${props.apiBase}/review-links`)).review_links || [] }
  catch { reviewLinks.value = [] }
}
async function createReviewLink() {
  emit('error', '')
  latestReviewURL.value = ''
  try {
    const amount = Math.max(1, Number(reviewExpiresValue.value) || 1)
    const days = { hours: Math.ceil(amount / 24), days: amount, weeks: amount * 7, months: amount * 30, never: 365 }[reviewExpiresUnit.value] || amount
    const payload = { label: reviewLabel.value, days: Math.min(365, Math.max(1, days)) }
    const data = await api(`${props.apiBase}/review-links`, { method: 'POST', body: JSON.stringify(payload) })
    latestReviewURL.value = new URL(data.url, window.location.origin).href
    reviewLabel.value = ''
    reviewExpiresValue.value = 1
    reviewExpiresUnit.value = 'days'
    await load()
  } catch (caught) { emit('error', caught.message) }
}
async function revokeReviewLink(link) {
  const confirmed = await askConfirm({ title: 'Revoke review link?', message: 'Anyone using this private URL will lose access immediately.', confirmLabel: 'revoke link', danger: true })
  if (!confirmed) return
  try { await api(`${props.apiBase}/review-links/${link.id}`, { method: 'DELETE' }); await load() }
  catch (caught) { emit('error', caught.message) }
}
async function copyReviewURL() {
  if (!latestReviewURL.value) return
  try { await navigator.clipboard.writeText(latestReviewURL.value); emit('message', 'Review URL copied.') }
  catch { /* URL remains visible for manual copy. */ }
}

watch(() => props.apiBase, () => { latestReviewURL.value = ''; void load() }, { immediate: true })
</script>

<template>
  <EditorPanel class="review-links-panel" :header-class="headerClass" :number="number" title="private review links" :description="description" :collapsed="collapsed" collapse-label="private review links" @toggle="emit('toggle')">
    <div class="review-link-create">
      <label>label<input v-model="reviewLabel" :placeholder="labelPlaceholder"></label>
      <label>expires in<input v-model.number="reviewExpiresValue" type="number" min="1" max="365" :disabled="reviewExpiresUnit === 'never'"></label>
      <label>unit<select v-model="reviewExpiresUnit"><option value="hours">hours</option><option value="days">days</option><option value="weeks">weeks</option><option value="never">never</option></select></label>
      <button type="button" @click="createReviewLink">create private URL</button>
    </div>
    <div v-if="latestReviewURL" class="generated-review-url"><input :value="latestReviewURL" readonly><button type="button" @click="copyReviewURL">copy</button></div>
    <div class="review-link-list">
      <article v-for="link in reviewLinks" :key="link.id">
        <div>
          <strong>{{ link.label || `review ${link.id}` }}</strong>
          <small>created {{ formatReviewDate(link.created_at) }}<template v-if="validReviewDate(link.expires_at)"> · expires {{ formatReviewDate(link.expires_at) }}</template><template v-else> · no expiration</template></small>
          <small v-if="validReviewDate(link.last_used_at)">last used {{ formatReviewDate(link.last_used_at) }}</small>
        </div>
        <span>{{ reviewLinkState(link) }}</span>
        <button v-if="reviewLinkState(link) === 'active'" type="button" @click="revokeReviewLink(link)">revoke</button>
      </article>
      <p v-if="!reviewLinks.length">No private review links.</p>
    </div>
  </EditorPanel>
</template>
