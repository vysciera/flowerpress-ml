<script setup>
defineProps({
  image: { type: Object, required: true },
  titlePlaceholder: { type: String, default: '' },
})

const layouts = Object.freeze([
  ['left', 'float left'],
  ['right', 'float right'],
  ['center', 'center'],
  ['wide', 'wide'],
  ['full', 'full width'],
])
</script>

<template>
  <div class="article-image-fields">
    <label>title<input v-model="image.title" :placeholder="titlePlaceholder"></label>
    <label>caption<textarea v-model="image.description" rows="2"></textarea></label>
    <label>alt text<input v-model="image.alt_text"></label>
    <label>date<input v-model="image.date"></label>
    <label>layout<select v-model="image.article_layout"><option v-for="([value, label]) in layouts" :key="value" :value="value">{{ label }}</option></select></label>
  </div>
</template>
