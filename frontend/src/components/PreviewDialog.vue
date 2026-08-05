<script setup>
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'

const props = defineProps({
  open: { type: Boolean, default: false },
  label: { type: String, default: 'Preview' },
})
const emit = defineEmits(['close'])
const dialog = ref(null)

function close() { emit('close') }
function keydown(event) {
  if (!props.open) return
  if (event.key === 'Escape') {
    close()
    return
  }
  if (event.key !== 'Tab' || !dialog.value) return
  const controls = [...dialog.value.querySelectorAll('button:not([disabled]), a[href], input:not([disabled]), textarea:not([disabled])')]
  if (!controls.length) return
  const first = controls[0]
  const last = controls.at(-1)
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault()
    last.focus()
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault()
    first.focus()
  }
}

watch(() => props.open, async (open) => {
  document.body.classList.toggle('modal-open', open)
  if (open) {
    await nextTick()
    dialog.value?.querySelector('.preview-close')?.focus()
  }
})
window.addEventListener('keydown', keydown)
onBeforeUnmount(() => {
  window.removeEventListener('keydown', keydown)
  document.body.classList.remove('modal-open')
})
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="preview-overlay" @click.self="close">
      <section ref="dialog" class="preview-dialog" role="dialog" aria-modal="true" :aria-label="label">
        <button type="button" class="preview-close" aria-label="Close preview" @click="close">X</button>
        <header class="preview-dialog-header"><span>preview</span><slot name="header" /></header>
        <div class="preview-canvas"><slot /></div>
      </section>
    </div>
  </Teleport>
</template>
