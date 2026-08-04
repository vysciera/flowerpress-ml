<script setup>
import { ref, watch } from 'vue'

const props = defineProps({
  asset: { type: Object, default: null },
  review: { type: String, default: '' },
})
const emit = defineEmits(['close'])
const textContent = ref('')
const textLoading = ref(false)

function url(value) {
  if (!value) return ''
  const target = new URL(value, window.location.origin)
  if (props.review) target.searchParams.set('review', props.review)
  return target.pathname + target.search
}
async function loadText(asset) {
  textContent.value = ''
  if (!asset || asset.format !== 'txt') return
  textLoading.value = true
  try {
    const response = await fetch(url(asset.content_url), { credentials: 'same-origin' })
    if (!response.ok) throw new Error('could not open text')
    textContent.value = await response.text()
  } catch {
    textContent.value = asset.text_preview || 'Text preview unavailable.'
  } finally { textLoading.value = false }
}
watch(() => props.asset, loadText, { immediate: true })
</script>

<template>
  <div v-if="asset" class="asset-viewer-overlay" @click.self="emit('close')">
    <section class="asset-viewer" role="dialog" aria-modal="true" :aria-label="asset.title || asset.original_name || 'Document viewer'">
      <header>
        <div><strong>{{ asset.title || asset.original_name || 'untitled' }} - {{ String(asset.format || asset.kind || 'file').toUpperCase() }}</strong><small v-if="asset.page_count">{{ asset.page_count }} pages</small></div>
        <button type="button" @click="emit('close')">X</button>
      </header>
      <div v-if="asset.format === 'pdf'" class="asset-viewer-pdf-stage"><iframe :src="url(asset.content_url)" title="PDF document"></iframe></div>
      <pre v-else class="asset-text-viewer">{{ textLoading ? 'opening document…' : textContent }}</pre>
      <footer><a v-if="asset.download_enabled && asset.download_url" :href="url(asset.download_url)">download original</a><button type="button" @click="emit('close')">close</button></footer>
    </section>
  </div>
</template>
