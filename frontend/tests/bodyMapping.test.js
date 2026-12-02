import test from 'node:test'
import assert from 'node:assert/strict'
import { listFields, mapTemplateField } from '../src/lib/bodyMapping.js'

test('field picker supports arrays, spaces and escaped JSON pointer keys', () => {
  const fields = listFields({ data: [{ 'Incident ID': 42 }], 'a/b': { '~key': true } })
  assert.ok(fields.some(field => field.placeholder === '{{body#/data/0/Incident ID}}'))
  assert.ok(fields.some(field => field.placeholder === '{{body#/a~1b/~0key}}'))
})

test('variable browser preserves order, values and usable references for nested fields', () => {
  const fields = listFields({ event: 'alert', data: [{ id: 42, 'Incident ID': '123' }], 'a.b': false })
  assert.deepEqual(fields.map(field => field.reference), [
    'body', 'body.event', 'body.data', 'body.data.0', 'body.data.0.id', 'body#/data/0/Incident ID', 'body#/a.b',
  ])
  assert.equal(fields[1].value, 'alert')
  assert.equal(fields[4].value, 42)
  assert.equal(fields[4].depth, 3)
})
test('mapping preserves the output shape and maps the selected field only', () => {
  const mapped = JSON.parse(mapTemplateField('{"data":[{"Incident ID":"","Tenant":"Dev"}]}', '/data/0/Incident ID', '/incident/id'))
  assert.equal(mapped.data[0]['Incident ID'], '{{body#/incident/id}}')
  assert.equal(mapped.data[0].Tenant, 'Dev')
})
test('whole payload mapping and invalid target paths are handled safely', () => {
  assert.equal(JSON.parse(mapTemplateField('{}', '', '')), '{{body#}}')
  assert.throws(() => mapTemplateField('{}', '/missing/field', '/input'))
  assert.equal(Object.prototype.polluted, undefined)
})
