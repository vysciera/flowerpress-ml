import { beginOperation, endOperation, updateOperation } from '../state/operation.js'
import { showNotice } from '../state/notice.js'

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
  const { busy, busyMessage = 'saving changes...', successMessage = '', flashErrors = true, ...fetchOptions } = options
  const request = { credentials: 'same-origin', ...fetchOptions }
  request.headers = new Headers(fetchOptions.headers || {})
  const method = (request.method || 'GET').toUpperCase()
  const mutation = !['GET', 'HEAD', 'OPTIONS'].includes(method)
  const showBusy = busy === true || (busy !== false && mutation)
  const operationID = showBusy ? beginOperation(busyMessage) : 0
  if (!['GET', 'HEAD', 'OPTIONS'].includes(method)) {
    request.headers.set('X-CSRF-Token', cookie('flowerpress_csrf'))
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
    if (successMessage) showNotice(successMessage)
    return body
  } catch (error) {
    if (mutation && flashErrors) showNotice(error?.message || 'action failed', 'error')
    throw error
  } finally {
    if (operationID) endOperation(operationID)
  }
}

export function apiUpload(path, { method = 'POST', body, headers = {}, onProgress, busyMessage = 'uploading and saving...', successMessage = '', flashErrors = true } = {}) {
  const operationID = beginOperation(busyMessage)
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open(method, path)
    xhr.withCredentials = true
    xhr.setRequestHeader('X-CSRF-Token', cookie('flowerpress_csrf'))
    for (const [name, value] of Object.entries(headers)) xhr.setRequestHeader(name, value)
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
      if (flashErrors) showNotice(error.message, 'error')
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
        if (successMessage) showNotice(successMessage)
        resolve(payload)
        return
      }
      if (xhr.status === 401 && payload?.error === 'authentication required') authenticationExpired()
      const error = new Error(payload?.error || `Request failed (${xhr.status})`)
      error.status = xhr.status
      error.data = payload
      endOperation(operationID)
      if (flashErrors) showNotice(error.message, 'error')
      reject(error)
    }
    xhr.send(body)
  })
}
