import test from 'node:test'
import assert from 'node:assert/strict'
import { parseTemplate, templateDiagnostics, commentRanges } from '../src/lib/jsonTemplate.js'

test('JSONC allows line/block comments and preserves URLs, strings and placeholders', () => {
  const source = `{
    // IP ที่ได้รับทั้งหมด
    "blockip": "{{body.ip}}",
    /* ข้อมูลประกอบ */
    "url": "https://example.com/a//b",
    "text": "/* literal, not a comment */"
  } // end`
  assert.deepEqual(parseTemplate(source), { blockip: '{{body.ip}}', url: 'https://example.com/a//b', text: '/* literal, not a comment */' })
  assert.equal(templateDiagnostics(source).length, 0)
  const comments = commentRanges(source).map(range => source.slice(range.from, range.to))
  assert.deepEqual(comments, ['// IP ที่ได้รับทั้งหมด', '/* ข้อมูลประกอบ */', '// end'])
})

test('JSONC still rejects malformed JSON, unclosed comments and trailing commas', () => {
  for (const source of ['{ title: "wrong" }', '{"x": 1,}', '{"x": /* unclosed', '{"x": {{body.ip}}}', '// no JSON', '']) {
    assert.throws(() => parseTemplate(source), SyntaxError)
    assert.ok(templateDiagnostics(source).length)
  }
  assert.deepEqual(parseTemplate('[1, /* typed values */ true, null, {"x": "\\\"//still a string"}]'), [1, true, null, { x: '\"//still a string' }])
})
