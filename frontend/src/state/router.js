import { reactive, ref } from 'vue'
import { askConfirm } from './confirm.js'

export const route = reactive({ path: window.location.pathname, search: window.location.search })
export const navigationGuard = ref(null)

export function syncRoute() {
  route.path = window.location.pathname
  route.search = window.location.search
}

let listenersInstalled = false

export function installNavigationListeners() {
  if (listenersInstalled) return
  listenersInstalled = true
  window.addEventListener('popstate', syncRoute)
  window.addEventListener('beforeunload', (event) => {
    if (navigationGuard.value?.()) {
      event.preventDefault()
      event.returnValue = ''
    }
  })
}

export async function navigate(path, { replace = false, bypassGuard = false } = {}) {
  if (path === `${route.path}${route.search}`) return
  if (!bypassGuard && navigationGuard.value) {
    const message = navigationGuard.value()
    if (message) {
      const leave = await askConfirm({
        title: 'Leave without saving?',
        message,
        confirmLabel: 'leave anyway',
      })
      if (!leave) return
    }
  }
  const from = `${route.path}${route.search}`
  if (replace) history.replaceState({ ...(history.state || {}), from }, '', path)
  else history.pushState({ from }, '', path)
  syncRoute()
  window.scrollTo({ top: 0 })
}

export function routeClick(event, path) {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) return
  event.preventDefault()
  void navigate(path)
}

export function projectSlug(path) {
  const match = path.match(/^\/projects\/([^/]+)\/?$/)
  return match && match[1] !== 'new' ? decodeURIComponent(match[1]) : null
}

export function articleSlug(path) {
  const match = path.match(/^\/articles\/([^/]+)\/?$/)
  return match && match[1] !== 'new' ? decodeURIComponent(match[1]) : null
}

export function projectEditSlug(path) {
  const match = path.match(/^\/projects\/([^/]+)\/edit\/?$/)
  return match ? decodeURIComponent(match[1]) : null
}

export function articleEditSlug(path) {
  const match = path.match(/^\/articles\/([^/]+)\/edit\/?$/)
  return match ? decodeURIComponent(match[1]) : null
}

export function query(name, fallback = '') {
  return new URLSearchParams(route.search).get(name) || fallback
}
