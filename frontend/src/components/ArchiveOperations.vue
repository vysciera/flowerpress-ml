<script setup>
// Long-running archive operations: repair, database maintenance and restore
// rehearsals. One runs at a time on the server; this panel polls while one
// does, and shows the last result of each kind.
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { api, apiUpload } from '../lib/api.js'
import { humanBytes } from '../lib/format.js'
import { askConfirm } from '../state/confirm.js'

const props = defineProps({ backups: { type: Array, default: () => [] } })
const emit = defineEmits(['finished'])

const state = ref({ current: null, last: {}, database: null, maintenance_operations: [] })
const rehearsalBackup = ref('')
const uploadProgress = ref(0)
const error = ref('')
let timer = 0

const current = computed(() => state.value.current)
const busy = computed(() => Boolean(current.value) || uploadProgress.value > 0)
const lastRepair = computed(() => state.value.last?.repair)
const lastMaintenance = computed(() => state.value.last?.maintenance)
const lastRehearsal = computed(() => state.value.last?.rehearsal)
const db = computed(() => state.value.database)

const maintenanceHelp = {
  check: 'full integrity and foreign-key check; changes nothing',
  checkpoint: 'write the WAL back into the database file',
  analyze: 'refresh the query planner’s statistics',
  optimize: 'SQLite’s own light tidy-up',
  vacuum: 'rebuild the file and return free space to the disk',
}

const when = (value) => (value ? new Date(value).toLocaleString() : '')
const short = (sha) => String(sha || '').slice(0, 12)
const statusWord = (op) => ({ ok: 'done', attention: 'needs attention', failed: 'failed', running: 'running' })[op?.status] || ''

async function load() {
  try {
    state.value = await api('/api/operations')
  } catch (caught) {
    error.value = caught.message
  }
  if (state.value.current) schedule()
}

function schedule() {
  window.clearTimeout(timer)
  timer = window.setTimeout(async () => {
    const wasRunning = Boolean(state.value.current)
    await load()
    if (wasRunning && !state.value.current) emit('finished')
  }, 800)
}

async function start(path, body) {
  error.value = ''
  try {
    state.value = { ...state.value, current: await api(path, { method: 'POST', body: JSON.stringify(body), busy: false }) }
    schedule()
  } catch (caught) {
    error.value = caught.message
  }
}

const repair = (verify) => start('/api/operations/repair', { verify })

async function maintain(operation) {
  if (operation === 'vacuum') {
    const ok = await askConfirm({ title: 'Rebuild the database?', message: 'VACUUM rewrites the whole database file. Writes wait while it runs; on a large archive that can take a while.', confirmLabel: 'vacuum' })
    if (!ok) return
  }
  await start('/api/operations/maintenance', { operation })
}

const rehearse = () => start('/api/operations/rehearsal', { backup: rehearsalBackup.value })

async function rehearseExport(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  error.value = ''
  const body = new FormData()
  body.append('archive', file)
  try {
    const op = await apiUpload('/api/operations/rehearsal/export', { body, busyMessage: 'uploading the export...', onProgress: (v) => { uploadProgress.value = Math.max(1, v) } })
    state.value = { ...state.value, current: op }
    schedule()
  } catch (caught) {
    error.value = caught.message
  } finally {
    uploadProgress.value = 0
  }
}

function nodeCounts(summary) {
  return Object.entries(summary?.nodes || {}).map(([kind, n]) => `${n} ${kind}${n === 1 ? '' : 's'}`).join(', ') || 'no nodes'
}

onMounted(load)
onBeforeUnmount(() => window.clearTimeout(timer))
</script>

<template>
  <div class="archive-operations">
    <p v-if="current" class="operation-running" role="status">running: {{ current.kind }}<template v-if="current.label"> ({{ current.label }})</template><template v-if="current.step"> · {{ current.step }}</template></p>
    <p v-else-if="uploadProgress" class="operation-running" role="status">uploading the export… {{ uploadProgress }}%</p>
    <p v-if="error" class="field-error">{{ error }}</p>

    <section class="editor-panel">
      <header><span>03</span><div><h2>repair</h2><p>Puts back missing originals from any snapshot that still has a good copy, rebuilds lost or failed renditions, re-derives references from text, and clears old upload leftovers. Verifying also reads every original against its checksum; damaged files move to <code>damaged/</code>.</p></div></header>
      <div class="editor-actions">
        <button type="button" :disabled="busy" @click="repair(false)">repair</button>
        <button type="button" :disabled="busy" @click="repair(true)">verify originals and repair</button>
      </div>
      <div v-if="lastRepair" class="operation-result" :class="`operation-result--${lastRepair.status}`">
        <p><strong>{{ statusWord(lastRepair) }}</strong> · {{ lastRepair.label }} · {{ when(lastRepair.finished_at) }}</p>
        <p v-if="lastRepair.error" class="field-error">{{ lastRepair.error }}</p>
        <ul v-else-if="lastRepair.result">
          <li>{{ lastRepair.result.checked }} material(s) checked{{ lastRepair.result.verified ? ' and verified' : '' }}; {{ lastRepair.result.snapshots_consulted }} snapshot(s) consulted</li>
          <li v-if="lastRepair.result.restored_originals.length">{{ lastRepair.result.restored_originals.length }} original(s) put back from snapshots</li>
          <li v-if="lastRepair.result.damaged_originals.length">{{ lastRepair.result.damaged_originals.length }} damaged original(s) set aside: {{ lastRepair.result.damaged_originals.map(short).join(', ') }}</li>
          <li v-if="lastRepair.result.unrecoverable.length" class="field-error">{{ lastRepair.result.unrecoverable.length }} original(s) couldn't be put back: {{ (lastRepair.result.unrecoverable_titles || []).join(', ') || lastRepair.result.unrecoverable.map(short).join(', ') }}. Restore them from an off-host copy, or remove what uses them.</li>
          <li>{{ lastRepair.result.renditions_requeued.length }} material(s) queued for new renditions</li>
          <li>references: {{ lastRepair.result.references_before }} → {{ lastRepair.result.references_after }}</li>
          <li v-if="lastRepair.result.temp_removed">{{ lastRepair.result.temp_removed }} leftover upload(s) removed</li>
        </ul>
      </div>
    </section>

    <section class="editor-panel">
      <header><span>04</span><div><h2>database</h2><p>SQLite maintenance. None of it runs on its own; check is safe at any time.</p></div></header>
      <dl v-if="db" class="health-facts">
        <dt>size</dt><dd>{{ humanBytes(db.bytes) }} · {{ db.pages }} pages, {{ db.free_pages }} free</dd>
        <dt>write-ahead log</dt><dd>{{ humanBytes(db.wal_bytes) }} · {{ db.journal_mode }}</dd>
        <dt>schema</dt><dd>{{ db.schema }}</dd>
        <dt>last maintenance</dt><dd>{{ db.last_maintenance ? `${db.last_maintenance}, ${when(db.last_maintenance_at)}` : 'never' }}</dd>
      </dl>
      <ul class="maintenance-list">
        <li v-for="op in state.maintenance_operations" :key="op"><button type="button" :disabled="busy" @click="maintain(op)">{{ op }}</button> <small>{{ maintenanceHelp[op] }}</small></li>
      </ul>
      <div v-if="lastMaintenance" class="operation-result" :class="`operation-result--${lastMaintenance.status}`">
        <p><strong>{{ lastMaintenance.label }}: {{ statusWord(lastMaintenance) }}</strong> · {{ when(lastMaintenance.finished_at) }}</p>
        <p v-if="lastMaintenance.error" class="field-error">{{ lastMaintenance.error }}</p>
        <template v-else-if="lastMaintenance.result">
          <p>{{ lastMaintenance.result.message }}</p>
          <ul v-if="lastMaintenance.result.problems?.length"><li v-for="p in lastMaintenance.result.problems" :key="p">{{ p }}</li></ul>
        </template>
      </div>
    </section>

    <section class="editor-panel">
      <header><span>05</span><div><h2>restore rehearsal</h2><p>Restores a copy somewhere harmless and checks it: checksums, that this version opens the database, its integrity, an owner, and an original for every material. Nothing live changes. Rehearse the off-host export too: that's the copy that matters when the disk is lost.</p></div></header>
      <div class="editor-actions">
        <label>snapshot<select v-model="rehearsalBackup"><option value="">the newest</option><option v-for="b in props.backups" :key="b.name" :value="b.name">{{ b.name }}</option></select></label>
        <button type="button" :disabled="busy || !props.backups.length" @click="rehearse">rehearse the snapshot</button>
        <label class="file-button">rehearse an export ZIP…<input type="file" accept=".zip,application/zip" :disabled="busy" @change="rehearseExport"></label>
      </div>
      <div v-if="lastRehearsal" class="operation-result" :class="`operation-result--${lastRehearsal.status}`">
        <p><strong>{{ lastRehearsal.result?.restorable ? 'restorable' : 'not restorable' }}</strong> · {{ lastRehearsal.result?.kind }} {{ lastRehearsal.label }} · {{ when(lastRehearsal.finished_at) }}</p>
        <template v-if="lastRehearsal.result">
          <p>{{ lastRehearsal.result.summary?.owner ? `owner ${lastRehearsal.result.summary.owner}; ` : '' }}{{ nodeCounts(lastRehearsal.result.summary) }}; {{ lastRehearsal.result.summary?.published || 0 }} published; {{ lastRehearsal.result.objects }} originals, {{ humanBytes(lastRehearsal.result.object_bytes) }}<template v-if="lastRehearsal.result.created_at">; made {{ when(lastRehearsal.result.created_at) }}</template>; checked in {{ lastRehearsal.result.seconds }} s</p>
          <ul v-if="lastRehearsal.result.problems?.length"><li v-for="p in lastRehearsal.result.problems" :key="p">{{ p }}</li></ul>
        </template>
      </div>
    </section>
  </div>
</template>

<style scoped>
.operation-running { font-family: var(--mono, ui-monospace, monospace); padding: 8px 12px; border: 1px dashed currentColor; }
.operation-result { margin-top: 12px; padding: 8px 12px; border-left: 3px solid #6a6; }
.operation-result--attention { border-left-color: #c90; }
.operation-result--failed { border-left-color: #c33; }
.operation-result ul { margin: 4px 0 0; padding-left: 20px; }
.maintenance-list { list-style: none; padding: 0; display: grid; gap: 6px; }
.file-button input { display: block; }
</style>
