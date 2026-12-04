import { apiJSON } from './api.js'
import { buildSessionPolicy } from './sessionPolicy.js'
import { parse, printParseErrorCode } from 'jsonc-parser'

export function metadataDiagnostics(source) {
  const errors = []
  parse(source, errors, { disallowComments: true, allowTrailingComma: false })
  if (errors.length) return errors.slice(0, 50).map(error => ({ from: error.offset, to: Math.min(source.length, error.offset + Math.max(1, error.length)), severity: 'error', message: printParseErrorCode(error.error) }))
  try { parseMetadata(source); return [] }
  catch (cause) { return [{ from: 0, to: source.length, severity: 'error', message: cause.message }] }
}

export function parseMetadata(source) {
  const value = JSON.parse(source)
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error('metadata ต้องเป็น JSON object')
  if (new TextEncoder().encode(source).byteLength > 65536) throw new Error('metadata ต้องไม่เกิน 64 KiB')
  return value
}
export async function registerSession(apiBase, token, metadatas, policy = {}) {
  if (!token?.trim()) throw new Error('ต้องระบุ Webhook token ก่อน Register session')
  return apiJSON(apiBase, '/webhook-sessions', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ token: token.trim(), metadatas, ...(Object.keys(policy).length ? buildSessionPolicy(policy) : {}) }) })
}
export const isUUID = value => /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(value)
