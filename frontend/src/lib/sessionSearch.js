import { sessionStatus, sessionStatusLabel } from './sessionPolicy.js'

export function sessionEntries(sessions, endpoints) {
  const owners = new Map(endpoints.map(endpoint => [endpoint.token_key, endpoint]))
  return sessions.map(session => {
    const owner = owners.get(session.token_key)
    return { ...session, id: session.session, name: session.session, token: owner?.token || '',
      webhookName: owner?.name || 'Token เดิมถูกลบหรือเปลี่ยนแล้ว',
      description: `${owner ? `${owner.name} · Token ${owner.token}` : 'Token เดิมถูกลบหรือเปลี่ยนแล้ว'} · ${sessionStatusLabel(session)}`, disabled: !owner || sessionStatus(session) !== 'active' }
  })
}
export function filterSessions(entries, tokenQuery = '', uuidQuery = '') {
  const token = tokenQuery.trim().toLocaleLowerCase(), uuid = uuidQuery.trim().toLocaleLowerCase()
  return entries.filter(item => `${item.token} ${item.webhookName}`.toLocaleLowerCase().includes(token) && item.session.toLocaleLowerCase().includes(uuid))
}
