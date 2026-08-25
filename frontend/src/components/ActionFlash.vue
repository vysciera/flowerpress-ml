<script setup>
import { notice, dismissNotice } from '../state/notice.js'
</script>

<template>
  <Transition name="action-flash">
    <aside
      v-if="notice.visible"
      class="action-result-flash"
      :class="`action-result-flash--${notice.kind}`"
      :role="notice.kind === 'error' ? 'alert' : 'status'"
      :aria-live="notice.kind === 'error' ? 'assertive' : 'polite'"
    >
      <span class="action-result-mark" aria-hidden="true">{{ notice.kind === 'error' ? '!' : '✓' }}</span>
      <strong>{{ notice.message }}</strong>
      <button type="button" aria-label="Dismiss message" @click="dismissNotice">×</button>
    </aside>
  </Transition>
</template>
