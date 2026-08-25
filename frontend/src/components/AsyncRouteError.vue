<script setup>
import { computed } from 'vue'
import { route } from '../state/router.js'

defineProps({
  error: { type: Object, default: null },
})

const recovery = computed(() => {
  if (route.path.startsWith('/articles')) return { href: '/articles', label: 'return to articles' }
  if (route.path.startsWith('/exhibitions')) return { href: '/exhibitions', label: 'return to exhibitions' }
  if (route.path.startsWith('/account')) return { href: '/account', label: 'return to account' }
  return { href: '/projects', label: 'return to projects' }
})
</script>

<template>
  <section class="route-load-error" role="alert">
    <h1>route failed to load/</h1>
    <p>The Flowerpress shell is running, but this route could not be compiled or loaded.</p>
    <pre v-if="error?.message">{{ error.message }}</pre>
    <p><a :href="recovery.href">{{ recovery.label }}</a></p>
  </section>
</template>
