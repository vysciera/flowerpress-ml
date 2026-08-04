<script setup>
import { computed, ref } from 'vue'

const props = defineProps({
  modelValue: { type: Number, default: 1 },
  label: { type: String, default: 'Volume' },
})
const emit = defineEmits(['update:modelValue'])
const dragging = ref(false)
const percent = computed(() => Math.round(Math.max(0, Math.min(1, Number(props.modelValue) || 0)) * 100))

function updateFromPointer(event) {
  const bounds = event.currentTarget.getBoundingClientRect()
  const value = Math.max(0, Math.min(1, (event.clientX - bounds.left) / bounds.width))
  emit('update:modelValue', Math.round(value * 100) / 100)
}
function pointerDown(event) {
  dragging.value = true
  event.currentTarget.setPointerCapture?.(event.pointerId)
  updateFromPointer(event)
}
function pointerMove(event) {
  if (dragging.value) updateFromPointer(event)
}
function pointerUp(event) {
  dragging.value = false
  event.currentTarget.releasePointerCapture?.(event.pointerId)
}
function keydown(event) {
  let next = Number(props.modelValue) || 0
  if (event.key === 'ArrowLeft' || event.key === 'ArrowDown') next -= .05
  else if (event.key === 'ArrowRight' || event.key === 'ArrowUp') next += .05
  else if (event.key === 'Home') next = 0
  else if (event.key === 'End') next = 1
  else return
  event.preventDefault()
  emit('update:modelValue', Math.max(0, Math.min(1, Math.round(next * 100) / 100)))
}
</script>

<template>
  <div
    class="audio-volume-track"
    role="slider"
    tabindex="0"
    :aria-label="label"
    aria-valuemin="0"
    aria-valuemax="100"
    :aria-valuenow="percent"
    @pointerdown="pointerDown"
    @pointermove="pointerMove"
    @pointerup="pointerUp"
    @pointercancel="pointerUp"
    @keydown="keydown"
  >
    <span class="audio-volume-fill" :style="{ width: `${percent}%` }"></span>
    <i :style="{ left: `${percent}%` }"></i>
  </div>
</template>
