<script setup>
import { routeClick } from '../state/router.js'
import { session } from '../state/session.js'

defineProps({ collection: Boolean })
</script>

<template>
  <section class="empty-state">
    <span class="info-icon" aria-hidden="true">i</span>
    <h1>{{ collection ? 'Collection' : 'Asunder' }}</h1>
    <p>{{ collection ? 'this Collection is empty.' : 'there are no projects yet.' }}</p>
    <a v-if="session.authenticated" class="primary-button" href="/projects/new" @click="routeClick($event, '/projects/new')">
      {{ collection ? 'add images' : 'begin cartography' }}
    </a>
  </section>
</template>
