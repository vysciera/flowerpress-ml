<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { changeImage, closeLightbox, lightbox, setMode, setZoom } from '../state/lightbox.js'

const frame = ref(null)
const dialog = ref(null)
const copied = ref(false)
const dragging = ref(false)
const dragMoved = ref(false)
const dragStart = ref({ x: 0, y: 0, panX: 0, panY: 0 })
const current = computed(() => lightbox.items[lightbox.index] || {})
const imageStyle = computed(() => lightbox.mode === 'inspect'
  ? { transform: `translate(${lightbox.panX}px, ${lightbox.panY}px) scale(${lightbox.zoom})` }
  : {})

function keydown(event) {
  if (!lightbox.open) return
  if (event.key === 'Escape') closeLightbox()
  if (event.key === 'ArrowLeft') changeImage(-1)
  if (event.key === 'ArrowRight') changeImage(1)
  if (event.key === '+' || event.key === '=') setZoom(lightbox.zoom + 0.25)
  if (event.key === '-') setZoom(lightbox.zoom - 0.25)
  if (event.key === '0') setMode('fit')
  if (event.key.toLowerCase() === 'a') setMode('actual')
  if (event.key.toLowerCase() === 'i') setMode('inspect')
  if (event.key.toLowerCase() === 'm') lightbox.metadataOpen = !lightbox.metadataOpen
  if (event.key.toLowerCase() === 'f') toggleFullscreen()
  if (event.key !== 'Tab') return
  const controls = [...dialog.value.querySelectorAll('button:not([disabled])')]
  if (!controls.length) return
  const first = controls[0]
  const last = controls.at(-1)
  if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last.focus() }
  else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus() }
}
function toggleFullscreen() {
  if (!document.fullscreenElement) frame.value?.requestFullscreen?.()
  else document.exitFullscreen?.()
}
function fullscreenChange() { lightbox.fullscreen = Boolean(document.fullscreenElement) }
function pointerDown(event) {
  if (lightbox.mode !== 'inspect') return
  dragging.value = true
  dragMoved.value = false
  dragStart.value = { x: event.clientX, y: event.clientY, panX: lightbox.panX, panY: lightbox.panY }
  event.currentTarget.setPointerCapture?.(event.pointerId)
}
function pointerMove(event) {
  if (lightbox.mode !== 'inspect') return
  if (dragging.value) {
    const deltaX = event.clientX - dragStart.value.x
    const deltaY = event.clientY - dragStart.value.y
    if (Math.hypot(deltaX, deltaY) > 4) dragMoved.value = true
    lightbox.panX = dragStart.value.panX + deltaX
    lightbox.panY = dragStart.value.panY + deltaY
    return
  }
  const bounds = event.currentTarget.getBoundingClientRect()
  const horizontal = ((event.clientX - bounds.left) / bounds.width) - 0.5
  const vertical = ((event.clientY - bounds.top) / bounds.height) - 0.5
  const overflowX = Math.max(0, bounds.width * (lightbox.zoom - 1) * 0.5)
  const overflowY = Math.max(0, bounds.height * (lightbox.zoom - 1) * 0.5)
  lightbox.panX = -horizontal * overflowX * 2
  lightbox.panY = -vertical * overflowY * 2
}
function pointerUp() { dragging.value = false }
function stageClick(event) {
  if (dragMoved.value) {
    dragMoved.value = false
    return
  }
  // Pointer capture during inspection may retarget the click to the stage.
  // Treat any stationary click in the zoomed stage as the explicit unzoom.
  if (lightbox.mode === 'inspect' || lightbox.zoom > 1) {
    setMode('fit')
    return
  }
  if (event.target?.tagName === 'IMG') setZoom(2)
}
async function copyDeepLink() {
  if (!current.value.deep_link) return
  const absolute = new URL(current.value.deep_link, window.location.origin).href
  try {
    await navigator.clipboard.writeText(absolute)
    copied.value = true
    window.setTimeout(() => { copied.value = false }, 1600)
  } catch { window.location.hash = current.value.deep_link.split('#')[1] || '' }
}
function humanBytes(value) {
  const size = Number(value) || 0
  if (!size) return ''
  if (size < 1024) return `${size} B`
  if (size < 1024 ** 2) return `${(size / 1024).toFixed(1)} KB`
  if (size < 1024 ** 3) return `${(size / 1024 ** 2).toFixed(1)} MB`
  return `${(size / 1024 ** 3).toFixed(2)} GB`
}
watch(() => lightbox.open, async (open) => {
  document.body.classList.toggle('lightbox-open', open)
  copied.value = false
  if (open) { await nextTick(); dialog.value?.querySelector('.lightbox-close')?.focus() }
})
watch(() => lightbox.index, () => { copied.value = false })
onMounted(() => { window.addEventListener('keydown', keydown); document.addEventListener('fullscreenchange', fullscreenChange) })
onBeforeUnmount(() => { window.removeEventListener('keydown', keydown); document.removeEventListener('fullscreenchange', fullscreenChange); document.body.classList.remove('lightbox-open') })
</script>

<template>
  <div v-if="lightbox.open" class="lightbox-overlay" @click.self="closeLightbox">
    <section ref="frame" class="lightbox-frame" :class="{ fullscreen: lightbox.fullscreen }">
      <div ref="dialog" class="lightbox-dialog" role="dialog" aria-modal="true" aria-label="Image inspection">
        <button type="button" class="lightbox-close" aria-label="Close image" @click="closeLightbox">X</button>
        <button v-if="lightbox.items.length > 1" type="button" class="lightbox-arrow lightbox-arrow--left" aria-label="Previous image" @click="changeImage(-1)">‹</button>
        <div class="lightbox-stage" :class="[`mode-${lightbox.mode}`, { dragging }]" @pointerdown="pointerDown" @pointermove="pointerMove" @pointerup="pointerUp" @pointercancel="pointerUp" @click="stageClick">
          <img :src="current.url" :srcset="current.srcset || undefined" :alt="current.alt || lightbox.alt" :style="imageStyle" draggable="false">
        </div>
        <div class="lightbox-caption" aria-live="polite">
          <strong>{{ current.title || 'untitled' }}</strong>
          <i v-if="current.date">{{ current.date }}</i>
          <p v-if="current.description">{{ current.description }}</p>
        </div>
        <button v-if="lightbox.items.length > 1" type="button" class="lightbox-arrow lightbox-arrow--right" aria-label="Next image" @click="changeImage(1)">›</button>
        <aside v-if="lightbox.metadataOpen" class="lightbox-metadata-panel">
          <header><strong>{{ current.title || 'untitled' }}</strong><button type="button" aria-label="Close metadata" @click="lightbox.metadataOpen = false">X</button></header>
          <dl>
            <div v-if="current.date"><dt>date</dt><dd>{{ current.date }}</dd></div>
            <div v-if="current.description"><dt>description</dt><dd>{{ current.description }}</dd></div>
            <div v-if="current.alt"><dt>alt text</dt><dd>{{ current.alt }}</dd></div>
            <div v-if="current.width"><dt>dimensions</dt><dd>{{ current.width }} × {{ current.height }}</dd></div>
            <div v-if="current.size_bytes"><dt>file size</dt><dd>{{ humanBytes(current.size_bytes) }}</dd></div>
            <div v-if="current.color_profile"><dt>colour profile</dt><dd>{{ current.color_profile }}</dd></div>
            <div v-if="current.processing_status"><dt>processing</dt><dd>{{ current.processing_status }}</dd></div>
            <div v-if="current.animated"><dt>animation</dt><dd>{{ current.frame_count || 'multiple' }} frames<template v-if="current.duration_ms"> · {{ (current.duration_ms / 1000).toFixed(1) }}s</template></dd></div>
            <div v-if="current.captured_at"><dt>captured</dt><dd>{{ current.captured_at }}</dd></div>
            <div v-if="current.camera"><dt>camera</dt><dd>{{ current.camera }}</dd></div>
            <div v-if="current.lens"><dt>lens</dt><dd>{{ current.lens }}</dd></div>
            <div v-if="current.exposure"><dt>exposure</dt><dd>{{ current.exposure }}</dd></div>
            <div v-if="current.iso"><dt>ISO</dt><dd>{{ current.iso }}</dd></div>
          </dl>
          <button v-if="current.deep_link" type="button" @click="copyDeepLink">{{ copied ? 'copied direct link' : 'copy direct link' }}</button>
        </aside>
        <div class="lightbox-controls">
          <button type="button" :class="{ active: lightbox.mode === 'fit' }" @click="setMode('fit')">fit</button>
          <button type="button" :class="{ active: lightbox.mode === 'actual' }" @click="setMode('actual')">actual</button>
          <button type="button" :class="{ active: lightbox.mode === 'inspect' }" @click="setMode('inspect')">inspect</button>
          <button type="button" :disabled="lightbox.mode !== 'inspect' || lightbox.zoom <= 1" @click="setZoom(lightbox.zoom - 0.25)">−</button>
          <span>{{ Math.round(lightbox.zoom * 100) }}%</span>
          <button type="button" @click="setZoom(lightbox.zoom + 0.25)">+</button>
          <button type="button" @click="lightbox.metadataOpen = !lightbox.metadataOpen">metadata</button>
          <button type="button" @click="toggleFullscreen">⌗</button>
        </div>
        <p v-if="lightbox.items.length > 1" class="lightbox-counter">{{ lightbox.index + 1 }} / {{ lightbox.items.length }}</p>
      </div>
    </section>
  </div>
</template>
