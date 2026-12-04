import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { createRequire } from 'node:module'
import { pathToFileURL } from 'node:url'
import { parse, compileScript } from '@vue/compiler-sfc'
import { createRenderer, h, nextTick, ref } from 'vue'

test('management lists webhooks and opens Create with the existing record for editing', async () => {
  const require = createRequire(import.meta.url)
  const vueUrl = pathToFileURL(require.resolve('vue')).href
  const source = await readFile(new URL('../src/components/WebhookSetup.vue', import.meta.url), 'utf8')
  const { descriptor } = parse(source)
  const compiled = compileScript(descriptor, { id: 'sidebar-test', inlineTemplate: true }).content
    .replace(/from ["']vue["']/g, `from ${JSON.stringify(vueUrl)}`)
    .replace("import BodyMapper from './BodyMapper.vue'", 'const BodyMapper = { render: () => null }')
    .replace("import RuleBuilder from './RuleBuilder.vue'", 'const RuleBuilder = { render: () => null }')
    .replace("'../lib/ruleBuilder.js'", JSON.stringify(new URL('../src/lib/ruleBuilder.js', import.meta.url).href))
    .replace("import AttachMetadata from './AttachMetadata.vue'", 'const AttachMetadata = { render: () => null }')
    .replace("'../lib/routeToken.js'", JSON.stringify(new URL('../src/lib/routeToken.js', import.meta.url).href))
    .replaceAll("'../lib/api.js'", JSON.stringify(new URL('../src/lib/api.js', import.meta.url).href))
    .replace("'../lib/jsonTemplate.js'", JSON.stringify(new URL('../src/lib/jsonTemplate.js', import.meta.url).href))
  const { default: Setup } = await import(`data:text/javascript;base64,${Buffer.from(compiled).toString('base64')}`)
  const makeNode = (type, text = '') => ({ type, text, children: [], parent: null, props: {}, style: {}, addEventListener() {}, removeEventListener() {}, setAttribute() {}, removeAttribute() {}, get options() { return this.children.filter(node => node.type === 'option') } })
  const root = makeNode('root')
  const find = (node, predicate) => predicate(node) ? node : node.children.map(child => find(child, predicate)).find(Boolean)
  const renderer = createRenderer({
    createElement: makeNode, createText: text => makeNode('text', text), createComment: text => makeNode('comment', text),
    setText: (node, text) => { node.text = text }, setElementText: (node, text) => { node.text = text; node.children = [] },
    parentNode: node => node.parent, nextSibling: node => node.parent?.children[node.parent.children.indexOf(node) + 1] || null,
    patchProp: (node, key, previous, value) => { node.props[key] = value; if (key === 'value') node.value = value },
    querySelector: selector => find(root, node => `#${node.props.id}` === selector),
    insert(node, parent, anchor = null) {
      if (node.parent) node.parent.children.splice(node.parent.children.indexOf(node), 1)
      const index = anchor ? parent.children.indexOf(anchor) : -1
      parent.children.splice(index < 0 ? parent.children.length : index, 0, node)
      node.parent = parent
    },
    remove(node) { node.parent?.children.splice(node.parent.children.indexOf(node), 1); node.parent = null },
  })
  const originalFetch = globalThis.fetch
  const record = { id: '9bc2624a-893a-4241-868a-b3500a81de4b', name: 'Saved webhook', token: 'a'.repeat(32), metadata_template_id: '550e8400-e29b-41d4-a716-446655440000', destination_method: 'POST', destination_url: 'https://example.com', body_mode: 'template', body_template: { event: '{{body.event}}' }, body_template_source: '{\n // Keep this note when editing\n "event": "{{body.event}}"\n}' }
  let records = [record]
  const requests = []
  globalThis.fetch = async (url, options) => {
    requests.push({ url, options })
    if (options?.method === 'DELETE') { records = []; return { ok: true, status: 204 } }
    return { ok: true, json: async () => options?.method === 'PATCH' ? record : records }
  }
  const warnings = []
  const page = ref('management')
  const role = ref('admin')
  const app = renderer.createApp({ render: () => h(Setup, { apiBase: 'http://test', prefixDomain: 'https://public.example///', userRole: role.value, view: page.value, onEditKey: () => { page.value = 'create' }, onCreateKey: () => { page.value = 'create' } }) })
  app.config.warnHandler = message => warnings.push(message)
  const flush = async () => { for (let index = 0; index < 8; index++) { await Promise.resolve(); await nextTick() } }
  const button = label => find(root, node => node.type === 'button' && node.text.trim() === label)
  try {
    app.mount(root)
    await flush()
    const table = find(root, node => node.type === 'table')
    assert.ok(find(table, node => node.text === 'Saved webhook'))
    role.value = 'visitor'; await flush()
    assert.equal(button('แก้ไข'), undefined)
    assert.equal(button('ยิงทดสอบ'), undefined)
    assert.equal(button('ลบ'), undefined)
    assert.equal(button('สร้าง Webhook'), undefined)
    assert.ok(button('ดู'))
    role.value = 'user'; await flush()
    assert.ok(button('แก้ไข')); assert.ok(button('ยิงทดสอบ')); assert.equal(button('ลบ'), undefined)
    role.value = 'admin'; await flush()
    button('แก้ไข').props.onClick()
    await flush()
    assert.equal(page.value, 'create')
    assert.equal(find(root, node => node.props.id === 'saved-route-key').props.value, record.token)
    assert.ok(find(root, node => node.type === 'code' && node.text === `https://public.example/webhook?token=${record.token}`))
    assert.ok(find(root, node => node.text === 'กำลังแก้ไข'))
    const form = find(root, node => node.type === 'form')
    await form.props.onSubmit({ preventDefault() {} })
    await flush()
    const patch = requests.find(request => request.options?.method === 'PATCH')
    assert.equal(patch.url, 'http://test/api/v1/webhook-endpoints/9bc2624a-893a-4241-868a-b3500a81de4b')
    assert.equal(JSON.parse(patch.options.body).token, record.token)
    assert.equal(JSON.parse(patch.options.body).metadata_template_id, record.metadata_template_id)
    assert.equal(JSON.parse(patch.options.body).body_template_source, record.body_template_source)
    assert.deepEqual(JSON.parse(patch.options.body).body_template, record.body_template)
    page.value = 'management'
    await flush()
    button('สร้าง Webhook').props.onClick()
    await flush()
    assert.equal(page.value, 'create')
    assert.equal(find(root, node => node.props.id === 'saved-route-key'), undefined)
    assert.equal(find(root, node => node.text === 'กำลังแก้ไข'), undefined)
    page.value = 'management'
    await flush()
    button('ลบ').props.onClick()
    await flush()
    assert.equal(requests.some(request => request.options?.method === 'DELETE'), false)
    assert.ok(button('ยืนยันลบ').props.class.includes('primary'))
    await button('ยืนยันลบ').props.onClick()
    await flush()
    assert.equal(requests.find(request => request.options?.method === 'DELETE').url, 'http://test/api/v1/webhook-endpoints/9bc2624a-893a-4241-868a-b3500a81de4b')
    assert.equal(find(table, node => node.text === 'Saved webhook'), undefined)
    assert.equal(warnings.length, 0, warnings.join('\n'))
  } finally {
    app.unmount()
    globalThis.fetch = originalFetch
  }
})
