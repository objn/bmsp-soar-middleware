<script setup>
import { ref, onMounted, computed, defineAsyncComponent } from 'vue'
import { apiJSON, can } from '../lib/api.js'
import { parseMetadata, metadataDiagnostics } from '../lib/session.js'
const JsonTemplateEditor = defineAsyncComponent(() => import('./JsonTemplateEditor.vue'))
const props = defineProps({ apiBase: String, userRole: String })
const templates = ref([]), search = ref('')
const filteredTemplates = computed(() => templates.value.filter(item => item.name.toLocaleLowerCase().includes(search.value.trim().toLocaleLowerCase())))
const name = ref(''), metadata = ref('{}'), editId = ref('')
const busy = ref(false), error = ref(''), notice = ref(''), deleteKey = ref(''), selected = ref(null)
const metadataInvalid = computed(() => metadataDiagnostics(metadata.value).length > 0)
let loadGeneration = 0
const canWrite = computed(() => can(props.userRole, 'write'))
const canDelete = computed(() => can(props.userRole, 'delete'))
async function load() {
  const generation = ++loadGeneration
  error.value = ''
  try {
    const data = await apiJSON(props.apiBase, '/session-templates')
    if (generation === loadGeneration) templates.value = data
  } catch (cause) { if (generation === loadGeneration) error.value = cause.message }
}
function reset() { editId.value = ''; name.value = ''; metadata.value = '{}'; deleteKey.value = '' }
function edit(item) {
  editId.value = item.id; name.value = item.name; metadata.value = JSON.stringify(item.metadatas, null, 2)
}
async function refresh() { await load() }
async function save() {
  if (busy.value || metadataInvalid.value) return
  busy.value = true; error.value = ''; notice.value = ''
  try {
    await apiJSON(props.apiBase, '/session-templates'+(editId.value ? '/'+editId.value : ''), { method: editId.value ? 'PATCH' : 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name: name.value, metadatas: parseMetadata(metadata.value) }) })
    reset(); notice.value = 'บันทึก Template แล้ว'; await refresh()
  } catch (cause) { error.value = cause.message } finally { busy.value = false }
}
async function remove(kind, id) {
  const key = kind+'/'+id
  if (deleteKey.value !== key) { deleteKey.value = key; return }
  busy.value = true; error.value = ''
  try { await apiJSON(props.apiBase, '/'+key, { method:'DELETE' }); deleteKey.value = ''; selected.value = null; if (editId.value === id) reset(); await refresh() }
  catch (cause) { error.value = cause.message } finally { busy.value = false }
}
onMounted(refresh)
</script>

<template>
  <section class="panel session-management metadata-templates">
    <div class="panel-title"><h2>Metadata Templates</h2><button class="button secondary" :disabled="busy" @click="refresh">รีเฟรช</button></div>
    <div class="configuration-body">
      <p v-if="error" class="config-error" role="alert">{{ error }}</p><p v-if="notice" class="config-notice" role="status">{{ notice }}</p>
      <div class="metadata-template-columns" :class="{ 'metadata-template-readonly': !canWrite }">
        <section class="metadata-template-list" aria-label="รายการ Metadata Templates">
          <h3>Templates <span class="muted-label">{{ filteredTemplates.length }} / {{ templates.length }}</span></h3>
          <label class="input-label">ค้นหา Template ตามชื่อ<input v-model="search" type="search" placeholder="ชื่อ Metadata Template" /></label>
          <div class="webhook-table-scroll"><table class="webhook-table"><thead><tr><th>ชื่อ Template</th><th>Metadata</th><th>จัดการ</th></tr></thead><tbody>
            <tr v-if="!filteredTemplates.length"><td colspan="3">{{ templates.length ? 'ไม่พบ Template ที่ค้นหา' : 'ยังไม่มี Template' }}</td></tr>
            <tr v-for="item in filteredTemplates" :key="item.id"><td>{{ item.name }}</td><td><button class="button secondary" @click="selected = item">ดู JSON</button></td><td><div class="table-actions"><button v-if="canWrite" class="button secondary" :disabled="busy" @click="edit(item)">แก้ไข</button><button v-if="canDelete" class="button secondary" :disabled="busy" @click="remove('session-templates',item.id)">{{ deleteKey === 'session-templates/'+item.id ? 'ยืนยันลบ' : 'ลบ' }}</button></div></td></tr>
          </tbody></table></div>
        </section>
        <section v-if="canWrite" class="metadata-template-editor" aria-label="สร้างหรือแก้ไข Metadata Template">
          <h3>{{ editId ? 'แก้ไข Template' : 'สร้าง Template' }}</h3>
          <p class="input-help">สร้าง Template กลาง แล้วเลือกใช้จากหน้าตั้งค่า Webhook ข้อมูลจริงไม่จำเป็นต้องตรง Template</p>
          <form class="session-template-form" @submit.prevent="save">
            <label class="input-label">ชื่อ Template<input v-model="name" required maxlength="120" :disabled="busy" /></label>
            <JsonTemplateEditor v-model="metadata" metadata-only :disabled="busy" />
            <div class="configuration-actions"><button class="button primary" :disabled="busy || metadataInvalid">{{ editId ? 'บันทึกการแก้ไข' : 'สร้าง Template' }}</button><button v-if="editId" class="button secondary" type="button" @click="reset">ยกเลิก</button></div>
          </form>
        </section>
      </div>
    </div>
  </section>
  <Teleport v-if="selected" to="body"><div class="modal-overlay" @click.self="selected = null" @keydown.esc="selected = null"><section class="account-modal" role="dialog" aria-modal="true" aria-label="Metadata Template" tabindex="-1"><div class="modal-heading"><h2>{{ selected.name }}</h2><button class="button secondary" aria-label="ปิด" @click="selected = null">×</button></div><pre class="details-json">{{ JSON.stringify(selected.metadatas,null,2) }}</pre></section></div></Teleport>
</template>
