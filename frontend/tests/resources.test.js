import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { createRequire } from 'node:module'
import { pathToFileURL } from 'node:url'
import { parse, compileScript } from '@vue/compiler-sfc'
import { h, nextTick } from 'vue'
import { harness } from './helpers/vueHarness.js'

async function component(name) {
  const vueURL = pathToFileURL(createRequire(import.meta.url).resolve('vue')).href
  const { descriptor } = parse(await readFile(new URL(`../src/components/${name}.vue`, import.meta.url), 'utf8'))
  const code = compileScript(descriptor, { id: name, inlineTemplate: true }).content
    .replace(/from ['"]vue['"]/g, `from ${JSON.stringify(vueURL)}`)
    .replace(/from ['"]\.\.\/lib\/api.js['"]/g, `from ${JSON.stringify(new URL('../src/lib/api.js', import.meta.url).href)}`)
    .replace("import AccountModal from './AccountModal.vue'", 'const AccountModal = { render() { return null } }')
  return (await import(`data:text/javascript;base64,${Buffer.from(code).toString('base64')}`)).default
}
const text = node => String(node.text || '') + node.children.map(text).join('')
const flush = async () => { for (let i = 0; i < 25; i++) { await Promise.resolve(); await nextTick() } }

test('raw file editor sends only appended text for PATCH, preserves token and honors read-only roles', async () => {
  const RawFiles = await component('RawFiles'), original = globalThis.fetch
  const originalDocument = globalThis.Document, originalShadowRoot = globalThis.ShadowRoot
  globalThis.Document = class {}; globalThis.ShadowRoot = class {}
  const file = { id: 'file-id', name: 'events.txt', token: 'a'.repeat(64), content: 'original', size: 8, updated_at: '2026-12-08T00:00:00Z' }, calls = []
  globalThis.fetch = async (url, options) => {
    calls.push({ url, options })
    if (options.method === 'PATCH') { file.content += JSON.parse(options.body).content; file.size = file.content.length }
    return { ok: true, status: 200, json: async () => url.endsWith('/raw-files') ? [{ ...file, content: '' }] : { ...file } }
  }
  const ui = harness(), app = ui.renderer.createApp({ render: () => h(RawFiles, { apiBase: 'http://test', userRole: 'admin' }) })
  const button = label => ui.find(ui.root, node => node.type === 'button' && text(node) === label)
  try {
    app.mount(ui.root); await flush()
    await button('เปิด / แก้ไข').props.onClick(); await flush()
    const mode = ui.find(ui.root, node => node.type === 'select')
    mode.props['onUpdate:modelValue']('PATCH'); mode.props.onChange(); await flush()
    let editor = ui.find(ui.root, node => node.type === 'textarea')
    assert.equal(editor.value, '')
    editor.props['onUpdate:modelValue']('+new'); await flush()
    await ui.find(ui.root, node => node.type === 'form').props.onSubmit({ preventDefault() {} }); await flush()
    const request = calls.find(call => call.options.method === 'PATCH')
    assert.deepEqual(JSON.parse(request.options.body), { name: 'events.txt', content: '+new' })
    assert.equal(request.options.headers.get('X-CSRF-Protection'), '1')
    assert.equal(ui.find(ui.root, node => node.type === 'textarea').value, 'original+new')
    assert.equal(ui.find(ui.root, node => node.type === 'input' && node.props.readonly !== undefined)?.props.value, file.token)
    app.unmount()
    const visitor = harness(), visitorApp = visitor.renderer.createApp({ render: () => h(RawFiles, { apiBase: 'http://test', userRole: 'visitor' }) })
    visitorApp.mount(visitor.root); await flush()
    assert.equal(visitor.find(visitor.root, node => node.type === 'button' && text(node) === 'เพิ่มไฟล์'), undefined)
    assert.equal(visitor.find(visitor.root, node => node.type === 'button' && text(node) === 'ลบ'), undefined)
    visitorApp.unmount()
  } finally { app.unmount(); globalThis.fetch = original; globalThis.Document = originalDocument; globalThis.ShadowRoot = originalShadowRoot }
})

test('only an Admin in BMSP can create customer groups and add special-group members', async () => {
  const Customers = await component('CustomerManagement'), original = globalThis.fetch
  const special = '00000000-0000-4000-8000-000000000001', regular = '00000000-0000-4000-8000-000000000002'
  globalThis.fetch = async url => ({ ok: true, status: 200, json: async () => url.endsWith('/customers') ? [{ id: special, name: 'BMSP Admin', members: 1, special: true }, { id: regular, name: 'Default Customer', members: 0 }] : [] })
  try {
    for (const [customer_id, role, expected] of [[special, 'admin', true], [special, 'developer', false], [regular, 'admin', false]]) {
      const ui = harness(), app = ui.renderer.createApp({ render: () => h(Customers, { apiBase: 'http://test', currentUser: { id: 'actor', customer_id, role } }) })
      app.mount(ui.root); await flush()
      assert.equal(!!ui.find(ui.root, node => node.type === 'button' && text(node) === 'เพิ่ม Customer'), expected)
      if (customer_id === special) assert.equal(!!ui.find(ui.root, node => node.type === 'button' && text(node) === 'เพิ่มสมาชิก'), expected)
      app.unmount()
    }
  } finally { globalThis.fetch = original }
})
