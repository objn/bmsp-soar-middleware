import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { createRequire } from 'node:module'
import { pathToFileURL } from 'node:url'
import { parse, compileScript } from '@vue/compiler-sfc'
import { h, nextTick } from 'vue'
import { harness } from './helpers/vueHarness.js'
import { setCustomerScope } from '../src/lib/api.js'

async function component(name, asURL = false) {
  const vueURL = pathToFileURL(createRequire(import.meta.url).resolve('vue')).href
  const { descriptor } = parse(await readFile(new URL(`../src/components/${name}.vue`, import.meta.url), 'utf8'))
  let code = compileScript(descriptor, { id: name, inlineTemplate: true }).content
    .replace(/from ['"]vue['"]/g, `from ${JSON.stringify(vueURL)}`)
    .replace(/from ['"]\.\.\/lib\/api.js['"]/g, `from ${JSON.stringify(new URL('../src/lib/api.js', import.meta.url).href)}`)
    .replace("import AccountModal from './AccountModal.vue'", 'const AccountModal = { render() { return null } }')
  if (code.includes("import OverwriteFileModal from './OverwriteFileModal.vue'")) code = code.replace("'./OverwriteFileModal.vue'", JSON.stringify(await component('OverwriteFileModal', true)))
  const moduleURL = `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
  return asURL ? moduleURL : (await import(moduleURL)).default
}
const text = node => String(node.text || '') + node.children.map(text).join('')
const flush = async () => { for (let i = 0; i < 25; i++) { await Promise.resolve(); await nextTick() } }

test('raw file editor loads content and replaces it with PUT without offering a method selector', async () => {
  const RawFiles = await component('RawFiles'), original = globalThis.fetch
  const originalDocument = globalThis.Document, originalShadowRoot = globalThis.ShadowRoot
  globalThis.Document = class {}; globalThis.ShadowRoot = class {}
  const file = { id: 'file-id', name: 'events.txt', token: 'a'.repeat(64), content: 'original', size: 8, updated_at: '2026-12-08T00:00:00Z' }, calls = []
  globalThis.fetch = async (url, options) => {
    calls.push({ url, options })
    if (options.method === 'PUT') { file.content = JSON.parse(options.body).content; file.size = file.content.length }
    return { ok: true, status: 200, json: async () => url.endsWith('/raw-files') ? [{ ...file, content: '' }] : { ...file } }
  }
  const ui = harness(), app = ui.renderer.createApp({ render: () => h(RawFiles, { apiBase: 'http://test', prefixDomain: 'https://public.example/mid/api', userRole: 'admin' }) })
  const button = label => ui.find(ui.root, node => node.type === 'button' && text(node) === label)
  try {
    app.mount(ui.root); await flush()
    await button('เปิด / แก้ไข').props.onClick(); await flush()
    assert.equal(ui.find(ui.root, node => node.type === 'select'), undefined)
    let editor = ui.find(ui.root, node => node.type === 'textarea')
    assert.equal(editor.value, 'original')
    editor.props['onUpdate:modelValue']('replacement'); await flush()
    await ui.find(ui.root, node => node.type === 'form').props.onSubmit({ preventDefault() {} }); await flush()
    const request = calls.find(call => call.options.method === 'PUT')
    assert.deepEqual(JSON.parse(request.options.body), { name: 'events.txt', content: 'replacement' })
    assert.equal(request.options.headers.get('X-CSRF-Protection'), '1')
    assert.equal(ui.find(ui.root, node => node.type === 'textarea').value, 'replacement')
    const info = ui.find(ui.root, node => node.props.class === 'raw-api-info')
    assert.ok(ui.find(info, node => node.type === 'input' && node.props.value === file.token))
    assert.ok(ui.find(info, node => node.type === 'input' && node.props.value === 'https://public.example/mid/api/raw-files/events.txt'))
    assert.equal(calls.some(call => call.options.method === 'PATCH'), false)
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

test('adding a duplicate file asks for confirmation and overwrites only the server-identified file', async () => {
  const RawFiles = await component('RawFiles'), original = globalThis.fetch
  const originalDocument = globalThis.document, originalDocumentType = globalThis.Document, originalShadowRoot = globalThis.ShadowRoot
  globalThis.Document = class {}; globalThis.ShadowRoot = class {}
  globalThis.document = { body: { style: {} }, activeElement: { focus() {} }, addEventListener() {}, removeEventListener() {} }
  const calls = [], target = { id: 'correct-customer-file', customer_id: 'b', name: 'feedip.txt', token: 'b'.repeat(64), content: 'original', size: 8, updated_at: '2026-12-08T00:00:00Z' }
  const other = { ...target, id: 'other-customer-file', customer_id: 'a', token: 'a'.repeat(64) }
  globalThis.fetch = async (url, options) => {
    calls.push({ url, options })
    if (url.endsWith('/raw-files/token')) return { ok: true, status: 200, json: async () => ({ token: 'c'.repeat(64) }) }
    if (options.method === 'POST') return { ok: false, status: 409, json: async () => ({ error: 'filename already exists', existing_file: { ...target, content: '' } }) }
    if (options.method === 'PUT') target.content = JSON.parse(options.body).content
    return { ok: true, status: 200, json: async () => url.endsWith('/raw-files') ? [other, target] : { ...target } }
  }
  const ui = harness(), app = ui.renderer.createApp({ render: () => h(RawFiles, { apiBase: 'http://test', userRole: 'admin' }) })
  const button = label => ui.find(ui.root, node => node.type === 'button' && text(node) === label)
  const submit = async () => { await ui.find(ui.root, node => node.type === 'form').props.onSubmit({ preventDefault() {} }); await flush() }
  try {
    app.mount(ui.root); await flush()
    await button('เพิ่มไฟล์').props.onClick(); await flush()
    ui.find(ui.root, node => node.type === 'input' && node.props.required !== undefined).props['onUpdate:modelValue']('feedip.txt')
    ui.find(ui.root, node => node.type === 'textarea').props['onUpdate:modelValue']('new content'); await flush()
    await submit()
    assert.ok(ui.find(ui.root, node => node.props.role === 'alertdialog'))
    assert.equal(calls.some(call => call.options.method === 'PUT'), false)
    button('ยกเลิก').props.onClick(); await flush()
    assert.equal(ui.find(ui.root, node => node.props.role === 'alertdialog'), undefined)
    assert.equal(ui.find(ui.root, node => node.type === 'textarea').value, 'new content')
    assert.equal(target.content, 'original')
    await submit()
    await button('ยืนยันเขียนทับ').props.onClick(); await flush()
    const writes = calls.filter(call => call.options.method === 'PUT')
    assert.equal(writes.length, 1)
    assert.equal(writes[0].url, 'http://test/api/v1/raw-files/correct-customer-file')
    assert.deepEqual(JSON.parse(writes[0].options.body), { name: 'feedip.txt', content: 'new content' })
    assert.equal(other.content, 'original')
    assert.ok(ui.find(ui.root, node => node.type === 'input' && node.props.value === target.token))
    assert.equal(ui.find(ui.root, node => node.props.role === 'alertdialog'), undefined)
  } finally { app.unmount(); globalThis.fetch = original; globalThis.document = originalDocument; globalThis.Document = originalDocumentType; globalThis.ShadowRoot = originalShadowRoot }
})

test('choosing a raw file retains the native filename after reading and clears only rejected files', async () => {
  const RawFiles = await component('RawFiles'), original = globalThis.fetch
  const originalDocument = globalThis.Document, originalShadowRoot = globalThis.ShadowRoot
  globalThis.Document = class {}; globalThis.ShadowRoot = class {}
  globalThis.fetch = async url => ({ ok: true, status: 200, json: async () => url.endsWith('/raw-files/token') ? { token: 'c'.repeat(64) } : [] })
  const ui = harness(), app = ui.renderer.createApp({ render: () => h(RawFiles, { apiBase: 'http://test', userRole: 'admin' }) })
  const button = label => ui.find(ui.root, node => node.type === 'button' && text(node) === label)
  try {
    app.mount(ui.root); await flush()
    await button('เพิ่มไฟล์').props.onClick(); await flush()
    const input = ui.find(ui.root, node => node.props.type === 'file')
    let finishRead
    const chosen = { name: 'feedip.txt', size: 12, text: () => new Promise(resolve => { finishRead = resolve }) }
    const target = { files: [chosen], value: 'C:\\fakepath\\feedip.txt' }
    const upload = input.props.onChange({ target }); await flush()
    assert.equal(button('กำลังอ่านไฟล์…').props.disabled, true, 'save must wait until the selected file has been read')
    finishRead('192.0.2.1\n'); await upload; await flush()
    assert.equal(target.value, 'C:\\fakepath\\feedip.txt', 'successful reading must keep the browser file selection')
    assert.equal(ui.find(ui.root, node => node.type === 'textarea').value, '192.0.2.1\n')
    assert.equal(ui.find(ui.root, node => node.type === 'input' && node.props.required !== undefined).value, 'feedip.txt')
    const rejected = { files: [{ name: 'large.txt', size: 1048577 }], value: 'large.txt' }
    await input.props.onChange({ target: rejected }); await flush()
    assert.equal(rejected.value, '')
    assert.equal(ui.find(ui.root, node => node.type === 'textarea').value, '192.0.2.1\n', 'a rejected file must preserve the editor content')
    await button('เพิ่มไฟล์').props.onClick(); await flush()
    assert.notEqual(ui.find(ui.root, node => node.props.type === 'file'), input, 'starting a new file must clear the previous source selection')
  } finally { app.unmount(); globalThis.fetch = original; globalThis.Document = originalDocument; globalThis.ShadowRoot = originalShadowRoot }
})

test('new raw files display their auth hash before saving and persist the same hash', async () => {
  const RawFiles = await component('RawFiles'), original = globalThis.fetch
  const originalDocument = globalThis.Document, originalShadowRoot = globalThis.ShadowRoot
  globalThis.Document = class {}; globalThis.ShadowRoot = class {}
  let generated = 0, posted = null
  const files = []
  globalThis.fetch = async (url, options) => {
    if (url.endsWith('/raw-files/token')) return { ok: true, status: 200, json: async () => ({ token: (++generated === 1 ? 'a' : 'b').repeat(64) }) }
    if (options.method === 'POST') { posted = JSON.parse(options.body); const file = { ...posted, id: 'new', size: posted.content.length, updated_at: '2026-12-08T00:00:00Z' }; files.push(file); return { ok: true, status: 201, json: async () => file } }
    return { ok: true, status: 200, json: async () => files }
  }
  const ui = harness(), app = ui.renderer.createApp({ render: () => h(RawFiles, { apiBase: 'http://test', userRole: 'admin' }) })
  const add = () => ui.find(ui.root, node => node.type === 'button' && text(node) === 'เพิ่มไฟล์')
  try {
    app.mount(ui.root); await flush()
    await add().props.onClick(); await flush()
    assert.ok(ui.find(ui.root, node => node.type === 'input' && node.props.value === 'a'.repeat(64)))
    assert.equal(ui.find(ui.root, node => node.props.class === 'raw-api-methods'), undefined)
    ui.find(ui.root, node => node.type === 'input' && node.props.required !== undefined).props['onUpdate:modelValue']('new.txt')
    ui.find(ui.root, node => node.type === 'textarea').props['onUpdate:modelValue']('hello'); await flush()
    await ui.find(ui.root, node => node.type === 'form').props.onSubmit({ preventDefault() {} }); await flush()
    assert.equal(posted.token, 'a'.repeat(64))
    assert.ok(ui.find(ui.root, node => node.type === 'input' && node.props.value === posted.token))
    await add().props.onClick(); await flush()
    assert.ok(ui.find(ui.root, node => node.type === 'input' && node.props.value === 'b'.repeat(64)))
  } finally { app.unmount(); globalThis.fetch = original; globalThis.Document = originalDocument; globalThis.ShadowRoot = originalShadowRoot }
})

test('Customer Management honors workspace scope for both groups and members', async () => {
  const Customers = await component('CustomerManagement'), original = globalThis.fetch
  const special = '00000000-0000-4000-8000-000000000001', regular = '00000000-0000-4000-8000-000000000002'
  const requests = []
  setCustomerScope(regular)
  globalThis.fetch = async (url, options) => {
    requests.push({ url, scope: options.headers.get('X-Customer-ID') })
    const groups = [{ id: regular, name: 'Default Customer', members: 1 }]
    const users = [{ id: 'alice', name: 'Alice', email: 'alice@example.com', role: 'user', customer_id: regular }]
    return { ok: true, status: 200, json: async () => url.endsWith('/customers') ? groups : users }
  }
  const ui = harness(), app = ui.renderer.createApp({ render: () => h(Customers, { apiBase: 'http://test', currentUser: { id: 'global', customer_id: special, role: 'admin' } }) })
  try {
    app.mount(ui.root); await flush()
    assert.ok(requests.length === 2 && requests.every(request => request.scope === regular), 'group/member requests must not bypass workspace scope')
    assert.ok(text(ui.root).includes('Default Customer'))
    assert.ok(text(ui.root).includes('Alice'), 'member panel must select the active customer instead of the account membership')
    assert.equal(ui.find(ui.root, node => node.type === 'strong' && text(node) === 'BMSP Admin'), undefined)
  } finally { app.unmount(); globalThis.fetch = original; setCustomerScope() }
})

test('User Management saves multiple customer checkboxes while keeping the primary group', async () => {
  const Modal = await component('AccountModal'), original = globalThis.fetch
  const originalDocument = globalThis.document, originalDocumentType = globalThis.Document, originalShadowRoot = globalThis.ShadowRoot
  globalThis.Document = class {}; globalThis.ShadowRoot = class {}
  globalThis.document = { body: { style: {} }, activeElement: { focus() {} }, addEventListener() {}, removeEventListener() {} }
  const special = '00000000-0000-4000-8000-000000000001', a = '00000000-0000-4000-8000-000000000002', b = '00000000-0000-4000-8000-000000000003'
  const calls = [], account = { id: 'member', name: 'Member', email: 'member@example.com', role: 'user', customer_id: a, customer_ids: [a] }
  globalThis.fetch = async (url, options) => {
    calls.push({ url, options })
    return { ok: true, status: 200, json: async () => url.endsWith('/customers') ? [{ id: special, name: 'BMSP Admin', special: true }, { id: a, name: 'Default Customer' }, { id: b, name: 'Customer B' }] : { ...account, ...JSON.parse(options.body) } }
  }
  const ui = harness(), app = ui.renderer.createApp({ render: () => h(Modal, { apiBase: 'http://test', currentUser: { id: 'global', customer_id: special, role: 'admin' }, account }) })
  try {
    app.mount(ui.root); await flush()
    const primary = ui.find(ui.root, node => node.props.type === 'checkbox' && node.props.value === a)
    const extra = ui.find(ui.root, node => node.props.type === 'checkbox' && node.props.value === b)
    assert.equal(primary.props.disabled, true)
    assert.ok(extra)
    assert.equal(ui.find(ui.root, node => node.props.type === 'checkbox' && node.props.value === special), undefined, 'global membership cannot be added as an ordinary visibility grant')
    extra.props['onUpdate:modelValue']([a, b]); await flush()
    await ui.find(ui.root, node => node.type === 'form').props.onSubmit({ preventDefault() {} }); await flush()
    const input = JSON.parse(calls.find(call => call.options.method === 'PATCH').options.body)
    assert.equal(input.customer_id, a)
    assert.deepEqual(input.customer_ids, [a, b])
  } finally { app.unmount(); globalThis.fetch = original; globalThis.document = originalDocument; globalThis.Document = originalDocumentType; globalThis.ShadowRoot = originalShadowRoot }
})
