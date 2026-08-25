import { reactive } from 'vue'

export const notice = reactive({
  visible: false,
  message: '',
  kind: 'notice',
  id: 0,
})

let hideTimer = null
let nextID = 1

export function showNotice(message, kind = 'notice', duration) {
  const text = String(message || '').trim()
  if (!text) return 0
  const id = nextID++
  if (hideTimer) clearTimeout(hideTimer)
  notice.id = id
  notice.message = text
  notice.kind = kind === 'error' ? 'error' : 'notice'
  notice.visible = true
  const lifetime = Number.isFinite(Number(duration))
    ? Math.max(800, Number(duration))
    : (notice.kind === 'error' ? 5200 : 2600)
  hideTimer = setTimeout(() => {
    if (notice.id !== id) return
    notice.visible = false
    hideTimer = null
  }, lifetime)
  return id
}

export function dismissNotice() {
  if (hideTimer) clearTimeout(hideTimer)
  hideTimer = null
  notice.visible = false
}
