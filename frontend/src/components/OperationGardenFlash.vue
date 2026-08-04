<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { operation } from '../state/operation.js'

const flowers = ref([])
const simulated = ref(0)
const visible = ref(false)
let growthTimer = 0
let showTimer = 0
let hideTimer = 0
let visibleSince = 0

const SHOW_DELAY_MS = 320
const MIN_VISIBLE_MS = 900

function seededFlowers() {
  const symbols = ['ꕥ', '𖧷', '𖤓']
  return Array.from({ length: 36 }, (_, index) => ({
    id: `${Date.now()}-${index}`,
    symbol: symbols[index % symbols.length],
    left: 4 + Math.random() * 92,
    top: 8 + Math.random() * 82,
    size: .8 + Math.random() * 1.25,
    delay: Math.random() * 1.4,
    duration: 1.1 + Math.random() * 1.6,
  }))
}

function stopGrowthTimer() {
  if (growthTimer) window.clearInterval(growthTimer)
  growthTimer = 0
}

function clearTransitionTimers() {
  if (showTimer) window.clearTimeout(showTimer)
  if (hideTimer) window.clearTimeout(hideTimer)
  showTimer = 0
  hideTimer = 0
}

function resetVisuals() {
  stopGrowthTimer()
  simulated.value = 0
  flowers.value = []
  visibleSince = 0
}

function reveal() {
  if (!operation.active) return
  visible.value = true
  visibleSince = Date.now()
  simulated.value = Math.max(4, Number(operation.progress) || 0)
  flowers.value = seededFlowers()
  stopGrowthTimer()
  growthTimer = window.setInterval(() => {
    if (simulated.value < 92) simulated.value += Math.max(.4, (92 - simulated.value) * .035)
  }, 120)
}

function concealWhenReady() {
  const elapsed = visibleSince ? Date.now() - visibleSince : MIN_VISIBLE_MS
  const remaining = Math.max(0, MIN_VISIBLE_MS - elapsed)
  hideTimer = window.setTimeout(() => {
    visible.value = false
    resetVisuals()
    hideTimer = 0
  }, remaining)
}

watch(() => operation.active, (active) => {
  clearTransitionTimers()
  if (active) {
    if (visible.value) return
    showTimer = window.setTimeout(() => {
      showTimer = 0
      reveal()
    }, SHOW_DELAY_MS)
    return
  }

  if (!visible.value) {
    resetVisuals()
    return
  }
  concealWhenReady()
}, { immediate: true })

watch(() => operation.progress, (value) => {
  simulated.value = Math.max(simulated.value, Number(value) || 0)
})

const displayedProgress = computed(() => Math.round(Math.min(100, Math.max(simulated.value, operation.progress || 0))))

onBeforeUnmount(() => {
  clearTransitionTimers()
  resetVisuals()
})
</script>

<template>
  <div v-if="visible" class="operation-garden-overlay" role="status" aria-live="polite" aria-busy="true">
    <section class="operation-garden-flash">
      <header>
        <strong>{{ operation.message }}</strong>
        <span>{{ displayedProgress }}%</span>
      </header>
      <div class="operation-garden-stage" aria-hidden="true">
        <span
          v-for="flower in flowers"
          :key="flower.id"
          class="operation-garden-flower"
          :style="{
            left: `${flower.left}%`,
            top: `${flower.top}%`,
            fontSize: `${flower.size}rem`,
            animationDelay: `${flower.delay}s`,
            animationDuration: `${flower.duration}s`,
          }"
        >{{ flower.symbol }}</span>
      </div>
      <progress max="100" :value="displayedProgress"></progress>
    </section>
  </div>
</template>
