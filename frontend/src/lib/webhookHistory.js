// Only request settings are retained. Tokens are represented by SHA-256 keys.
const prefix = 'bmsp.webhook-last-request.v1:'
async function historyKey(apiBase, token) {
  if (!token.trim()) return null
  const bytes = new TextEncoder().encode(`${apiBase.replace(/\/+$/, '')}\n${token.trim()}`)
  const digest = await globalThis.crypto.subtle.digest('SHA-256', bytes)
  return prefix + Array.from(new Uint8Array(digest), byte => byte.toString(16).padStart(2, '0')).join('')
}
export async function readWebhookHistory(apiBase, token) {
  try {
    if (!globalThis.localStorage) return null
    const key = await historyKey(apiBase, token)
    if (!key) return null
    const value = JSON.parse(globalThis.localStorage.getItem(key))
    if (!value || !['GET','POST'].includes(value.method) || !['rows','raw'].includes(value.queryMode) || !['json','raw','none'].includes(value.bodyMode) || typeof value.body !== 'string' || typeof value.rawQuery !== 'string' || typeof value.contentType !== 'string' || !Array.isArray(value.queryRows) || value.queryRows.some(row => !row || typeof row.name !== 'string' || typeof row.value !== 'string' || typeof row.enabled !== 'boolean') || typeof value.session !== 'string' || !Number.isFinite(value.sentAt)) return null
    return value
  } catch { return null }
}
export async function saveWebhookHistory(apiBase, token, input) {
  try {
    if (!globalThis.localStorage) return false
    const key = await historyKey(apiBase, token)
    if (!key) return false
    const value = { method:input.method, queryMode:input.queryMode, queryRows:input.queryRows.map(({enabled,name,value}) => ({enabled,name,value})), rawQuery:input.rawQuery, bodyMode:input.bodyMode, body:input.body, contentType:input.contentType, session:input.session || '', sentAt:Date.now() }
    const storage = globalThis.localStorage
    const keys = Object.keys(storage).filter(name => name.startsWith(prefix))
    const oldest = keys.filter(name => name !== key).map(name => {
      try { return {name,time:JSON.parse(storage.getItem(name)).sentAt || 0} } catch { return {name,time:0} }
    }).sort((a,b) => a.time-b.time)
    const encoded = JSON.stringify(value)
    try { storage.setItem(key, encoded) } catch (error) {
      if (error.name !== 'QuotaExceededError') return false
      let saved = false
      while (oldest.length) {
        storage.removeItem(oldest.shift().name)
        try { storage.setItem(key, encoded); saved = true; break } catch { /* Try the next oldest request. */ }
      }
      if (!saved) return false
    }
    // Bound retained histories; storage failures never block sending.
    const overflow = Object.keys(storage).filter(name => name.startsWith(prefix)).length - 20
    if (overflow > 0) for (const entry of oldest.slice(0,overflow)) storage.removeItem(entry.name)
    return true
  } catch { return false }
}
