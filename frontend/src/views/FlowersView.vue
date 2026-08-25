<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'

const ambientFlowers = ref([])
const centerRotation = ref(0)
const centerSpinMs = ref(780)
const centerCanvas = ref(null)

let spawnTimer = 0
let flowerID = 0
const removalTimers = new Set()

function between(min, max) {
  return min + Math.random() * (max - min)
}


function drawCenterFlower() {
  const canvas = centerCanvas.value
  if (!canvas) return

  const button = canvas.closest('.center-flower')
  const buttonStyle = button ? window.getComputedStyle(button) : null
  const fontFamily = buttonStyle?.fontFamily || 'sans-serif'
  const cssSize = 280
  const fontSize = 208
  const dpr = Math.max(1, window.devicePixelRatio || 1)

  canvas.width = Math.round(cssSize * dpr)
  canvas.height = Math.round(cssSize * dpr)
  canvas.style.width = `${cssSize}px`
  canvas.style.height = `${cssSize}px`

  const ctx = canvas.getContext('2d')
  if (!ctx) return

  // Render once to an unrotated scratch canvas, then center the actual
  // painted alpha mass rather than the font's em box. This keeps the
  // asymmetrical Flowerpress glyph visually pinned to the rotation axis.
  const scratch = document.createElement('canvas')
  scratch.width = cssSize
  scratch.height = cssSize
  const scratchCtx = scratch.getContext('2d', { willReadFrequently: true })
  if (!scratchCtx) return

  scratchCtx.clearRect(0, 0, cssSize, cssSize)
  scratchCtx.fillStyle = '#111'
  scratchCtx.font = `${fontSize}px ${fontFamily}`
  scratchCtx.textAlign = 'center'
  scratchCtx.textBaseline = 'middle'
  scratchCtx.fillText('𖧷', cssSize / 2, cssSize / 2)

  const pixels = scratchCtx.getImageData(0, 0, cssSize, cssSize).data
  let weight = 0
  let weightedX = 0
  let weightedY = 0
  for (let y = 0; y < cssSize; y += 1) {
    for (let x = 0; x < cssSize; x += 1) {
      const alpha = pixels[((y * cssSize) + x) * 4 + 3]
      if (!alpha) continue
      weight += alpha
      weightedX += x * alpha
      weightedY += y * alpha
    }
  }

  const paintedCenterX = weight ? weightedX / weight : cssSize / 2
  const paintedCenterY = weight ? weightedY / weight : cssSize / 2
  const offsetX = (cssSize / 2) - paintedCenterX
  const offsetY = (cssSize / 2) - paintedCenterY

  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
  ctx.clearRect(0, 0, cssSize, cssSize)
  ctx.drawImage(scratch, offsetX, offsetY)
}

function spinCenter() {
  const direction = Math.random() < 0.5 ? -1 : 1
  centerSpinMs.value = Math.round(between(1500, 2000))
  centerRotation.value += direction * 360
}

const centerStyle = computed(() => ({
  transform: `rotate(${centerRotation.value}deg)`,
  transitionDuration: `${centerSpinMs.value}ms`,
}))

function removeAmbientFlower(id) {
  ambientFlowers.value = ambientFlowers.value.filter((flower) => flower.id !== id)
}

function spawnAmbientFlower() {
  if (document.hidden) return

  const id = ++flowerID
  const lifetime = Math.round(between(7200, 14000))
  const startRotation = Math.round(between(-80, 80))
  const turn = (Math.random() < 0.5 ? -1 : 1) * between(35, 150)

  ambientFlowers.value.push({
    id,
    x: between(-2, 102),
    y: between(-3, 103),
    size: between(20, 74),
    opacity: between(0.16, 0.5),
    lifetime,
    startRotation,
    endRotation: startRotation + turn,
    driftX: between(-36, 36),
    driftY: between(-42, 22),
  })

  if (ambientFlowers.value.length > 30) {
    ambientFlowers.value.splice(0, ambientFlowers.value.length - 30)
  }

  const timer = window.setTimeout(() => {
    removeAmbientFlower(id)
    removalTimers.delete(timer)
  }, lifetime + 250)
  removalTimers.add(timer)
}

function scheduleNextFlower(delay = Math.round(between(700, 1900))) {
  window.clearTimeout(spawnTimer)
  spawnTimer = window.setTimeout(() => {
    spawnTimer = 0
    spawnAmbientFlower()
    scheduleNextFlower()
  }, delay)
}

function ambientStyle(flower) {
  return {
    left: `${flower.x}vw`,
    top: `${flower.y}vh`,
    fontSize: `${flower.size}px`,
    '--flower-opacity': flower.opacity,
    '--flower-life': `${flower.lifetime}ms`,
    '--flower-start': `${flower.startRotation}deg`,
    '--flower-end': `${flower.endRotation}deg`,
    '--flower-drift-x': `${flower.driftX}px`,
    '--flower-drift-y': `${flower.driftY}px`,
  }
}

function handleVisibilityChange() {
  if (document.hidden) {
    window.clearTimeout(spawnTimer)
    spawnTimer = 0
    return
  }
  if (!spawnTimer) scheduleNextFlower(500)
}

onMounted(() => {
  nextTick(() => {
    drawCenterFlower()
    document.fonts?.ready?.then(drawCenterFlower)
  })
  scheduleNextFlower(500)
  document.addEventListener('visibilitychange', handleVisibilityChange)
})

onBeforeUnmount(() => {
  window.clearTimeout(spawnTimer)
  spawnTimer = 0
  removalTimers.forEach((timer) => window.clearTimeout(timer))
  removalTimers.clear()
  document.removeEventListener('visibilitychange', handleVisibilityChange)
})
</script>

<template>
  <section class="flowers-page" aria-label="flowers">
    <Teleport to="body">
      <div class="flowers-field" aria-hidden="true">
        <span
          v-for="flower in ambientFlowers"
          :key="flower.id"
          class="ambient-flower"
          :style="ambientStyle(flower)"
        >𖧷</span>
      </div>
    </Teleport>

    <button
      type="button"
      class="center-flower"
      aria-label="spin flower"
      @click="spinCenter"
    >
      <canvas ref="centerCanvas" class="center-flower-rotor" :style="centerStyle" aria-hidden="true"></canvas>
    </button>
  </section>
</template>

<style scoped>
.flowers-page {
  position: relative;
  display: grid;
  place-items: center;
  min-height: clamp(620px, calc(100vh - 185px), 880px);
  isolation: isolate;
}

.flowers-field {
  position: fixed;
  inset: 0;
  z-index: 20;
  overflow: visible;
  pointer-events: none;
}

.center-flower {
  position: relative;
  z-index: 21;
  width: 280px;
  height: 280px;
  padding: 0;
  border: 0;
  border-radius: 50%;
  background: transparent;
  color: #111;
  font: inherit;
  cursor: pointer;
  user-select: none;
}

.center-flower-rotor {
  position: absolute;
  left: 50%;
  top: 50%;
  display: block;
  width: 280px;
  height: 280px;
  transform-origin: 50% 50%;
  translate: -50% -50%;
  transition-property: transform;
  transition-timing-function: cubic-bezier(.2, .78, .24, 1);
  will-change: transform;
  pointer-events: none;
}

.center-flower:hover,
.center-flower:focus-visible {
  background: transparent;
  color: #111;
}

.center-flower:focus-visible {
  outline: 1px dashed #777;
  outline-offset: 10px;
}

.center-flower:active {
  background: transparent;
}

.ambient-flower {
  position: absolute;
  display: block;
  color: #111;
  line-height: 1;
  opacity: 0;
  transform-origin: center;
  animation: ambient-flower var(--flower-life) ease-in-out forwards;
  will-change: transform, opacity;
}

@keyframes ambient-flower {
  0% {
    opacity: 0;
    transform: translate(-50%, -50%) rotate(var(--flower-start)) scale(.18);
  }
  13% {
    opacity: var(--flower-opacity);
    transform: translate(-50%, -50%) rotate(var(--flower-start)) scale(1);
  }
  72% {
    opacity: var(--flower-opacity);
  }
  100% {
    opacity: 0;
    transform:
      translate(
        calc(-50% + var(--flower-drift-x)),
        calc(-50% + var(--flower-drift-y))
      )
      rotate(var(--flower-end))
      scale(.76);
  }
}

@media (prefers-reduced-motion: reduce) {
  .center-flower-rotor {
    transition-duration: 1ms !important;
  }

  .ambient-flower {
    animation-name: ambient-flower-reduced;
  }

  @keyframes ambient-flower-reduced {
    0%, 100% { opacity: 0; transform: translate(-50%, -50%) scale(.9); }
    15%, 75% { opacity: var(--flower-opacity); transform: translate(-50%, -50%) scale(1); }
  }
}
</style>
