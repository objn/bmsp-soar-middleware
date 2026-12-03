<script setup>
import { apiFetch as fetch } from '../lib/api.js'
import { computed, ref, watch, defineAsyncComponent } from 'vue'
import { buildWebhookRequest } from '../lib/webhookRequest.js'
import { apiJSON } from '../lib/api.js'
import { parseMetadata, registerSession, metadataDiagnostics } from '../lib/session.js'
const JsonTemplateEditor = defineAsyncComponent(() => import('./JsonTemplateEditor.vue'))

const props = defineProps({ apiBase: { type: String, required: true }, initialToken: { type: String, default: '' }, initialMethod:{type:String,default:'POST'}, initialMetadataTemplateId: { type:String,default:'' }, selectedName: { type:String,default:'' } })
const emit = defineEmits(['received'])
const token = ref(props.initialToken)
watch(() => props.initialToken, value => { token.value = value })
const sessionMode = ref('none'), sessionID = ref(''), sessionMetadata = ref('{}'), metadataTemplateName = ref(''), sessionBusy = ref(false)
const metadataInvalid = computed(() => metadataDiagnostics(sessionMetadata.value).length > 0)
let sessionGeneration = 0
watch([token, () => props.initialMetadataTemplateId], async () => {
 const generation = ++sessionGeneration
 sessionMode.value = 'none'; sessionID.value = ''; sessionMetadata.value = '{}'; metadataTemplateName.value = ''
 if (!token.value) return
 try {
  const endpoints = await apiJSON(props.apiBase, '/webhook-endpoints')
  const endpoint = endpoints.find(item => item.token === token.value)
  let template = endpoint?.metadata_template
  if (!endpoint && token.value === props.initialToken && props.initialMetadataTemplateId) { const templates = await apiJSON(props.apiBase, '/session-templates'); template = templates.find(item => item.id === props.initialMetadataTemplateId) }
  if (generation === sessionGeneration && template) { sessionMetadata.value=JSON.stringify(template.metadatas,null,2); metadataTemplateName.value=template.name }
 } catch { /* Metadata can still be entered manually. */ }
}, { immediate:true })
async function createSession() {
 if (sessionBusy.value || metadataInvalid.value) return
 sessionBusy.value=true; requestError.value=''
 const generation=sessionGeneration
 try { const item=await registerSession(props.apiBase,token.value,parseMetadata(sessionMetadata.value)); if (generation===sessionGeneration) sessionID.value=item.session }
 catch(cause) { if (generation===sessionGeneration) requestError.value=cause.message } finally { sessionBusy.value=false }
}
const method = ref(props.initialMethod)
watch(() => props.initialMethod, value => { method.value = value })
const queryMode = ref('rows')
const queryRows = ref([{ id: 0, enabled: true, name: 'event', value: 'test' }])
let nextRowId = 1
const rawQuery = ref('event=test')
const bodyMode = ref('json')
const body = ref('{\n  "event": "test",\n  "source": "soar-console"\n}')
const contentType = ref('text/plain')
const sending = ref(false)
const result = ref(null)
const requestError = ref('')
const requestInput = () => ({ apiBase: props.apiBase, method: method.value, token: token.value, session: sessionMode.value === 'none' ? '' : sessionID.value, queryMode: queryMode.value, queryRows: queryRows.value, rawQuery: rawQuery.value, bodyMode: bodyMode.value, body: body.value, contentType: contentType.value })
const preview = computed(() => {
  try { return buildWebhookRequest({ ...requestInput(), method: 'GET', token: token.value || 'preview' }).displayUrl }
  catch { return `${props.apiBase}/webhook?token=••••` }
})

function changeQueryMode(mode) {
  if (mode === queryMode.value) return
  if (mode === 'raw') {
    const params = new URLSearchParams()
    for (const row of queryRows.value) if (row.enabled && row.name) params.append(row.name, row.value)
    rawQuery.value = params.toString()
  } else {
    queryRows.value = Array.from(new URLSearchParams(rawQuery.value.replace(/^\?/, '')), ([name, value]) => ({ id: nextRowId++, enabled: true, name, value }))
  }
  queryMode.value = mode
}

async function sendWebhook() {
  if (sending.value || sessionBusy.value) return
  requestError.value = ''; result.value = null
  if (sessionMode.value !== 'none' && !sessionID.value.trim()) { requestError.value = 'กรุณาใส่ UUID หรือกดลงทะเบียน session ก่อนส่ง'; return }
  let request
  try { request = buildWebhookRequest(requestInput()) } catch (error) { requestError.value = error.message; return }
  sending.value = true
  const start = performance.now()
  try {
    const response = await fetch(request.url, { ...request.options, signal: AbortSignal.timeout(15000) })
    const text = await response.text()
    let formatted = text
    try { formatted = JSON.stringify(JSON.parse(text), null, 2) } catch { /* Preserve non-JSON responses. */ }
    result.value = { status: response.status, ok: response.ok, body: formatted, duration: Math.round(performance.now() - start), contentType: response.headers.get('content-type') || 'ไม่ได้ระบุ' }
    emit('received')
  } catch (error) {
    requestError.value = error.name === 'TimeoutError' ? 'หมดเวลารอการตอบกลับจาก Backend' : 'เชื่อมต่อ Backend ไม่ได้ กรุณาตรวจสอบ API URL และสถานะเซิร์ฟเวอร์'
  } finally { sending.value = false }
}
</script>

<template>
  <div class="tester-page">
    <div class="test-key-banner"><span>{{ selectedName ? `ทดสอบ key: ${selectedName}` : 'วาง key ที่ต้องการทดสอบ' }}</span><a class="button secondary" href="#/webhooks">Webhook Managment</a></div>
    <div class="info-note tester-intro"><span class="info-symbol">i</span><p>เลือก method ของคำขอที่ส่งเข้า <code>/webhook</code> ส่วน URL และ method ที่ส่งต่อไปปลายทางใช้ config ของ token คำขอทดสอบจะส่งต่อจริงเมื่อ rules ตรง</p></div>
    <div class="console-grid">
      <section class="panel request-panel">
        <div class="panel-title"><h2>สร้างคำขอทดสอบ</h2><span class="muted-label">REQUEST</span></div>
        <form @submit.prevent="sendWebhook">
          <label class="input-label" for="test-token">Webhook token</label>
          <input id="test-token" v-model="token" type="text" required autocomplete="off" :disabled="sending" placeholder="วาง key ที่สร้างไว้" />
          <p class="input-help">ส่งเป็น query parameter token ทั้ง GET และ POST ค่านี้ไม่ถูกบันทึกใน browser storage</p>
          <label class="input-label" for="session-mode">Session (ไม่บังคับ)</label>
          <select class="tester-select" id="session-mode" v-model="sessionMode" :disabled="sending || sessionBusy"><option value="none">ไม่ใช้ session</option><option value="existing">ใช้ UUID เดิม</option><option value="create">ลงทะเบียน session ใหม่</option></select>
          <template v-if="sessionMode === 'create'">
<p v-if="metadataTemplateName" class="input-help">ตัวอย่างจากแม่แบบของ Webhook: {{ metadataTemplateName }} (แก้ค่าจริงด้านล่างได้)</p>
            <JsonTemplateEditor v-model="sessionMetadata" metadata-only :disabled="sending || sessionBusy" />
            <button class="button secondary" type="button" :disabled="sending || sessionBusy || !token || metadataInvalid" @click="createSession">{{ sessionBusy ? 'กำลังลงทะเบียน…' : sessionID ? 'สร้าง session ใหม่จาก JSON นี้' : 'ลงทะเบียน session' }}</button>
            <p class="input-help">ลงทะเบียนแล้วใช้ UUID เดิมซ้ำจนกดสร้างใหม่ หาก token ยังไม่บันทึก ให้เปิดทดสอบรับค่าก่อน</p>
          </template>
          <label v-if="sessionMode !== 'none'" class="input-label">Session UUID<input v-model="sessionID" :readonly="sessionMode === 'create'" :disabled="sending || sessionBusy" autocomplete="off" placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx" /></label>
          <label class="input-label" for="test-method">HTTP method ขาเข้า</label>
          <div class="endpoint-input"><select id="test-method" v-model="method" :disabled="sending"><option>GET</option><option>POST</option></select><code>/webhook</code></div>

          <div class="input-heading"><label class="input-label" :for="queryMode === 'raw' ? 'test-query-raw' : undefined">Query parameters</label><div class="query-mode"><button type="button" :class="{ selected: queryMode === 'rows' }" :disabled="sending" @click="changeQueryMode('rows')">Key / Value</button><button type="button" :class="{ selected: queryMode === 'raw' }" :disabled="sending" @click="changeQueryMode('raw')">Query string</button></div></div>
          <template v-if="queryMode === 'rows'">
            <div v-for="(row, index) in queryRows" :key="row.id" class="query-editor-row">
              <input v-model="row.enabled" type="checkbox" :disabled="sending" :aria-label="`ใช้ parameter แถว ${index + 1}`" />
              <input v-model="row.name" :disabled="sending" :aria-label="`ชื่อ parameter แถว ${index + 1}`" placeholder="key" />
              <input v-model="row.value" :disabled="sending" :aria-label="`ค่า parameter แถว ${index + 1}`" placeholder="value" />
              <button type="button" class="button secondary" :disabled="sending" :aria-label="`ลบ parameter แถว ${index + 1}`" @click="queryRows.splice(index, 1)">ลบ</button>
            </div>
            <button type="button" class="button secondary add-query" :disabled="sending" @click="queryRows.push({ id: nextRowId++, enabled: true, name: '', value: '' })">เพิ่ม parameter</button>
          </template>
          <textarea v-else id="test-query-raw" v-model="rawQuery" class="query-raw" :disabled="sending" spellcheck="false" placeholder="event=alert&amp;severity=critical&amp;tag=a&amp;tag=b"></textarea>
          <p class="input-help">รองรับ key ซ้ำและ URL encoding ใส่ token ในช่องแยกด้านบน {{ method === 'POST' ? 'query อื่นของ POST จะไม่ถูกนำไปรวมกับ body' : 'query ที่เหลือจะเป็น payload JSON ของ GET' }}</p>

          <template v-if="method === 'POST'">
            <div class="input-heading"><label class="input-label" for="test-body-mode">Request body</label></div>
            <select id="test-body-mode" v-model="bodyMode" class="tester-select" :disabled="sending"><option value="json">JSON</option><option value="raw">Raw / Text</option><option value="none">ไม่มี body</option></select>
            <label v-if="bodyMode === 'raw'" class="input-label content-type-label" for="test-content-type">Content-Type<input id="test-content-type" v-model="contentType" :disabled="sending" placeholder="text/plain หรือ application/xml" /></label>
            <textarea v-if="bodyMode !== 'none'" id="test-body" v-model="body" :disabled="sending" spellcheck="false" aria-label="Request body" aria-describedby="test-body-help"></textarea>
            <p id="test-body-help" class="input-help">{{ bodyMode === 'json' ? 'ตรวจรูปแบบ JSON ก่อนส่ง' : bodyMode === 'none' ? 'ส่ง POST โดยไม่มี body' : 'ส่งข้อความเดิมตาม Content-Type ที่กำหนด' }} · ขนาดสูงสุด 1 MiB</p>
          </template>
          <p v-else class="input-help get-body-note">GET ไม่ส่ง HTTP body ให้เพิ่ม payload ใน query parameters</p>

          <div class="request-destination"><span>REQUEST URL</span><code>{{ preview }}</code></div>
          <button class="button primary send-button" type="submit" :disabled="sending || sessionBusy">{{ sending ? 'กำลังส่ง…' : 'ส่งคำขอทดสอบ' }}</button>
        </form>
      </section>

      <section class="panel response-panel" aria-live="polite" :aria-busy="sending">
        <div class="panel-title"><h2>ผลการตอบกลับ</h2><span class="muted-label">RESPONSE</span></div>
        <div v-if="requestError" class="request-error" role="alert"><strong>ส่งคำขอไม่สำเร็จ</strong><p>{{ requestError }}</p></div>
        <template v-else-if="result"><div class="result-meta"><span class="status-badge" :class="{ failure: !result.ok }">HTTP {{ result.status }}</span><span>{{ result.duration }} ms</span></div><p class="response-content-type">{{ result.contentType }}</p><pre class="response-code">{{ result.body || '(empty response)' }}</pre></template>
        <div v-else class="empty-response"><div class="empty-icon"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.4" aria-hidden="true"><path d="M7 3H4v18h3m10-18h3v18h-3M10 9l-2 3 2 3m4-6 2 3-2 3"/></svg></div><h3>{{ sending ? 'กำลังรอการตอบกลับ' : 'พร้อมรับการตอบกลับ' }}</h3><p>เลือก method ใส่ query parameters หรือ body<br />แล้วส่งคำขอเพื่อดูผลลัพธ์ที่นี่</p></div>
      </section>
    </div>
  </div>
</template>
