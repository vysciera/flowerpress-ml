<script setup>
import EditorPanel from './EditorPanel.vue'
import { projectPublicationLabel } from '../../lib/resources.js'

const props = defineProps({
  revisions: { type: Array, default: () => [] },
  changes: { type: Function, required: true },
  number: { type: String, required: true },
  description: { type: String, required: true },
  mode: { type: String, default: 'header' },
  collapsed: { type: Boolean, default: false },
  open: { type: Boolean, default: false },
})
const emit = defineEmits(['toggle', 'restore'])

function changesLabel(revision) {
  return props.changes(revision).join(', ') || 'no current fields'
}
</script>

<template>
  <EditorPanel
    :number="number"
    title="revision history"
    :description="description"
    :collapsible="mode === 'header'"
    :collapsed="mode === 'header' ? collapsed : false"
    collapse-label="revision history"
    :body-class="mode === 'header' ? 'revision-list' : ''"
    @toggle="emit('toggle')"
  >
    <button v-if="mode === 'button'" type="button" @click="emit('toggle')">{{ open ? 'hide revisions' : `show revisions (${revisions.length})` }}</button>
    <div v-if="mode === 'button' && open" class="revision-list">
      <article v-for="revision in revisions" :key="revision.id">
        <div><strong>{{ revision.project.title }}</strong><small>{{ revision.label }} · {{ new Date(revision.created_at).toLocaleString() }}</small><small>differs in: {{ changesLabel(revision) }}</small></div>
        <span>{{ projectPublicationLabel(revision.project) }}</span>
        <button type="button" @click="emit('restore', revision)">restore</button>
      </article>
      <p v-if="!revisions.length">No saved revisions yet.</p>
    </div>
    <template v-else-if="mode === 'header'">
      <article v-for="revision in revisions" :key="revision.id">
        <div><strong>{{ revision.project.title }}</strong><small>{{ revision.label }} · {{ new Date(revision.created_at).toLocaleString() }}</small><small>differs in: {{ changesLabel(revision) }}</small></div>
        <span>{{ projectPublicationLabel(revision.project) }}</span>
        <button type="button" @click="emit('restore', revision)">restore</button>
      </article>
      <p v-if="!revisions.length">No saved revisions yet.</p>
    </template>
  </EditorPanel>
</template>
