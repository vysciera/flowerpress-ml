<script setup>
import { routeClick } from '../state/router.js'
</script>

<template>
  <section class="empty-state not-found">
    <span class="not-found-number">404</span><h1>Oops!</h1><p>Seems like there's nothing here. Strange.</p>
    <div><a class="secondary-button" href="/projects" @click="routeClick($event, '/projects')">go home</a></div>
  </section>
</template>
