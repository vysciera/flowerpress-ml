import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const main = fs.readFileSync(path.join(root, 'src/main.js'), 'utf8')
const app = fs.readFileSync(path.join(root, 'src/App.vue'), 'utf8')
const index = fs.readFileSync(path.join(root, 'index.html'), 'utf8')
const vite = fs.readFileSync(path.join(root, 'vite.config.js'), 'utf8')
const makefile = fs.readFileSync(path.resolve(root, '..', 'Makefile'), 'utf8')
const projectView = fs.readFileSync(path.join(root, 'src/views/ProjectView.vue'), 'utf8')
const routeError = fs.readFileSync(path.join(root, 'src/components/AsyncRouteError.vue'), 'utf8')
const loadingFlash = fs.readFileSync(path.join(root, 'src/components/RouteLoadingFlash.vue'), 'utf8')
const actionFlash = fs.readFileSync(path.join(root, 'src/components/ActionFlash.vue'), 'utf8')
const api = fs.readFileSync(path.join(root, 'src/lib/api.js'), 'utf8')
const accountHealth = fs.readFileSync(path.join(root, 'src/views/AccountHealth.vue'), 'utf8')
const nodeEditor = fs.readFileSync(path.join(root, 'src/views/NodeEditor.vue'), 'utf8')

assert.match(main, /import\('\.\/App\.vue'\)/, 'App must be dynamically imported so boot failures can be reported')
assert.match(main, /renderBootFailure/, 'boot failures must render visibly')
assert.match(index, /loading flowerpress/, 'index must have a non-blank boot fallback')
assert.match(app, /defineAsyncComponent/, 'route components must be isolated behind async loading')
assert.doesNotMatch(app, /import\s+\w+\s+from\s+'\.\/views\//, 'views must not be eagerly imported into the root module graph')
for (const route of ['/api', '/m', '/robots.txt', '/sitemap.xml', '/feed.xml', '/site.webmanifest']) {
  assert.ok(vite.includes(`'${route}'`), `Vite proxy must include ${route}`)
}
assert.ok(vite.includes("'^/favicon\\\\.ico$'"), 'favicon proxy must match the browser asset URL exactly and must not catch ?import requests')
assert.match(projectView, /:src=\"FAVICON_URL\"/, 'runtime favicon fallbacks must not become Vite asset imports')
assert.doesNotMatch(projectView, /src=\"\/favicon\.ico\"/, 'Vue templates must not statically import the dynamic favicon')
assert.match(routeError, /route\.path\.startsWith\('\/articles'\)/, 'route load errors must recover to the Articles index for Article routes')
assert.match(loadingFlash, /route-loading-copy/, 'mutation progress must use the compact popup flash')
assert.match(actionFlash, /action-result-flash/, 'completed mutations must have a separate compact result flash')
assert.match(api, /successMessage/, 'mutation API helpers must support success result flashes')
assert.match(api, /showNotice\(error\?\.message/, 'failed mutations must surface their backend error reason in a popup flash')
assert.match(accountHealth, /successMessage: 'discovery settings saved'/, 'Archive health settings saves must emit a compact success flash')
assert.match(nodeEditor, /publish to show these changes to visitors/, 'Saving a published node must say the change is a working copy')
assert.match(makefile, /assert-dev-ports-free\.mjs 8080 5173/, 'make dev must reject stale backend/frontend listeners')
console.log('checked frontend boot isolation, development proxy routes, and stale-port protection')
