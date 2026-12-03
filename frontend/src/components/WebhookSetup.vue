<script setup>
import { apiFetch as fetch } from '../lib/api.js'
import { can, apiJSON } from '../lib/api.js'
import { computed, defineAsyncComponent, onMounted, ref, watch } from 'vue'
import BodyMapper from './BodyMapper.vue'
const JsonTemplateEditor = defineAsyncComponent(() => import('./JsonTemplateEditor.vue'))
import { generateRouteToken } from '../lib/routeToken.js'
import { parseTemplate } from '../lib/jsonTemplate.js'

const props = defineProps({ apiBase: String, prefixDomain: String, refreshSignal: Number, active: Boolean, view: { type: String, default: 'create' }, userRole: { type: String, default: 'visitor' } })
const canWrite = computed(() => can(props.userRole, 'write'))
const canTest = computed(() => can(props.userRole, 'test'))
const canDelete = computed(() => can(props.userRole, 'delete'))
const detailsItem = ref(null), detailsSample = ref(null), detailsNotice = ref('')
async function details(item) {
  detailsItem.value = item; detailsSample.value = null; detailsNotice.value = ''
  try { const sample = await request(`/${item.id}/sample`); if (detailsItem.value?.id === item.id) detailsSample.value = sample }
  catch (cause) { if (detailsItem.value?.id === item.id) detailsNotice.value = cause.message }
}
const emit = defineEmits(['test-key', 'edit-key', 'create-key'])
const endpoints = ref([])
const metadataTemplates = ref([]), metadataTemplateId = ref('')
const selectedMetadataTemplate = computed(() => metadataTemplates.value.find(item => item.id === metadataTemplateId.value) || null)
async function loadMetadataTemplates() { try { metadataTemplates.value = await apiJSON(props.apiBase, '/session-templates') } catch (cause) { error.value = cause.message } }
const editId = ref(null)
const name = ref('')
const description = ref('')
const routeKey = ref('')
const destinationUrl = ref('')
const destinationMethod = ref('POST')
const bodyMode = ref('original')
const bodyTemplate = ref('{\n  "message": "{{body.event}}",\n  "data": "{{body}}"\n}')
const conditions = ref([])
const busy = ref(false)
const error = ref('')
const notice = ref('')
const deleteId = ref(null)
const conditionValues = computed(() => conditions.value.map(item => {
  let value = item.value
  try { value = JSON.parse(value) } catch { /* Plain text is compared as a string. */ }
  return { field: item.field, equals: value }
}))
const receiveUrl = computed(() => `${(props.prefixDomain || props.apiBase).replace(/\/+$/, '')}/webhook?token=${encodeURIComponent(routeKey.value)}`)

async function request(path = '', options = {}) {
  const response = await fetch(`${props.apiBase}/api/v1/webhook-endpoints${path}`, { ...options, cache: 'no-store', signal: AbortSignal.timeout(8000) })
  if (response.status === 204) return null
  const data = await response.json()
  if (!response.ok) throw new Error(data.error || 'บันทึกไม่สำเร็จ')
  return data
}
async function loadKeys() {
  try {
    endpoints.value = await request()
    if (editId.value && !routeKey.value) routeKey.value = endpoints.value.find(item => item.id === editId.value)?.token || ''
  } catch (cause) { error.value = cause.message }
}
function reset() {
  editId.value = null; metadataTemplateId.value = ''; name.value = ''; description.value = ''; routeKey.value = ''; destinationUrl.value = ''
  destinationMethod.value = 'POST'; bodyMode.value = 'original'; conditions.value = []
  bodyTemplate.value = '{\n  "message": "{{body.event}}",\n  "data": "{{body}}"\n}'
  error.value = ''; notice.value = ''
}
function select(item) {
  editId.value = item.id; metadataTemplateId.value = item.metadata_template_id || ''; name.value = item.name; description.value = item.description || ''; routeKey.value = item.token || ''
  destinationUrl.value = item.destination_url; destinationMethod.value = item.destination_method || 'POST'
  bodyMode.value = item.body_mode || 'original'; bodyTemplate.value = item.body_template_source || JSON.stringify(item.body_template ?? { message: '{{body.event}}', data: '{{body}}' }, null, 2)
  conditions.value = (item.conditions || []).map(condition => ({ field: condition.field, value: JSON.stringify(condition.equals) }))
  error.value = ''; notice.value = ''
  emit('edit-key')
}
async function save() {
  if (busy.value || !canWrite.value) return
  busy.value = true; error.value = ''; notice.value = ''
  try {
    const input = { metadata_template_id: metadataTemplateId.value, name: name.value, description: description.value, destination_url: destinationUrl.value, destination_method: destinationMethod.value, token:routeKey.value, body_mode: bodyMode.value, body_template: bodyMode.value === 'template' ? parseTemplate(bodyTemplate.value) : null, body_template_source: bodyMode.value === 'template' ? bodyTemplate.value : '', conditions: conditionValues.value }
    const item = await request(editId.value ? `/${editId.value}` : '', { method: editId.value ? 'PATCH' : 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(input) })
    select(item)
    notice.value = 'บันทึกแล้ว'
    await loadKeys()
  } catch (cause) { error.value = cause instanceof SyntaxError ? 'JSON template ไม่ถูกต้อง ตรวจ double quotes และ comma ก่อนบันทึก' : cause.message } finally { busy.value = false }
}
async function copy(value) {
  try { await navigator.clipboard.writeText(value); notice.value = 'คัดลอกแล้ว' } catch { error.value = 'เลือกข้อความแล้วคัดลอกด้วยตนเองได้เลย' }
}
function createToken() { routeKey.value = generateRouteToken() }
function testKey(item) { emit('test-key', { id: item.id, name: item.name, token: item.token || '' }) }
async function remove(item) {
  if (!canDelete.value || busy.value) return
  if (deleteId.value !== item.id) { deleteId.value = item.id; return }
  busy.value = true
  try { await request(`/${item.id}`, { method: 'DELETE' }); if (editId.value === item.id) reset(); deleteId.value = null; await loadKeys() }
  catch (cause) { error.value = cause.message } finally { busy.value = false }
}
watch(() => props.refreshSignal, loadKeys)
watch(() => props.active, active => { if (active) loadMetadataTemplates() })
watch(() => props.view, view => { if (view === 'management') { deleteId.value = null; loadKeys() } })
onMounted(() => { loadKeys(); loadMetadataTemplates() })
defineExpose({ reset })
</script>

<template>
  <div class="settings-workspace">
  <section v-show="view === 'create' && canWrite" class="panel configuration-panel">
    <div class="panel-title"><h2>{{ editId ? `แก้ไข ${name}` : 'สร้าง Webhook' }}<span v-if="editId" class="edit-mode-label">กำลังแก้ไข</span></h2><div class="configuration-actions"><button v-if="routeKey" type="button" class="button secondary" :disabled="busy" @click="reset">สร้างรายการใหม่</button><a class="button secondary" href="#/webhooks">กลับรายการ</a></div></div>
    <div class="configuration-body workflow-body">
      <p v-if="error" class="config-error" role="alert">{{ error }}</p><p v-if="notice" class="config-notice" role="status">{{ notice }}</p>
      <form id="route-config-form" @submit.prevent="save">
        <section class="workflow-step token-step">
          <div class="workflow-heading"><span class="workflow-number">1</span><div><h3>สร้าง Token</h3><p>Token นี้ใช้ระบุ webhook ที่จะรับข้อมูล</p></div></div>
          <button v-if="!routeKey" type="button" class="button primary" @click="createToken">สร้าง Token</button>
          <div v-else class="key-display"><label class="input-label" for="saved-route-key">Token<input id="saved-route-key" :value="routeKey" readonly autocomplete="off" /></label><code>{{ receiveUrl }}</code><div class="configuration-actions"><button type="button" class="button secondary" @click="copy(routeKey)">คัดลอก token</button><button type="button" class="button secondary" @click="copy(receiveUrl)">คัดลอก URL รับเข้า</button></div></div>
        </section>
        <template v-if="routeKey">
          <section class="workflow-step">
            <div class="workflow-heading"><span class="workflow-number">2</span><div><h3>ตั้งชื่อ</h3><p>ตั้งชื่อให้จำได้ว่า webhook นี้รับข้อมูลอะไร</p></div></div>
            <div class="configuration-form"><label class="input-label">ชื่อ<input v-model="name" required maxlength="120" :disabled="busy" placeholder="เช่น Customer email" /></label><label class="input-label">คำอธิบาย<input v-model="description" maxlength="2000" :disabled="busy" placeholder="รายละเอียดเพิ่มเติม" /></label></div>
          </section>
          <section class="workflow-step">
            <h3>แม่แบบ Metadata ของ Webhook นี้</h3>
            <label class="input-label">Metadata<select class="tester-select" v-model="metadataTemplateId" :disabled="busy"><option value="">ไม่ใช้แม่แบบ metadata</option><option v-for="item in metadataTemplates" :key="item.id" :value="item.id">{{ item.name }}</option><option v-if="metadataTemplateId && !selectedMetadataTemplate" :value="metadataTemplateId" disabled>แม่แบบเดิมถูกลบแล้ว กรุณาเลือกใหม่</option></select></label>
            <p class="input-help">แม่แบบนี้ใช้แสดงตัวแปรและ Preview และเป็นตัวอย่างใน Tester ส่วน session จริงลงทะเบียนกับ token ของ Webhook นี้เสมอ</p>
          </section>
          <BodyMapper :metadata-template="selectedMetadataTemplate" v-slot="{ sampleBody, metadatas }" :token="routeKey" :endpoint-id="editId" :api-base="apiBase" v-model:template="bodyTemplate" v-model:mode="bodyMode" :destination-url="destinationUrl" :destination-method="destinationMethod" :conditions="conditionValues" :refresh-signal="refreshSignal" :active="active" @send-test="method => emit('test-key', { id: editId, name, token: routeKey, method, metadata_template_id: metadataTemplateId })">
            <section class="workflow-step destination-step">
              <div class="workflow-heading"><span class="workflow-number">4</span><div><h3>ตั้งค่าขาออก</h3><p>กำหนดว่าจะส่งไปที่ไหน ใช้ method อะไร และส่ง body แบบใด</p></div></div>
              <div class="configuration-form">
                <label class="input-label">Destination URL<input v-model="destinationUrl" type="url" required :disabled="busy" placeholder="https://example.com/events" /></label>
                <label class="input-label">Method ขาออก<select v-model="destinationMethod" :disabled="busy"><option>GET</option><option>POST</option><option>PUT</option><option>PATCH</option><option>DELETE</option></select></label>
                <label class="input-label configuration-wide">Body ขาออก<select v-model="bodyMode" :disabled="busy"><option value="original">ส่ง body ที่ได้รับตามเดิม</option><option value="template">กำหนด JSON ขาออก / Map fields</option></select></label>
                <JsonTemplateEditor v-if="bodyMode === 'template'" v-model="bodyTemplate" :sample="sampleBody" :metadatas="metadatas" :sources="endpoints" :context-key="editId" :disabled="busy" class="configuration-wide" />
                <div class="configuration-wide"><div class="rule-heading"><span class="input-label">เงื่อนไขก่อนส่งต่อ (เว้นว่าง = ส่งทั้งหมด)</span><button type="button" class="button secondary" :disabled="busy || conditions.length >= 20" @click="conditions.push({ field: '', value: '' })">เพิ่มเงื่อนไข</button></div><div v-for="(condition,index) in conditions" :key="index" class="rule-row"><input v-model="condition.field" required aria-label="Field เงื่อนไข" placeholder="severity" /><span>เท่ากับ</span><input v-model="condition.value" aria-label="ค่าเงื่อนไข" placeholder="critical" /><button type="button" class="button secondary" @click="conditions.splice(index,1)">ลบ</button></div></div>
              </div>
            </section>
          </BodyMapper>
          <section class="workflow-step workflow-save"><div class="workflow-heading"><span class="workflow-number">5</span><div><h3>บันทึก</h3><p>บันทึกชื่อ ปลายทาง และการ map โดยใช้ token ที่สร้างไว้</p></div></div><button type="submit" class="button primary" :disabled="busy">{{ busy ? 'กำลังบันทึก…' : 'บันทึก' }}</button></section>
        </template>
      </form>
    </div>
  </section>
  <section v-show="view === 'management'" class="panel webhook-management">
    <div class="panel-title"><h2>Webhook ทั้งหมด <span class="management-count">{{ endpoints.length }}</span></h2><div class="configuration-actions"><button type="button" class="button secondary" :disabled="busy" @click="loadKeys">รีเฟรชรายการ</button><button v-if="canWrite" type="button" class="button primary" :disabled="busy" @click="reset(); emit('create-key')">สร้าง Webhook</button></div></div>
    <div v-if="error || notice" class="management-feedback"><p v-if="error" class="config-error" role="alert">{{ error }}</p><p v-if="notice" class="config-notice" role="status">{{ notice }}</p></div>
    <div class="webhook-table-scroll">
      <table class="webhook-table">
        <thead><tr><th scope="col">ชื่อ / คำอธิบาย</th><th scope="col">Token</th><th scope="col">ปลายทาง</th><th scope="col">จัดการ</th></tr></thead>
        <tbody>
          <tr v-if="!endpoints.length"><td colspan="4" class="management-empty">ยังไม่มี Webhook กดสร้าง Webhook เพื่อเริ่มต้น</td></tr>
          <tr v-for="item in endpoints" :key="item.id">
            <td><strong>{{ item.name }}</strong><p v-if="item.description" class="endpoint-description">{{ item.description }}</p></td>
            <td><code class="table-token">{{ item.token }}</code><button type="button" class="button secondary table-copy" :disabled="!item.token" @click="copy(item.token)">คัดลอก token</button></td>
            <td><span class="method-badge">{{ item.destination_method }}</span><code class="table-destination">{{ item.destination_url }}</code></td>
            <td><div class="table-actions"><button type="button" class="button secondary" @click="details(item)">ดู</button><button v-if="canTest" type="button" class="button secondary" @click="testKey(item)">ยิงทดสอบ</button><button v-if="canWrite" type="button" class="button secondary" @click="select(item)">แก้ไข</button><button v-if="canDelete" type="button" class="button table-delete" :class="deleteId === item.id ? 'primary' : 'secondary'" :disabled="busy" @click="remove(item)">{{ deleteId === item.id ? 'ยืนยันลบ' : 'ลบ' }}</button></div></td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
  </div>
  <Teleport v-if="detailsItem" to="body"><div class="modal-overlay" @click.self="detailsItem = null" @keydown.esc="detailsItem = null"><section class="account-modal webhook-details" role="dialog" aria-modal="true" aria-labelledby="webhook-details-title" tabindex="-1"><div class="modal-heading"><h2 id="webhook-details-title">{{ detailsItem.name }}</h2><button type="button" class="button secondary" aria-label="ปิด" @click="detailsItem = null">×</button></div><div class="details-body"><h3>Webhook config</h3><pre class="details-json">{{ JSON.stringify(detailsItem,null,2) }}</pre><h3>ข้อมูลขาเข้าล่าสุด</h3><pre v-if="detailsSample" class="details-json">{{ detailsSample.body }}</pre><template v-if="detailsSample?.session"><h3>Session {{ detailsSample.session }}</h3><pre class="details-json">{{ JSON.stringify(detailsSample.metadatas,null,2) }}</pre></template><p v-else class="input-help">{{ detailsNotice || 'กำลังโหลด…' }}</p></div></section></div></Teleport>
</template>
