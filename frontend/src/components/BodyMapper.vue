<script setup>
import { apiFetch as fetch } from '../lib/api.js'
import { parseTemplate } from '../lib/jsonTemplate.js'
import { parseMetadata } from '../lib/session.js'
import { computed, onUnmounted, ref, watch } from 'vue'


const props = defineProps({ apiBase: String, token: String, endpointId: String, template: String, mode: String, destinationUrl: String, destinationMethod: String, conditions: Array, rules: Object, refreshSignal: Number, active: Boolean })
const emit = defineEmits(['update:template', 'update:mode', 'send-test'])
const incomingMethod = ref('POST')
const captureError = ref('')

const sampleBody = ref('')
const sampleSession = ref(''), metadataText = ref(''), receivedMetadata = ref('')
const applyRuleResult = ref(false), ruleResult = ref(null)
function setApplyRuleResult(value) { applyRuleResult.value = value }
function setRuleResult(value) { ruleResult.value = value }
const mappingBody = computed(() => applyRuleResult.value && ruleResult.value ? ruleResult.value.body : sampleBody.value)
const mappingMetadatas = computed(() => applyRuleResult.value && ruleResult.value ? JSON.stringify(ruleResult.value.metadatas ?? {}, null, 2) : metadataText.value)
let attachmentControlled = false
function setMetadatas(value) { attachmentControlled = true; metadataText.value = value }
const sampleType = ref('application/json')
const receivedAt = ref('')
const sampleMethod = ref('')
const notice = ref('')
const error = ref('')


const preview = ref(null)
const previewing = ref(false)
let previewGeneration = 0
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
  sampleSession.value = sample.session || ''; receivedMetadata.value = sample.metadatas ? JSON.stringify(sample.metadatas,null,2) : ''
  if (!attachmentControlled) metadataText.value=receivedMetadata.value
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
  sampleBody.value = ''; receivedAt.value = ''; preview.value = null; sampleSession.value=''; if (!attachmentControlled) metadataText.value=''; receivedMetadata.value=''
  waiting.value = true; captureToken = token; captureError.value = ''
  notice.value = `กำลังรอ ${incomingMethod.value} เข้า URL ของ token นี้ คำขอถัดไปจะใช้เป็นตัวอย่างและไม่ส่งปลายทาง`
  try {
    const response = await fetch(`${props.apiBase}/api/v1/webhook-capture?token=${encodeURIComponent(token)}&method=${incomingMethod.value}`, { method: 'POST', signal: AbortSignal.timeout(5000) })
    const state = await response.json()
    if (!response.ok) throw new Error(state.error || 'เริ่มรอรับค่าไม่สำเร็จ')
    if (captureToken !== token) return
    timer = setInterval(pollCapture, 1000)
    pollCapture()
  } catch (cause) { stopWaiting(false); captureError.value = cause.message }
}
async function previewBody() {
  const generation = ++previewGeneration
  previewing.value = true; error.value = ''; preview.value = null
  try {
    const response = await fetch(`${props.apiBase}/api/v1/webhook-preview`, {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, signal: AbortSignal.timeout(8000),
      body: JSON.stringify({ body_mode: props.mode, body_template: props.mode === 'template' ? parseTemplate(props.template) : null, body_template_source: props.mode === 'template' ? props.template : '', conditions: props.rules ? [] : props.conditions, rules: props.rules, apply_rule_result: applyRuleResult.value, destination_method: props.destinationMethod, destination_url: props.destinationUrl, metadatas: metadataText.value ? parseMetadata(metadataText.value) : {}, sample_body: sampleBody.value, content_type: sampleType.value }),
    })
    const result = await response.json()
    if (generation !== previewGeneration) return
    if (!response.ok) throw new Error(result.error || 'สร้างตัวอย่างไม่สำเร็จ')
    try { result.body = JSON.stringify(JSON.parse(result.body), null, 2) } catch { /* Show raw body unchanged. */ }
    preview.value = result
  } catch (cause) { if (generation !== previewGeneration) return; error.value = cause instanceof SyntaxError ? 'JSON ขาออกไม่ถูกต้อง กรุณาตรวจเครื่องหมายคำพูดและ comma' : cause.message } finally { if (generation === previewGeneration) previewing.value = false }
}
watch(() => props.token, () => { stopWaiting(); applyRuleResult.value = false; ruleResult.value = null; sampleBody.value = ''; receivedAt.value = ''; preview.value = null; error.value = ''; captureError.value = ''; notice.value = ''; incomingMethod.value = 'POST'; sampleSession.value=''; metadataText.value=''; receivedMetadata.value=''; loadSample() }, { immediate: true })
watch(() => props.endpointId, () => { stopWaiting(); loadSample() })
watch(() => props.refreshSignal, () => waiting.value ? pollCapture() : loadSample())
watch([metadataText, sampleBody, () => props.template, () => props.mode, () => props.destinationMethod, () => props.destinationUrl, () => props.conditions, () => props.rules, applyRuleResult], () => { ++previewGeneration; previewing.value = false; preview.value = null }, { deep: true })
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
    <slot :sample-body="sampleBody" :metadatas="metadataText" :set-metadatas="setMetadatas" :received-metadatas="receivedMetadata" :sample-session="sampleSession" :mapping-body="mappingBody" :mapping-metadatas="mappingMetadatas" :apply-rule-result="applyRuleResult" :set-apply-rule-result="setApplyRuleResult" :set-rule-result="setRuleResult" />
    <section v-if="mode === 'template' || sampleBody" class="mapping-tools">
      <button type="button" class="button secondary preview-button" :disabled="previewing || (!sampleBody && !metadataText)" @click="previewBody">{{ previewing ? 'กำลังตรวจสอบ…' : 'ดูตัวอย่าง JSON ขาออก (ไม่ส่งจริง)' }}</button><p v-if="error" class="config-error" role="alert">{{ error }}</p>
      <p v-if="preview?.rule_result && preview.rule_result.status !== 'pass'" class="input-help">Rule: {{ preview.rule_result.status }} · {{ preview.mapping_source === 'original' ? 'ตัวอย่างใช้ข้อมูลก่อน Rule สำหรับ map ค่า การยิงจริงยังใช้ Rule เสมอ' : 'ตัวอย่างใช้ผล Rule' }}</p><div v-if="preview" class="mapped-preview"><strong>{{ preview.status === 'skipped' ? 'เงื่อนไขไม่ตรง — ไม่ส่งต่อ' : 'JSON ขาออกที่จะส่ง' }}</strong><code>{{ preview.method }} {{ preview.url || '(ยังไม่กำหนด URL)' }}</code><pre class="response-code">{{ preview.body || '(ไม่มี HTTP body)' }}</pre></div>
    </section>
  </div>
</template>
