export const policyLabels = { unlimited: 'ไม่มีหมดอายุ', single_use: 'ใช้ครั้งเดียว', expires_at: 'หมดตามเวลา', max_uses: 'หมดตามจำนวนครั้งที่ใช้' }
export function buildSessionPolicy(input = {}, now = Date.now()) {
  const mode = input.expiration_mode || 'unlimited'
  if (mode === 'unlimited' || mode === 'single_use') return { expiration_mode: mode }
  if (mode === 'expires_at') {
    const date = new Date(input.expires_at)
    if (!Number.isFinite(date.getTime()) || date.getTime() <= now) throw new Error('กรุณาระบุเวลาหมดอายุในอนาคต')
    return { expiration_mode: mode, expires_at: date.toISOString() }
  }
  if (mode === 'max_uses') {
    const count = Number(input.max_uses)
    if (!Number.isSafeInteger(count) || count < 1 || count > 1000000000) throw new Error('จำนวนครั้งต้องเป็นจำนวนเต็ม 1–1,000,000,000')
    return { expiration_mode: mode, max_uses: count }
  }
  throw new Error('ประเภทอายุ Session ไม่ถูกต้อง')
}
export function sessionStatus(item, now = Date.now()) {
  if (item.expires_at && new Date(item.expires_at).getTime() <= now) return 'expired'
  if (item.max_uses != null && (item.use_count || 0) >= item.max_uses) return 'exhausted'
  return item.status || 'active'
}
export function sessionStatusLabel(item) {
  return { active: 'ใช้งานได้', expired: 'หมดอายุ', exhausted: 'ใช้ครบจำนวนแล้ว' }[sessionStatus(item)]
}
