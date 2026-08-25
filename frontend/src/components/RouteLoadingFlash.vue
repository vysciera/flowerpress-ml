<script setup>
import { operation } from '../state/operation.js'

defineProps({ active: { type: Boolean, default: false } })
</script>

<template>
  <Transition name="loading-flash">
    <div v-if="active" class="route-loading-flash" role="status" aria-live="polite" :aria-label="operation.message">
      <svg class="route-loading-spinner" viewBox="0 0 64 64" aria-hidden="true">
        <text class="route-loading-flower" x="32" y="32" text-anchor="middle" dominant-baseline="central">𖧷</text>
      </svg>
      <div class="route-loading-copy">
        <strong>{{ operation.message }}</strong>
        <progress v-if="operation.progress > 0" max="100" :value="operation.progress"></progress>
      </div>
    </div>
  </Transition>
</template>
