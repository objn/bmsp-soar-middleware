<script setup>
import { computed, onMounted, ref } from 'vue'
import { apiJSON, can } from '../lib/api.js'
import OverwriteFileModal from './OverwriteFileModal.vue'
const props = defineProps({ apiBase: String, prefixDomain: String, userRole: String })
const files = ref([]), selected = ref(null), name = ref(''), content = ref(''), search = ref('')
const editing = ref(false), busy = ref(false), loading = ref(false), error = ref(''), notice = ref(''), deleteId = ref('')
const uploadKey = ref(0)
const pendingOverwrite = ref(null), reading = ref(false)
const draftToken = ref('')
const canWrite = computed(() => can(props.userRole, 'write')), canDelete = computed(() => can(props.userRole, 'delete'))
const filtered = computed(() => files.value.filter(file => file.name.toLowerCase().includes(search.value.toLowerCase())))
const externalURL = computed(() => `${(props.prefixDomain || props.apiBase || '').replace(/\/+$/, '')}/raw-files/${encodeURIComponent(name.value || 'filename.txt')}`)
async function load() {
  loading.value = true
  try { files.value = await apiJSON(props.apiBase, '/raw-files') } catch (cause) { error.value = cause.message } finally { loading.value = false }
}
async function create() {
  if (busy.value) return
  busy.value = true; error.value = ''; notice.value = ''
  try {
    const data = await apiJSON(props.apiBase, '/raw-files/token', { method: 'POST' })
    draftToken.value = data.token; selected.value = null; name.value = ''; content.value = ''; editing.value = true; pendingOverwrite.value = null; uploadKey.value++
  } catch (cause) { error.value = cause.message } finally { busy.value = false }
}
async function open(file) {
  busy.value = true; error.value = ''; notice.value = ''
  try { selected.value = await apiJSON(props.apiBase, `/raw-files/${file.id}`); name.value = selected.value.name; content.value = selected.value.content; editing.value = true; uploadKey.value++; pendingOverwrite.value = null }
  catch (cause) { error.value = cause.message } finally { busy.value = false }
}
async function upload(event) {
  const file = event.target.files?.[0]; if (!file) return
  error.value = ''; notice.value = ''
  if (file.size > 1048576) { error.value = 'ไฟล์ต้องมีขนาดไม่เกิน 1 MiB'; event.target.value = ''; return }
  busy.value = true; reading.value = true
  try { content.value = await file.text(); if (!selected.value) name.value = file.name }
  catch { error.value = 'อ่านไฟล์ไม่สำเร็จ'; event.target.value = '' }
  finally { busy.value = false; reading.value = false }
}
async function writeFile(input, id = '') {
  busy.value = true; error.value = ''; notice.value = ''
  try {
    const payload = id ? { name: input.name, content: input.content } : input
    const file = await apiJSON(props.apiBase, id ? `/raw-files/${id}` : '/raw-files', { method: id ? 'PUT' : 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload) })
    selected.value = file; name.value = file.name; content.value = file.content; pendingOverwrite.value = null; notice.value = 'บันทึกไฟล์แล้ว'; await load()
  } catch (cause) {
    if (!id && cause.status === 409 && cause.data?.existing_file?.id) {
      pendingOverwrite.value = { target: cause.data.existing_file, input }
    } else { pendingOverwrite.value = null; error.value = cause.message }
  } finally { busy.value = false }
}
async function save() {
  if (busy.value || pendingOverwrite.value) return
  if (new TextEncoder().encode(content.value).length > 1048576) { error.value = 'เนื้อหาต้องมีขนาดไม่เกิน 1 MiB'; return }
  await writeFile({ name: name.value, content: content.value, ...(!selected.value ? { token: draftToken.value } : {}) }, selected.value?.id)
}
async function confirmOverwrite() {
  if (busy.value || !pendingOverwrite.value) return
  const { input, target } = pendingOverwrite.value
  await writeFile(input, target.id)
}
function cancelOverwrite() { if (!busy.value) pendingOverwrite.value = null }
async function remove(file) {
  if (deleteId.value !== file.id) { deleteId.value = file.id; return }
  busy.value = true; error.value = ''
  try { await apiJSON(props.apiBase, `/raw-files/${file.id}`, { method: 'DELETE' }); if (selected.value?.id === file.id) { selected.value = null; editing.value = false }; deleteId.value = ''; notice.value = 'ลบไฟล์แล้ว'; await load() }
  catch (cause) { error.value = cause.message } finally { busy.value = false }
}
async function copy(token) { try { await navigator.clipboard.writeText(token); notice.value = 'คัดลอก token แล้ว' } catch { error.value = 'คัดลอกไม่สำเร็จ กรุณาคัดลอกจากช่อง token' } }
onMounted(load)
</script>
<template>
  <div class="resource-page raw-files-page">
  <section class="panel webhook-management">
    <div class="panel-title"><h2>Raw Files <span class="management-count">{{ files.length }}</span></h2><div class="configuration-actions"><button class="button secondary" :disabled="busy || loading" @click="load">รีเฟรช</button><button v-if="canWrite" class="button primary" :disabled="busy" @click="create">เพิ่มไฟล์</button></div></div>
    <div class="management-feedback"><p v-if="error" class="config-error" role="alert">{{ error }}</p><p v-if="notice" class="config-notice" role="status">{{ notice }}</p><label class="input-label">ค้นหาชื่อไฟล์<input v-model="search" type="search" placeholder="filename.txt" /></label></div>
    <div class="webhook-table-scroll"><table class="webhook-table"><thead><tr><th>ชื่อไฟล์</th><th>ขนาด</th><th>อัปเดตล่าสุด</th><th>จัดการ</th></tr></thead><tbody>
      <tr v-for="file in filtered" :key="file.id"><td><strong>{{ file.name }}</strong></td><td>{{ file.size.toLocaleString() }} bytes</td><td>{{ new Date(file.updated_at).toLocaleString('th-TH') }}</td><td><div class="table-actions"><button class="button secondary" :disabled="busy" @click="open(file)">{{ canWrite ? 'เปิด / แก้ไข' : 'ดูไฟล์' }}</button><button class="button secondary" @click="copy(file.token)">คัดลอก token</button><button v-if="canDelete" class="button table-delete" :disabled="busy" @click="remove(file)">{{ deleteId === file.id ? 'ยืนยันลบ' : 'ลบ' }}</button><button v-if="deleteId === file.id" class="button secondary" @click="deleteId = ''">ยกเลิก</button></div></td></tr>
      <tr v-if="!filtered.length"><td colspan="4" class="management-empty">{{ loading ? 'กำลังโหลด…' : 'ไม่พบไฟล์' }}</td></tr>
    </tbody></table></div>
  </section>
  <section v-if="editing" class="panel resource-editor">
    <div class="panel-title"><h2>{{ selected ? selected.name : 'เพิ่ม Raw File' }}</h2><button class="button secondary" :disabled="busy" @click="editing = false">ปิด</button></div>
    <form class="resource-form" @submit.prevent="save">
      <label class="input-label">ชื่อไฟล์ (ตรงตัวพิมพ์เล็ก–ใหญ่)<input v-model="name" required maxlength="255" :disabled="busy || !canWrite" /></label>
      <div class="raw-api-info">
        <label class="input-label">URL สำหรับเรียกไฟล์จากภายนอก<input :value="externalURL" readonly class="raw-content" /></label>
        <label class="input-label">Header auth — SHA-256 hash<input :value="selected?.token || draftToken" readonly class="raw-content" /></label>
        <p v-if="selected && name !== selected.name" class="input-help">URL ใหม่นี้จะใช้งานได้หลังบันทึกการเปลี่ยนชื่อ</p>
      </div>
      <label v-if="canWrite" class="input-label">อ่านเนื้อหาจากไฟล์ข้อความ<input :key="uploadKey" type="file" :disabled="busy" @change="upload" /></label>
      <label class="input-label">เนื้อหาไฟล์<textarea v-model="content" rows="16" spellcheck="false" :readonly="!canWrite" :disabled="busy" class="raw-content"></textarea></label>
      <p class="input-help">รองรับข้อความ UTF-8 ขนาดไม่เกิน 1 MiB</p>
      <button v-if="canWrite" class="button primary" :disabled="busy" type="submit">{{ reading ? 'กำลังอ่านไฟล์…' : busy ? 'กำลังบันทึก…' : 'บันทึกไฟล์' }}</button>
    </form>
  </section>
  <OverwriteFileModal v-if="pendingOverwrite" :filename="pendingOverwrite.target.name" :busy="busy" @confirm="confirmOverwrite" @cancel="cancelOverwrite" />
  </div>
</template>
