import test, { before, after } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { createRequire } from 'node:module'
import { pathToFileURL } from 'node:url'
import { parse, compileScript } from '@vue/compiler-sfc'
import { h, ref, nextTick } from 'vue'
import { harness } from './helpers/vueHarness.js'

async function component(name, asURL = false) {
  const vueURL = pathToFileURL(createRequire(import.meta.url).resolve('vue')).href
  const { descriptor } = parse(await readFile(new URL(`../src/components/${name}.vue`, import.meta.url), 'utf8'), {filename: name+'.vue'})
  let code = compileScript(descriptor, { id: name, inlineTemplate: true }).content
    .replace(/from ["']vue["']/g, `from ${JSON.stringify(vueURL)}`)
    .replace("const JsonTemplateEditor = defineAsyncComponent(() => import('./JsonTemplateEditor.vue'))", "const JsonTemplateEditor = { props: ['modelValue', 'disabled'], emits: ['update:modelValue'], setup(props, { emit }) { return () => stubH('textarea', { 'aria-label': 'Metadata JSON', value: props.modelValue, disabled: props.disabled, 'onUpdate:modelValue': value => emit('update:modelValue', value) }) } }")
    .replace(/from ['"]\.\.\/lib\/([^'"]+)['"]/g, (_, file) => `from ${JSON.stringify(new URL(`../src/lib/${file}`, import.meta.url).href)}`)
  for (const dependency of ['SearchSelect','SessionPolicyFields','SessionRegister','RuleLiteralEditor','RuleOperandEditor','RuleConditionEditor','RuleTraceView']) {
    const statement=`import ${dependency} from './${dependency}.vue'`
    if (code.includes(statement)) code=code.replace(statement,`import ${dependency} from ${JSON.stringify(await component(dependency,true))}`)
  }
  const moduleURL = `data:text/javascript;base64,${Buffer.from(`import { h as stubH } from ${JSON.stringify(vueURL)};\n${code}`).toString('base64')}`
  return asURL ? moduleURL : (await import(moduleURL)).default
}
const flush = async () => { for (let i = 0; i < 30; i++) { await Promise.resolve(); await nextTick() } }
const text = node => String(node.text || '') + node.children.map(text).join('')
const id = '550e8400-e29b-41d4-a716-446655440000'
const originalDocument = globalThis.Document, originalShadowRoot = globalThis.ShadowRoot
before(() => { globalThis.Document = class Document {}; globalThis.ShadowRoot = class ShadowRoot {} })
after(() => { globalThis.Document = originalDocument; globalThis.ShadowRoot = originalShadowRoot })

test('Rule Builder edits ordered blocks, nested conditions, previews and mapping toggle', async () => {
  const Builder=await component('RuleBuilder'), ui=harness(), original=globalThis.fetch
  const rules=ref({version:1,blocks:[]}), apply=ref(false), results=[], requests=[]
  globalThis.fetch=async (url,options)=>{
    requests.push(JSON.parse(options.body))
    return {ok:true,json:async()=>({status:'pass',body:'{"items":["a"]}',metadatas:{},trace:rules.value.blocks.map(b=>({id:b.id,status:'continue',input_count:2,output_count:1,matched_count:1,removed_count:1,items:[]}))})}
  }
  const app=ui.renderer.createApp({render:()=>h(Builder,{modelValue:rules.value,'onUpdate:modelValue':v=>rules.value=v,apiBase:'http://test',sampleBody:'{"items":["a","b"]}',metadatas:'{}',applyResult:apply.value,'onUpdate:applyResult':v=>apply.value=v,onResult:v=>results.push(v)})})
  const button=label=>ui.find(ui.root,n=>n.type==='button' && text(n)===label)
  try {
    app.mount(ui.root); await flush()
    assert.equal(apply.value,false)
    button('เพิ่ม Rule').props.onClick();await flush()
    button('เพิ่ม Rule').props.onClick();await flush()
    const first=rules.value.blocks[0].id
    button('ลง').props.onClick();await flush()
    assert.equal(rules.value.blocks[1].id,first)
    button('เพิ่มกลุ่ม').props.onClick();await flush()
    assert.equal(rules.value.blocks[0].condition.children[1].kind,'group')
    const select=ui.find(ui.root,n=>n.type==='select' && n.props['aria-label']==='รวมเงื่อนไขด้วย')
    select.props.onChange({target:{value:'or'}});await flush()
    assert.equal(rules.value.blocks[0].condition.operator,'or')
    ui.find(ui.root,n=>String(n.props.class).includes('rule-operand')).props.onFocusin();await flush()
    button('body.items').props.onClick();await flush()
    assert.equal(rules.value.blocks[0].condition.children[0].left.pointer,'/items')
    const checkbox=ui.find(ui.root,n=>n.type==='label' && text(n).includes('ใช้ผล Rule กับตัวอย่าง'))
    checkbox.children.find(n=>n.type==='input').props.onChange({target:{checked:true}});await flush()
    assert.equal(apply.value,true)
    await button('ทดสอบ Rule').props.onClick();await flush()
    assert.equal(requests.at(-1).rules.blocks.length,2)
    assert.equal(results.at(-1).status,'pass')
    const variables=ui.find(ui.root,n=>n.type==='aside')
    assert.ok(text(variables).includes('ตัวแปรหลัง Rule'))
    assert.ok(text(variables).includes('array (1)'))
    assert.ok(!text(variables).includes('body.items.1'))
    checkbox.children.find(n=>n.type==='input').props.onChange({target:{checked:false}});await flush()
    assert.ok(text(variables).includes('array (2)'))
    assert.ok(text(variables).includes('body.items.1'))
    button('ขั้นถัดไป').props.onClick();await flush()
    assert.ok(ui.find(ui.root,n=>String(n.props.class).includes('rule-step-active')))
  } finally {app.unmount();globalThis.fetch=original}
})

test('mapper uses filtered values only when enabled and sends the UI-only preview flag', async () => {
  const Mapper=await component('BodyMapper'), ui=harness(), original=globalThis.fetch
  const token=ref('a'.repeat(32)), rules={version:1,blocks:[]}, requests=[]
  let slot
  globalThis.fetch=async (url,options)=>{
    requests.push({url,options})
    return {ok:true,json:async()=>url.endsWith('/sample') ? {body:'{"items":[1,2]}',method:'POST',received_at:'now',content_type:'application/json'} : {status:'ready',body:'{}'}}
  }
  const app=ui.renderer.createApp({render:()=>h(Mapper,{apiBase:'http://test',token:token.value,endpointId:id,mode:'original',rules,destinationMethod:'POST'}, {default:v=>{slot=v;return h('span')}})})
  try {
    app.mount(ui.root);await flush()
    assert.equal(slot.applyRuleResult,false)
    slot.setRuleResult({status:'pass',body:'{"items":[2]}',metadatas:{allowed:[2]}})
    await flush();assert.deepEqual(JSON.parse(slot.mappingBody),{items:[1,2]})
    slot.setApplyRuleResult(true);await flush()
    assert.deepEqual(JSON.parse(slot.mappingBody),{items:[2]})
    assert.deepEqual(JSON.parse(slot.mappingMetadatas),{allowed:[2]})
    await ui.find(ui.root,n=>n.type==='button' && String(n.props.class).includes('preview-button')).props.onClick();await flush()
    const input=JSON.parse(requests.find(r=>r.url.endsWith('/webhook-preview')).options.body)
    assert.equal(input.apply_rule_result,true)
    assert.deepEqual(JSON.parse(input.sample_body),{items:[1,2]})
    token.value='b'.repeat(32);await flush();assert.equal(slot.applyRuleResult,false)
  } finally {app.unmount();globalThis.fetch=original}
})

test('tester registers selected metadata, reuses UUID, and clears it when token changes', async () => {
  const Tester = await component('WebhookTester'), ui = harness(), original = globalThis.fetch
  const initialToken = ref('a'.repeat(32)), requests = []
  globalThis.fetch = async (url, options) => {
    requests.push({ url, options })
    const data = url.endsWith('/webhook-endpoints') ? [{ token: initialToken.value, metadata_template: { id, name: 'Customer', metadatas: { customer: 'Acme' } } }] : url.endsWith('/session-templates') ? [{ id, name:'Customer', metadatas:{customer:'Acme'} }] : url.endsWith('/webhook-sessions') ? options.method === 'POST' ? { session:id, token_key:'digest' } : [] : { status:'captured' }
    return { ok: true, status: url.endsWith('/webhook-sessions') ? 201 : 200, headers: new Headers(), json: async () => data, text: async () => JSON.stringify(data) }
  }
  const app = ui.renderer.createApp({ render: () => h(Tester, { apiBase: 'http://test', initialToken: initialToken.value }) })
  try {
    app.mount(ui.root); await flush()
    const select = ui.find(ui.root, n => n.props.id === 'session-mode')
    select.props['onUpdate:modelValue']('create'); await flush()
    await ui.find(ui.root, n => n.type === 'button' && text(n) === 'ลงทะเบียน session').props.onClick(); await flush()
    assert.deepEqual(JSON.parse(requests.find(r => r.url.endsWith('/webhook-sessions') && r.options.method === 'POST').options.body).metadatas, { customer: 'Acme' })
    const form = ui.find(ui.root, n => n.type === 'form')
    for (let i = 0; i < 2; i++) { await form.props.onSubmit({ preventDefault() {} }); await flush() }
    assert.equal(requests.filter(r => r.url.endsWith('/webhook-sessions') && r.options.method === 'POST').length, 1)
    assert.equal(requests.filter(r => r.url.includes('/webhook?')).length, 2)
    assert.ok(requests.filter(r => r.url.includes('/webhook?')).every(r => new URL(r.url).searchParams.get('session') === id))
    initialToken.value = 'b'.repeat(32); await flush()
    assert.equal(ui.find(ui.root, n => n.props.placeholder === 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'), undefined)
    await form.props.onSubmit({ preventDefault() {} }); await flush()
    assert.equal(new URL(requests.at(-1).url).searchParams.has('session'), false)
  } finally { app.unmount(); globalThis.fetch = original }
})

test('tester restores latest sent settings per token across a fresh mount', async () => {
  const {saveWebhookHistory,readWebhookHistory}=await import('../src/lib/webhookHistory.js')
  const Tester=await component('WebhookTester'), original=globalThis.fetch, previousStorage=globalThis.localStorage, values={}
  globalThis.localStorage={getItem:k=>values[k]??null,setItem:(k,v)=>values[k]=v,removeItem:k=>delete values[k]}
  const initial=ref('a'.repeat(32)), sent=[]
  globalThis.fetch=async (url,options)=>{
    if(url.includes('/webhook?')) sent.push({url,options})
    return {ok:true,status:200,headers:new Headers(),json:async()=>[],text:async()=>'{}'}
  }
  const ui=harness(), app=ui.renderer.createApp({render:()=>h(Tester,{apiBase:'http://test',initialToken:initial.value})})
  const settle=async()=>{for(let i=0;i<10;i++){await new Promise(resolve=>setImmediate(resolve));await flush()}}
  const input={method:'POST',queryMode:'rows',queryRows:[{enabled:true,name:'customer',value:'Acme'}],rawQuery:'customer=Acme',bodyMode:'raw',body:'last payload',contentType:'text/custom',session:''}
  try {
    await saveWebhookHistory('http://test',initial.value,input)
    app.mount(ui.root);await settle()
    assert.equal(ui.find(ui.root,n=>n.props.id==='test-body').value,'last payload')
    assert.equal(ui.find(ui.root,n=>n.props.id==='test-content-type').value,'text/custom')
    ui.find(ui.root,n=>n.props.id==='test-body').props['onUpdate:modelValue']('sent update');await flush()
    await ui.find(ui.root,n=>n.type==='form').props.onSubmit({preventDefault(){}});await settle()
    assert.equal(sent[0].options.body,'sent update')
    assert.equal((await readWebhookHistory('http://test',initial.value)).body,'sent update')
    initial.value='b'.repeat(32);await settle()
    assert.ok(ui.find(ui.root,n=>n.props.id==='test-body').value.includes('soar-console'))
    initial.value='a'.repeat(32);await settle()
    assert.equal(ui.find(ui.root,n=>n.props.id==='test-body').value,'sent update')
    app.unmount()
    const fresh=harness(), freshApp=fresh.renderer.createApp({render:()=>h(Tester,{apiBase:'http://test',initialToken:initial.value})})
    try {freshApp.mount(fresh.root);await settle();assert.equal(fresh.find(fresh.root,n=>n.props.id==='test-body').value,'sent update')}
    finally {freshApp.unmount()}
  } finally {app.unmount();globalThis.fetch=original;globalThis.localStorage=previousStorage}
})

test('metadata templates page creates and edits templates, confirms deletes, and respects roles', async () => {
  const Management = await component('MetadataTemplates'), ui = harness(), original = globalThis.fetch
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
    assert.equal(button('สร้าง Template').props.disabled, true)
    const writesBefore = requests.filter(r => r.options.method === 'POST').length
    await form.props.onSubmit({ preventDefault() {} }); await flush()
    assert.equal(requests.filter(r => r.options.method === 'POST').length, writesBefore)
    metadataEditor.props['onUpdate:modelValue']('{}'); await flush()
    assert.equal(button('สร้าง Template').props.disabled, false)
    button('ลบ').props.onClick(); await flush()
    assert.equal(requests.filter(r => r.options.method === 'DELETE').length, 0)
    await button('ยืนยันลบ').props.onClick(); await flush()
    assert.equal(requests.filter(r => r.options.method === 'DELETE').length, 1)
    role.value = 'visitor'; await flush()
    assert.equal(button('แก้ไข'), undefined); assert.equal(button('ลบ'), undefined)
    assert.equal(ui.find(ui.root, n => n.type === 'form'), undefined)
    assert.ok(button('ดู JSON'))
  } finally { app.unmount(); globalThis.fetch = original }
})

test('mapper exposes received metadata and previews the template selected in Attach metadata', async () => {
  const Mapper = await component('BodyMapper'), Attach = await component('AttachMetadata'), ui = harness(), original = globalThis.fetch
  const refresh = ref(0), requests = []
  let sample = { method: 'POST', body: '{"event":"alert"}', content_type: 'application/json', received_at: '2026-12-03T00:00:00Z', session: id, metadatas: { customer: 'Received' } }
  globalThis.fetch = async (url, options) => {
    requests.push({ url, options })
    const data = url.includes('/sample') ? sample : url.includes('/session-templates') ? [{ id, name: 'Example', metadatas: { customer: 'Template' } }] : { status: 'ready', body: '{"customer":"Template"}', method: 'POST', url: 'https://example.com' }
    return { ok: true, status: 200, json: async () => data }
  }
  const app = ui.renderer.createApp({ render: () => h(Mapper, { apiBase: 'http://test', token: 'a'.repeat(32), endpointId: id, mode: 'template', template: '{"customer":"{{metadatas.customer}}"}', destinationMethod: 'POST', destinationUrl: 'https://example.com', metadataTemplate: { id, name: 'Example', metadatas: { customer: 'Template' } }, conditions: [], refreshSignal: refresh.value }, { default: values => [h('pre', { class: 'mapper-context' }, JSON.stringify(values)), h(Attach, { apiBase:'http://test', token:'a'.repeat(32), templateId:id, templates:[{id,name:'Example',metadatas:{customer:'Template'}}], endpoints:[{id:'owner',token:'a'.repeat(32),token_key:'owner-key',name:'SOAR'}], receivedMetadatas:values.receivedMetadatas, sampleSession:values.sampleSession, onMetadata:values.setMetadatas })] }) })
  const context = () => JSON.parse(ui.find(ui.root, n => n.props.class === 'mapper-context').text)
  try {
    app.mount(ui.root); await flush()
    assert.deepEqual(JSON.parse(context().metadatas), { customer: 'Received' })
    assert.deepEqual(JSON.parse(context().sampleBody), { event: 'alert' })
    ui.find(ui.root, n => n.props.role === 'tab' && text(n) === 'Metadata').props.onClick(); await flush()
    const previewButton = ui.find(ui.root, n => n.type === 'button' && text(n) === 'ดูตัวอย่าง JSON ขาออก (ไม่ส่งจริง)')
    await previewButton.props.onClick(); await flush()
    const preview = JSON.parse(requests.find(r => r.url.endsWith('/webhook-preview')).options.body)
    assert.deepEqual(preview.metadatas, { customer: 'Template' })
    assert.deepEqual(JSON.parse(preview.sample_body), { event: 'alert' })
    sample = { method: 'GET', body: '{"event":"plain"}', content_type: 'application/json', received_at: '2026-12-03T00:01:00Z' }
    refresh.value++; await flush()
    assert.deepEqual(JSON.parse(context().metadatas), { customer:'Template' })
    assert.deepEqual(JSON.parse(context().sampleBody), { event: 'plain' })
    assert.ok(!text(ui.root).includes(`Session UUID: ${id}`))
  } finally { app.unmount(); globalThis.fetch = original }
})

test('session management searches registered sessions and confirms deletion without template controls', async () => {
  const Management = await component('SessionManagement'), ui = harness(), original = globalThis.fetch
  const role = ref('admin'), requests = [], token = 'a'.repeat(32)
  const records = [{ session: id, token_key: 'owner', metadatas: { customer: 'Acme' }, created_at: '2026-12-03T00:00:00Z' }]
  globalThis.fetch = async (url, options) => {
    requests.push({ url, options })
    return { ok: true, status: options.method === 'DELETE' ? 204 : 200, json: async () => url.endsWith('/webhook-endpoints') ? [{ token, token_key: 'owner', name: 'SOAR' }] : records }
  }
  const app = ui.renderer.createApp({ render: () => h(Management, { apiBase: 'http://test', userRole: role.value }) })
  const button = label => ui.find(ui.root, n => n.type === 'button' && text(n) === label)
  try {
    app.mount(ui.root); await flush()
    assert.equal(ui.find(ui.root, n => n.type === 'form'), undefined)
    assert.ok(!requests.some(r => r.url.includes('/session-templates')))
    const tokenSearch = ui.find(ui.root, n => n.props.placeholder === 'Token หรือชื่อ Webhook')
    tokenSearch.props['onUpdate:modelValue']('other'); await flush()
    assert.ok(text(ui.root).includes('ไม่พบ Session ที่ค้นหา'))
    tokenSearch.props['onUpdate:modelValue']('SOAR'); await flush()
    assert.ok(text(ui.root).includes(id))
    const uuidSearch = ui.find(ui.root, n => n.props.placeholder === 'UUID ทั้งหมดหรือบางส่วน')
    uuidSearch.props['onUpdate:modelValue']('446655'); await flush()
    assert.ok(text(ui.root).includes(id))
    button('ลบ').props.onClick(); await flush()
    assert.equal(requests.some(r => r.options.method === 'DELETE'), false)
    await button('ยืนยันลบ').props.onClick(); await flush()
    assert.ok(requests.some(r => r.options.method === 'DELETE' && r.url.endsWith('/'+id)))
    role.value = 'visitor'; await flush()
    assert.equal(button('ลบ'), undefined)
    assert.ok(button('ดู metadata'))
  } finally { app.unmount(); globalThis.fetch = original }
})

test('session management edits metadata and policy, preserves drafts on errors, and respects write permissions', async () => {
  const Management = await component('SessionManagement'), ui = harness(), original = globalThis.fetch
  const role = ref('user'), requests = []
  let fail = false
  let record = { session: id, token_key: 'owner', metadatas: { customer: 'Acme' }, created_at: '2026-12-03T00:00:00Z', expiration_mode: 'expires_at', expires_at: '2000-01-01T00:00:00Z', use_count: 2, status: 'expired' }
  globalThis.fetch = async (url, options) => {
    requests.push({url, options})
    if (options.method === 'PATCH') {
      if (fail) return {ok:false, status:409, json:async()=>({error:'busy'})}
      record = {...record, ...JSON.parse(options.body)}
      return {ok:true, status:200, json:async()=>record}
    }
    return {ok:true, status:200, json:async()=>url.endsWith('/webhook-endpoints') ? [{token_key:'owner', name:'SOAR'}] : [record]}
  }
  const app = ui.renderer.createApp({render:()=>h(Management,{apiBase:'http://test',userRole:role.value})})
  const button = label => ui.find(ui.root,n=>n.type==='button' && text(n)===label)
  const field = () => ui.find(ui.root,n=>n.props['aria-label']==='Metadata JSON')
  const form = () => ui.find(ui.root,n=>n.type==='form')
  try {
    app.mount(ui.root); await flush()
    assert.ok(button('แก้ไข')); assert.equal(button('ลบ'),undefined)
    button('แก้ไข').props.onClick(); await flush()
    assert.ok(field().props.value.includes('Acme'))
    field().props['onUpdate:modelValue']('[]'); await flush()
    assert.equal(button('บันทึก Session').props.disabled,true)
    field().props['onUpdate:modelValue']('{"customer":"Updated"}'); await flush()
    await form().props.onSubmit({preventDefault(){}}); await flush()
    const metadataPatch = JSON.parse(requests.find(r=>r.options.method==='PATCH').options.body)
    assert.deepEqual(metadataPatch,{metadatas:{customer:'Updated'}})
    assert.equal(form(),undefined)
    button('แก้ไข').props.onClick(); await flush()
    ui.find(ui.root,n=>n.props['aria-label']==='อายุ Session').props.onChange({target:{value:'max_uses'}}); await flush()
    ui.find(ui.root,n=>n.props['aria-label']==='จำนวนครั้งที่ใช้ Session').props.onInput({target:{value:'5'}}); await flush()
    fail=true
    await form().props.onSubmit({preventDefault(){}}); await flush()
    assert.ok(text(ui.root).includes('Session กำลังส่งข้อมูลอยู่'))
    assert.ok(field().props.value.includes('Updated'))
    fail=false
    await form().props.onSubmit({preventDefault(){}}); await flush()
    const updated = JSON.parse(requests.at(-1).options.body)
    assert.equal(updated.expiration_mode,'max_uses'); assert.equal(updated.max_uses,5)
    assert.equal(record.use_count,2)
    button('แก้ไข').props.onClick(); await flush()
    field().props['onUpdate:modelValue']('{"discard":true}'); await flush()
    const beforeCancel = requests.length
    button('ยกเลิก').props.onClick(); await flush()
    assert.equal(requests.length,beforeCancel)
    role.value='visitor'; await flush()
    assert.equal(button('แก้ไข'),undefined)
  } finally {app.unmount(); globalThis.fetch=original}
})

test('tester searches template names and requires a token before registering their data', async () => {
  const Tester = await component('WebhookTester'), ui = harness(), original = globalThis.fetch, requests = []
  globalThis.fetch = async (url, options) => {
    requests.push({ url, options })
    return { ok: true, status: 200, json: async () => url.endsWith('/session-templates') ? [{ id, name: 'SPM 10 Playbook', metadatas: { log: 'SPM' } }, { id: 'other', name: 'Another template', metadatas: {} }] : [] }
  }
  const app = ui.renderer.createApp(Tester, { apiBase: 'http://test' })
  try {
    app.mount(ui.root); await flush()
    ui.find(ui.root, n => n.props.id === 'session-mode').props['onUpdate:modelValue']('create'); await flush()
    const search = ui.find(ui.root, n => n.props['aria-label'] === 'ค้นหา Metadata Templates')
    search.props.onFocus(); search.props.onInput({ target: { value: 'playbook' } }); await flush()
    assert.ok(ui.find(ui.root, n => n.props.role === 'option' && text(n).includes('SPM 10 Playbook')))
    assert.equal(ui.find(ui.root, n => n.props.role === 'option' && text(n).includes('Another template')), undefined)
    ui.find(ui.root, n => n.props.role === 'option').props.onClick(); await flush()
    const editor = ui.find(ui.root, n => n.props['aria-label'] === 'Metadata JSON')
    assert.deepEqual(JSON.parse(editor.props.value), { log: 'SPM' })
    const register = ui.find(ui.root, n => n.type === 'button' && text(n) === 'ลงทะเบียน session')
    assert.equal(register.props.disabled, true)
    await register.props.onClick(); await flush()
    assert.equal(requests.some(r => r.options.method === 'POST'), false)
  } finally { app.unmount(); globalThis.fetch = original }
})

test('tester session search selects the owning token and rechecks ownership before sending', async () => {
  const Tester = await component('WebhookTester'), ui = harness(), original = globalThis.fetch
  const tokenA = 'a'.repeat(32), tokenB = 'b'.repeat(32), requests = []
  let deleted = false
  globalThis.fetch = async (url, options) => {
    requests.push({ url, options })
    let data = []
    if (url.endsWith('/webhook-endpoints')) data = [{ token: tokenA, token_key: 'a', name: 'SOAR A' }, { token: tokenB, token_key: 'b', name: 'SOAR B' }]
    else if (url.endsWith('/webhook-sessions')) data = [{ session: id, token_key: 'b', metadatas: {} }, { session: 'deleted-owner', token_key: 'orphan', metadatas: {} }]
    else if (url.includes('/webhook-sessions/'+id)) data = deleted ? { error: 'session not found for this token' } : { session: id, token_key: 'b' }
    else if (url.includes('/webhook?')) data = { status: 'captured' }
    const status = deleted && url.includes('/webhook-sessions/'+id) ? 404 : 200
    return { ok: status === 200, status, json: async () => data, text: async () => JSON.stringify(data), headers: new Headers() }
  }
  const app = ui.renderer.createApp(Tester, { apiBase: 'http://test', initialToken: tokenA })
  try {
    app.mount(ui.root); await flush()
    ui.find(ui.root, n => n.props.id === 'session-mode').props['onUpdate:modelValue']('existing'); await flush()
    const search = ui.find(ui.root, n => n.props['aria-label'] === 'ค้นหา Session จาก Token หรือ UUID')
    search.props.onFocus(); search.props.onInput({ target: { value: tokenB.slice(0, 8) } }); await flush()
    assert.ok(ui.find(ui.root, n => n.props.role === 'option' && text(n).includes(id)))
    await ui.find(ui.root, n => n.props.role === 'option').props.onClick(); await flush()
    assert.equal(ui.find(ui.root, n => n.props.id === 'test-token').value, tokenB)
    const form = ui.find(ui.root, n => n.type === 'form')
    await form.props.onSubmit({ preventDefault() {} }); await flush()
    assert.ok(requests.some(r => r.url.includes('/webhook-sessions/'+id+'?token='+tokenB)))
    const sends = requests.filter(r => r.url.includes('/webhook?'))
    assert.equal(sends.length, 1)
    assert.equal(new URL(sends[0].url).searchParams.get('token'), tokenB)
    assert.equal(new URL(sends[0].url).searchParams.get('session'), id)
    deleted = true
    await form.props.onSubmit({ preventDefault() {} }); await flush()
    assert.equal(requests.filter(r => r.url.includes('/webhook?')).length, 1)
    assert.ok(text(ui.root).includes('session not found for this token'))
  } finally { app.unmount(); globalThis.fetch = original }
})

test('search selection supports keyboard navigation and skips unavailable sessions', async () => {
  const Picker = await component('SearchSelect'), ui = harness(), selected = []
  const app = ui.renderer.createApp(Picker, { label: 'Session', options: [{ id: 'old', name: 'Old UUID', disabled: true }, { id, name: 'Valid UUID', description: 'Token abc' }], onSelect: item => selected.push(item.id) })
  try {
    app.mount(ui.root); await flush()
    const input = ui.find(ui.root, n => n.props.role === 'combobox')
    input.props.onFocus(); await flush()
    assert.equal(ui.find(ui.root, n => n.props.role === 'option' && text(n).includes('Old UUID')).props.disabled, true)
    for (const key of ['ArrowDown', 'Enter']) { input.props.onKeydown({ key, preventDefault() {} }); await flush() }
    assert.deepEqual(selected, [id])
    assert.equal(input.props['aria-expanded'], false)
    input.props.onFocus(); input.props.onInput({ target: { value: 'does not exist' } }); await flush()
    assert.ok(text(ui.root).includes('ไม่พบรายการที่ค้นหา'))
    input.props.onKeydown({ key: 'Escape' }); await flush()
    assert.equal(input.props['aria-expanded'], false)
  } finally { app.unmount() }
})

test('Session Register tab posts JSON with each lifetime policy and returns a reusable UUID', async () => {
  const Register = await component('SessionRegister'), ui = harness(), original = globalThis.fetch
  const requests = [], registered = [], used = [], token = 'a'.repeat(32)
  globalThis.fetch = async (url, options) => {
    requests.push({ url, options })
    const data = url.includes('/webhook/sessions?') ? { session: id, token_key: 'owner', status: 'active', ...JSON.parse(options.body) } : []
    return { ok: true, status: url.includes('/webhook/sessions?') ? 201 : 200, json: async () => data, text: async () => JSON.stringify(data) }
  }
  const app = ui.renderer.createApp(Register, { apiBase: 'http://test', initialToken: token, onRegistered: item => registered.push(item), onUseSession: item => used.push(item) })
  try {
    app.mount(ui.root); await flush()
    const form = ui.find(ui.root, n => n.type === 'form')
    for (const mode of ['unlimited', 'single_use', 'expires_at', 'max_uses']) {
      const select = ui.find(ui.root, n => n.props['aria-label'] === 'อายุ Session')
      select.props.onChange({ target: { value: mode } }); await flush()
      if (mode === 'expires_at') { ui.find(ui.root, n => n.props['aria-label'] === 'เวลาหมดอายุ Session').props.onInput({ target: { value: '2099-01-01T12:00' } }); await flush() }
      if (mode === 'max_uses') { ui.find(ui.root, n => n.props['aria-label'] === 'จำนวนครั้งที่ใช้ Session').props.onInput({ target: { value: '3' } }); await flush() }
      await form.props.onSubmit({ preventDefault() {} }); await flush()
      const request = requests.at(-1), payload = JSON.parse(request.options.body)
      assert.equal(request.options.method, 'POST')
      assert.equal(new URL(request.url).pathname, '/webhook/sessions')
      assert.equal(new URL(request.url).searchParams.get('token'), token)
      assert.equal(payload.expiration_mode, mode)
      if (mode === 'max_uses') assert.equal(payload.max_uses, 3)
      if (mode === 'expires_at') assert.equal(payload.expires_at, new Date('2099-01-01T12:00').toISOString())
      assert.equal(registered.at(-1).session, id)
      assert.equal(registered.at(-1).token, token)
    }
    ui.find(ui.root, n => n.type === 'button' && text(n) === 'ใช้ Session นี้ในแท็บ Webhook').props.onClick(); await flush()
    assert.equal(used[0].session, id)
    assert.ok(!requests.some(r => new URL(r.url).pathname === '/webhook'))
  } finally { app.unmount(); globalThis.fetch = original }
})

test('tester has separate Webhook and Session Register tabs', async () => {
  const Tester = await component('WebhookTester'), ui = harness(), original = globalThis.fetch
  globalThis.fetch = async () => ({ ok: true, status: 200, json: async () => [] })
  const app = ui.renderer.createApp(Tester, { apiBase: 'http://test' })
  try {
    app.mount(ui.root); await flush()
    const webhook = ui.find(ui.root, n => n.props.id === 'tester-tab-webhook'), register = ui.find(ui.root, n => n.props.id === 'tester-tab-register')
    assert.equal(webhook.props['aria-selected'], true)
    register.props.onClick(); await flush()
    assert.equal(register.props['aria-selected'], true)
    assert.equal(webhook.props['aria-selected'], false)
    webhook.props.onClick(); await flush()
    assert.equal(webhook.props['aria-selected'], true)
  } finally { app.unmount(); globalThis.fetch = original }
})

test('Attach metadata selects a template or a named Webhook followed by its registered session', async () => {
  const Attach = await component('AttachMetadata'), ui = harness(), original = globalThis.fetch
  const tokenA='a'.repeat(32), tokenB='b'.repeat(32), idB='550e8400-e29b-41d4-a716-446655440001'
  const requests=[], values=[], templateID=ref(id)
  let invalidOwner=false
  globalThis.fetch = async (url,options) => {
    requests.push({url,options})
    const isB=new URL(url).searchParams.get('token')===tokenB
    const record={session:isB ? idB : id,token_key:isB || invalidOwner ? 'b' : 'a',metadatas:{customer:isB ? 'Bravo' : 'Alpha'},status:'active'}
    return {ok:true,status:200,json:async()=>new URL(url).pathname.endsWith('/webhook-sessions') ? [{...record,token_key:isB ? 'b' : 'a'}] : record}
  }
  const app=ui.renderer.createApp({render:()=>h(Attach,{apiBase:'http://test',token:tokenA,templateId:templateID.value,templates:[{id,name:'Customer template',metadatas:{customer:'Template'}}],endpoints:[{id:'a',name:'SOAR Alpha',token:tokenA,token_key:'a'},{id:'b',name:'SOAR Bravo',token:tokenB,token_key:'b'}],onMetadata:value=>values.push(value),'onUpdate:templateId':value=>{templateID.value=value}})})
  const picker=label=>ui.find(ui.root,n=>n.props.role==='combobox' && n.props['aria-label']===label)
  const choose=async(label,query)=>{const input=picker(label); input.props.onFocus(); input.props.onInput({target:{value:query}}); await flush(); ui.find(ui.root,n=>n.props.role==='option').props.onClick(); await flush()}
  try {
    app.mount(ui.root); await flush()
    assert.deepEqual(JSON.parse(values.at(-1)),{customer:'Template'})
    ui.find(ui.root,n=>n.props.role==='tab' && text(n)==='Session').props.onClick(); await flush()
    assert.equal(picker('เลือก Session ของ Webhook').props.disabled,true)
    await choose('เลือกชื่อ Webhook ของ Session','Bravo')
    assert.equal(picker('เลือกชื่อ Webhook ของ Session').props.value,'SOAR Bravo')
    assert.ok(requests.some(r=>r.url.endsWith('/webhook-sessions?token='+tokenB)))
    await choose('เลือก Session ของ Webhook',idB)
    assert.deepEqual(JSON.parse(values.at(-1)),{customer:'Bravo'})
    assert.ok(requests.some(r=>r.url.includes('/webhook-sessions/'+idB+'?token='+tokenB)))
    assert.equal(templateID.value,id,'preview session does not overwrite the saved template')
    await choose('เลือกชื่อ Webhook ของ Session','Alpha')
    assert.equal(values.at(-1),'','changing owner clears old metadata')
    assert.equal(picker('เลือก Session ของ Webhook').props.value,'')
    invalidOwner=true
    await choose('เลือก Session ของ Webhook',id)
    assert.equal(values.at(-1),'')
    assert.ok(text(ui.root).includes('Session นี้ไม่ได้ผูกกับ token'))
    assert.ok(requests.every(r=>!r.options.method || r.options.method==='GET'))
    ui.find(ui.root,n=>n.props.role==='tab' && text(n)==='Metadata').props.onClick(); await flush()
    assert.deepEqual(JSON.parse(values.at(-1)),{customer:'Template'})
    await choose('เลือก Metadata template','ไม่ใช้ template')
    assert.equal(templateID.value,''); assert.equal(values.at(-1),'')
  } finally { app.unmount(); globalThis.fetch=original }
})

test('Attach metadata retains captured snapshots and ignores stale session responses after changing owner', async () => {
  const Attach=await component('AttachMetadata'), ui=harness(), original=globalThis.fetch
  const tokenA='a'.repeat(32), tokenB='b'.repeat(32), snapshot=ref('{"customer":"Snapshot"}'), values=[]
  let resolveA
  globalThis.fetch=async url=>({ok:true,status:200,json:async()=>new URL(url).searchParams.get('token')===tokenA ? await new Promise(resolve=>{resolveA=resolve}) : []})
  const app=ui.renderer.createApp({render:()=>h(Attach,{apiBase:'http://test',token:tokenA,templateId:'',receivedMetadatas:snapshot.value,sampleSession:snapshot.value ? id : '',endpoints:[{id:'a',name:'Alpha',token:tokenA,token_key:'a'},{id:'b',name:'Bravo',token:tokenB,token_key:'b'}],onMetadata:value=>values.push(value)})})
  try {
    app.mount(ui.root); await flush()
    assert.deepEqual(JSON.parse(values.at(-1)),{customer:'Snapshot'})
    const input=ui.find(ui.root,n=>n.props['aria-label']==='เลือกชื่อ Webhook ของ Session')
    input.props.onFocus(); input.props.onInput({target:{value:'Bravo'}}); await flush()
    ui.find(ui.root,n=>n.props.role==='option').props.onClick(); await flush()
    assert.equal(values.at(-1),'')
    resolveA([{session:id,token_key:'a',metadatas:{customer:'Old'},status:'active'}]); await flush()
    const sessions=ui.find(ui.root,n=>n.props['aria-label']==='เลือก Session ของ Webhook')
    sessions.props.onFocus(); await flush()
    assert.equal(ui.find(ui.root,n=>n.props.role==='option'),undefined)
    snapshot.value=''; await flush()
    assert.equal(values.at(-1),'')
  } finally { app.unmount(); globalThis.fetch=original }
})
