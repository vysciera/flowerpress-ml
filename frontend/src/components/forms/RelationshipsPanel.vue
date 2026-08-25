<script setup>
import { computed } from 'vue'
import EditorPanel from './EditorPanel.vue'

const props = defineProps({
  form: { type: Object, required: true },
  options: { type: Array, default: () => [] },
  number: { type: String, required: true },
  title: { type: String, default: 'relationships' },
  description: { type: String, required: true },
  collapsed: { type: Boolean, default: true },
  noun: { type: String, default: 'resource' },
  optionTypes: { type: Boolean, default: false },
  relatedSize: { type: Number, default: 6 },
  relatedExcludeTypes: { type: Array, default: () => [] },
  showBacklinksToggle: { type: Boolean, default: false },
})
const emit = defineEmits(['toggle'])

function label(project) {
  return props.optionTypes ? `${project.title} · ${project.type}` : project.title
}
const excludedTypes = computed(() => new Set((props.relatedExcludeTypes || []).map((value) => String(value))))
const relatedOptions = computed(() => props.options.filter((project) => !excludedTypes.value.has(String(project.type))))
const excludedRelatedIDs = computed(() => new Set(props.options.filter((project) => excludedTypes.value.has(String(project.type))).map((project) => String(project.id))))
const visibleRelatedIDs = computed(() => (props.form.related_project_ids || []).filter((id) => !excludedRelatedIDs.value.has(String(id))))
function updateRelated(event) {
  const selected = Array.from(event.target.selectedOptions).map((option) => option._value ?? option.value)
  const preserved = (props.form.related_project_ids || []).filter((id) => excludedRelatedIDs.value.has(String(id)))
  props.form.related_project_ids = [...preserved, ...selected]
}
</script>

<template>
  <EditorPanel :number="number" :title="title" :description="description" :collapsed="collapsed" :collapse-label="title" @toggle="emit('toggle')">
    <div class="form-grid relationship-grid">
      <label>parent {{ noun }}<select v-model="form.parent_project_id"><option value="">none</option><option v-for="project in options" :key="`parent-${project.id}`" :value="project.id">{{ label(project) }}</option></select></label>
      <label>previous {{ noun }}<select v-model="form.previous_project_id"><option value="">none</option><option v-for="project in options" :key="`previous-${project.id}`" :value="project.id">{{ label(project) }}</option></select></label>
      <label>next {{ noun }}<select v-model="form.next_project_id"><option value="">none</option><option v-for="project in options" :key="`next-${project.id}`" :value="project.id">{{ label(project) }}</option></select></label>
      <label>related {{ noun }}s<select :value="visibleRelatedIDs" multiple :size="relatedSize" @change="updateRelated"><option v-for="project in relatedOptions" :key="`related-${project.id}`" :value="project.id">{{ label(project) }}</option></select></label>
      <label v-if="showBacklinksToggle" class="relationship-visibility-toggle"><input v-model="form.show_backlinks" type="checkbox"><span><strong>show “referenced by”</strong><small>Allow visitors to see projects that reference this project. The owner always sees the list.</small></span></label>
    </div>
    <slot />
  </EditorPanel>
</template>
