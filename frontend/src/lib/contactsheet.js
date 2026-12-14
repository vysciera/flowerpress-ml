// Contact sheets, made in the browser: lay the selected photographs out on
// printable pages, draw them on canvases from their renditions, and export
// JPEG or PNG pages or a PDF. Nothing here talks to the server, so sheets
// need no image tools on the host and the preview is live.

export const DPI = 200

// Page sizes in inches (portrait).
export const PAGES = { letter: [8.5, 11], a4: [210 / 25.4, 297 / 25.4], a3: [297 / 25.4, 420 / 25.4] }

export const LABELS = ['number', 'title', 'date', 'filename', 'dimensions']

export const PRESETS = {
  sequence: 'sequence proof',
  darkroom: 'darkroom',
  archive: 'archival catalogue',
  review: 'annotated review',
  study: 'study (three images)',
}

export function defaultOptions() {
  return {
    preset: 'sequence', page: 'letter', orientation: 'landscape', columns: 4, fit: 'contain',
    labels: ['number', 'title', 'date'], background: 'white', spacing: 'standard', margin: 'print',
    pageName: '', title: '', subtitle: '', pageNumbers: true, annotationLines: 0,
  }
}

const clampInt = (value, min, max, fallback) => {
  const n = Math.round(Number(value))
  return Number.isFinite(n) && n >= min && n <= max ? n : fallback
}

// effectiveOptions validates options and applies the preset, as the v81
// server did: a preset sets its look unless the owner changed it.
export function effectiveOptions(input = {}) {
  const o = { ...defaultOptions(), ...input }
  o.page = PAGES[o.page] ? o.page : 'letter'
  o.orientation = o.orientation === 'portrait' ? 'portrait' : 'landscape'
  o.fit = o.fit === 'crop' ? 'crop' : 'contain'
  o.background = ['white', 'black', 'transparent'].includes(o.background) ? o.background : 'white'
  o.spacing = ['compact', 'standard', 'generous'].includes(o.spacing) ? o.spacing : 'standard'
  o.margin = ['edge', 'print', 'wide'].includes(o.margin) ? o.margin : 'print'
  o.columns = clampInt(o.columns, 2, 8, 4)
  o.annotationLines = clampInt(o.annotationLines, 0, 8, 0)
  o.labels = (Array.isArray(o.labels) ? o.labels : []).filter((label) => LABELS.includes(label))
  if (!o.labels.length) o.labels = ['number', 'title', 'date']
  o.limit = 0
  switch (o.preset) {
    case 'darkroom':
      if (o.columns === 4) o.columns = 6
      o.background = 'black'
      o.spacing = 'compact'
      o.labels = ['number']
      break
    case 'archive':
      if (o.columns === 4) o.columns = 3
      o.labels = [...LABELS]
      break
    case 'review':
      if (o.columns === 4) o.columns = 3
      o.spacing = 'generous'
      o.labels = [...new Set([...o.labels, 'number', 'title'])]
      if (!o.annotationLines) o.annotationLines = 2
      break
    case 'study':
      o.columns = Math.min(o.columns, 3)
      o.spacing = 'generous'
      o.labels = [...new Set([...o.labels, 'number', 'title'])]
      o.limit = 3
      break
    default:
      o.preset = 'sequence'
  }
  return o
}

export function pageSize(page, orientation, dpi = DPI) {
  const [w, h] = PAGES[page] || PAGES.letter
  const [iw, ih] = orientation === 'landscape' ? [h, w] : [w, h]
  return { width: Math.round(iw * dpi), height: Math.round(ih * dpi), inches: [iw, ih] }
}

// labelLines are the text lines under one image (annotation lines are drawn
// as rules, not text).
export function labelLines(image, index, options) {
  const lines = []
  const has = (label) => options.labels.includes(label)
  if (has('number')) lines.push(String(index + 1).padStart(2, '0'))
  if (has('title')) lines.push(image.title || 'untitled')
  if (has('date') && image.date) lines.push(image.date)
  if (has('filename') && image.filename) lines.push(image.filename)
  if (has('dimensions') && image.width > 0 && image.height > 0) lines.push(`${image.width} × ${image.height}`)
  return lines
}

// layoutSheet places count images on pages. All sizes are canvas pixels.
export function layoutSheet(options, count, dpi = DPI) {
  const o = options
  const { width, height, inches } = pageSize(o.page, o.orientation, dpi)
  const inch = (n) => Math.round(n * dpi)
  const margin = inch({ edge: 0.3, print: 0.5, wide: 0.85 }[o.margin])
  const [gapX, gapY] = { compact: [0.06, 0.1], standard: [0.12, 0.2], generous: [0.22, 0.38] }[o.spacing].map(inch)
  const font = { name: inch(0.1), title: inch(0.2), subtitle: inch(0.11), label: inch(0.09), footer: inch(0.085) }
  const headerHeight = Math.round(font.name * 1.6 + font.title * 1.35 + font.subtitle * 1.6 + inch(0.12))
  const footerHeight = Math.round(font.footer * 2.2)
  const contentWidth = width - margin * 2
  const contentTop = margin + headerHeight
  const contentHeight = height - margin * 2 - headerHeight - footerHeight
  const cellWidth = Math.floor((contentWidth - gapX * (o.columns - 1)) / o.columns)
  const imageHeight = Math.round(cellWidth * 0.75)
  const lineHeight = Math.round(font.label * 1.4)
  const textLines = o.labels.length + o.annotationLines
  const labelHeight = textLines ? Math.round(inch(0.05) + textLines * lineHeight) : 0
  const rowHeight = imageHeight + labelHeight
  const rows = Math.max(1, Math.floor((contentHeight + gapY) / (rowHeight + gapY)))
  const perPage = rows * o.columns
  const pages = Math.max(1, Math.ceil(count / perPage))
  const cell = (index) => {
    const onPage = index % perPage
    return {
      page: Math.floor(index / perPage),
      x: margin + (onPage % o.columns) * (cellWidth + gapX),
      y: contentTop + Math.floor(onPage / o.columns) * (rowHeight + gapY),
    }
  }
  return { width, height, inches, dpi, margin, gapX, gapY, font, headerHeight, footerHeight, contentWidth, contentTop,
    contentHeight, cellWidth, imageHeight, lineHeight, labelHeight, rowHeight, rows, columns: o.columns, perPage, pages, cell }
}

// pickSource chooses the smallest rendition at least as wide as the tile.
export function pickSource(image, tileWidth) {
  const sources = [...(image.sources || [])].filter((s) => s.url).sort((a, b) => a.width - b.width)
  return (sources.find((s) => s.width >= tileWidth) || sources[sources.length - 1])?.url || image.url
}

export function loadImage(url) {
  return new Promise((resolve, reject) => {
    const img = new Image()
    img.decoding = 'async'
    img.onload = () => resolve(img)
    img.onerror = () => reject(new Error(`couldn't load ${url}`))
    img.src = url
  })
}

const palette = (background) => background === 'black'
  ? { paper: '#111111', ink: '#f2f2f2', muted: '#9a9a9a', rule: '#4a4a4a' }
  : { paper: '#ffffff', ink: '#111111', muted: '#666666', rule: '#bbbbbb' }

const MONO = 'ui-monospace, "SF Mono", Menlo, Consolas, monospace'
const SERIF = 'Georgia, "Iowan Old Style", "Times New Roman", serif'

function fitText(ctx, text, width) {
  if (ctx.measureText(text).width <= width) return text
  let lo = 0
  let hi = text.length
  while (lo < hi) {
    const mid = Math.ceil((lo + hi) / 2)
    if (ctx.measureText(`${text.slice(0, mid)}…`).width <= width) lo = mid
    else hi = mid - 1
  }
  return `${text.slice(0, lo)}…`
}

function drawTile(ctx, img, x, y, w, h, fit, focal) {
  const iw = img.naturalWidth || img.width
  const ih = img.naturalHeight || img.height
  if (!iw || !ih) return
  if (fit === 'crop') {
    const scale = Math.max(w / iw, h / ih)
    const sw = w / scale
    const sh = h / scale
    const fx = (Number(focal?.x) || 50) / 100
    const fy = (Number(focal?.y) || 50) / 100
    const sx = Math.min(Math.max(iw * fx - sw / 2, 0), iw - sw)
    const sy = Math.min(Math.max(ih * fy - sh / 2, 0), ih - sh)
    ctx.drawImage(img, sx, sy, sw, sh, x, y, w, h)
    return
  }
  const scale = Math.min(w / iw, h / ih)
  const dw = iw * scale
  const dh = ih * scale
  ctx.drawImage(img, x + (w - dw) / 2, y + (h - dh) / 2, dw, dh)
}

// drawPage draws one page. images are the sheet's images in order (with
// title, date, filename, width, height, focal_x/y); loaded maps their ids to
// decoded images (a missing entry draws an empty frame).
export function drawPage(ctx, layout, pageIndex, images, loaded, options, meta = {}) {
  const L = layout
  const c = palette(options.background)
  ctx.save()
  ctx.clearRect(0, 0, L.width, L.height)
  if (options.background !== 'transparent') {
    ctx.fillStyle = c.paper
    ctx.fillRect(0, 0, L.width, L.height)
  }
  ctx.textBaseline = 'alphabetic'
  // Header.
  let y = L.margin + L.font.name
  ctx.fillStyle = c.muted
  ctx.font = `${L.font.name}px ${MONO}`
  ctx.fillText(fitText(ctx, meta.pageName || '', L.contentWidth), L.margin, y)
  y += Math.round(L.font.title * 1.4)
  ctx.fillStyle = c.ink
  ctx.font = `${L.font.title}px ${SERIF}`
  ctx.fillText(fitText(ctx, meta.title || '', L.contentWidth), L.margin, y)
  y += Math.round(L.font.subtitle * 1.6)
  ctx.fillStyle = c.muted
  ctx.font = `${L.font.subtitle}px ${MONO}`
  ctx.fillText(fitText(ctx, meta.subtitle || '', L.contentWidth), L.margin, y)
  // Cells.
  const first = pageIndex * L.perPage
  const last = Math.min(images.length, first + L.perPage)
  for (let index = first; index < last; index += 1) {
    const image = images[index]
    const { x, y: top } = L.cell(index)
    const img = loaded.get(String(image.id))
    if (img) {
      drawTile(ctx, img, x, top, L.cellWidth, L.imageHeight, options.fit, { x: image.focal_x, y: image.focal_y })
    } else {
      ctx.strokeStyle = c.rule
      ctx.lineWidth = 2
      ctx.strokeRect(x + 1, top + 1, L.cellWidth - 2, L.imageHeight - 2)
    }
    let ly = top + L.imageHeight + Math.round(L.lineHeight * 0.95)
    labelLines(image, index, options).forEach((line, n) => {
      ctx.fillStyle = n === 0 ? c.ink : c.muted
      ctx.font = `${n === 0 && options.labels.includes('number') ? '600 ' : ''}${L.font.label}px ${MONO}`
      ctx.fillText(fitText(ctx, line, L.cellWidth), x, ly)
      ly += L.lineHeight
    })
    ctx.strokeStyle = c.rule
    ctx.lineWidth = Math.max(1, Math.round(L.dpi / 150))
    for (let n = 0; n < options.annotationLines; n += 1) {
      const ry = ly - Math.round(L.lineHeight * 0.25)
      ctx.beginPath()
      ctx.moveTo(x, ry)
      ctx.lineTo(x + L.cellWidth, ry)
      ctx.stroke()
      ly += L.lineHeight
    }
  }
  // Footer.
  ctx.fillStyle = c.muted
  ctx.font = `${L.font.footer}px ${MONO}`
  const parts = [`${images.length} image${images.length === 1 ? '' : 's'}`, `generated ${meta.date || ''}`]
  if (options.pageNumbers) parts.unshift(`page ${pageIndex + 1} / ${L.pages}`)
  const footer = parts.join(' · ')
  ctx.textAlign = 'right'
  ctx.fillText(footer, L.width - L.margin, L.height - L.margin)
  ctx.restore()
}

// sheetImages applies the preset's limit.
export function sheetImages(images, options) {
  return options.limit ? images.slice(0, options.limit) : images
}

// renderSheet draws every page onto new canvases.
export async function renderSheet(images, options, meta = {}, dpi = DPI) {
  const list = sheetImages(images, options)
  const layout = layoutSheet(options, list.length, dpi)
  const loaded = new Map()
  const failed = []
  await Promise.all(list.map(async (image) => {
    try {
      loaded.set(String(image.id), await loadImage(pickSource(image, layout.cellWidth)))
    } catch {
      failed.push(image)
    }
  }))
  const canvases = []
  for (let page = 0; page < layout.pages; page += 1) {
    const canvas = document.createElement('canvas')
    canvas.width = layout.width
    canvas.height = layout.height
    drawPage(canvas.getContext('2d'), layout, page, list, loaded, options, meta)
    canvases.push(canvas)
  }
  return { canvases, layout, failed }
}

export function canvasBlob(canvas, type = 'image/jpeg', quality = 0.92) {
  return new Promise((resolve, reject) => canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error('the page could not be encoded'))), type, quality))
}

// JPEG pages are always on paper: a transparent sheet gets white.
export async function jpegBytes(canvas) {
  let source = canvas
  if (canvas.getContext('2d').getImageData(0, 0, 1, 1).data[3] < 255) {
    source = document.createElement('canvas')
    source.width = canvas.width
    source.height = canvas.height
    const ctx = source.getContext('2d')
    ctx.fillStyle = '#ffffff'
    ctx.fillRect(0, 0, source.width, source.height)
    ctx.drawImage(canvas, 0, 0)
  }
  return new Uint8Array(await (await canvasBlob(source, 'image/jpeg', 0.92)).arrayBuffer())
}

// buildPDF wraps JPEG pages into a PDF, each filling a page of the given
// size in inches. It needs nothing but the JPEG bytes and their pixel sizes.
export function buildPDF(pages, inches) {
  const encoder = new TextEncoder()
  const chunks = []
  const offsets = []
  let length = 0
  const push = (part) => {
    const bytes = typeof part === 'string' ? encoder.encode(part) : part
    chunks.push(bytes)
    length += bytes.length
  }
  const object = (n, body) => {
    offsets[n] = length
    push(`${n} 0 obj\n`)
    body()
    push('\nendobj\n')
  }
  const [pw, ph] = inches.map((n) => Math.round(n * 72 * 100) / 100)
  push('%PDF-1.4\n%âãÏÓ\n')
  const kids = pages.map((_page, i) => `${3 + i * 3} 0 R`).join(' ')
  object(1, () => push('<< /Type /Catalog /Pages 2 0 R >>'))
  object(2, () => push(`<< /Type /Pages /Kids [${kids}] /Count ${pages.length} >>`))
  pages.forEach((page, i) => {
    const pageObj = 3 + i * 3
    const content = `q ${pw} 0 0 ${ph} 0 0 cm /Im0 Do Q`
    object(pageObj, () => push(`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 ${pw} ${ph}] /Resources << /XObject << /Im0 ${pageObj + 2} 0 R >> >> /Contents ${pageObj + 1} 0 R >>`))
    object(pageObj + 1, () => push(`<< /Length ${content.length} >>\nstream\n${content}\nendstream`))
    object(pageObj + 2, () => {
      push(`<< /Type /XObject /Subtype /Image /Width ${page.width} /Height ${page.height} /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length ${page.jpeg.length} >>\nstream\n`)
      push(page.jpeg)
      push('\nendstream')
    })
  })
  const count = 3 + pages.length * 3
  const xref = length
  push(`xref\n0 ${count}\n0000000000 65535 f \n`)
  for (let n = 1; n < count; n += 1) push(`${String(offsets[n]).padStart(10, '0')} 00000 n \n`)
  push(`trailer\n<< /Size ${count} /Root 1 0 R >>\nstartxref\n${xref}\n%%EOF\n`)
  const out = new Uint8Array(length)
  let at = 0
  for (const chunk of chunks) {
    out.set(chunk, at)
    at += chunk.length
  }
  return out
}

export function download(blob, filename) {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
}
