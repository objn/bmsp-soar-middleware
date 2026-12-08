let customerScope = ''
export function setCustomerScope(id = '') { customerScope = id }
export function getCustomerScope() { return customerScope }
export async function apiFetch(url, options = {}) {
  const headers = new Headers(options.headers)
  if (customerScope && !headers.has('X-Customer-ID')) headers.set('X-Customer-ID', customerScope)
  if (!['GET', 'HEAD'].includes((options.method || 'GET').toUpperCase())) headers.set('X-CSRF-Protection', '1')
  const response = await globalThis.fetch(url, { ...options, headers, credentials: 'include' })
  if (response.status === 401 && !String(url).includes('/auth/login') && typeof window !== 'undefined') window.dispatchEvent(new Event('session-expired'))
  return response
}
export async function apiJSON(base, path, options = {}) {
  const response = await apiFetch(`${base}/api/v1${path}`, { ...options, signal: options.signal || AbortSignal.timeout(15000) })
  const data = response.status === 204 ? null : await response.json()
  if (!response.ok) { const error = new Error(data?.error || 'ดำเนินการไม่สำเร็จ'); error.status = response.status; throw error }
  return data
}
export function can(role, permission) {
  const permissions = { read: ['admin', 'developer', 'user', 'visitor'], write: ['admin', 'developer', 'user'], test: ['admin', 'developer', 'user'], delete: ['admin', 'developer'], users: ['admin', 'developer'] }
  return (permissions[permission] || []).includes(role)
}
