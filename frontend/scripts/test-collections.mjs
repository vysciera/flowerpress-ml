import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const frontendRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const view = fs.readFileSync(path.join(frontendRoot, 'src/views/AccountCollections.vue'), 'utf8')
const styles = fs.readFileSync(path.join(frontendRoot, 'src/styles.css'), 'utf8')
const dashboard = fs.readFileSync(path.join(frontendRoot, 'src/views/AccountDashboard.vue'), 'utf8')
const projectForm = fs.readFileSync(path.join(frontendRoot, 'src/views/ProjectFormView.vue'), 'utf8')

assert.match(view, /body:\s*JSON\.stringify\(payload\(\)\)/, 'Collection save requests must send valid JSON')
assert.match(styles, /\.account-collections-page\s*\{[^}]*width:\s*100%[^}]*max-width:\s*100%[^}]*min-width:\s*0/s, 'Collections workspace must stay within the owner shell')
assert.doesNotMatch(styles, /\.account-collections-page\s*\{[^}]*1500px/s, 'Collections workspace must not overflow the owner shell')
const exhibitionAt = dashboard.indexOf('new exhibition')
const collectionsAt = dashboard.indexOf('manage collections')
assert.ok(exhibitionAt >= 0 && collectionsAt > exhibitionAt, 'Dashboard must place manage collections after new exhibition')
assert.doesNotMatch(projectForm, /optional sequence or section|v-model=\"form\.group\"/, 'Legacy free-form Project group must not remain authorable')
assert.match(projectForm, /project-connections-collections/, 'Collection membership must live under Project Connections')

console.log('checked Collection save transport and owner-shell layout')
