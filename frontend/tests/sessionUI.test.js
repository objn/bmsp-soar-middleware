import test, { before, after } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { createRequire } from 'node:module'
import { pathToFileURL } from 'node:url'
import { parse, compileScript } from '@vue/compiler-sfc'
import { h, ref, nextTick } from 'vue'
import { harness } from './helpers/vueHarness.js'

async function component(name) {
  const vueURL = pathToFileURL(createRequire(import.meta.url).resolve('vue')).href
  const { descriptor } = parse(await readFile(new URL(`../src/components/${name}.vue`, import.meta.url), 'utf8'))
  const code = compileScript(descriptor, { id: name, inlineTemplate: true }).content
    .replace(/from ["']vue["']/g, `from ${JSON.stringify(vueURL)}`)
    .replace("const JsonTemplateEditor = defineAsyncComponent(() => import('./JsonTemplateEditor.vue'))", "const JsonTemplateEditor = { props: ['modelValue', 'disabled'], emits: ['update:modelValue'], setup(props, { emit }) { return () => stubH('textarea', { 'aria-label': 'Metadata JSON', value: props.modelValue, disabled: props.disabled, 'onUpdate:modelValue': value => emit('update:modelValue', value) }) } }")
    .replace(/from ['"]\.\.\/lib\/([^'"]+)['"]/g, (_, file) => `from ${JSON.stringify(new URL(`../src/lib/${file}`, import.meta.url).href)}`)
  return (await import(`data:text/javascript;base64,${Buffer.from(`import { h as stubH } from ${JSON.stringify(vueURL)};\n${code}`).toString('base64')}`)).default
}
const flush = async () => { for (let i = 0; i < 30; i++) { await Promise.resolve(); await nextTick() } }
const text = node => String(node.text || '') + node.children.map(text).join('')
const id = '550e8400-e29b-41d4-a716-446655440000'
const originalDocument = globalThis.Document, originalShadowRoot = globalThis.ShadowRoot
before(() => { globalThis.Document = class Document {}; globalThis.ShadowRoot = class ShadowRoot {} })
after(() => { globalThis.Document = originalDocument; globalThis.ShadowRoot = originalShadowRoot })

test('tester registers selected metadata, reuses UUID, and clears it when token changes', async () => {
  const Tester = await component('WebhookTester'), ui = harness(), original = globalThis.fetch
  const initialToken = ref('a'.repeat(32)), requests = []
  globalThis.fetch = async (url, options) => {
    requests.push({ url, options })
    const data = url.endsWith('/webhook-endpoints') ? [{ token: initialToken.value, metadata_template: { id, name: 'Customer', metadatas: { customer: 'Acme' } } }] : url.endsWith('/webhook-sessions') ? { session: id } : { status: 'captured' }
    return { ok: true, status: url.endsWith('/webhook-sessions') ? 201 : 200, headers: new Headers(), json: async () => data, text: async () => JSON.stringify(data) }
  }
  const app = ui.renderer.createApp({ render: () => h(Tester, { apiBase: 'http://test', initialToken: initialToken.value }) })
  try {
    app.mount(ui.root); await flush()
    const select = ui.find(ui.root, n => n.props.id === 'session-mode')
    select.props['onUpdate:modelValue']('create'); await flush()
    await ui.find(ui.root, n => n.type === 'button' && text(n) === 'ลงทะเบียน session').props.onClick(); await flush()
    assert.deepEqual(JSON.parse(requests.find(r => r.url.endsWith('/webhook-sessions')).options.body).metadatas, { customer: 'Acme' })
    const form = ui.find(ui.root, n => n.type === 'form')
    for (let i = 0; i < 2; i++) { await form.props.onSubmit({ preventDefault() {} }); await flush() }
    assert.equal(requests.filter(r => r.url.endsWith('/webhook-sessions')).length, 1)
    assert.equal(requests.filter(r => r.url.includes('/webhook?')).length, 2)
    assert.ok(requests.filter(r => r.url.includes('/webhook?')).every(r => new URL(r.url).searchParams.get('session') === id))
    initialToken.value = 'b'.repeat(32); await flush()
    assert.equal(ui.find(ui.root, n => n.props.placeholder === 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'), undefined)
    await form.props.onSubmit({ preventDefault() {} }); await flush()
    assert.equal(new URL(requests.at(-1).url).searchParams.has('session'), false)
  } finally { app.unmount(); globalThis.fetch = original }
})

test('session management creates and edits templates, confirms deletes, and respects roles', async () => {
  const Management = await component('SessionManagement'), ui = harness(), original = globalThis.fetch
  const role = ref('admin'), requests = []
  const token = 'a'.repeat(32), template = { id, token_key: 'digest', name: 'Customer', metadatas: { customer: 'Acme' } }
  globalThis.fetch = async (url, options) => {
    requests.push({ url, options })
    const data = url.includes('/webhook-endpoints') ? [{ id, name: 'Webhook', token, token_key: 'digest' }] : url.includes('/session-templates') ? [template] : [{ session: id, token_key: 'digest', metadatas: {}, created_at: '2026-12-03T00:00:00Z' }]
    return { ok: true, status: options.method === 'DELETE' ? 204 : 200, json: async () => data }
  }
  const app = ui.renderer.createApp({ render: () => h(Management, { apiBase: 'http://test', userRole: role.value }) })
  const button = label => ui.find(ui.root, n => n.type === 'button' && text(n) === label)
  try {
    app.mount(ui.root); await flush()
    assert.ok(text(ui.root).includes('Customer'))
    assert.ok(!text(ui.root).includes('กรอง Webhook'))
    assert.equal(ui.find(ui.root, n => n.type === 'select'), undefined)
    button('แก้ไข').props.onClick(); await flush()
    const form = ui.find(ui.root, n => n.type === 'form')
    await form.props.onSubmit({ preventDefault() {} }); await flush()
    const update = requests.find(r => r.options.method === 'PATCH')
    assert.equal(update.url, `http://test/api/v1/session-templates/${id}`)
    assert.deepEqual(JSON.parse(update.options.body), { name: 'Customer', metadatas: { customer: 'Acme' } })
    const metadataEditor = ui.find(ui.root, n => n.type === 'textarea' && n.props['aria-label'] === 'Metadata JSON')
    metadataEditor.props['onUpdate:modelValue']('{'); await flush()
    assert.equal(button('สร้างแม่แบบ').props.disabled, true)
    const writesBefore = requests.filter(r => r.options.method === 'POST').length
    await form.props.onSubmit({ preventDefault() {} }); await flush()
    assert.equal(requests.filter(r => r.options.method === 'POST').length, writesBefore)
    metadataEditor.props['onUpdate:modelValue']('{}'); await flush()
    assert.equal(button('สร้างแม่แบบ').props.disabled, false)
    button('ลบ').props.onClick(); await flush()
    assert.equal(requests.filter(r => r.options.method === 'DELETE').length, 0)
    await button('ยืนยันลบ').props.onClick(); await flush()
    assert.equal(requests.filter(r => r.options.method === 'DELETE').length, 1)
    role.value = 'visitor'; await flush()
    assert.equal(button('แก้ไข'), undefined); assert.equal(button('ลบ'), undefined)
    assert.equal(ui.find(ui.root, n => n.type === 'form'), undefined)
    assert.ok(button('ดู metadata'))
  } finally { app.unmount(); globalThis.fetch = original }
})

test('mapper exposes received metadata with body, previews selected template, and clears stale context', async () => {
  const Mapper = await component('BodyMapper'), ui = harness(), original = globalThis.fetch
  const refresh = ref(0), requests = []
  let sample = { method: 'POST', body: '{"event":"alert"}', content_type: 'application/json', received_at: '2026-12-03T00:00:00Z', session: id, metadatas: { customer: 'Received' } }
  globalThis.fetch = async (url, options) => {
    requests.push({ url, options })
    const data = url.includes('/sample') ? sample : url.includes('/session-templates') ? [{ id, name: 'Example', metadatas: { customer: 'Template' } }] : { status: 'ready', body: '{"customer":"Template"}', method: 'POST', url: 'https://example.com' }
    return { ok: true, status: 200, json: async () => data }
  }
  const app = ui.renderer.createApp({ render: () => h(Mapper, { apiBase: 'http://test', token: 'a'.repeat(32), endpointId: id, mode: 'template', template: '{"customer":"{{metadatas.customer}}"}', destinationMethod: 'POST', destinationUrl: 'https://example.com', metadataTemplate: { id, name: 'Example', metadatas: { customer: 'Template' } }, conditions: [], refreshSignal: refresh.value }, { default: values => h('pre', { class: 'mapper-context' }, JSON.stringify(values)) }) })
  const context = () => JSON.parse(ui.find(ui.root, n => n.props.class === 'mapper-context').text)
  try {
    app.mount(ui.root); await flush()
    assert.deepEqual(JSON.parse(context().metadatas), { customer: 'Received' })
    assert.deepEqual(JSON.parse(context().sampleBody), { event: 'alert' })
    const source = ui.find(ui.root, n => n.type === 'select' && n.children.some(c => text(c) === 'แม่แบบของ Webhook: Example'))
    source.props['onUpdate:modelValue']('template'); source.props.onChange(); await flush()
    const previewButton = ui.find(ui.root, n => n.type === 'button' && text(n) === 'ดูตัวอย่าง JSON ขาออก (ไม่ส่งจริง)')
    await previewButton.props.onClick(); await flush()
    const preview = JSON.parse(requests.find(r => r.url.endsWith('/webhook-preview')).options.body)
    assert.deepEqual(preview.metadatas, { customer: 'Template' })
    assert.deepEqual(JSON.parse(preview.sample_body), { event: 'alert' })
    sample = { method: 'GET', body: '{"event":"plain"}', content_type: 'application/json', received_at: '2026-12-03T00:01:00Z' }
    refresh.value++; await flush()
    assert.equal(context().metadatas, '')
    assert.deepEqual(JSON.parse(context().sampleBody), { event: 'plain' })
    assert.ok(!text(ui.root).includes(`Session UUID: ${id}`))
  } finally { app.unmount(); globalThis.fetch = original }
})
