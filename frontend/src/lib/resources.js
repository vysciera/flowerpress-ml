export const PROJECT_TYPES = Object.freeze({
  ARTICLE: 'Article',
  DOCUMENT: 'Document',
  PHOTOGRAPHIC: 'Photographic',
  ARTIFACT: 'Artifact',
  APPLICATION: 'Application',
})

export const APPLICATION_STATUSES = Object.freeze({
  ONLINE: 'online',
  STARTING: 'starting',
  OFFLINE: 'offline',
  UNAVAILABLE: 'unavailable',
})

export const PRESENTATION_PROFILES = Object.freeze({
  STANDARD: 'standard',
  READER: 'reader',
  SLIDESHOW: 'slideshow',
  VERTICAL: 'vertical',
  GRID: 'grid',
  FIELD: 'field',
  CONTACT_SHEET: 'contact_sheet',
  ARTIFACT: 'artifact',
  APPLICATION: 'application',
})

export const PROJECT_TYPE_VALUES = Object.freeze(Object.values(PROJECT_TYPES))
export const APPLICATION_STATUS_VALUES = Object.freeze(Object.values(APPLICATION_STATUSES))

export function isApplication(project) {
  return project?.type === PROJECT_TYPES.APPLICATION
}

export function canLaunchApplication(project) {
  return isApplication(project)
    && Boolean(String(project?.application_url || '').trim())
    && String(project?.application_status || '').toLowerCase() !== APPLICATION_STATUSES.OFFLINE
}

export function projectActions(project, { showView = true, viewLabel = 'view →', launchLabel = 'launch ↗' } = {}) {
  const actions = []
  if (showView && project?.link_url) actions.push({ key: 'view', label: viewLabel, href: project.link_url, external: false })
  if (canLaunchApplication(project)) actions.push({ key: 'launch', label: launchLabel, href: project.application_url, external: true })
  return actions
}

export function splitHTTPURL(value, fallbackScheme = 'https://') {
  const raw = String(value || '').trim()
  const match = raw.match(/^(https?:\/\/)(.*)$/i)
  if (!match) return { scheme: fallbackScheme, address: raw.replace(/^https?:\/\//i, '') }
  return { scheme: match[1].toLowerCase(), address: match[2] }
}

export function joinHTTPURL(scheme, address) {
  const cleanAddress = String(address || '').trim().replace(/^https?:\/\//i, '')
  return cleanAddress ? `${scheme === 'http://' ? 'http://' : 'https://'}${cleanAddress}` : ''
}

export const PUBLICATION_LIFECYCLE_VALUES = Object.freeze(['draft', 'published', 'archived'])
export const PUBLICATION_VISIBILITY_VALUES = Object.freeze(['public', 'unlisted', 'private'])

export function publicationLabel(lifecycle, visibility, publishAt = '') {
  if (lifecycle === 'archived') return 'Archived'
  if (lifecycle === 'draft') {
    const at = publishAt ? new Date(publishAt).getTime() : 0
    return at && at > Date.now() ? 'Scheduled' : 'Draft'
  }
  if (visibility === 'unlisted') return 'Unlisted'
  if (visibility === 'private') return 'Private'
  return 'Published'
}

export function projectPublicationLabel(project) {
  const state = project?.publication || {}
  return publicationLabel(state.lifecycle, state.visibility, state.publish_at)
}
