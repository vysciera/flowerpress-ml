import { beginOperation, endOperation, updateOperation } from '../state/operation.js'

let unauthorizedHandler = null

export function configureUnauthorizedHandler(handler) {
  unauthorizedHandler = handler
}

function cookie(name) {
  const prefix = `${encodeURIComponent(name)}=`
  const item = document.cookie.split('; ').find((part) => part.startsWith(prefix))
  return item ? decodeURIComponent(item.slice(prefix.length)) : ''
}

function authenticationExpired() {
  queueMicrotask(() => unauthorizedHandler?.())
}

export async function api(path, options = {}) {
  const { busy = false, busyMessage = 'uploading and saving...', ...fetchOptions } = options
  const operationID = busy ? beginOperation(busyMessage) : 0
  const request = { credentials: 'same-origin', ...fetchOptions }
  request.headers = new Headers(fetchOptions.headers || {})
  const method = (request.method || 'GET').toUpperCase()
  if (!['GET', 'HEAD', 'OPTIONS'].includes(method)) {
    request.headers.set('X-CSRF-Token', cookie('neworigami_csrf'))
  }
  if (request.body && !(request.body instanceof FormData) && !request.headers.has('Content-Type')) {
    request.headers.set('Content-Type', 'application/json')
  }

  try {
    let response
    try {
      response = await fetch(path, request)
    } catch {
      const error = new Error('connection lost. please try again.')
      error.status = 0
      throw error
    }

    const contentType = response.headers.get('content-type') || ''
    const body = contentType.includes('application/json') ? await response.json() : null
    if (!response.ok) {
      if (response.status === 401 && body?.error === 'authentication required') authenticationExpired()
      const error = new Error(body?.error || `Request failed (${response.status})`)
      error.status = response.status
      error.data = body
      throw error
    }
    if (operationID) updateOperation(operationID, 100)
    return body
  } finally {
    if (operationID) endOperation(operationID)
  }
}

export function apiUpload(path, { method = 'POST', body, onProgress, busyMessage = 'uploading and saving...' } = {}) {
  const operationID = beginOperation(busyMessage)
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open(method, path)
    xhr.withCredentials = true
    xhr.setRequestHeader('X-CSRF-Token', cookie('neworigami_csrf'))
    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable) {
        const value = Math.round((event.loaded / event.total) * 100)
        onProgress?.(value)
        updateOperation(operationID, value)
      }
    }
    xhr.onerror = () => {
      const error = new Error('connection lost. please try again.')
      error.status = 0
      endOperation(operationID)
      reject(error)
    }
    xhr.onload = () => {
      let payload = null
      try {
        payload = xhr.responseText ? JSON.parse(xhr.responseText) : null
      } catch {
        // Non-JSON error responses fall through to the generic message below.
      }
      if (xhr.status >= 200 && xhr.status < 300) {
        onProgress?.(100)
        updateOperation(operationID, 100)
        endOperation(operationID)
        resolve(payload)
        return
      }
      if (xhr.status === 401 && payload?.error === 'authentication required') authenticationExpired()
      const error = new Error(payload?.error || `Request failed (${xhr.status})`)
      error.status = xhr.status
      error.data = payload
      endOperation(operationID)
      reject(error)
    }
    xhr.send(body)
  })
}
