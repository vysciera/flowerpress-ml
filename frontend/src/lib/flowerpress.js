// The bridge between the rewritten API and the components. Witness views
// (nodes behind the membrane) are adapted into the shapes the public
// components have always rendered, so the visual language stays as it was.
import { api } from './api.js'

const TYPES = { project: { document: 'Document', photographic: 'Photographic' }, article: 'Article', artifact: 'Artifact', application: 'Application', exhibition: 'Exhibition', photograph: 'Photograph' }

export function typeOf(kind, form) {
  const entry = TYPES[kind]
  return typeof entry === 'object' ? (entry[form] || 'Document') : (entry || 'Document')
}

export function kindForType(type) {
  switch (String(type || '').toLowerCase()) {
    case 'photographic': return { kind: 'project', form: 'photographic' }
    case 'article': return { kind: 'article', form: 'paged' }
    case 'artifact': return { kind: 'artifact', form: 'image' }
    case 'application': return { kind: 'application', form: '' }
    case 'exhibition': return { kind: 'exhibition', form: '' }
    default: return { kind: 'project', form: 'document' }
  }
}

// Views use dashes in the API and underscores in the components.
export const viewToProfile = (view) => String(view || '').replaceAll('-', '_')
export const profileToView = (profile) => String(profile || '').replaceAll('_', '-')

const LAYOUTS = { single: 'Single', diptych: 'Side by side', 'diptych-stacked': 'Stacked', triptych: 'Triptych' }

export function adaptImage(image) {
  if (!image) return null
  const exif = image.exif || {}
  return {
    id: image.id,
    url: image.url,
    full_url: image.full_url || image.url,
    title: image.title || '',
    description: image.caption || '',
    date: image.date || '',
    alt_text: image.alt || image.title || '',
    focal_x: image.focal_x ?? 50,
    focal_y: image.focal_y ?? 50,
    width: image.width || 0,
    height: image.height || 0,
    srcset: image.srcset || '',
    sources: image.sources || [],
    animated: Boolean(image.animated),
    poster_url: image.poster_url || '',
    processing_status: image.pending ? 'pending' : 'ready',
    deep_link: image.deep_link || '',
    article_layout: image.layout || 'center',
    display_width: image.display_width || 'large',
    hide_info: Boolean(image.hide_info),
    camera: exif.camera || '',
    lens: exif.lens || '',
    exposure: exif.exposure || '',
    iso: exif.iso || '',
    aperture: exif.aperture || '',
    focal_length: exif.focal_length || '',
    captured_at: exif.captured_at || '',
  }
}

// Spreads arrive as "joined to previous" flags; components group by spread_id.
export function adaptImages(images = []) {
  const out = []
  let group = null
  images.forEach((image, index) => {
    const adapted = adaptImage(image)
    if (image.joined && group) {
      group.members.push(adapted)
    } else {
      group = { id: `spread-${index + 1}`, note: image.note || '', members: [adapted] }
    }
    adapted._group = group
    out.push(adapted)
  })
  for (const image of out) {
    const g = image._group
    delete image._group
    if (g.members.length > 1) {
      image.spread_id = g.id
      image.spread_note = g.note
      image.spread_prose_enabled = Boolean(g.note)
    }
  }
  return out
}

export function adaptAsset(asset) {
  const audio = asset.display === 'audio'
  return {
    id: asset.id,
    kind: audio ? 'audio' : 'file',
    format: asset.format,
    title: asset.title || asset.name || '',
    description: asset.caption || '',
    date: asset.date || '',
    original_name: asset.name || '',
    mime_type: asset.mime,
    size_bytes: asset.size,
    url: asset.url,
    playback_url: asset.playback_url || (audio ? asset.url : ''),
    download_url: `${asset.url}?download=1`,
    duration_seconds: (asset.duration_ms || 0) / 1000,
    page_count: asset.pages || 0,
    display_mode: asset.display,
    download_enabled: true,
  }
}

// A card or list entry, in the v81 PublicProject shape the lists render.
export function adaptSummary(node) {
  if (!node || node.hidden) return { hidden: true, title: '', link_url: '' }
  const cover = adaptImage(node.cover)
  return {
    id: node.key,
    resource_name: node.key,
    slug: node.key,
    kind: node.kind,
    form: node.form,
    title: node.title || '',
    description: node.summary || '',
    date_year: node.date || '',
    type: typeOf(node.kind, node.form),
    link_url: node.url || '',
    thumbnail_url: cover?.url || '',
    image_url: cover?.url || '',
    thumbnail_image: cover,
    password_protected: Boolean(node.locked),
    images: cover ? [cover] : [],
    image_urls: cover ? [cover.url] : [],
  }
}

// A full page.
export function adaptNode(node) {
  const base = adaptSummary(node)
  const attrs = node.attributes || {}
  const views = attrs.views || {}
  const images = adaptImages(node.images || [])
  const relations = node.relations || []
  const pick = (kind, direction) => relations.filter((r) => r.kind === kind && (!direction || r.direction === direction)).map((r) => ({ ...adaptSummary(r.node), _label: r.label }))
  return {
    ...base,
    text: node.body || '',
    password_hint: node.password_hint || '',
    presentation_profile: node.kind === 'project' && node.form === 'photographic' ? viewToProfile(views.default || 'slideshow') : (node.kind === 'project' ? 'standard' : ''),
    alternate_presentations: (views.alternates || []).map(viewToProfile),
    photographic_grid_columns: attrs.grid_columns || 0,
    reading_mode: node.kind === 'article' ? (node.form === 'continuous' ? 'Continuous' : 'Paged') : '',
    artifact_layout: LAYOUTS[attrs.layout] || '',
    artifact_subtype: node.kind === 'artifact' ? node.form : '',
    show_artifact_image_info: !attrs.hide_image_info,
    show_backlinks: !attrs.hide_backlinks,
    application_url: attrs.url || '',
    application_status: attrs.status?.state || '',
    application_checked_at: attrs.status?.checked_at || '',
    starts_at: attrs.starts_at || '',
    ends_at: attrs.ends_at || '',
    venue: attrs.venue || '',
    images,
    image_urls: images.map((image) => image.url),
    assets: (node.assets || []).map(adaptAsset),
    items: (node.items || []).map((item) => ({ ...adaptSummary(item.node), caption: item.caption || '', note: item.note || '' })),
    references: node.references || {},
    relations,
    related: pick('relates'),
    previous: pick('precedes', 'in')[0] || null,
    next: pick('precedes', 'out')[0] || null,
    derived_from: pick('derives', 'out'),
    sources_of: pick('derives', 'in'),
    backlinks: (node.backlinks || []).map(adaptSummary),
    discovery: node.discovery || {},
    publication: { published_at: node.published_at || null },
    updated_at: node.updated_at,
    review: Boolean(node.review),
    locked: Boolean(node.locked),
  }
}

function reviewSuffix(review) {
  return review ? `?review=${encodeURIComponent(review)}` : ''
}

export const witness = {
  async nodes(kind = '') {
    const data = await api(`/api/w/nodes${kind ? `?kind=${encodeURIComponent(kind)}` : ''}`)
    return (data.nodes || []).map(adaptSummary)
  },
  async node(ref, review = '') {
    return adaptNode(await api(`/api/w/nodes/${encodeURIComponent(ref)}${reviewSuffix(review)}`, { cache: 'no-store' }))
  },
  async unlock(ref, password) {
    return api(`/api/w/nodes/${encodeURIComponent(ref)}/unlock`, { method: 'POST', body: JSON.stringify({ password }), busyMessage: 'unlocking...' })
  },
  site: () => api('/api/w/site'),
  about: () => api('/api/w/about'),
  house: () => api('/api/w/house'),
  listening: () => api('/api/w/listening'),
}

// The owner's side.
export const owner = {
  list: (params = {}) => api(`/api/nodes?${new URLSearchParams(params)}`).then((d) => d.nodes || []),
  get: (id) => api(`/api/nodes/${encodeURIComponent(id)}`),
  create: (body, options = {}) => api('/api/nodes', { method: 'POST', body: JSON.stringify(body), busyMessage: 'creating...', ...options }),
  update: (id, body, options = {}) => api(`/api/nodes/${encodeURIComponent(id)}`, { method: 'PUT', body: JSON.stringify(body), ...options }),
  remove: (id) => api(`/api/nodes/${encodeURIComponent(id)}`, { method: 'DELETE', busyMessage: 'deleting...' }),
  publish: (id) => api(`/api/nodes/${encodeURIComponent(id)}/publish`, { method: 'POST', busyMessage: 'publishing...' }),
  unpublish: (id) => api(`/api/nodes/${encodeURIComponent(id)}/unpublish`, { method: 'POST' }),
  archive: (id) => api(`/api/nodes/${encodeURIComponent(id)}/archive`, { method: 'POST' }),
  contents: (id, items) => api(`/api/nodes/${encodeURIComponent(id)}/contents`, { method: 'PUT', body: JSON.stringify(items) }),
  links: (id, links) => api(`/api/nodes/${encodeURIComponent(id)}/links`, { method: 'PUT', body: JSON.stringify(links) }),
  preview: (id) => api(`/api/nodes/${encodeURIComponent(id)}/preview`).then(adaptNode),
  revisions: (id) => api(`/api/nodes/${encodeURIComponent(id)}/revisions`).then((d) => d.revisions || []),
  revision: (id, n) => api(`/api/nodes/${encodeURIComponent(id)}/revisions/${n}`),
  restore: (id, n) => api(`/api/nodes/${encodeURIComponent(id)}/revisions/${n}/restore`, { method: 'POST', busyMessage: 'restoring...' }),
  materials: () => api('/api/materials').then((d) => d.materials || []),
  edges: () => api('/api/edges').then((d) => d.edges || []),
  createEdge: (edge) => api('/api/edges', { method: 'POST', body: JSON.stringify(edge) }),
  updateEdge: (id, edge) => api(`/api/edges/${id}`, { method: 'PUT', body: JSON.stringify(edge) }),
  deleteEdge: (id) => api(`/api/edges/${id}`, { method: 'DELETE' }),
}

export function mediaURL(sha, name = 'w640') {
  return sha ? `/m/${sha}/${name}` : ''
}

// Best rendition URL of a material record for owner thumbnails.
export function materialThumb(material, name = 'w640') {
  if (!material) return ''
  const ready = new Map((material.renditions || []).filter((r) => r.status === 'ready').map((r) => [r.name, r]))
  if (ready.has(name)) return mediaURL(material.sha, name)
  if (ready.has('poster')) return mediaURL(material.sha, 'poster')
  for (const n of ['w640', 'w1280', 'full']) if (ready.has(n)) return mediaURL(material.sha, n)
  return material.mime?.startsWith('image/') ? mediaURL(material.sha, 'original') : ''
}

// An exhibition in the shape its views render: ordered entries, each a
// photograph or a resource (a hidden resource stays a placeholder).
export function adaptExhibition(node) {
  const page = adaptNode(node)
  const entries = []
  for (const step of node.sequence || []) {
    if (step.image !== undefined && step.image !== null) {
      const image = page.images[step.image]
      if (image) entries.push({ image, caption: image.description, project: { id: image.id, title: image.title, link_url: '', thumbnail_image: image } })
    } else if (step.item !== undefined && step.item !== null) {
      const item = page.items[step.item]
      if (!item) continue
      if (item.hidden) entries.push({ image: null, caption: '', hidden: true, project: { id: `hidden-${entries.length}`, title: '◌', link_url: '', thumbnail_image: null, hidden: true } })
      else entries.push({ image: null, caption: item.caption, project: item })
    }
  }
  return { ...page, id: page.resource_name, slug: page.resource_name, items: entries }
}

export async function witnessExhibitions() {
  const list = await witness.nodes('exhibition')
  const pages = await Promise.all(list.map((summary) => api(`/api/w/nodes/${encodeURIComponent(summary.resource_name)}`).catch(() => null)))
  return pages.filter(Boolean).map(adaptExhibition)
}

// House: the relationship map. The central Flowerpress node is the Witness's
// "you are here" marker; it is drawn here and never stored. Display
// overrides (labels, comments, hidden edges, orbits) are House settings.
function houseKind(node) {
  if (node.kind === 'project') return node.form === 'photographic' ? 'photographic' : 'document'
  return node.kind
}

export function edgeKey(edge) {
  return `${edge.source}|${edge.target}|${edge.kind}|${edge.label || ''}`
}

export function buildHouse(data, settings = {}, siteTitle = 'flowerpress') {
  const cards = settings.cards || {}
  const hidden = new Set(settings.hidden_edges || [])
  const fp = settings.flowerpress || {}
  const nodes = [{ id: 'flowerpress', kind: 'flowerpress', label: siteTitle, default_label: siteTitle, description: fp.description || '', date: fp.date || '', url: '/projects' }]
  const raw = data.nodes || []
  const edges = []
  const incoming = new Set()
  for (const edge of data.edges || []) {
    const id = edgeKey(edge)
    const visible = !hidden.has(id)
    edges.push({ id, edge_id: id, source: edge.source, target: edge.target, kind: edge.kind, label: edge.label || '', directed: edge.directed, visible })
    if (visible) incoming.add(edge.target)
  }
  for (const node of raw) {
    const card = cards[node.id] || {}
    const label = card.override_label && card.label ? card.label : node.title
    const entry = {
      id: node.id, kind: houseKind(node), label, default_label: node.title, label_overridden: Boolean(card.override_label && card.label),
      subtitle: typeOf(node.kind, node.form).toLowerCase(), description: card.description || node.summary || '', date: card.date || node.date || '',
      comment: card.comment || '', show_immediate_associations: !card.hide_associations, url: node.url, cover: adaptImage(node.cover),
    }
    if (node.kind === 'artifact') {
      // Artifacts orbit outside the central graph: around what they relate to, else Flowerpress.
      const link = (data.edges || []).find((edge) => edge.source === node.id || edge.target === node.id)
      entry.host_id = link ? (link.source === node.id ? link.target : link.source) : 'flowerpress'
    }
    nodes.push(entry)
    if (node.kind !== 'artifact' && !incoming.has(node.id)) {
      edges.push({ id: `flowerpress|${node.id}`, edge_id: '', source: 'flowerpress', target: node.id, kind: 'root', label: '', visible: true })
    }
  }
  return { nodes, edges, orbit_globals: settings.orbit_globals || {}, orbit_settings: settings.orbits || [], stats: { houses: raw.length } }
}

// The owner's dashboard numbers, gathered from the node list and the
// media, listening and health endpoints.
export function ownerProject(n) {
  const section = n.kind === 'article' ? 'articles' : n.kind === 'exhibition' ? 'exhibitions' : 'projects'
  return {
    id: n.id, key: n.key, title: n.title || n.key, type: typeOf(n.kind, n.form), kind: n.kind, form: n.form,
    lifecycle: n.lifecycle, visibility: n.visibility, scheduled: n.scheduled, protected: n.protected, working_changes: n.working_changes,
    link_url: n.url || '', edit_url: `/${section}/${n.key}/edit`, thumbnail_url: n.cover?.url || '', image_url: n.cover?.url || '',
    thumbnail_image: adaptImage(n.cover), updated_at: n.updated_at, date_year: n.date || '',
    publication: { lifecycle: n.lifecycle, visibility: n.visibility },
  }
}

export async function ownerDashboard(session) {
  const [nodes, materials, listening, health] = await Promise.all([
    owner.list(), owner.materials(), api('/api/settings/listening').catch(() => null), api('/api/health/archive').catch(() => null),
  ])
  const stats = { project_total: 0, articles: 0, documents: 0, photographic: 0, artifacts: 0, applications: 0, exhibitions: 0, collections: 0, resource_collections: 0 }
  const bump = (key) => { stats[key] = (stats[key] || 0) + 1 }
  for (const n of nodes) {
    if (n.kind === 'photograph') continue
    const prefix = n.kind === 'article' ? 'article_' : 'project_'
    if (n.kind === 'article') bump('articles')
    else if (n.kind === 'exhibition') bump('exhibitions')
    else {
      bump('project_total')
      bump({ project: n.form === 'photographic' ? 'photographic' : 'documents', artifact: 'artifacts', application: 'applications' }[n.kind])
    }
    if (n.kind === 'exhibition') continue
    if (n.lifecycle === 'draft') bump(n.scheduled ? `${prefix}scheduled` : `${prefix}drafts`)
    else if (n.lifecycle === 'archived') bump(`${prefix}archived`)
    else if (n.visibility === 'public') bump(`${prefix}published`)
    else bump(`${prefix}${n.visibility}`)
  }
  stats.media_assets = materials.filter((m) => m.mime.startsWith('image/')).length
  stats.uploaded_audio = materials.filter((m) => m.mime.startsWith('audio/')).length
  stats.uploaded_documents = materials.filter((m) => m.mime === 'application/pdf' || m.mime.startsWith('text/') || m.mime.includes('opendocument')).length
  stats.uploaded_zips = materials.filter((m) => m.mime === 'application/zip').length
  stats.listening_publications = listening?.history?.length || 0
  const ls = listening?.settings || {}
  const published = listening?.state?.published
  return {
    user: session.user || {},
    stats,
    recent_projects: nodes.filter((n) => n.kind !== 'photograph').slice().sort((a, b) => String(b.updated_at).localeCompare(String(a.updated_at))).slice(0, 6).map(ownerProject),
    listening: {
      mode: ls.mode === 'latest' ? 'recent' : ls.mode, visible: Boolean(ls.visible), username: ls.username || '', api_configured: Boolean(listening?.configured),
      published: published ? { track_name: published.track, artist: published.artist, album: published.album, lastfm_url: published.url } : null,
      weekly_count: listening?.state?.weekly?.length || 0, motd_count: (ls.motds || []).length, publication_count: listening?.history?.length || 0,
    },
    diagnostics: health ? {
      database: health.database, schema: health.schema, materials: health.materials, pending_renditions: health.pending_jobs,
      missing_originals: health.missing_originals.length, unused_media: health.unused_materials.length,
      imagemagick: health.tools.imagemagick ? 'available' : 'not installed', ffmpeg: health.tools.ffmpeg ? 'available' : 'not installed',
    } : {},
  }
}

export async function uploadMaterial(file, apiUploadFn, options = {}) {
  const body = new FormData()
  body.append('file', file)
  const data = await apiUploadFn('/api/materials', { body, ...options })
  return data.uploads[0].material
}
