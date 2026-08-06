<script setup>
import { computed, ref } from 'vue'
import AssetViewer from './AssetViewer.vue'
import AudioPlayer from './AudioPlayer.vue'

const props = defineProps({
  assets: { type: Array, default: () => [] },
  review: { type: String, default: '' },
})

const viewer = ref(null)
const visibleAssets = computed(() => props.assets.filter((asset) => asset.display_mode !== 'hidden'))

function url(value) {
  if (!value) return ''
  const target = new URL(value, window.location.origin)
  if (props.review) target.searchParams.set('review', props.review)
  return target.pathname + target.search
}
function humanBytes(value) {
  const size = Number(value) || 0
  if (!size) return ''
  if (size < 1024) return `${size} B`
  if (size < 1024 ** 2) return `${(size / 1024).toFixed(1)} KB`
  if (size < 1024 ** 3) return `${(size / 1024 ** 2).toFixed(1)} MB`
  return `${(size / 1024 ** 3).toFixed(2)} GB`
}
function formatDuration(seconds) {
  const value = Math.max(0, Math.round(Number(seconds) || 0))
  return `${Math.floor(value / 60).toString().padStart(2, '0')}:${(value % 60).toString().padStart(2, '0')}`
}
</script>

<template>
  <section v-if="visibleAssets.length" class="project-assets project-assets--unified">
    <h2>files/</h2>
    <article v-for="asset in visibleAssets" :id="`asset-${asset.id}`" :key="asset.id" class="project-asset-card" :class="`asset-${asset.kind}`">
      <header>
        <div><strong>{{ asset.title || asset.original_name || 'untitled' }}</strong><u>{{ asset.format.toUpperCase() }}</u></div>
        <i v-if="asset.date">{{ asset.date }}</i>
      </header>
      <p v-if="asset.description">{{ asset.description }}</p>
      <small><template v-if="asset.creator">{{ asset.creator }} · </template><template v-if="asset.page_count">{{ asset.page_count }} pages · </template><template v-if="asset.duration_seconds">{{ formatDuration(asset.duration_seconds) }} · </template>{{ humanBytes(asset.size_bytes) }}</small>

      <AudioPlayer v-if="asset.kind === 'audio' && asset.display_mode === 'inline'" :src="url(asset.playback_url)" :title="asset.title || asset.original_name || 'audio'" :duration="asset.duration_seconds" :waveform="url(asset.waveform_url)" />
      <pre v-else-if="asset.format === 'txt' && asset.display_mode === 'inline'" class="asset-text-excerpt">{{ asset.text_preview }}</pre>

      <div class="asset-card-actions">
        <button v-if="(asset.format === 'pdf' || asset.format === 'txt') && asset.display_mode !== 'downloads'" type="button" @click="viewer = asset">{{ asset.format === 'pdf' ? 'open document' : 'view complete file' }}</button>
        <a v-if="asset.download_enabled && asset.download_url" :href="url(asset.download_url)">download original</a>
      </div>
    </article>
  </section>

  <AssetViewer :asset="viewer" :review="review" @close="viewer = null" />
</template>
