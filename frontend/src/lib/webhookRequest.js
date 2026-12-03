import { isUUID } from './session.js'

export function buildWebhookRequest({ apiBase, method, token, session = '', queryMode, queryRows = [], rawQuery = '', bodyMode = 'json', body = '', contentType = 'text/plain' }) {
  if (!apiBase) throw new Error('กรุณากำหนด VITE_API_BASE_URL ใน .env')
  if (!['GET', 'POST'].includes(method)) throw new Error('Webhook รองรับ GET และ POST')
  if (!token.trim()) throw new Error('กรุณาระบุ token ของ webhook')

  const params = new URLSearchParams()
  if (queryMode === 'raw') {
    const raw = new URLSearchParams(rawQuery.replace(/^\?/, ''))
    for (const [name, value] of raw) params.append(name, value)
  } else {
    for (const row of queryRows) {
      if (!row.enabled || (!row.name && !row.value)) continue
      if (!row.name) throw new Error('กรุณาระบุชื่อ query parameter')
      params.append(row.name, row.value)
    }
  }
  if (params.has('session')) throw new Error('กรุณาใส่ session ในช่อง Session UUID แยกจาก query parameters')
  if (session && !isUUID(session.trim())) throw new Error('Session ต้องเป็น UUID')
  if (params.has('token')) throw new Error('กรุณาใส่ token ในช่อง Webhook token แยกจาก query parameters')

  const withToken = new URLSearchParams({ token: token.trim() })
  if (session.trim()) withToken.set('session', session.trim())
  for (const [name, value] of params) withToken.append(name, value)
  const base = `${apiBase.replace(/\/+$/, '')}/webhook`
  const url = `${base}?${withToken}`
  const displayUrl = `${base}?token=••••${session.trim() ? `&session=${encodeURIComponent(session.trim())}` : ''}${params.size ? `&${params}` : ''}`
  const options = { method }

  if (method === 'POST' && bodyMode !== 'none') {
    if (bodyMode === 'json') {
      try { JSON.parse(body) } catch { throw new Error('รูปแบบ JSON ไม่ถูกต้อง หรือเลือก “ไม่มี body” หากต้องการส่ง body ว่าง') }
      options.headers = { 'Content-Type': 'application/json' }
    } else {
      if (/[\r\n]/.test(contentType)) throw new Error('Content-Type ไม่ถูกต้อง')
      options.headers = { 'Content-Type': contentType.trim() || 'application/octet-stream' }
    }
    if (new TextEncoder().encode(body).byteLength > 1048576) throw new Error('Request body ต้องมีขนาดไม่เกิน 1 MiB')
    options.body = body
  }
  return { url, displayUrl, options }
}
