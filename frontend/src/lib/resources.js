export const PROJECT_TYPES = Object.freeze({
  ARTICLE: 'Article',
  DOCUMENT: 'Document',
  COLLECTION: 'Collection',
  ARTIFACT: 'Artifact',
  APPLICATION: 'Application',
})

export const PROJECT_STATUSES = Object.freeze({
  DRAFT: 'Draft',
  PUBLISHED: 'Published',
  UNLISTED: 'Unlisted',
  SCHEDULED: 'Scheduled',
  ARCHIVED: 'Archived',
})

export const APPLICATION_STATUSES = Object.freeze({
  ONLINE: 'online',
  STARTING: 'starting',
  OFFLINE: 'offline',
  UNAVAILABLE: 'unavailable',
})

export const PROJECT_TYPE_VALUES = Object.freeze(Object.values(PROJECT_TYPES))
export const PROJECT_STATUS_VALUES = Object.freeze(Object.values(PROJECT_STATUSES))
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
