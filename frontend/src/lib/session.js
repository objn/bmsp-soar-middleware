import { apiJSON } from './api.js'

export function parseMetadata(source) {
  const value = JSON.parse(source)
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error('metadata ต้องเป็น JSON object')
  if (new TextEncoder().encode(source).byteLength > 65536) throw new Error('metadata ต้องไม่เกิน 64 KiB')
  return value
}
export async function registerSession(apiBase, token, metadatas) {
  return apiJSON(apiBase, '/webhook-sessions', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ token, metadatas }) })
}
export const isUUID = value => /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(value)
