import { reactive } from 'vue'

export const operation = reactive({
  active: false,
  message: 'uploading and saving...',
  progress: 0,
})

let nextID = 1
const activeOperations = new Map()

function syncOperation() {
  const entries = [...activeOperations.values()]
  if (!entries.length) {
    operation.active = false
    operation.progress = 0
    operation.message = 'uploading and saving...'
    return
  }
  const latest = entries.at(-1)
  operation.active = true
  operation.message = latest.message || 'uploading and saving...'
  operation.progress = Number(latest.progress) || 0
}

export function beginOperation(message = 'uploading and saving...') {
  const id = nextID++
  activeOperations.set(id, { message, progress: 0 })
  syncOperation()
  return id
}

export function updateOperation(id, progress) {
  const entry = activeOperations.get(id)
  if (!entry) return
  entry.progress = Math.max(0, Math.min(100, Number(progress) || 0))
  syncOperation()
}

export function endOperation(id, { delay = 220 } = {}) {
  const entry = activeOperations.get(id)
  if (!entry) return
  entry.progress = 100
  syncOperation()
  window.setTimeout(() => {
    activeOperations.delete(id)
    syncOperation()
  }, delay)
}
