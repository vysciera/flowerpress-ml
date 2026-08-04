<script setup>
import { onMounted, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api } from '../lib/api.js'
import { askConfirm } from '../state/confirm.js'
import { routeClick } from '../state/router.js'

const loading = ref(true)
const repairing = ref(false)
const rehearsing = ref(false)
const rehearsal = ref(null)
const health = ref(null)
const deployment = ref(null)
const readiness = ref(null)
const audit = ref([])
const error = ref('')
const message = ref('')
async function load() {
  loading.value = true
  try {
    const [healthData, deploymentData, auditData] = await Promise.all([api('/api/account/health'), api('/api/account/deployment'), api('/api/account/audit?limit=150')])
    health.value = healthData; deployment.value = deploymentData.deployment; readiness.value = deploymentData.readiness; rehearsal.value = deploymentData.rehearsal?.status ? deploymentData.rehearsal : null; audit.value = auditData.audit || []
  } catch (caught) { error.value = caught.message }
  finally { loading.value = false }
}
async function repair() {
  if (!await askConfirm({ title: 'Repair archive?', message: 'Responsive derivatives and technical image metadata will be regenerated. Originals are not rewritten.', confirmLabel: 'run repair' })) return
  repairing.value = true; error.value = ''; message.value = ''
  try { const data = await api('/api/account/health/repair', { method: 'POST' }); health.value = data; message.value = `${data.repaired} media records repaired; ${data.failed} failed.`; await load() }
  catch (caught) { error.value = caught.message }
  finally { repairing.value = false }
}
async function rehearse() { rehearsing.value = true; error.value=''; message.value=''; try { const data=await api('/api/account/restore-rehearsal',{method:'POST'}); rehearsal.value=data.rehearsal; message.value=`Restore rehearsal: ${data.rehearsal.status}.` } catch(caught){ error.value=caught.message } finally { rehearsing.value=false } }

function humanBytes(value) {
  const size = Number(value) || 0
  if (!size) return '0 B'
  if (size >= 1024 ** 3) return `${(size / (1024 ** 3)).toFixed(1)} GB`
  if (size >= 1024 ** 2) return `${(size / (1024 ** 2)).toFixed(1)} MB`
  if (size >= 1024) return `${(size / 1024).toFixed(1)} KB`
  return `${size} B`
}
function displayDeploymentValue(key, value) {
  return key.endsWith('_bytes') ? humanBytes(value) : value
}
function detail(entry) { return entry.details ? Object.entries(entry.details).map(([key, value]) => `${key}: ${Array.isArray(value) ? value.join(', ') : value}`).join(' · ') : '' }
onMounted(load)
</script>
<template>
  <section class="account-workspace health-workspace">
    <div class="page-tools"><a href="/account" @click="routeClick($event, '/account')">← account</a></div>
    <header class="section-heading"><h1>archive operations/</h1><div class="editor-actions"><button type="button" :disabled="rehearsing" @click="rehearse">{{ rehearsing ? 'verifying...' : 'verify restore' }}</button><button type="button" :disabled="repairing" @click="repair">{{ repairing ? 'repairing...' : 'repair archive' }}</button></div></header>
    <template v-if="!loading">
      <FlashMessage :message="error" kind="error"/><FlashMessage :message="message"/>
      <section v-if="readiness" class="editor-panel readiness-panel" :class="`readiness-${readiness.status}`"><header><span>01</span><div><h2>deployment readiness</h2><p>One-screen status for publishing and maintaining this installation.</p></div><strong class="readiness-overall">{{ readiness.status }}</strong></header><div class="readiness-checks"><article v-for="check in readiness.checks" :key="check.name" :class="check.status"><span>{{ check.status === 'ready' ? '✓' : check.status === 'blocked' ? '×' : '!' }}</span><div><strong>{{ check.name }}</strong><small>{{ check.detail }}</small></div></article></div></section>
      <section v-if="health" class="editor-panel"><header><span>02</span><div><h2>archive health</h2><p>File integrity, derivatives, relationships, and deduplication state.</p></div></header>
        <dl class="health-summary"><div><dt>errors</dt><dd>{{ health.health?.errors || 0 }}</dd></div><div><dt>warnings</dt><dd>{{ health.health?.warnings || 0 }}</dd></div><div><dt>repairable</dt><dd>{{ health.health?.repairable || 0 }}</dd></div></dl>
        <div class="health-issues"><article v-for="issue in health.issues" :key="`${issue.code}-${issue.entity_id}`" :class="issue.severity"><strong>{{ issue.code }}</strong><span>{{ issue.entity }} {{ issue.entity_id }}</span><p>{{ issue.message }}</p><small v-if="issue.repairable">automatic repair available</small></article><p v-if="!health.issues?.length">No archive health issues detected.</p></div>
      </section>
      <section v-if="rehearsal" class="editor-panel"><header><span>03</span><div><h2>restore rehearsal</h2><p>{{ rehearsal.message }}</p></div></header><dl class="deployment-grid"><div><dt>status</dt><dd>{{ rehearsal.status }}</dd></div><div><dt>ran at</dt><dd>{{ new Date(rehearsal.ran_at).toLocaleString() }}</dd></div><div><dt>database</dt><dd>{{ rehearsal.database_ok ? 'verified' : 'failed' }}</dd></div><div><dt>files checked</dt><dd>{{ rehearsal.files_checked || 0 }}</dd></div><div><dt>bytes checked</dt><dd>{{ humanBytes(rehearsal.bytes_checked) }}</dd></div><div><dt>duration</dt><dd>{{ rehearsal.duration_ms || 0 }} ms</dd></div></dl><p v-if="rehearsal.missing_files?.length" class="field-error">missing: {{ rehearsal.missing_files.join(', ') }}</p><p v-if="rehearsal.checksum_failures?.length" class="field-error">checksum failures: {{ rehearsal.checksum_failures.join(', ') }}</p></section>
      <section v-if="deployment" class="editor-panel"><header><span>04</span><div><h2>deployment status</h2><p>Runtime and storage conditions for this installation.</p></div></header>
        <dl class="deployment-grid"><div v-for="(value, key) in deployment" :key="key"><dt>{{ key.replaceAll('_', ' ') }}</dt><dd>{{ displayDeploymentValue(key, value) }}</dd></div></dl>
      </section>
      <section class="editor-panel"><header><span>05</span><div><h2>audit log</h2><p>Owner-only record of consequential archive changes.</p></div></header>
        <div class="audit-list"><article v-for="entry in audit" :key="entry.id"><time>{{ new Date(entry.created_at).toLocaleString() }}</time><strong>{{ entry.action }} {{ entry.entity }}</strong><span>{{ entry.actor }}<template v-if="entry.entity_id"> · {{ entry.entity_id }}</template></span><small>{{ detail(entry) }}</small></article><p v-if="!audit.length">No audit entries.</p></div>
      </section>
    </template>
  </section>
</template>
