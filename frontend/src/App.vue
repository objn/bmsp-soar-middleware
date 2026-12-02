<script setup>
import { computed, onMounted, ref } from 'vue'

const apiBase = (import.meta.env.VITE_API_BASE_URL || '').replace(/\/+$/, '')
const method = ref('POST')
const query = ref('event=test')
const payload = ref('{\n  "event": "test",\n  "source": "soar-console"\n}')
const health = ref('unchecked')
const checking = ref(false)
const sending = ref(false)
const result = ref(null)
const requestError = ref('')
const healthLabel = computed(() => ({ unchecked: 'ยังไม่ได้ตรวจสอบ', online: 'พร้อมใช้งาน', offline: 'เชื่อมต่อไม่ได้' })[health.value])
const endpoint = computed(() => `${apiBase}/webhook${method.value === 'GET' && query.value ? `?${query.value.replace(/^\?/, '')}` : ''}`)

async function checkHealth() {
  if (checking.value) return
  checking.value = true
  try {
    if (!apiBase) throw new Error('Missing API URL')
    const response = await fetch(`${apiBase}/health`, { signal: AbortSignal.timeout(8000) })
    const data = await response.json()
    health.value = response.ok && data.status === 'ok' ? 'online' : 'offline'
  } catch {
    health.value = 'offline'
  } finally {
    checking.value = false
  }
}

async function sendWebhook() {
  if (sending.value) return
  sending.value = true
  requestError.value = ''
  result.value = null
  const start = performance.now()
  try {
    if (!apiBase) throw new Error('กรุณากำหนด VITE_API_BASE_URL ใน .env ของ Frontend')
    if (method.value === 'POST' && payload.value.trim()) JSON.parse(payload.value)
    const response = await fetch(endpoint.value, {
      method: method.value,
      ...(method.value === 'POST' ? { headers: { 'Content-Type': 'application/json' }, body: payload.value } : {}),
      signal: AbortSignal.timeout(10000),
    })
    const text = await response.text()
    let body = text
    try { body = JSON.stringify(JSON.parse(text), null, 2) } catch { /* Display non-JSON responses as text. */ }
    result.value = { status: response.status, ok: response.ok, body, duration: Math.round(performance.now() - start) }
  } catch (error) {
    requestError.value = error instanceof SyntaxError ? 'รูปแบบ JSON ไม่ถูกต้อง กรุณาตรวจสอบ payload' : error.name === 'TimeoutError' ? 'หมดเวลารอการตอบกลับจาก Backend' : error.message === 'Failed to fetch' ? 'เชื่อมต่อ Backend ไม่ได้ กรุณาตรวจสอบ URL และสถานะเซิร์ฟเวอร์' : error.message
  } finally {
    sending.value = false
  }
}

onMounted(checkHealth)
</script>

<template>
  <div class="app-shell">
    <aside class="sidebar">
      <a class="brand" href="#"><span class="brand-mark">B</span><span>BMSP<span class="brand-sub">SOAR MIDDLEWARE</span></span></a>
      <div class="workspace-label">WORKSPACE</div>
      <a class="nav-item active" href="#webhook" aria-current="page">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><path d="m8 7-5 5 5 5m8-10 5 5-5 5m-3-13-2 16"/></svg>
        Webhook console
      </a>
      <div class="sidebar-note"><span class="note-line"></span><p>Connect. Receive. Automate.</p><span>พื้นที่เริ่มต้นสำหรับการเชื่อมต่อระบบ</span></div>
      <div class="sidebar-footer"><span class="avatar">BM</span><div>BMSP Platform<small>Integration workspace</small></div></div>
    </aside>

    <div class="main-shell">
      <header class="topbar"><div><span class="breadcrumb">Workspace</span><span class="slash">/</span>Webhook console</div><span class="version">v0.1.0</span></header>
      <main id="webhook">
        <div class="page-heading"><div><div class="eyebrow">INTEGRATION TOOLS</div><h1>Webhook console<span>.</span></h1><p>ทดสอบการรับ webhook และตรวจสอบการเชื่อมต่อ Backend</p></div><span class="stack-tag">Vue 3 + Go</span></div>

        <section class="connection-card" aria-label="Backend connection">
          <div class="connection-icon"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true"><rect x="4" y="3" width="16" height="7" rx="2"/><rect x="4" y="14" width="16" height="7" rx="2"/><path d="M7 6.5h2m-2 11h2"/></svg></div>
          <div class="connection-info"><span class="field-label">BACKEND CONNECTION</span><code>{{ apiBase || 'ยังไม่ได้กำหนด API URL' }}</code></div>
          <span class="connection-status" :class="health" role="status"><i></i>{{ checking ? 'กำลังตรวจสอบ…' : healthLabel }}</span>
          <button class="button secondary" type="button" :disabled="checking" @click="checkHealth">{{ checking ? 'กำลังตรวจสอบ…' : 'ตรวจสอบการเชื่อมต่อ' }}</button>
        </section>

        <div class="console-grid">
          <section class="panel request-panel"><div class="panel-title"><div><span class="section-number">01</span><h2>ส่ง Webhook</h2></div><span class="muted-label">REQUEST</span></div>
            <form @submit.prevent="sendWebhook">
              <label class="input-label" for="method">HTTP method</label>
              <div class="endpoint-input"><select id="method" v-model="method" :disabled="sending"><option>GET</option><option>POST</option></select><code>/webhook</code></div>
              <template v-if="method === 'POST'"><div class="input-heading"><label class="input-label" for="payload">Request body</label><span>application/json</span></div><textarea id="payload" v-model="payload" :disabled="sending" spellcheck="false" aria-describedby="payload-help"></textarea><p id="payload-help" class="input-help">ส่งข้อมูล JSON ขนาดไม่เกิน 1 MiB</p></template>
              <template v-else><div class="input-heading"><label class="input-label" for="query">Query parameters</label><span>URL query</span></div><input id="query" v-model="query" :disabled="sending" placeholder="event=test&amp;source=console" /><p class="input-help">ใส่ค่าในรูปแบบ key=value และคั่นแต่ละค่าด้วย &amp;</p></template>
              <div class="request-destination"><span>REQUEST URL</span><code>{{ endpoint }}</code></div>
              <button class="button primary send-button" type="submit" :disabled="sending">{{ sending ? 'กำลังส่ง…' : 'ส่ง Webhook' }}<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true"><path d="m21 3-7 18-4-7-7-4L21 3Z"/><path d="m10 14 5-5"/></svg></button>
            </form>
          </section>

          <section class="panel response-panel" aria-live="polite" :aria-busy="sending"><div class="panel-title"><div><span class="section-number">02</span><h2>ผลการตอบกลับ</h2></div><span class="muted-label">RESPONSE</span></div>
            <div v-if="requestError" class="request-error" role="alert"><strong>ส่งคำขอไม่สำเร็จ</strong><p>{{ requestError }}</p></div>
            <template v-else-if="result"><div class="result-meta"><span class="status-badge" :class="{ failure: !result.ok }">HTTP {{ result.status }}</span><span>{{ result.duration }} ms</span></div><pre class="response-code">{{ result.body || '(empty response)' }}</pre></template>
            <div v-else class="empty-response"><div class="empty-icon"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.4" aria-hidden="true"><path d="M7 3H4v18h3m10-18h3v18h-3M10 9l-2 3 2 3m4-6 2 3-2 3"/></svg></div><h3>{{ sending ? 'กำลังรอการตอบกลับ' : 'พร้อมรับการตอบกลับ' }}</h3><p>เลือก method และส่ง webhook<br />ผลลัพธ์จาก Backend จะแสดงที่นี่</p></div>
          </section>
        </div>
        <div class="info-note"><span class="info-symbol">i</span><p>Webhook นี้ตอบรับข้อมูลเท่านั้น ยังไม่มีการบันทึก ประมวลผล หรือตรวจสอบ signature</p></div>
        <footer class="page-footer"><span>BMSP SOAR Middleware</span><span>Integration starts here.</span></footer>
      </main>
    </div>
  </div>
</template>
