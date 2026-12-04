import test from 'node:test'
import assert from 'node:assert/strict'
import { buildSessionPolicy, sessionStatus } from '../src/lib/sessionPolicy.js'
import { sessionEntries } from '../src/lib/sessionSearch.js'

test('session lifetime options produce validated registration payloads', () => {
  const now = Date.parse('2026-12-03T00:00:00Z')
  assert.deepEqual(buildSessionPolicy({}), { expiration_mode: 'unlimited' })
  assert.deepEqual(buildSessionPolicy({ expiration_mode: 'single_use', max_uses: 99 }), { expiration_mode: 'single_use' })
  assert.deepEqual(buildSessionPolicy({ expiration_mode: 'max_uses', max_uses: '5' }), { expiration_mode: 'max_uses', max_uses: 5 })
  assert.deepEqual(buildSessionPolicy({ expiration_mode: 'expires_at', expires_at: '2026-12-03T08:00:00+07:00' }, now), { expiration_mode: 'expires_at', expires_at: '2026-12-03T01:00:00.000Z' })
  for (const count of [0, -1, 1.5, '', 1000000001]) assert.throws(() => buildSessionPolicy({ expiration_mode: 'max_uses', max_uses: count }))
  for (const value of ['', 'bad', '2026-12-02T00:00:00Z', '2026-12-03T00:00:00Z']) assert.throws(() => buildSessionPolicy({ expiration_mode: 'expires_at', expires_at: value }, now))
  assert.throws(() => buildSessionPolicy({ expiration_mode: 'unknown' }))
})
test('expired and exhausted sessions remain visible but cannot be selected', () => {
  assert.equal(sessionStatus({}), 'active')
  assert.equal(sessionStatus({ max_uses: 1, use_count: 1 }), 'exhausted')
  assert.equal(sessionStatus({ expires_at: '2000-01-01T00:00:00Z' }), 'expired')
  const rows = sessionEntries([{ session: 'expired', token_key: 'key', expires_at: '2000-01-01T00:00:00Z' }, { session: 'used', token_key: 'key', max_uses: 1, use_count: 1 }], [{ token_key: 'key', token: 'a'.repeat(32), name: 'Webhook' }])
  assert.ok(rows.every(row => row.disabled))
})
