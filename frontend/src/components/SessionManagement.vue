<script setup>
import { ref, onMounted, computed, defineAsyncComponent } from 'vue'
import { apiJSON, can } from '../lib/api.js'
import { parseMetadata, metadataDiagnostics } from '../lib/session.js'
const JsonTemplateEditor = defineAsyncComponent(() => import('./JsonTemplateEditor.vue'))
const props = defineProps({ apiBase: String, userRole: String })
const templates = ref([]), sessions = ref([]), endpoints = ref([])
const filter = ref(''), name = ref(''), token = ref(''), metadata = ref('{}'), editId = ref('')
const busy = ref(false), error = ref(''), notice = ref(''), deleteKey = ref(''), selected = ref(null)
const metadataInvalid = computed(() => metadataDiagnostics(metadata.value).length > 0)
let loadGeneration = 0
const canWrite = computed(() => can(props.userRole, 'write'))
const canDelete = computed(() => can(props.userRole, 'delete'))
async function load() {
  const generation = ++loadGeneration
  error.value = ''
  try {
    const query = filter.value ? `?token=${encodeURIComponent(filter.value)}` : ''
    const data = await Promise.all([apiJSON(props.apiBase, '/session-templates'+query), apiJSON(props.apiBase, '/webhook-sessions'+query), apiJSON(props.apiBase, '/webhook-endpoints')])
    if (generation === loadGeneration) [templates.value, sessions.value, endpoints.value] = data
  } catch (cause) { if (generation === loadGeneration) error.value = cause.message }
}
function reset() { editId.value = ''; name.value = ''; token.value = ''; metadata.value = '{}'; deleteKey.value = '' }
function edit(item) {
  editId.value = item.id; name.value = item.name; metadata.value = JSON.stringify(item.metadatas, null, 2)
  token.value = endpoints.value.find(e => e.token_key === item.token_key)?.token || ''
}
function endpointName(key) { return endpoints.value.find(e => e.token_key === key)?.name || 'Token เดิม / ยังไม่บันทึก / ถูกลบแล้ว' }
async function refresh() { await load() }
async function save() {
  if (busy.value || metadataInvalid.value) return
  busy.value = true; error.value = ''; notice.value = ''
  try {
    await apiJSON(props.apiBase, '/session-templates'+(editId.value ? '/'+editId.value : ''), { method: editId.value ? 'PATCH' : 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ token: token.value, name: name.value, metadatas: parseMetadata(metadata.value) }) })
    reset(); notice.value = 'บันทึกแม่แบบแล้ว'; await refresh()
  } catch (cause) { error.value = cause.message } finally { busy.value = false }
}
async function remove(kind, id) {
  const key = kind+'/'+id
  if (deleteKey.value !== key) { deleteKey.value = key; return }
  busy.value = true; error.value = ''
  try { await apiJSON(props.apiBase, '/'+key, { method:'DELETE' }); deleteKey.value = ''; selected.value = null; if (editId.value === id) reset(); await refresh() }
  catch (cause) { error.value = cause.message } finally { busy.value = false }
}
async function copy(value) { try { await navigator.clipboard.writeText(value); notice.value = 'คัดลอก UUID แล้ว' } catch { notice.value = 'เลือก UUID เพื่อคัดลอกได้' } }
onMounted(refresh)
</script>

<template>
  <section class="panel session-management">
    <div class="panel-title"><h2>Session Management</h2><button class="button secondary" :disabled="busy" @click="refresh">รีเฟรช</button></div>
    <div class="configuration-body">
      <p v-if="error" class="config-error" role="alert">{{ error }}</p><p v-if="notice" class="config-notice" role="status">{{ notice }}</p>
      <label class="input-label">กรอง Webhook<select class="tester-select" v-model="filter" @change="refresh"><option value="">ทั้งหมด รวม token เดิม</option><option v-for="e in endpoints" :key="e.id" :value="e.token">{{ e.name }}</option></select></label>
      <h3>แม่แบบ metadata</h3><p class="input-help">แม่แบบช่วยเลือกตัวแปรและ Preview ข้อมูลจริงไม่จำเป็นต้องตรงแม่แบบ</p>
      <form v-if="canWrite" class="session-template-form" @submit.prevent="save">
        <label class="input-label">Webhook<select class="tester-select" v-model="token" required :disabled="busy"><option value="">เลือก Webhook (เลือกใหม่หาก token เดิมถูกเปลี่ยนหรือลบ)</option><option v-for="e in endpoints" :key="e.id" :value="e.token">{{ e.name }}</option></select></label>
        <label class="input-label">ชื่อแม่แบบ<input v-model="name" required maxlength="120" :disabled="busy" /></label>
        <JsonTemplateEditor v-model="metadata" metadata-only :disabled="busy" />
        <div class="configuration-actions"><button class="button primary" :disabled="busy || metadataInvalid">{{ editId ? 'บันทึกการแก้ไข' : 'สร้างแม่แบบ' }}</button><button v-if="editId" class="button secondary" type="button" @click="reset">ยกเลิก</button></div>
      </form>
      <div class="webhook-table-scroll"><table class="webhook-table"><thead><tr><th>ชื่อ / Webhook</th><th>Metadata</th><th>จัดการ</th></tr></thead><tbody>
        <tr v-if="!templates.length"><td colspan="3">ยังไม่มีแม่แบบ</td></tr>
        <tr v-for="item in templates" :key="item.id"><td>{{ item.name }}<p class="input-help">{{ endpointName(item.token_key) }}</p></td><td><button class="button secondary" @click="selected = item">ดู JSON</button></td><td><div class="table-actions"><button v-if="canWrite" class="button secondary" :disabled="busy" @click="edit(item)">แก้ไข</button><button v-if="canDelete" class="button secondary" :disabled="busy" @click="remove('session-templates',item.id)">{{ deleteKey === 'session-templates/'+item.id ? 'ยืนยันลบ' : 'ลบ' }}</button></div></td></tr>
      </tbody></table></div>
      <h3>Session จริง</h3><p class="input-help">UUID ลงทะเบียนจาก API ไม่มีวันหมดอายุอัตโนมัติ การลบทำให้ UUID นี้ใช้รับ webhook ใหม่ไม่ได้</p>
      <div class="webhook-table-scroll"><table class="webhook-table"><thead><tr><th>Session UUID / Webhook</th><th>สร้างเมื่อ</th><th>จัดการ</th></tr></thead><tbody>
        <tr v-if="!sessions.length"><td colspan="3">ยังไม่มี session</td></tr>
        <tr v-for="item in sessions" :key="item.session"><td><code>{{ item.session }}</code><p class="input-help">{{ endpointName(item.token_key) }}</p></td><td>{{ new Date(item.created_at).toLocaleString() }}</td><td><div class="table-actions"><button class="button secondary" @click="selected = item">ดู metadata</button><button class="button secondary" @click="copy(item.session)">คัดลอก UUID</button><button v-if="canDelete" class="button secondary" :disabled="busy" @click="remove('webhook-sessions',item.session)">{{ deleteKey === 'webhook-sessions/'+item.session ? 'ยืนยันลบ' : 'ลบ' }}</button></div></td></tr>
      </tbody></table></div>
    </div>
  </section>
  <Teleport v-if="selected" to="body"><div class="modal-overlay" @click.self="selected = null" @keydown.esc="selected = null"><section class="account-modal" role="dialog" aria-modal="true" aria-label="Session metadata" tabindex="-1"><div class="modal-heading"><h2>{{ selected.name || selected.session }}</h2><button class="button secondary" aria-label="ปิด" @click="selected = null">×</button></div><pre class="details-json">{{ JSON.stringify(selected.metadatas,null,2) }}</pre></section></div></Teleport>
</template>
