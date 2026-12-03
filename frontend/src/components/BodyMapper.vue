<script setup>
import { apiFetch as fetch } from '../lib/api.js'
import { parseTemplate } from '../lib/jsonTemplate.js'
import { apiJSON } from '../lib/api.js'
import { parseMetadata } from '../lib/session.js'
import { onUnmounted, ref, watch, defineAsyncComponent } from 'vue'


const JsonTemplateEditor = defineAsyncComponent(() => import('./JsonTemplateEditor.vue'))
const props = defineProps({ apiBase: String, token: String, endpointId: String, template: String, mode: String, destinationUrl: String, destinationMethod: String, conditions: Array, refreshSignal: Number, active: Boolean })
const emit = defineEmits(['update:template', 'update:mode', 'send-test'])
const incomingMethod = ref('POST')
const captureError = ref('')

const sampleBody = ref('')
const sampleSession = ref(''), metadataText = ref(''), metadataSource = ref('received'), sessionTemplates = ref([])
function selectMetadata() {
 if (metadataSource.value === 'received') metadataText.value = receivedMetadata
 else { const item=sessionTemplates.value.find(t=>t.id===metadataSource.value); metadataText.value=item ? JSON.stringify(item.metadatas,null,2) : '' }
}
let receivedMetadata = ''
let templateGeneration = 0
async function loadTemplates() {
 const generation=++templateGeneration
 if(!props.token) return
 try { const items=await apiJSON(props.apiBase,'/session-templates?token='+encodeURIComponent(props.token)); if(generation===templateGeneration) sessionTemplates.value=items } catch { /* Unsaved tokens have no templates until capture starts. */ }
}
const sampleType = ref('application/json')
const receivedAt = ref('')
const sampleMethod = ref('')
const notice = ref('')
const error = ref('')


const preview = ref(null)
const previewing = ref(false)
const waiting = ref(false)
let timer = null
let loading = false
let captureToken = ''

function stopWaiting(remove = true) {
  const token = captureToken
  clearInterval(timer); timer = null; waiting.value = false; captureToken = ''
  if (remove && token) fetch(`${props.apiBase}/api/v1/webhook-capture?token=${encodeURIComponent(token)}`, { method: 'DELETE' }).catch(() => {})
}
function applySample(sample) {
  let formatted = sample.body
  try { formatted = JSON.stringify(JSON.parse(sample.body), null, 2) } catch { /* Display non-JSON input as text. */ }
  sampleSession.value = sample.session || ''; receivedMetadata = sample.metadatas ? JSON.stringify(sample.metadatas,null,2) : ''
  metadataSource.value='received'; metadataText.value=receivedMetadata
  sampleBody.value = formatted; sampleType.value = sample.content_type || 'application/octet-stream'
  receivedAt.value = sample.received_at; sampleMethod.value = sample.method
  if (['GET', 'POST'].includes(sample.method)) incomingMethod.value = sample.method
  notice.value = 'ได้รับข้อมูลแล้ว ใช้ JSON ด้านล่างเพื่อ map ขาออกได้เลย'; captureError.value = ''
}
async function loadSample(quiet = false) {
  if (!props.endpointId || loading) return
  const id = props.endpointId
  loading = true
  try {
    const response = await fetch(`${props.apiBase}/api/v1/webhook-endpoints/${id}/sample`, { cache: 'no-store', signal: AbortSignal.timeout(5000) })
    if (id !== props.endpointId || waiting.value) return
    if (response.status === 404) { if (!quiet) notice.value = 'ยังไม่มี body ที่รับเข้ามา ยิงเข้า URL ของ key นี้ หรือวางตัวอย่างเองด้านล่างได้'; return }
    const sample = await response.json()
    if (!response.ok) throw new Error(sample.error || 'โหลดตัวอย่างไม่สำเร็จ')
    if (sample.received_at !== receivedAt.value) {
      applySample(sample)
    }
  } catch (cause) { if (!quiet) captureError.value = cause.message } finally { loading = false }
}
async function pollCapture() {
  const token = captureToken
  if (!token || loading) return
  loading = true
  try {
    const response = await fetch(`${props.apiBase}/api/v1/webhook-capture?token=${encodeURIComponent(token)}`, { cache: 'no-store', signal: AbortSignal.timeout(5000) })
    if (token !== captureToken) return
    if (response.status === 404) { stopWaiting(false); notice.value = 'หมดเวลารอ กดทดสอบรับค่าเพื่อเริ่มใหม่ได้'; return }
    const state = await response.json()
    if (!response.ok) throw new Error(state.error || 'รับตัวอย่างไม่สำเร็จ')
    if (state.sample) { applySample(state.sample); stopWaiting(false) }
  } catch (cause) { captureError.value = cause.message } finally { loading = false }
}
async function waitForSample() {
  if (waiting.value) { stopWaiting(); return }
  const token = props.token
  if (!token) { captureError.value = 'ไม่มี token'; return }
  sampleBody.value = ''; receivedAt.value = ''; preview.value = null; sampleSession.value=''; metadataText.value=''; receivedMetadata=''; metadataSource.value='received'
  waiting.value = true; captureToken = token; captureError.value = ''
  notice.value = `กำลังรอ ${incomingMethod.value} เข้า URL ของ token นี้ คำขอถัดไปจะใช้เป็นตัวอย่างและไม่ส่งปลายทาง`
  try {
    const response = await fetch(`${props.apiBase}/api/v1/webhook-capture?token=${encodeURIComponent(token)}&method=${incomingMethod.value}`, { method: 'POST', signal: AbortSignal.timeout(5000) })
    const state = await response.json()
    if (!response.ok) throw new Error(state.error || 'เริ่มรอรับค่าไม่สำเร็จ')
    if (captureToken !== token) return
    loadTemplates()
    timer = setInterval(pollCapture, 1000)
    pollCapture()
  } catch (cause) { stopWaiting(false); captureError.value = cause.message }
}
async function previewBody() {
  previewing.value = true; error.value = ''; preview.value = null
  try {
    const response = await fetch(`${props.apiBase}/api/v1/webhook-preview`, {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, signal: AbortSignal.timeout(8000),
      body: JSON.stringify({ body_mode: props.mode, body_template: props.mode === 'template' ? parseTemplate(props.template) : null, body_template_source: props.mode === 'template' ? props.template : '', conditions: props.conditions, destination_method: props.destinationMethod, destination_url: props.destinationUrl, metadatas: metadataText.value ? parseMetadata(metadataText.value) : {}, sample_body: sampleBody.value, content_type: sampleType.value }),
    })
    const result = await response.json()
    if (!response.ok) throw new Error(result.error || 'สร้างตัวอย่างไม่สำเร็จ')
    try { result.body = JSON.stringify(JSON.parse(result.body), null, 2) } catch { /* Show raw body unchanged. */ }
    preview.value = result
  } catch (cause) { error.value = cause instanceof SyntaxError ? 'JSON ขาออกไม่ถูกต้อง กรุณาตรวจเครื่องหมายคำพูดและ comma' : cause.message } finally { previewing.value = false }
}
watch(() => props.token, () => { stopWaiting(); sampleBody.value = ''; receivedAt.value = ''; preview.value = null; error.value = ''; captureError.value = ''; notice.value = ''; incomingMethod.value = 'POST'; sampleSession.value=''; metadataText.value=''; receivedMetadata=''; metadataSource.value='received'; sessionTemplates.value=[]; loadSample(); loadTemplates() }, { immediate: true })
watch(() => props.endpointId, () => { stopWaiting(); loadSample() })
watch(() => props.refreshSignal, () => waiting.value ? pollCapture() : loadSample())
watch([metadataText, sampleBody, () => props.template, () => props.mode, () => props.destinationMethod, () => props.destinationUrl, () => props.conditions], () => { preview.value = null })
onUnmounted(stopWaiting)
defineExpose({ waitForSample, waiting })
</script>

<template>
  <div class="body-mapper workflow-mapper">
    <section class="workflow-step receive-step">
      <div class="workflow-heading"><span class="workflow-number">3</span><div><h3>ทดสอบรับค่า</h3><p>เลือก method ขาเข้า กดรอรับ แล้วส่งข้อมูลเข้า URL ของ token เพื่อดู JSON ที่ได้รับ</p></div></div>
      <div class="receive-controls"><label class="input-label" for="incoming-method">Method ขาเข้า<select id="incoming-method" v-model="incomingMethod" class="tester-select" :disabled="waiting"><option>GET</option><option>POST</option></select></label><button class="button primary" type="button" @click="waitForSample">{{ waiting ? 'หยุดรอรับค่า' : 'ทดสอบรับค่า' }}</button><button class="button secondary" type="button" @click="emit('send-test', incomingMethod)">เปิดหน้ายิงทดสอบ</button><button v-if="endpointId" class="button secondary" type="button" :disabled="waiting" @click="loadSample()">โหลดข้อมูลล่าสุด</button></div>
      <div v-if="notice" class="receive-status" :class="{ listening: waiting }" role="status">{{ notice }}</div><p v-if="captureError" class="config-error" role="alert">{{ captureError }}</p>
      <label class="input-label" for="sample-input">JSON ขาเข้าที่ได้รับ<textarea id="sample-input" v-model="sampleBody" spellcheck="false" placeholder='ข้อมูลที่ยิงเข้ามาจะแสดงที่นี่ เช่น {"event":"alert","data":[{"Incident ID":"123"}]}'></textarea></label>
      <p v-if="receivedAt" class="input-help">รับด้วย {{ sampleMethod }} · {{ sampleType }} · {{ new Date(receivedAt).toLocaleString() }}</p><p v-else class="input-help">ทดสอบรับค่าหรือวาง JSON ตัวอย่างเองก็ได้ หากยังไม่มีข้อมูลสามารถตั้งค่าปลายทางแล้วบันทึกก่อนได้</p>
    </section>
    <section class="workflow-step session-metadata-step">
      <h3>Session metadata</h3>
      <p v-if="sampleSession" class="input-help">Session UUID: <code>{{ sampleSession }}</code></p>
      <label class="input-label">แหล่ง metadata สำหรับตัวแปรและ Preview<select class="tester-select" v-model="metadataSource" @change="selectMetadata"><option value="received">ข้อมูลที่รับจริง {{ sampleSession ? '(มี session)' : '(ไม่มี session)' }}</option><option v-for="item in sessionTemplates" :key="item.id" :value="item.id">แม่แบบ: {{ item.name }}</option><option value="custom">JSON ตัวอย่างที่กำหนดเอง</option></select></label>
      <JsonTemplateEditor v-if="metadataText || metadataSource === 'custom'" v-model="metadataText" metadata-only :disabled="metadataSource !== 'custom'" />
      <p class="input-help">{{ metadataSource === 'received' ? 'แสดง metadata snapshot คู่กับ Body ที่รับมา' : 'ใช้ตัวอย่างนี้ช่วยเขียน JSON และ Preview เท่านั้น ไม่เติม metadata ให้คำขอจริง' }}</p>
    </section>
    <slot :sample-body="sampleBody" :metadatas="metadataText" />
    <section v-if="mode === 'template' || sampleBody" class="mapping-tools">
      <button type="button" class="button secondary preview-button" :disabled="previewing || (!sampleBody && !metadataText)" @click="previewBody">{{ previewing ? 'กำลังตรวจสอบ…' : 'ดูตัวอย่าง JSON ขาออก (ไม่ส่งจริง)' }}</button><p v-if="error" class="config-error" role="alert">{{ error }}</p>
      <div v-if="preview" class="mapped-preview"><strong>{{ preview.status === 'skipped' ? 'เงื่อนไขไม่ตรง — ไม่ส่งต่อ' : 'JSON ขาออกที่จะส่ง' }}</strong><code>{{ preview.method }} {{ preview.url || '(ยังไม่กำหนด URL)' }}</code><pre class="response-code">{{ preview.body || '(ไม่มี HTTP body)' }}</pre></div>
    </section>
  </div>
</template>
