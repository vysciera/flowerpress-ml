<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import VolumeControl from './VolumeControl.vue'

const props = defineProps({
  src: { type: String, default: '' },
  title: { type: String, default: 'audio' },
  duration: { type: Number, default: 0 },
  waveform: { type: String, default: '' },
})

const audio = ref(null)
const playing = ref(false)
const current = ref(0)
const knownDuration = ref(Number(props.duration) || 0)
const volume = ref(1)
const error = ref('')
const available = computed(() => Boolean(props.src))
const progress = computed(() => knownDuration.value > 0 ? Math.min(100, (current.value / knownDuration.value) * 100) : 0)

function formatTime(seconds) {
  const value = Math.max(0, Math.round(Number(seconds) || 0))
  return `${Math.floor(value / 60).toString().padStart(2, '0')}:${(value % 60).toString().padStart(2, '0')}`
}
function pauseForOtherPlayer(event) {
  if (event.detail !== audio.value && audio.value && !audio.value.paused) audio.value.pause()
}
async function toggle() {
  if (!audio.value || !available.value) return
  error.value = ''
  if (!audio.value.paused) {
    audio.value.pause()
    return
  }
  window.dispatchEvent(new CustomEvent('neworigami:audio-play', { detail: audio.value }))
  try { await audio.value.play() }
  catch (caught) { playing.value = false; error.value = caught instanceof Error ? caught.message : 'audio playback failed' }
}
function updateTime() {
  if (!audio.value) return
  current.value = Number(audio.value.currentTime) || 0
  knownDuration.value = Number(audio.value.duration) || knownDuration.value
}
function seek(event) {
  if (!audio.value) return
  audio.value.currentTime = Number(event.target.value) || 0
  updateTime()
}
function seekWaveform(event) {
  if (!audio.value || !knownDuration.value) return
  const bounds = event.currentTarget.getBoundingClientRect()
  const ratio = Math.max(0, Math.min(1, (event.clientX - bounds.left) / bounds.width))
  audio.value.currentTime = ratio * knownDuration.value
  updateTime()
}
function setVolume(value) {
  volume.value = Math.max(0, Math.min(1, Number(value) || 0))
  if (audio.value) audio.value.volume = volume.value
}
watch(() => props.src, () => {
  playing.value = false
  current.value = 0
  error.value = ''
  audio.value?.load()
})
onMounted(() => window.addEventListener('neworigami:audio-play', pauseForOtherPlayer))
onBeforeUnmount(() => { audio.value?.pause(); window.removeEventListener('neworigami:audio-play', pauseForOtherPlayer) })
</script>

<template>
  <div v-if="available" class="archive-audio-player audio-player-component">
    <audio ref="audio" :src="src" preload="metadata" @loadedmetadata="updateTime" @durationchange="updateTime" @timeupdate="updateTime" @play="playing = true" @pause="playing = false" @ended="playing = false" />
    <button type="button" class="audio-player-toggle" @click="toggle">{{ playing ? 'pause' : 'play' }}</button>
    <div class="audio-player-timeline">
      <button v-if="waveform" type="button" class="audio-waveform" :aria-label="`Seek ${title}`" @click="seekWaveform">
        <img :src="waveform" alt="">
        <i :style="{ left: `${progress}%` }"></i>
      </button>
      <input v-else :value="current" type="range" min="0" :max="knownDuration || 0" step="0.01" :aria-label="`Seek ${title}`" @input="seek">
      <span>{{ formatTime(current) }} / {{ formatTime(knownDuration) }}</span>
    </div>
    <div class="audio-player-volume"><span>volume</span><VolumeControl :model-value="volume" :label="`Volume for ${title}`" @update:model-value="setVolume" /></div>
    <small v-if="error" class="field-error audio-player-error">{{ error }}</small>
  </div>
  <p v-else class="asset-processing-note">browser playback unavailable · original download only</p>
</template>
