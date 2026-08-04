<script setup>
defineProps({
  message: { type: String, default: '' },
  kind: { type: String, default: 'notice' },
})
</script>

<template>
  <p v-if="message" class="flash" :class="`flash--${kind}`" :role="kind === 'error' ? 'alert' : 'status'">
    {{ message }}
  </p>
</template>
