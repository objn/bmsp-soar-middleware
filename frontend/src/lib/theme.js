import { ref } from 'vue'

export const THEME_KEY = 'bmsp-theme'
const normalize = value => value === 'light' ? 'light' : 'dark'
export function savedTheme(storage) {
  try { return normalize((storage ?? globalThis.localStorage)?.getItem(THEME_KEY)) } catch { return 'dark' }
}
export const theme = ref(typeof document !== 'undefined' && document.documentElement?.dataset.theme ? normalize(document.documentElement.dataset.theme) : savedTheme())
let transitionTimer
export function setTheme(value, { persist = true } = {}) {
  theme.value = normalize(value)
  if (typeof document !== 'undefined') {
    const root = document.documentElement
    if (root.dataset.theme && root.dataset.theme !== theme.value) {
      root.dataset.themeTransition = 'true'
      clearTimeout(transitionTimer)
      transitionTimer = setTimeout(() => { delete root.dataset.themeTransition }, 350)
    }
    root.dataset.theme = theme.value
    root.style.colorScheme = theme.value
    document.querySelector('meta[name="theme-color"]')?.setAttribute('content', theme.value === 'dark' ? '#202022' : '#ffffff')
  }
  if (persist) { try { globalThis.localStorage?.setItem(THEME_KEY, theme.value) } catch { /* Keep the selected theme even when storage is blocked. */ } }
}
export function toggleTheme() { setTheme(theme.value === 'dark' ? 'light' : 'dark') }
