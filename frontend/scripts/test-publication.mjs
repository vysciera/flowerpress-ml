import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const frontendRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const view = fs.readFileSync(path.join(frontendRoot, 'src/views/ProjectFormView.vue'), 'utf8')
const exhibitions = fs.readFileSync(path.join(frontendRoot, 'src/views/AccountExhibitions.vue'), 'utf8')
const projectIndex = fs.readFileSync(path.join(frontendRoot, 'src/views/AccountProjectIndex.vue'), 'utf8')
const shell = fs.readFileSync(path.join(frontendRoot, 'src/components/SiteShell.vue'), 'utf8')
const drafts = fs.readFileSync(path.join(frontendRoot, 'src/views/AccountDrafts.vue'), 'utf8')
const article = fs.readFileSync(path.join(frontendRoot, 'src/views/ArticleFormView.vue'), 'utf8')
const bulk = fs.readFileSync(path.join(frontendRoot, 'src/views/AccountBulk.vue'), 'utf8')

assert.match(view, /v-model="form\.lifecycle"/, 'Project publishing UI must expose canonical lifecycle')
assert.match(view, /v-model="form\.visibility"/, 'Project publishing UI must expose canonical visibility')
assert.match(view, /v-model="form\.unpublish_at"/, 'Project publishing UI must expose scheduled unpublish time')
assert.match(view, /data\.append\('hide_backlinks'/, 'Project form serialization should remain intact')
assert.doesNotMatch(view, /data\.append\(['"]status|payload\.status\s*=/, 'Project authoring must not write legacy status')
assert.doesNotMatch(view, /v-model="form\.status"/, 'Legacy status must not remain the primary Project publishing control')

assert.match(exhibitions, /v-model="form\.lifecycle"/, 'Exhibition publishing UI must expose canonical lifecycle')
assert.match(exhibitions, /v-model="form\.visibility"/, 'Exhibition publishing UI must expose canonical visibility')
assert.doesNotMatch(exhibitions, /status:\s*publicationStatus\.value/, 'Exhibition authoring must not write legacy status')
assert.doesNotMatch(exhibitions, /v-model="form\.status"/, 'Legacy Exhibition status must not remain the primary publishing control')

assert.match(projectIndex, /filters\.set\('lifecycle'/, 'Owner Project index must query canonical lifecycle')
assert.match(projectIndex, /filters\.set\('visibility'/, 'Owner Project index must query canonical visibility')
assert.match(projectIndex, /filters\.set\('scheduled'/, 'Owner Project index must distinguish scheduled drafts canonically')
assert.match(shell, /lifecycle=published&visibility=private/, 'Owner utility links must expose published-private resources')
assert.doesNotMatch(shell, /\?status=/, 'Owner utility links must not generate legacy status filters')
assert.match(drafts, /lifecycle=draft&scheduled=false/, 'Draft workspace must use canonical lifecycle/scheduling filters')
assert.match(exhibitions, /publicationFilter/, 'Exhibition owner filtering must use canonical publication state')

assert.match(article, /v-model="form\.lifecycle"/, 'Article publishing UI must expose canonical lifecycle')
assert.match(article, /v-model="form\.visibility"/, 'Article publishing UI must expose canonical visibility')
assert.match(article, /v-model="form\.unpublish_at"/, 'Article publishing UI must expose scheduled unpublish time')
assert.doesNotMatch(article, /v-model="form\.status"|status:\s*status/, 'Article authoring must not write legacy status')
assert.match(bulk, /lifecycle:\s*bulk\.lifecycle/, 'Bulk editor must submit canonical lifecycle')
assert.match(bulk, /visibility:\s*bulk\.visibility/, 'Bulk editor must submit canonical visibility')
assert.doesNotMatch(bulk, /status:\s*bulk\.status/, 'Bulk editor must not submit legacy status')

console.log('checked canonical publication controls, owner filters, Article authoring, and bulk editing')
