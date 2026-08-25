import fs from 'node:fs'

const read = (path) => fs.readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')
const health = read('src/views/AccountHealth.vue')
const dashboard = read('src/views/AccountDashboard.vue')
const showcase = read('src/views/AccountSiteSettings.vue')
const projectForm = read('src/views/ProjectFormView.vue')
const articleForm = read('src/views/ArticleFormView.vue')
const aboutEditor = read('src/views/AboutEditor.vue')
const siteShell = read('src/components/SiteShell.vue')

for (const phrase of ['site identity / sharing', 'search / machine discovery', 'discovery diagnostics', '/robots.txt', '/sitemap.xml', '/feed.xml', '/site.webmanifest']) {
  if (!health.includes(phrase)) throw new Error(`Archive Operations is missing discovery control: ${phrase}`)
}
if (!dashboard.includes('site identity and discovery')) throw new Error('Archive Operations dashboard description does not expose discovery management')
if (dashboard.includes('<strong>site & discovery</strong>')) throw new Error('Site & Discovery should not be a separate dashboard destination')
if (!showcase.includes('...baseSettings.value')) throw new Error('Showcase saves must preserve global discovery settings')
for (const [name, source] of [['Project', projectForm], ['Article', articleForm]]) {
  if (!source.includes('discovery / sharing') || !source.includes('discovery_indexing')) throw new Error(`${name} editor is missing per-resource discovery overrides`)
}

console.log('checked Archive Operations discovery placement and metadata preservation')

const vite = read('vite.config.js')
for (const route of ['/robots.txt', '/sitemap.xml', '/feed.xml', '/site.webmanifest']) {
  if (!vite.includes(`'${route}': backendTarget`)) throw new Error(`Vite dev proxy must forward ${route} to Go`)
}
if (!vite.includes("'^/favicon\\\\.ico$': backendTarget")) throw new Error('Vite dev proxy must forward the exact browser favicon URL to Go without catching Vite ?import requests')
if (!health.includes('site discovery backend routes are unavailable')) throw new Error('Archive Operations must identify frontend/backend discovery skew')
if (!health.includes('Root-site') || !health.includes('root site description')) throw new Error('Site discovery must identify / as the root metadata target')
if (!aboutEditor.includes('visibility / publishing') || !aboutEditor.includes('unlisted — direct URL only')) throw new Error('About editor must expose explicit visibility controls')
if (!siteShell.includes('showAboutNavigation')) throw new Error('Primary navigation must honor About visibility')
if (!health.includes(':disabled="!discoveryAvailable"')) throw new Error('Archive Operations must disable discovery writes when the backend route is missing')
