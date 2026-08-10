<script setup>
const props = defineProps({
  number: { type: String, default: '' },
  title: { type: String, required: true },
  description: { type: String, default: '' },
  collapsed: { type: Boolean, default: false },
  collapsible: { type: Boolean, default: true },
  collapseLabel: { type: String, default: '' },
  actionsClass: { type: String, default: '' },
  bodyClass: { type: String, default: '' },
  headerClass: { type: String, default: '' },
})
const emit = defineEmits(['toggle'])

function label() {
  const subject = props.collapseLabel || props.title
  return `${props.collapsed ? 'expand' : 'collapse'} ${subject}`
}
</script>

<template>
  <section class="editor-panel">
    <header :class="headerClass">
      <span v-if="number">{{ number }}</span>
      <div><h2>{{ title }}</h2><p v-if="description">{{ description }}</p></div>
      <div v-if="$slots.actions" :class="actionsClass">
        <slot name="actions" />
        <button v-if="collapsible" type="button" class="section-collapse-arrow" :aria-expanded="!collapsed" :aria-label="label()" @click="emit('toggle')">{{ collapsed ? '▸' : '▾' }}</button>
      </div>
      <button v-else-if="collapsible" type="button" class="section-collapse-arrow" :aria-expanded="!collapsed" :aria-label="label()" @click="emit('toggle')">{{ collapsed ? '▸' : '▾' }}</button>
    </header>
    <div v-show="!collapsed" class="editor-panel-body" :class="bodyClass"><slot /></div>
  </section>
</template>
