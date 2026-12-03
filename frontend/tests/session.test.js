import test from 'node:test'
import assert from 'node:assert/strict'
import { buildWebhookRequest } from '../src/lib/webhookRequest.js'
import { listFields } from '../src/lib/bodyMapping.js'
import { parseMetadata, registerSession, metadataDiagnostics } from '../src/lib/session.js'

const id = '550e8400-e29b-41d4-a716-446655440000'
const input = { apiBase: 'http://test', method: 'GET', token: 'test', queryMode: 'rows', queryRows: [{ enabled: true, name: 'event', value: 'test' }] }
test('metadata editor diagnostics validate syntax, object shape and size without allowing JSONC', () => {
  assert.deepEqual(metadataDiagnostics('{"customer":"Acme","ids":[1,2]}'), [])
  for (const source of ['', '{', '{"customer":}', '{"a":1,}', '{/* note */"a":1}', '[]', 'null', '1']) {
    const diagnostics = metadataDiagnostics(source)
    assert.ok(diagnostics.length > 0, `must reject ${source}`)
    assert.ok(diagnostics.every(item => item.severity === 'error' && item.from >= 0 && item.to <= source.length))
  }
  assert.match(metadataDiagnostics(JSON.stringify({ a: 'ก'.repeat(30000) }))[0].message, /64 KiB/)
  assert.deepEqual(metadataDiagnostics('{"a":1}'), [], 'errors clear when corrected')
})
test('optional session is sent separately from incoming payload for GET and POST', () => {
  for (const method of ['GET', 'POST']) {
    const request = buildWebhookRequest({ ...input, method, session: id, body: '{"session":"body value"}' })
    const url = new URL(request.url)
    assert.equal(url.searchParams.get('session'), id)
    assert.equal(url.searchParams.get('event'), 'test')
    assert.ok(request.displayUrl.includes(`session=${id}`))
    assert.ok(request.displayUrl.includes('token=••••'))
    if (method === 'POST') assert.equal(request.options.body, '{"session":"body value"}')
  }
  assert.equal(new URL(buildWebhookRequest(input).url).searchParams.has('session'), false)
  assert.throws(() => buildWebhookRequest({ ...input, session: 'bad' }), /UUID/)
  assert.throws(() => buildWebhookRequest({ ...input, queryMode: 'raw', rawQuery: `session=${id}` }), /Session UUID/)
})
test('metadata variable references preserve roots, arrays and JSON pointer escaping', () => {
  const fields = listFields({ customer: 'Acme', ids: [1, 2], 'a/b': { 'with space': true } }, '', 'metadatas', [], 'metadatas')
  assert.equal(fields[0].reference, 'metadatas')
  assert.equal(fields.find(f => f.pointer === '/ids/1').reference, 'metadatas.ids.1')
  assert.equal(fields.find(f => f.value === true).reference, 'metadatas#/a~1b/with space')
  assert.equal(fields.find(f => f.value === true).placeholder, '{{metadatas#/a~1b/with space}}')
  assert.ok(fields.every(f => f.reference.startsWith('metadatas')))
  assert.equal(listFields({ customer: 'body' })[1].reference, 'body.customer')
})
test('metadata requires a bounded JSON object and registration uses protected API', async () => {
  assert.deepEqual(parseMetadata('{"nested":{"ids":[1,true]}}'), { nested: { ids: [1, true] } })
  for (const value of ['null', '[]', '1', '"text"', '{']) assert.throws(() => parseMetadata(value))
  assert.throws(() => parseMetadata(JSON.stringify({ a: 'ก'.repeat(30000) })), /64 KiB/)
  const original = globalThis.fetch
  try {
    globalThis.fetch = async (url, options) => {
      assert.equal(url, 'http://test/api/v1/webhook-sessions')
      assert.equal(options.credentials, 'include')
      assert.equal(options.headers.get('X-CSRF-Protection'), '1')
      assert.deepEqual(JSON.parse(options.body), { token: 'token', metadatas: { customer: 'Acme' } })
      return { ok: true, status: 201, json: async () => ({ session: id }) }
    }
    assert.equal((await registerSession('http://test', 'token', { customer: 'Acme' })).session, id)
  } finally { globalThis.fetch = original }
})
