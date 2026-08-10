<script setup>
import { nextTick, ref, watch } from 'vue'
import { confirmState, resolveConfirm } from '../state/confirm.js'

const dialog = ref(null)

watch(() => confirmState.open, async (open) => {
  if (open) {
    await nextTick()
    dialog.value?.querySelector('button')?.focus()
    document.body.classList.add('modal-open')
  } else {
    document.body.classList.remove('modal-open')
  }
})

function keydown(event) {
  if (event.key === 'Escape') resolveConfirm(false)
  if (event.key !== 'Tab') return
  const items = [...dialog.value.querySelectorAll('button')]
  if (!items.length) return
  const first = items[0]
  const last = items.at(-1)
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault()
    last.focus()
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault()
    first.focus()
  }
}
</script>

<template>
  <div v-if="confirmState.open" class="modal-overlay" @click.self="resolveConfirm(false)">
    <section ref="dialog" class="confirm-dialog" role="alertdialog" aria-modal="true" aria-labelledby="confirm-title" @keydown="keydown">
      <button class="dialog-x" type="button" aria-label="Cancel" @click="resolveConfirm(false)">X</button>
      <div class="confirm-icon" :class="{ danger: confirmState.danger }">{{ confirmState.danger ? '!' : 'i' }}</div>
      <h2 id="confirm-title">{{ confirmState.title }}</h2>
      <p>{{ confirmState.message }}</p>
      <div class="dialog-actions">
        <button type="button" @click="resolveConfirm(false)">cancel</button>
        <button v-if="confirmState.alternateLabel" type="button" @click="resolveConfirm(confirmState.alternateValue)">
          {{ confirmState.alternateLabel }}
        </button>
        <button type="button" :class="{ 'danger-button': confirmState.danger }" @click="resolveConfirm(confirmState.confirmValue)">
          {{ confirmState.confirmLabel }}
        </button>
      </div>
    </section>
  </div>
</template>
