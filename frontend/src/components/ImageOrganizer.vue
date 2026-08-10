<script setup>
import { onBeforeUnmount, onMounted, ref } from 'vue'

const props = defineProps({
  images: { type: Array, default: () => [] },
  selectedIds: { type: Array, default: () => [] },
  projectTitle: { type: String, default: 'collection' },
})
const emit = defineEmits(['apply', 'close'])
const items = ref([])
const dragged = ref(-1)

function reset() {
  const selected = new Set(props.selectedIds.map(String))
  items.value = props.images.map((image, index) => ({
    id: String(image.id || index + 1),
    url: image.url,
    title: image.title || 'untitled',
    subtitle: image.subtitle || '',
    date: image.date || '',
    included: selected.size ? selected.has(String(image.id || index + 1)) : true,
  }))
}
function dragStart(index, event) {
  dragged.value = index
  event.dataTransfer.effectAllowed = 'move'
  event.dataTransfer.setData('text/plain', String(index))
}
function drop(target) {
  const source = dragged.value
  dragged.value = -1
  if (source < 0 || source === target) return
  const next = [...items.value]
  const [item] = next.splice(source, 1)
  next.splice(target, 0, item)
  items.value = next
}
function sortBy(field) {
  items.value = [...items.value].sort((left, right) => String(left[field] || '').localeCompare(String(right[field] || ''), undefined, { numeric: true, sensitivity: 'base' }))
}
function reverse() { items.value = [...items.value].reverse() }
function selectAll(value) { items.value.forEach((item) => { item.included = value }) }
function apply() {
  emit('apply', { order: items.value.map((item) => item.id), selectedIds: items.value.filter((item) => item.included).map((item) => item.id) })
}
function close() { emit('close') }
function keydown(event) { if (event.key === 'Escape') close() }
onMounted(() => { reset(); window.addEventListener('keydown', keydown) })
onBeforeUnmount(() => window.removeEventListener('keydown', keydown))
</script>

<template>
  <div class="image-organizer-overlay" @click.self="close">
    <section class="image-organizer" role="dialog" aria-modal="true" :aria-label="`Organize images for ${projectTitle}`">
      <header><div><strong>organize images</strong><small>{{ projectTitle }} · {{ items.filter((item) => item.included).length }} selected</small></div><button type="button" aria-label="Close organizer" @click="close">X</button></header>
      <div class="image-organizer-layout">
        <section class="image-organizer-library">
          <header><strong>current images</strong><span>drag thumbnails to reorder</span></header>
          <div class="image-organizer-thumbnails">
            <article v-for="(item, index) in items" :key="item.id" :class="{ omitted: !item.included, dragging: dragged === index }" draggable="true" @dragstart="dragStart(index, $event)" @dragend="dragged = -1" @dragover.prevent @drop="drop(index)">
              <label><input v-model="item.included" type="checkbox" :aria-label="`Include ${item.title}`"><img :src="item.url" alt=""><strong>{{ item.title }}</strong><small v-if="item.subtitle">{{ item.subtitle }}</small></label>
            </article>
          </div>
        </section>
        <aside class="image-organizer-tools">
          <section><h3>selection</h3><div class="organizer-button-grid"><button type="button" @click="selectAll(true)">select all</button><button type="button" @click="selectAll(false)">select none</button></div></section>
          <section><h3>sort</h3><div class="organizer-button-grid"><button type="button" @click="sortBy('title')">title</button><button type="button" @click="sortBy('date')">date</button><button type="button" @click="reverse">reverse</button></div></section>
          <section class="image-organizer-preview"><h3>preview sequence</h3><ol><li v-for="(item, index) in items.filter((entry) => entry.included)" :key="item.id"><span>{{ String(index + 1).padStart(2, '0') }}</span><img :src="item.url" alt=""><div><strong>{{ item.title }}</strong><small v-if="item.subtitle">{{ item.subtitle }}</small></div></li></ol></section>
        </aside>
      </div>
      <footer><button type="button" @click="close">cancel</button><button type="button" class="primary-button" @click="apply">apply organization</button></footer>
    </section>
  </div>
</template>
