import test from 'node:test'
import assert from 'node:assert/strict'
import { buildWebhookRequest } from '../src/lib/webhookRequest.js'

const input = {
  apiBase: 'http://localhost:3443/', method: 'GET', token: 'test-secret-token', queryMode: 'rows',
  queryRows: [
    { enabled: true, name: 'message', value: 'สวัสดี & a+b / ?' },
    { enabled: true, name: 'tag', value: 'a' },
    { enabled: true, name: 'tag', value: 'b' },
    { enabled: false, name: 'ignored', value: 'disabled' },
  ],
}

test('GET encodes values, preserves repeated keys and excludes disabled rows', () => {
  const request = buildWebhookRequest({ ...input, body: 'invalid JSON is irrelevant for GET' })
  const url = new URL(request.url)
  assert.equal(url.pathname, '/webhook')
  assert.equal(url.searchParams.get('token'), input.token)
  assert.equal(url.searchParams.get('message'), 'สวัสดี & a+b / ?')
  assert.deepEqual(url.searchParams.getAll('tag'), ['a', 'b'])
  assert.equal(url.searchParams.has('ignored'), false)
  assert.equal('body' in request.options, false)
  assert.equal(request.displayUrl.includes(input.token), false)
})

test('POST sends query parameters separately from its JSON body', () => {
  const body = '{\n "event": "alert"\n}'
  const request = buildWebhookRequest({ ...input, method: 'POST', body })
  assert.equal(new URL(request.url).searchParams.get('message'), input.queryRows[0].value)
  assert.equal(request.options.body, body)
  assert.equal(request.options.headers['Content-Type'], 'application/json')
})

test('raw query accepts leading question mark and preserves encoding/duplicates', () => {
  const request = buildWebhookRequest({ ...input, queryMode: 'raw', rawQuery: '?tag=a&tag=b&message=a%2Bb%20c' })
  const params = new URL(request.url).searchParams
  assert.deepEqual(params.getAll('tag'), ['a', 'b'])
  assert.equal(params.get('message'), 'a+b c')
})

test('token in query editor is rejected instead of silently overriding credentials', () => {
  assert.throws(() => buildWebhookRequest({ ...input, queryMode: 'raw', rawQuery: 'token=another' }), /token/)
  assert.throws(() => buildWebhookRequest({ ...input, queryRows: [{ enabled: true, name: 'token', value: 'another' }] }), /token/)
})

test('raw body preserves text and custom Content-Type without JSON validation', () => {
  const request = buildWebhookRequest({ ...input, method: 'POST', bodyMode: 'raw', body: '<event>test</event>\n', contentType: 'application/xml' })
  assert.equal(request.options.body, '<event>test</event>\n')
  assert.equal(request.options.headers['Content-Type'], 'application/xml')
})

test('empty POST mode sends no body or content type', () => {
  const request = buildWebhookRequest({ ...input, method: 'POST', bodyMode: 'none', body: 'stale text' })
  assert.equal('body' in request.options, false)
  assert.equal('headers' in request.options, false)
})

test('invalid JSON and oversized UTF-8 payloads are rejected before sending', () => {
  assert.throws(() => buildWebhookRequest({ ...input, method: 'POST', body: '{invalid}' }), /JSON/)
  assert.throws(() => buildWebhookRequest({ ...input, method: 'POST', bodyMode: 'raw', body: 'ก'.repeat(350000) }), /1 MiB/)
})

test('missing token, nameless parameters, and invalid content type are rejected', () => {
  assert.throws(() => buildWebhookRequest({ ...input, token: '  ' }), /token/)
  assert.throws(() => buildWebhookRequest({ ...input, queryRows: [{ enabled: true, name: '', value: 'value' }] }), /query parameter/)
  assert.throws(() => buildWebhookRequest({ ...input, method: 'POST', bodyMode: 'raw', contentType: 'text/plain\r\nInjected: value' }), /Content-Type/)
})
