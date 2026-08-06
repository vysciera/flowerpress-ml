import { nextTick, reactive } from 'vue'

export const lightbox = reactive({
  open: false,
  items: [],
  index: 0,
  alt: '',
  mode: 'fit',
  zoom: 1,
  panX: 0,
  panY: 0,
  fullscreen: false,
  metadataOpen: false,
  trigger: null,
})

function normalizeItem(item, alt) {
  const reducedMotion = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches || false
  if (typeof item === 'string') return { url: item, alt, title: 'untitled', description: '', date: '', deep_link: '' }
  return {
    id: item?.id || '',
    url: reducedMotion && item?.animated && item?.poster_url ? item.poster_url : (item?.url || item?.src || ''),
    original_url: item?.url || item?.src || '',
    srcset: item?.srcset || '',
    sources: item?.sources || [],
    alt: item?.alt_text || item?.alt || alt,
    title: String(item?.title || '').trim() || 'untitled',
    description: item?.description || '',
    date: item?.date || '',
    deep_link: item?.deep_link || '',
    focal_x: Number(item?.focal_x) || 50,
    focal_y: Number(item?.focal_y) || 50,
    width: Number(item?.width) || 0,
    height: Number(item?.height) || 0,
    size_bytes: Number(item?.size_bytes) || 0,
    color_profile: item?.color_profile || '',
    processing_status: item?.processing_status || '',
    captured_at: item?.captured_at || '',
    camera: item?.camera || '',
    lens: item?.lens || '',
    exposure: item?.exposure || '',
    iso: item?.iso || '',
    animated: Boolean(item?.animated),
    frame_count: Number(item?.frame_count) || 0,
    duration_ms: Number(item?.duration_ms) || 0,
    poster_url: item?.poster_url || '',
  }
}

function preloadAround(index) {
  if (!lightbox.items.length) return
  for (const offset of [-1, 1]) {
    const item = lightbox.items[(index + offset + lightbox.items.length) % lightbox.items.length]
    if (!item?.url) continue
    const image = new Image()
    image.srcset = item.srcset || ''
    image.src = item.url
  }
}

export function openLightbox(images, index = 0, alt = '', trigger = document.activeElement) {
  const source = Array.isArray(images) ? images : [images]
  const items = source.map((item) => normalizeItem(item, alt)).filter((item) => item.url)
  if (!items.length) return
  Object.assign(lightbox, {
    open: true,
    items,
    index: Math.min(Math.max(index, 0), items.length - 1),
    alt,
    mode: 'fit',
    zoom: 1,
    panX: 0,
    panY: 0,
    metadataOpen: false,
    trigger,
  })
  preloadAround(lightbox.index)
}

export function closeLightbox() {
  lightbox.open = false
  lightbox.items = []
  lightbox.mode = 'fit'
  lightbox.zoom = 1
  lightbox.panX = 0
  lightbox.panY = 0
  if (document.fullscreenElement) document.exitFullscreen().catch(() => {})
  nextTick(() => lightbox.trigger?.focus?.())
}

export function setMode(mode) {
  lightbox.mode = ['fit', 'actual', 'inspect'].includes(mode) ? mode : 'fit'
  lightbox.zoom = mode === 'inspect' ? Math.max(lightbox.zoom, 2) : 1
  lightbox.panX = 0
  lightbox.panY = 0
}

export function setZoom(value) {
  lightbox.mode = value > 1 ? 'inspect' : 'fit'
  lightbox.zoom = Math.min(8, Math.max(1, Math.round(value * 100) / 100))
  if (lightbox.zoom === 1) {
    lightbox.panX = 0
    lightbox.panY = 0
  }
}

export function changeImage(delta) {
  if (lightbox.items.length < 2) return
  lightbox.index = (lightbox.index + delta + lightbox.items.length) % lightbox.items.length
  lightbox.mode = 'fit'
  lightbox.zoom = 1
  lightbox.panX = 0
  lightbox.panY = 0
  preloadAround(lightbox.index)
}
