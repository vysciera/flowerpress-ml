import { reactive } from 'vue'

export const confirmState = reactive({
  open: false,
  title: '',
  message: '',
  confirmLabel: 'continue',
  danger: false,
  resolve: null,
})

export function askConfirm({ title, message, confirmLabel = 'continue', danger = false }) {
  return new Promise((resolve) => {
    Object.assign(confirmState, { open: true, title, message, confirmLabel, danger, resolve })
  })
}

export function resolveConfirm(value) {
  const done = confirmState.resolve
  confirmState.open = false
  confirmState.resolve = null
  done?.(value)
}
