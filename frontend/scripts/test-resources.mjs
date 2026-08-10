import assert from 'node:assert/strict'
import {
  APPLICATION_STATUSES,
  APPLICATION_STATUS_VALUES,
  PROJECT_STATUS_VALUES,
  canLaunchApplication,
  joinHTTPURL,
  projectActions,
  splitHTTPURL,
} from '../src/lib/resources.js'

const regular = { type: 'Collection', link_url: '/projects/collection' }
assert.deepEqual(projectActions(regular), [
  { key: 'view', label: 'view →', href: '/projects/collection', external: false },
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

assert.ok(PROJECT_STATUS_VALUES.includes('Draft'))
assert.ok(PROJECT_STATUS_VALUES.includes('Archived'))
assert.deepEqual(APPLICATION_STATUS_VALUES, ['online', 'starting', 'offline', 'unavailable'])

console.log('checked resource rules and URL helpers')
