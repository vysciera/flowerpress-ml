import { onBeforeUnmount, onMounted } from 'vue'
import { navigationGuard } from '../state/router.js'

export function useUnsavedGuard(dirty, message) {
  const guard = () => dirty.value ? message : ''
  onMounted(() => { navigationGuard.value = guard })
  onBeforeUnmount(() => {
    if (navigationGuard.value === guard) navigationGuard.value = null
  })
}
