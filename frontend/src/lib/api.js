let customerScope = ''
export function setCustomerScope(id = '') { customerScope = id }
export function getCustomerScope() { return customerScope }
export function customerIDs(user) { return [...new Set((Array.isArray(user?.customer_ids) ? user.customer_ids : [user?.customer_id]).filter(Boolean))] }
export function canManageUser(actor, account) {
  if (typeof account.can_manage === 'boolean') return account.can_manage
  const special = '00000000-0000-4000-8000-000000000001'
  if (account.customer_id === special && (actor.customer_id !== special || actor.role !== 'admin')) return false
  if (actor.customer_id !== special && !customerIDs(account).every(id => customerIDs(actor).includes(id))) return false
  return actor.role === 'admin' || actor.role === 'developer' && account.role !== 'admin'
}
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
  if (!response.ok) { const error = new Error(data?.error || 'ดำเนินการไม่สำเร็จ'); error.status = response.status; error.data = data; throw error }
  return data
}
export function can(role, permission) {
  const permissions = { read: ['admin', 'developer', 'user', 'visitor'], write: ['admin', 'developer', 'user'], test: ['admin', 'developer', 'user'], delete: ['admin', 'developer'], users: ['admin', 'developer'] }
  return (permissions[permission] || []).includes(role)
}
