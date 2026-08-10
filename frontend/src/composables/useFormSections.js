import { reactive } from 'vue'

export function useFormSections(initial = {}) {
  const collapsed = reactive({ ...initial })
  function toggleSection(name) {
    if (!(name in collapsed)) return
    collapsed[name] = !collapsed[name]
  }
  return { collapsed, toggleSection }
}
