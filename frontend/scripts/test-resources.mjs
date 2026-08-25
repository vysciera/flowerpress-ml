import assert from 'node:assert/strict'
import {
  APPLICATION_STATUSES,
  APPLICATION_STATUS_VALUES,
  canLaunchApplication,
  publicationLabel,
  joinHTTPURL,
  projectActions,
  splitHTTPURL,
} from '../src/lib/resources.js'

const regular = { type: 'Document', link_url: '/projects/document' }
assert.deepEqual(projectActions(regular), [
  { key: 'view', label: 'view →', href: '/projects/document', external: false },
])

const online = {
  type: 'Application',
  link_url: '/projects/garden',
  application_url: 'https://garden.example.test',
  application_status: APPLICATION_STATUSES.ONLINE,
}
assert.equal(canLaunchApplication(online), true)
assert.deepEqual(projectActions(online).map(({ key }) => key), ['view', 'launch'])

const offline = { ...online, application_status: APPLICATION_STATUSES.OFFLINE }
assert.equal(canLaunchApplication(offline), false)
assert.deepEqual(projectActions(offline).map(({ key }) => key), ['view'])

const missingURL = { ...online, application_url: '' }
assert.equal(canLaunchApplication(missingURL), false)

assert.deepEqual(splitHTTPURL('http://example.test/path'), { scheme: 'http://', address: 'example.test/path' })
assert.deepEqual(splitHTTPURL('example.test'), { scheme: 'https://', address: 'example.test' })
assert.equal(joinHTTPURL('http://', 'https://example.test/path'), 'http://example.test/path')
assert.equal(joinHTTPURL('https://', ''), '')

assert.equal(publicationLabel('draft', 'private'), 'Draft')
assert.equal(publicationLabel('archived', 'public'), 'Archived')
assert.equal(publicationLabel('published', 'unlisted'), 'Unlisted')
assert.deepEqual(APPLICATION_STATUS_VALUES, ['online', 'starting', 'offline', 'unavailable'])

console.log('checked resource rules and URL helpers')
