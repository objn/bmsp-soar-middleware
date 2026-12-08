import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { createRequire } from 'node:module'
import { pathToFileURL } from 'node:url'
import { parse, compileScript } from '@vue/compiler-sfc'
import { h, ref, nextTick } from 'vue'
import { harness } from './helpers/vueHarness.js'
import { apiFetch, can } from '../src/lib/api.js'

const vueURL = pathToFileURL(createRequire(import.meta.url).resolve('vue')).href
const apiURL = new URL('../src/lib/api.js', import.meta.url).href
async function compile(path, modify = code => code) {
  const { descriptor } = parse(await readFile(new URL(path, import.meta.url), 'utf8'))
  const code = modify(compileScript(descriptor, { id: 'auth-test', inlineTemplate: true }).content)
    .replace(/from ["']vue["']/g, `from ${JSON.stringify(vueURL)}`)
    .replace(/from ["'](?:\.\.\/lib|\.\/lib)\/api.js["']/g, `from ${JSON.stringify(apiURL)}`)
  return `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
}
const loginURL = await compile('../src/components/LoginView.vue')
const appURL = await compile('../src/App.vue', code => {
  code = code.replace('import.meta.env.VITE_API_BASE_URL', JSON.stringify('http://test'))
    .replace('import.meta.env.PREFIX_DOMAIN', JSON.stringify('https://public.example'))
    .replace("'./components/LoginView.vue'", JSON.stringify(loginURL))
  for (const name of ['MetadataTemplates', 'SessionManagement', 'WebhookSetup', 'WebhookTester', 'UserManagement', 'AccountModal', 'ThemeToggle', 'RawFiles', 'CustomerManagement']) code = code.replace(`import ${name} from './components/${name}.vue'`, `const ${name} = { render() { return stubH('div', { class: 'stub-${name}' }) } }`)
  return `import { h as stubH } from ${JSON.stringify(vueURL)};\n${code}`
})
const { default: App } = await import(appURL)
const flush = async () => { for (let i = 0; i < 20; i++) { await Promise.resolve(); await nextTick() } }
const textOf = node => String(node.text || '') + node.children.map(textOf).join('')

test('login gate, cookie restoration, role navigation, and logout', async () => {
  const originalFetch = globalThis.fetch, originalWindow = globalThis.window
  const originalDocument = globalThis.Document, originalShadowRoot = globalThis.ShadowRoot
  globalThis.Document = class Document {}
  globalThis.ShadowRoot = class ShadowRoot {}
  try {
    for (const role of ['admin', 'developer', 'user', 'visitor']) {
      let loggedIn = false
      const requests = [], listeners = new Map()
      globalThis.window = { location: { hash: '#/users', href: 'http://localhost:3444/#/users' }, addEventListener: (key, fn) => listeners.set(key, fn), removeEventListener: key => listeners.delete(key), dispatchEvent: event => listeners.get(event.type)?.(event) }
      const account = { id: '9bc2624a-893a-4241-868a-b3500a81de4b', name: 'Example', email: 'example@example.com', role }
      globalThis.fetch = async (url, options) => {
        requests.push({ url, options })
        if (url.endsWith('/auth/login')) loggedIn = true
        if (url.endsWith('/auth/logout')) loggedIn = false
        const status = url.endsWith('/auth/me') && !loggedIn ? 401 : url.endsWith('/auth/logout') ? 204 : 200
        return { status, ok: status < 400, json: async () => url.endsWith('/auth/status') ? { setup_required: false } : url.endsWith('/health') ? { status: 'ok' } : status === 401 ? { error: 'login required' } : account }
      }
      let surface = harness(), app = surface.renderer.createApp(App)
      app.mount(surface.root); await flush()
      assert.equal(surface.find(surface.root, node => node.props.class === 'app-shell'), undefined, 'workspace must not render before login')
      const email = surface.find(surface.root, node => node.type === 'input' && node.props.type === 'email')
      const password = surface.find(surface.root, node => node.type === 'input' && node.props.type === 'password')
      email.props['onUpdate:modelValue'](account.email); password.props['onUpdate:modelValue']('test-password-123')
      await surface.find(surface.root, node => node.type === 'form').props.onSubmit({ preventDefault() {} }); await flush()
      assert.ok(surface.find(surface.root, node => node.props.class === 'app-shell'))
      const nav = label => surface.find(surface.root, node => node.type === 'a' && textOf(node).includes(label))
      assert.equal(!!nav('User Management'), role === 'admin' || role === 'developer')
      assert.equal(!!nav('Webhook Create'), role !== 'visitor')
      assert.equal(!!nav('Webhook Tester'), role !== 'visitor')
      assert.ok(nav('Webhook Managment'))
      const login = requests.find(item => item.url.endsWith('/auth/login'))
      assert.equal(login.options.credentials, 'include')
      assert.equal(login.options.headers.get('X-CSRF-Protection'), '1')
      app.unmount()
      // Existing cookie/session response opens the workspace without displaying a login form.
      surface = harness(); app = surface.renderer.createApp(App); app.mount(surface.root); await flush()
      assert.ok(surface.find(surface.root, node => node.props.class === 'app-shell'))
      assert.equal(surface.find(surface.root, node => node.props.class === 'login-page'), undefined)
      await surface.find(surface.root, node => node.type === 'button' && textOf(node) === 'ออกจากระบบ').props.onClick(); await flush()
      assert.ok(surface.find(surface.root, node => node.props.class === 'login-page'))
      app.unmount()
    }
  } finally { globalThis.fetch = originalFetch; globalThis.window = originalWindow; globalThis.Document = originalDocument; globalThis.ShadowRoot = originalShadowRoot }
})

test('API client preserves headers and attaches cookie credentials and CSRF protection', async () => {
  const original = globalThis.fetch
  try {
    globalThis.fetch = async (url, options) => { assert.equal(options.credentials, 'include'); assert.equal(options.headers.get('Content-Type'), 'application/json'); assert.equal(options.headers.get('X-CSRF-Protection'), '1'); return { status: 200 } }
    await apiFetch('http://test/api/v1/users', { method: 'PATCH', headers: { 'Content-Type': 'application/json' } })
    assert.equal(can('developer', 'users'), true); assert.equal(can('user', 'delete'), false); assert.equal(can('visitor', 'write'), false); assert.equal(can('visitor', 'test'), false)
  } finally { globalThis.fetch = original }
})

test('Register is hidden until SECRET verification; expired proof returns to SECRET form', async () => {
  const originalFetch = globalThis.fetch, originalDocument = globalThis.Document, originalShadowRoot = globalThis.ShadowRoot
  globalThis.Document = class Document {}; globalThis.ShadowRoot = class ShadowRoot {}
  const { default: Login } = await import(loginURL)
  const authorized = ref(false), surface = harness()
  let registrationAttempts = 0, authenticated = null
  globalThis.fetch = async (url, options) => {
    const body = JSON.parse(options.body)
    if (url.endsWith('/setup/verify')) { const ok = body.secret === 'correct-secret'; return { status: ok ? 200 : 403, ok, json: async () => ok ? { setup_authorized: true } : { error: 'incorrect SECRET' } } }
    assert.equal(body.secret, undefined, 'registration must not retain or resubmit the SECRET')
    registrationAttempts++
    return { status: registrationAttempts === 1 ? 403 : 201, ok: registrationAttempts > 1, json: async () => registrationAttempts === 1 ? { error: 'verify SECRET before registration' } : { id: 'admin-fixture', role: 'admin' } }
  }
  const app = surface.renderer.createApp({ render: () => h(Login, { apiBase: 'http://test', setupRequired: true, setupAuthorized: authorized.value, onVerified: () => { authorized.value = true }, onSetupExpired: () => { authorized.value = false }, onAuthenticated: user => { authenticated = user } }) })
  const submit = async () => { await surface.find(surface.root, node => node.type === 'form').props.onSubmit({ preventDefault() {} }); await flush() }
  const heading = () => textOf(surface.find(surface.root, node => node.type === 'h2'))
  const verify = async secret => { surface.find(surface.root, node => node.type === 'input').props['onUpdate:modelValue'](secret); await submit() }
  const fillRegister = async () => {
    const inputs = []
    const collect = node => { if (node.type === 'input') inputs.push(node); node.children.forEach(collect) }; collect(surface.root)
    for (const input of inputs) input.props['onUpdate:modelValue'](input.props.type === 'email' ? 'admin@example.com' : input.props.type === 'password' ? 'valid-password-123' : 'Admin')
    await flush()
  }
  try {
    app.mount(surface.root); await flush()
    assert.equal(heading(), 'Verify SECRET')
    assert.equal(surface.find(surface.root, node => node.props.type === 'email'), undefined)
    await verify('wrong-secret'); assert.equal(heading(), 'Verify SECRET'); assert.equal(registrationAttempts, 0)
    await verify('correct-secret'); assert.equal(heading(), 'Register')
    await fillRegister(); await submit(); assert.equal(heading(), 'Verify SECRET')
    await verify('correct-secret'); await fillRegister(); await submit(); assert.equal(authenticated.role, 'admin')
  } finally { app.unmount(); globalThis.fetch = originalFetch; globalThis.Document = originalDocument; globalThis.ShadowRoot = originalShadowRoot }
})
