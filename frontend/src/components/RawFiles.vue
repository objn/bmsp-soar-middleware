<script setup>
import { computed, onMounted, ref } from 'vue'
import { apiJSON, can } from '../lib/api.js'
const props = defineProps({ apiBase: String, userRole: String })
const files = ref([]), selected = ref(null), name = ref(''), content = ref(''), mode = ref('PUT'), search = ref('')
const editing = ref(false), busy = ref(false), loading = ref(false), error = ref(''), notice = ref(''), deleteId = ref('')
const canWrite = computed(() => can(props.userRole, 'write')), canDelete = computed(() => can(props.userRole, 'delete'))
const filtered = computed(() => files.value.filter(file => file.name.toLowerCase().includes(search.value.toLowerCase())))
const externalURL = computed(() => `${props.apiBase}/raw-files/${encodeURIComponent(selected.value?.name || 'filename.txt')}`)
async function load() {
  loading.value = true
  try { files.value = await apiJSON(props.apiBase, '/raw-files') } catch (cause) { error.value = cause.message } finally { loading.value = false }
}
function create() { selected.value = null; name.value = ''; content.value = ''; mode.value = 'PUT'; editing.value = true; error.value = ''; notice.value = '' }
async function open(file) {
  busy.value = true; error.value = ''; notice.value = ''
  try { selected.value = await apiJSON(props.apiBase, `/raw-files/${file.id}`); name.value = selected.value.name; content.value = selected.value.content; mode.value = 'PUT'; editing.value = true }
  catch (cause) { error.value = cause.message } finally { busy.value = false }
}
function changeMode() { content.value = mode.value === 'PATCH' ? '' : selected.value?.content || '' }
async function upload(event) {
  const file = event.target.files?.[0]; if (!file) return
  if (file.size > 1048576) { error.value = 'ไฟล์ต้องมีขนาดไม่เกิน 1 MiB'; event.target.value = ''; return }
  try { content.value = await file.text(); if (!selected.value) name.value = file.name } catch { error.value = 'อ่านไฟล์ไม่สำเร็จ' }
  event.target.value = ''
}
async function save() {
  if (busy.value) return
  if (new TextEncoder().encode(content.value).length > 1048576) { error.value = 'เนื้อหาต้องมีขนาดไม่เกิน 1 MiB'; return }
  busy.value = true; error.value = ''; notice.value = ''
  try {
    const file = await apiJSON(props.apiBase, selected.value ? `/raw-files/${selected.value.id}` : '/raw-files', { method: selected.value ? mode.value : 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name: name.value, content: content.value }) })
    selected.value = file; name.value = file.name; content.value = file.content; mode.value = 'PUT'; notice.value = 'บันทึกไฟล์แล้ว'; await load()
  } catch (cause) { error.value = cause.message } finally { busy.value = false }
}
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
      <label v-if="selected && canWrite" class="input-label">วิธีบันทึก<select v-model="mode" :disabled="busy" @change="changeMode"><option value="PUT">แทนที่เนื้อหา (PUT)</option><option value="PATCH">เพิ่มต่อท้ายไฟล์ (PATCH)</option></select></label>
      <label v-if="canWrite" class="input-label">อ่านเนื้อหาจากไฟล์ข้อความ<input type="file" :disabled="busy" @change="upload" /></label>
      <label class="input-label">{{ mode === 'PATCH' ? 'เนื้อหาที่จะเพิ่มต่อท้าย' : 'เนื้อหาไฟล์' }}<textarea v-model="content" rows="16" spellcheck="false" :readonly="!canWrite" :disabled="busy" class="raw-content"></textarea></label>
      <p class="input-help">รองรับข้อความ UTF-8 ขนาดรวมไม่เกิน 1 MiB • PATCH ต่อท้ายตามที่ส่ง โดยไม่เติมบรรทัดใหม่ให้อัตโนมัติ</p>
      <button v-if="canWrite" class="button primary" :disabled="busy" type="submit">{{ busy ? 'กำลังบันทึก…' : 'บันทึกไฟล์' }}</button>
      <template v-if="selected"><label class="input-label">SHA-256 token<input :value="selected.token" readonly class="raw-content" /></label><p class="input-help">ใช้ชื่อไฟล์และ token คู่นี้สำหรับ API ภายนอก</p><pre class="raw-example">GET {{ externalURL }}
auth: {{ selected.token }}

POST / PUT → แทนที่เนื้อหา
PATCH → ต่อท้ายเนื้อหา
ส่งเนื้อหาไฟล์โดยตรงใน request body</pre></template>
    </form>
  </section>
</template>
