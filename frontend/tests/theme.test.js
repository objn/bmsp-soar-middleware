import test from 'node:test'
import assert from 'node:assert/strict'
import vm from 'node:vm'
import { readFile } from 'node:fs/promises'
import { createRequire } from 'node:module'
import { pathToFileURL } from 'node:url'
import { parse, compileScript } from '@vue/compiler-sfc'
import { nextTick } from 'vue'
import { THEME_KEY, savedTheme, setTheme, theme } from '../src/lib/theme.js'
import { harness } from './helpers/vueHarness.js'

function documentFixture() {
  const meta = {}
  return { documentElement: { dataset: {}, style: {} }, querySelector: () => ({ setAttribute: (key, value) => { meta[key] = value } }), meta }
}

test('pre-paint initialization defaults to dark and restores only a valid saved light preference', async () => {
  const html = await readFile(new URL('../index.html', import.meta.url), 'utf8')
  const script = html.match(/<script>([\s\S]*?)<\/script>/)[1]
  for (const [saved, expected] of [[null, 'dark'], ['dark', 'dark'], ['light', 'light'], ['invalid', 'dark']]) {
    const document = documentFixture()
    vm.runInNewContext(script, { document, localStorage: { getItem: () => saved } })
    assert.equal(document.documentElement.dataset.theme, expected)
    assert.equal(document.documentElement.style.colorScheme, expected)
  }
  const document = documentFixture()
  vm.runInNewContext(script, { document, localStorage: { getItem() { throw new Error('blocked') } } })
  assert.equal(document.documentElement.dataset.theme, 'dark')
})

test('theme selection persists and remains usable when local storage is blocked', () => {
  assert.equal(savedTheme({ getItem: () => null }), 'dark')
  assert.equal(savedTheme({ getItem: () => 'light' }), 'light')
  assert.equal(savedTheme({ getItem() { throw new Error('blocked') } }), 'dark')
  const originalDocument = globalThis.document, originalStorage = globalThis.localStorage
  const document = documentFixture(), values = new Map()
  globalThis.document = document
  globalThis.localStorage = { getItem: key => values.get(key), setItem: (key, value) => values.set(key, value) }
  try {
    setTheme('light')
    assert.equal(theme.value, 'light')
    assert.equal(values.get(THEME_KEY), 'light')
    assert.equal(document.documentElement.dataset.theme, 'light')
    assert.equal(document.meta.content, '#ffffff')
    globalThis.localStorage = { setItem() { throw new Error('blocked') } }
    assert.doesNotThrow(() => setTheme('dark'))
    assert.equal(document.documentElement.dataset.theme, 'dark')
  } finally { globalThis.document = originalDocument; globalThis.localStorage = originalStorage; setTheme('dark', { persist: false }) }
})

test('theme button switches both modes and synchronizes changes from other tabs', async () => {
  const { descriptor } = parse(await readFile(new URL('../src/components/ThemeToggle.vue', import.meta.url), 'utf8'))
  const vueURL = pathToFileURL(createRequire(import.meta.url).resolve('vue')).href
  const themeURL = new URL('../src/lib/theme.js', import.meta.url).href
  const code = compileScript(descriptor, { id: 'theme-test', inlineTemplate: true }).content
    .replace(/from ["']vue["']/g, `from ${JSON.stringify(vueURL)}`)
    .replace("'../lib/theme.js'", JSON.stringify(themeURL))
  const { default: Toggle } = await import(`data:text/javascript;base64,${Buffer.from(code).toString('base64')}`)
  const originalDocument = globalThis.document, originalWindow = globalThis.window, originalStorage = globalThis.localStorage
  globalThis.document = documentFixture()
  const listeners = new Map(), values = new Map()
  globalThis.window = { addEventListener: (key, callback) => listeners.set(key, callback), removeEventListener: key => listeners.delete(key) }
  globalThis.localStorage = { setItem: (key, value) => values.set(key, value) }
  const surface = harness(), app = surface.renderer.createApp(Toggle)
  setTheme('dark', { persist: false })
  try {
    app.mount(surface.root)
    const button = surface.find(surface.root, node => node.type === 'button')
    assert.equal(button.props['aria-checked'], true)
    button.props.onClick(); await nextTick()
    assert.equal(button.props['aria-checked'], false)
    assert.equal(values.get(THEME_KEY), 'light')
    listeners.get('storage')({ key: THEME_KEY, newValue: 'dark' }); await nextTick()
    assert.equal(button.props['aria-checked'], true)
    assert.equal(values.get(THEME_KEY), 'light', 'storage event must not write back to other tabs')
  } finally { app.unmount(); globalThis.document = originalDocument; globalThis.window = originalWindow; globalThis.localStorage = originalStorage; setTheme('dark', { persist: false }) }
})
