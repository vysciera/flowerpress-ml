export const defaultLaboratory = Object.freeze({
  preset: 'minimal',
  motion: 'continuous',
  rules: 'solid',
  speed: 'slow',
  rotation_minutes: 60,
  rotation_strategy: 'shuffle-bag',
  segment_seconds: 8,
  motd_position: 'after',
  motd_chance: 100,
  show_motd_alone: false,
  show_rank: false,
  fields: ['title', 'artist', 'album'],
  separator: '𖧷',
  label_text: '',
  prefix: '',
  suffix: '',
  case_mode: 'preserve',
  direction: 'left',
  scroll_seconds: 48,
  gap_rem: 6,
  rule_weight: 1,
  rule_inset: 0,
  strip_padding: 12,
  hover_effect: 'invert',
  link_style: 'flower-label',
  custom_template: '{title} — {artist} · {album} 𖧷 {motd}',
})

const validFields = new Set(['title', 'artist', 'album'])

export function normalizeLaboratory(value = {}) {
  const source = value && typeof value === 'object' ? value : {}
  const fields = Array.isArray(source.fields)
    ? source.fields.filter((field, index, list) => validFields.has(field) && list.indexOf(field) === index)
    : []
  return {
    ...defaultLaboratory,
    ...source,
    fields: fields.length ? fields : [...defaultLaboratory.fields],
    rotation_minutes: clampNumber(source.rotation_minutes, 1, 1440, defaultLaboratory.rotation_minutes),
    segment_seconds: clampNumber(source.segment_seconds, 2, 120, defaultLaboratory.segment_seconds),
    motd_chance: clampNumber(source.motd_chance, 1, 100, defaultLaboratory.motd_chance),
    scroll_seconds: clampNumber(source.scroll_seconds, 8, 180, speedSeconds(source.speed)),
    gap_rem: clampNumber(source.gap_rem, 2, 24, defaultLaboratory.gap_rem),
    rule_weight: clampNumber(source.rule_weight, 1, 4, defaultLaboratory.rule_weight),
    rule_inset: clampNumber(source.rule_inset, 0, 20, defaultLaboratory.rule_inset),
    strip_padding: clampNumber(source.strip_padding, 6, 32, defaultLaboratory.strip_padding),
  }
}

function clampNumber(value, min, max, fallback) {
  const number = Number(value)
  if (!Number.isFinite(number)) return fallback
  return Math.min(max, Math.max(min, number))
}

function speedSeconds(speed) {
  if (speed === 'quick') return 16
  if (speed === 'medium') return 28
  return 48
}

function fieldValue(track, field) {
  if (!track) return ''
  if (field === 'title') return String(track.track_name || '').trim()
  if (field === 'artist') return String(track.artist || '').trim()
  if (field === 'album') return String(track.album || '').trim()
  return ''
}

function applyCase(value, mode) {
  if (mode === 'lowercase') return value.toLocaleLowerCase()
  if (mode === 'uppercase') return value.toLocaleUpperCase()
  return value
}

function compact(value) {
  return String(value || '')
    .replace(/\s+/g, ' ')
    .replace(/\s+([·/\]])/g, ' $1')
    .replace(/([\[(/])\s+/g, '$1 ')
    .replace(/(?:\s+[·/—-])?\s*$/g, '')
    .trim()
}

export function formattedTrack(track, laboratory = {}) {
  if (!track) return ''
  const lab = normalizeLaboratory(laboratory)
  const values = lab.fields.map((field) => ({ field, value: fieldValue(track, field) })).filter((item) => item.value)
  let line = ''
  const order = values.map((item) => item.field).join('-')
  if (order === 'title-artist-album') {
    line = values[0]?.value || ''
    const artist = values.find((item) => item.field === 'artist')?.value
    const album = values.find((item) => item.field === 'album')?.value
    if (artist) line += `${line ? ' — ' : ''}${artist}`
    if (album) line += `${line ? ' · ' : ''}${album}`
  } else {
    line = values.map((item) => item.value).join(` ${lab.separator} `)
  }
  if (lab.show_rank && Number(track.rank) > 0) line = `${String(track.rank).padStart(2, '0')} / ${line}`
  if (lab.label_text) line = `${lab.label_text} / ${line}`
  if (lab.prefix) line = `${lab.prefix} ${line}`
  if (lab.suffix) line = `${line} ${lab.suffix}`
  return applyCase(compact(line), lab.case_mode)
}

export function composeLine(track, motd = '', laboratory = {}) {
  const lab = normalizeLaboratory(laboratory)
  const separator = ` ${lab.separator} `
  const title = fieldValue(track, 'title')
  const artist = fieldValue(track, 'artist')
  const album = fieldValue(track, 'album')
  const base = formattedTrack(track, lab)
  const message = applyCase(compact(motd), lab.case_mode)
  let line = base

  if (!track && lab.show_motd_alone) line = message
  else if (!track) line = ''
  else if (lab.preset === 'divided') line = lab.fields.map((field) => fieldValue(track, field)).filter(Boolean).join(separator)
  else if (lab.preset === 'transmission') line = `${lab.label_text || 'listening'} / ${title}${artist ? ` — ${artist}` : ''}`
  else if (lab.preset === 'motd-leading' && message) line = `${message}${separator}${base}`
  else if ((lab.preset === 'motd-trailing' || lab.preset === 'weekly-train') && message) line = `${base}${separator}${message}`
  else if (lab.preset === 'segmented') line = lab.fields.map((field) => fieldValue(track, field)).filter(Boolean).map((value) => `[ ${value} ]`).join(separator)
  else if (lab.preset === 'signal') line = `TRACK${separator}${title}${artist ? ` / ${artist}` : ''}${album ? ` / ${album}` : ''}`
  else if (lab.preset === 'custom') {
    line = String(lab.custom_template || defaultLaboratory.custom_template)
      .replaceAll('{title}', title)
      .replaceAll('{artist}', artist)
      .replaceAll('{album}', album)
      .replaceAll('{motd}', message)
      .replaceAll('{rank}', Number(track?.rank) > 0 ? String(track.rank) : '')
      .replaceAll('{flower}', lab.separator)
      .replaceAll('{label}', lab.label_text || '')
  } else if (lab.motd_position === 'before' && message) line = `${message}${separator}${base}`
  else if (lab.motd_position === 'after' && message) line = `${base}${separator}${message}`
  else if (lab.motd_position === 'alternate' && message) line = `${base}${separator}${message}`

  return applyCase(compact(line), lab.case_mode)
}

export function alternatingSegments(track, motd = '', laboratory = {}) {
  const lab = normalizeLaboratory(laboratory)
  const segments = lab.fields.map((field) => fieldValue(track, field)).filter(Boolean)
  if (lab.show_rank && Number(track?.rank) > 0) segments.unshift(`weekly ${String(track.rank).padStart(2, '0')}`)
  if (lab.label_text) segments.unshift(lab.label_text)
  if (motd && lab.motd_position !== 'hidden') segments.push(motd)
  if (!segments.length && motd && lab.show_motd_alone) segments.push(motd)
  return segments.map((segment) => applyCase(compact(segment), lab.case_mode))
}

export function trainLine(tracks = [], motds = [], laboratory = {}) {
  const lab = normalizeLaboratory(laboratory)
  const separator = ` ${lab.separator} `
  const lines = []
  tracks.forEach((track, index) => {
    const motd = motds.length ? motds[index % motds.length] : ''
    lines.push(composeLine(track, motd, { ...lab, preset: lab.preset === 'weekly-train' ? 'motd-trailing' : lab.preset }))
  })
  if (!lines.length && lab.show_motd_alone) lines.push(...motds)
  return compact(lines.filter(Boolean).join(separator))
}

export function transmissionStyle(laboratory = {}) {
  const lab = normalizeLaboratory(laboratory)
  return {
    '--transmission-scroll-seconds': `${lab.scroll_seconds}s`,
    '--transmission-gap': `${lab.gap_rem}rem`,
    '--transmission-rule-weight': `${lab.rule_weight}px`,
    '--transmission-rule-inset': `${lab.rule_inset}%`,
    '--transmission-padding': `${lab.strip_padding}px`,
  }
}
