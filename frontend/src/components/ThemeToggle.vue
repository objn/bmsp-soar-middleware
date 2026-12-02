<script setup>
import { onMounted, onUnmounted } from 'vue'
import { theme, toggleTheme, setTheme, THEME_KEY } from '../lib/theme.js'

function sync(event) { if (event.key === THEME_KEY || event.key === null) setTheme(event.newValue, { persist: false }) }
onMounted(() => { setTheme(theme.value, { persist: false }); window.addEventListener('storage', sync) })
onUnmounted(() => window.removeEventListener('storage', sync))
</script>
<template>
  <button class="theme-toggle" type="button" role="switch" aria-label="Dark mode" :aria-checked="theme === 'dark'" :title="theme === 'dark' ? 'เปลี่ยนเป็น Light mode' : 'เปลี่ยนเป็น Dark mode'" @mousedown.prevent @click="toggleTheme">
    <svg v-if="theme === 'dark'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><path d="M20.5 13.4A8.8 8.8 0 0 1 10.6 3.5 8.8 8.8 0 1 0 20.5 13.4Z"/></svg>
    <svg v-else viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5"/></svg>
  </button>
</template>
