<script setup>
import { computed } from 'vue'
import { projectActions } from '../lib/resources.js'
import { routeClick } from '../state/router.js'

const props = defineProps({
  project: { type: Object, required: true },
  showView: { type: Boolean, default: true },
  viewLabel: { type: String, default: 'view →' },
  launchLabel: { type: String, default: 'launch ↗' },
})

const actions = computed(() => projectActions(props.project, {
  showView: props.showView,
  viewLabel: props.viewLabel,
  launchLabel: props.launchLabel,
}))
</script>

<template>
  <a v-for="action in actions" :key="action.key" class="project-resource-link" :href="action.href" :target="action.external ? '_blank' : null" :rel="action.external ? 'noopener noreferrer' : null" @click="action.external ? null : routeClick($event, action.href)">{{ action.label }}</a>
</template>
