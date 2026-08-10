import { ref } from 'vue'
import { api } from '../lib/api.js'

export function useProjectRevisions(apiBase, enabled = true) {
  const revisions = ref([])

  async function loadRevisions() {
    if (!enabled || !apiBase) return
    try { revisions.value = (await api(`${apiBase}/revisions`)).revisions || [] }
    catch { revisions.value = [] }
  }

  return { revisions, loadRevisions }
}
