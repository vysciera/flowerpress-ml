<script setup>
import { onBeforeUnmount, ref, watch } from 'vue'
import { operation } from '../state/operation.js'

const flowers = ref([])
const visible = ref(false)
let plantingTimer = 0
let nextFlowerID = 1

function flower() {
  const symbols = ['ꕥ', '𖧷', '𖤓']
  return {
    id: nextFlowerID++,
    symbol: symbols[Math.floor(Math.random() * symbols.length)],
    left: 5 + Math.random() * 90,
    top: 7 + Math.random() * 86,
    size: .72 + Math.random() * 1.45,
    duration: 12 + Math.random() * 16,
    rotation: -18 + Math.random() * 36,
  }
}

function plantFlower() {
  if (!visible.value) return
  flowers.value.push(flower())
  if (flowers.value.length > 48) flowers.value.shift()
}

function startGarden() {
  visible.value = true
  flowers.value = Array.from({ length: 5 }, flower)
  if (plantingTimer) window.clearInterval(plantingTimer)
  plantingTimer = window.setInterval(plantFlower, 850)
}

function stopGarden() {
  if (plantingTimer) window.clearInterval(plantingTimer)
  plantingTimer = 0
  visible.value = false
  flowers.value = []
}

watch(() => operation.active, (active) => {
  if (active) startGarden()
  else stopGarden()
}, { immediate: true })

onBeforeUnmount(stopGarden)
</script>

<template>
  <div v-if="visible" class="operation-garden-overlay" role="status" aria-live="polite" aria-busy="true">
    <section class="operation-garden-flash">
      <header><strong>{{ operation.message }}</strong></header>
      <div class="operation-garden-stage" aria-hidden="true">
        <span
          v-for="item in flowers"
          :key="item.id"
          class="operation-garden-flower"
          :style="{
            left: `${item.left}%`,
            top: `${item.top}%`,
            fontSize: `${item.size}rem`,
            animationDuration: `${item.duration}s`,
            '--flower-rotation': `${item.rotation}deg`,
          }"
        >{{ item.symbol }}</span>
      </div>
    </section>
  </div>
</template>
