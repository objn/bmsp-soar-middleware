<script setup>
import { computed, defineAsyncComponent, onMounted, ref } from 'vue'
import { apiJSON, can } from '../lib/api.js'
import { buildSessionPolicy, policyLabels, sessionStatusLabel } from '../lib/sessionPolicy.js'
import { parseMetadata, metadataDiagnostics } from '../lib/session.js'
import { sessionEntries, filterSessions } from '../lib/sessionSearch.js'
import SessionPolicyFields from './SessionPolicyFields.vue'
const JsonTemplateEditor = defineAsyncComponent(() => import('./JsonTemplateEditor.vue'))
const props = defineProps({ apiBase: String, userRole: String })
const sessions = ref([]), endpoints = ref([]), tokenQuery = ref(''), uuidQuery = ref('')
const selected = ref(null), deleteID = ref(''), busy = ref(false), error = ref(''), notice = ref('')
const canDelete = computed(() => can(props.userRole, 'delete'))
const canWrite = computed(() => can(props.userRole, 'write'))
const editing = ref(null), metadata = ref('{}'), policy = ref({}), initialPolicy = ref(''), editError = ref('')
const metadataInvalid = computed(() => metadataDiagnostics(metadata.value).length > 0)
function edit(item) {
  if (!canWrite.value || busy.value) return
  editing.value = item; selected.value = null; editError.value = ''; notice.value = ''; deleteID.value = ''
  metadata.value = JSON.stringify(item.metadatas, null, 2)
  const date = item.expires_at ? new Date(item.expires_at) : null
  policy.value = { expiration_mode: item.expiration_mode || 'unlimited', max_uses: item.max_uses ?? 1, expires_at: date ? new Date(date.getTime()-date.getTimezoneOffset()*60000).toISOString().slice(0,19) : '' }
  initialPolicy.value = JSON.stringify(policy.value)
}
function cancelEdit() { if (!busy.value) { editing.value = null; editError.value = '' } }
async function save() {
  if (!canWrite.value || busy.value || !editing.value || metadataInvalid.value) return
  busy.value = true; editError.value = ''; notice.value = ''
  try {
    const body = { metadatas: parseMetadata(metadata.value), ...(JSON.stringify(policy.value) === initialPolicy.value ? {} : buildSessionPolicy(policy.value)) }
    const updated = await apiJSON(props.apiBase, '/webhook-sessions/'+editing.value.session, { method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
    sessions.value = sessions.value.map(item => item.session === updated.session ? updated : item)
    editing.value = null; notice.value = 'บันทึก Session แล้ว'
  } catch (cause) { editError.value = cause.status === 409 ? 'Session กำลังส่งข้อมูลอยู่ กรุณารอให้เสร็จแล้วบันทึกอีกครั้ง' : cause.message }
  finally { busy.value = false }
}
const rows = computed(() => filterSessions(sessionEntries(sessions.value, endpoints.value), tokenQuery.value, uuidQuery.value))
async function load() {
  busy.value = true; error.value = ''
  try { const data = await Promise.all([apiJSON(props.apiBase, '/webhook-sessions'), apiJSON(props.apiBase, '/webhook-endpoints')]); [sessions.value, endpoints.value] = data }
  catch (cause) { error.value = cause.message } finally { busy.value = false }
}
async function remove(item) {
  if (!canDelete.value || busy.value) return
  if (deleteID.value !== item.session) { deleteID.value = item.session; return }
  busy.value = true; error.value = ''
  try {
    await apiJSON(props.apiBase, '/webhook-sessions/'+item.session, { method: 'DELETE' })
    if (selected.value?.session === item.session) selected.value = null
    if (editing.value?.session === item.session) editing.value = null
    deleteID.value = ''; notice.value = 'ลบ session แล้ว'; await load()
  } catch (cause) { error.value = cause.message } finally { busy.value = false }
}
async function copy(value) { try { await navigator.clipboard.writeText(value); notice.value = 'คัดลอก UUID แล้ว' } catch { notice.value = 'เลือก UUID เพื่อคัดลอกได้' } }
onMounted(load)
</script>
<template>
  <section class="panel session-management">
    <div class="panel-title"><h2>Session Management</h2><button class="button secondary" :disabled="busy" @click="load">รีเฟรช</button></div>
    <div class="configuration-body">
      <p v-if="error" class="config-error" role="alert">{{ error }}</p><p v-if="notice" class="config-notice" role="status">{{ notice }}</p>
      <p class="input-help">Session ที่ Register เข้ามาจะผูกกับ Webhook token เสมอ สร้างจาก API หรือ Webhook Tester และใช้ UUID ข้าม token ไม่ได้</p>
      <div class="configuration-form">
        <label class="input-label">ค้นหา Token / Webhook<input v-model="tokenQuery" type="search" placeholder="Token หรือชื่อ Webhook" /></label>
        <label class="input-label">ค้นหา Session UUID<input v-model="uuidQuery" type="search" placeholder="UUID ทั้งหมดหรือบางส่วน" /></label>
      </div>
      <p class="input-help" role="status">{{ rows.length }} / {{ sessions.length }} sessions</p>
      <div class="webhook-table-scroll"><table class="webhook-table">
        <thead><tr><th>Session UUID</th><th>Webhook / Token</th><th>อายุ / การใช้งาน</th><th>Register เมื่อ</th><th>จัดการ</th></tr></thead>
        <tbody>
          <tr v-if="!rows.length"><td colspan="5">{{ sessions.length ? 'ไม่พบ Session ที่ค้นหา' : 'ยังไม่มี Session ที่ Register' }}</td></tr>
          <tr v-for="item in rows" :key="item.session">
            <td><code>{{ item.session }}</code></td><td>{{ item.webhookName }}<code v-if="item.token" class="table-token">{{ item.token }}</code></td>
            <td><strong>{{ sessionStatusLabel(item) }}</strong><p class="input-help">{{ policyLabels[item.expiration_mode || 'unlimited'] }}<br />ใช้แล้ว {{ item.use_count || 0 }}{{ item.max_uses != null ? ' / '+item.max_uses : '' }} ครั้ง<span v-if="item.expires_at"><br />หมดอายุ {{ new Date(item.expires_at).toLocaleString() }}</span></p></td>
            <td>{{ new Date(item.created_at).toLocaleString() }}</td>
            <td><div class="table-actions"><button class="button secondary" @click="selected = item">ดู metadata</button><button v-if="canWrite" class="button secondary" :disabled="busy" @click="edit(item)">แก้ไข</button><button class="button secondary" @click="copy(item.session)">คัดลอก UUID</button><button v-if="canDelete" class="button secondary" :disabled="busy" @click="remove(item)">{{ deleteID === item.session ? 'ยืนยันลบ' : 'ลบ' }}</button></div></td>
          </tr>
        </tbody>
      </table></div>
      <section v-if="editing && canWrite" class="session-edit-panel" aria-label="แก้ไข Session">
        <h3>แก้ไข Session</h3><code>{{ editing.session }}</code><p>{{ editing.webhookName }}</p>
        <p class="input-help">ใช้ UUID และ Webhook เดิม · ใช้ไปแล้ว {{ editing.use_count || 0 }} ครั้ง จำนวนครั้งที่กำหนดคือยอดรวมตลอดอายุ Session และจะไม่เริ่มนับใหม่</p>
        <form class="session-template-form" @submit.prevent="save">
          <JsonTemplateEditor v-model="metadata" metadata-only :disabled="busy" />
          <SessionPolicyFields v-model="policy" :disabled="busy" />
          <p v-if="editError" class="config-error" role="alert">{{ editError }}</p>
          <div class="configuration-actions"><button class="button primary" type="submit" :disabled="busy || metadataInvalid">{{ busy ? 'กำลังบันทึก…' : 'บันทึก Session' }}</button><button class="button secondary" type="button" :disabled="busy" @click="cancelEdit">ยกเลิก</button></div>
        </form>
      </section>
    </div>
  </section>
  <Teleport v-if="selected" to="body"><div class="modal-overlay" @click.self="selected = null" @keydown.esc="selected = null"><section class="account-modal webhook-details" role="dialog" aria-modal="true" aria-label="Session metadata" tabindex="-1"><div class="modal-heading"><h2>{{ selected.session }}</h2><button class="button secondary" aria-label="ปิด" @click="selected = null">×</button></div><div class="details-body"><p>{{ selected.webhookName }}</p><code v-if="selected.token">Token: {{ selected.token }}</code><pre class="details-json">{{ JSON.stringify(selected.metadatas,null,2) }}</pre></div></section></div></Teleport>
</template>
