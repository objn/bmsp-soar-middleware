<script setup>
import { onMounted, ref } from 'vue'
import { apiJSON } from '../lib/api.js'
import AccountModal from './AccountModal.vue'
const props = defineProps({ apiBase: String, currentUser: Object })
const emit = defineEmits(['updated-self'])
const users = ref([]), editing = ref(null), showModal = ref(false), error = ref(''), notice = ref(''), busy = ref(false), deleteId = ref(null)
const customers = ref([])
const specialID = '00000000-0000-4000-8000-000000000001'
const manageable = account => (account.customer_id !== specialID || props.currentUser.customer_id === specialID && props.currentUser.role === 'admin') && (props.currentUser.role === 'admin' || account.role !== 'admin')
onMounted(async () => { try { customers.value = await apiJSON(props.apiBase, '/customers') } catch (cause) { error.value = cause.message } })
async function load() { try { users.value = await apiJSON(props.apiBase, '/users') } catch (cause) { error.value = cause.message } }
function edit(account = null) { editing.value = account; showModal.value = true; error.value = ''; notice.value = '' }
async function saved(user) { showModal.value = false; notice.value = 'บันทึกผู้ใช้แล้ว'; if (user.id === props.currentUser.id) emit('updated-self', user); await load() }
async function remove(user) {
  if (busy.value) return
  if (deleteId.value !== user.id) { deleteId.value = user.id; return }
  busy.value = true; error.value = ''; notice.value = ''
  try { await apiJSON(props.apiBase, `/users/${user.id}`, { method: 'DELETE' }); deleteId.value = null; notice.value = 'ลบผู้ใช้แล้ว'; await load() }
  catch (cause) { error.value = cause.message } finally { busy.value = false }
}
onMounted(load)
</script>
<template>
  <section class="panel webhook-management"><div class="panel-title"><h2>ผู้ใช้ทั้งหมด <span class="management-count">{{ users.length }}</span></h2><div class="configuration-actions"><button class="button secondary" type="button" @click="load">รีเฟรชรายการ</button><button v-if="currentUser.customer_id !== specialID || currentUser.role === 'admin'" class="button primary" type="button" @click="edit()">สร้างผู้ใช้</button></div></div>
    <div v-if="error || notice" class="management-feedback"><p v-if="error" class="config-error" role="alert">{{ error }}</p><p v-if="notice" class="config-notice" role="status">{{ notice }}</p></div>
    <div class="webhook-table-scroll"><table class="webhook-table"><thead><tr><th scope="col">ชื่อ</th><th scope="col">Email</th><th scope="col">Customer</th><th scope="col">Role</th><th scope="col">จัดการ</th></tr></thead><tbody>
      <tr v-for="user in users" :key="user.id"><td><strong>{{ user.name }}</strong><span v-if="user.id === currentUser.id" class="edit-mode-label">คุณ</span></td><td>{{ user.email }}</td><td>{{ customers.find(c => c.id === user.customer_id)?.name || user.customer_id }}</td><td><span class="role-badge" :class="user.role">{{ user.role }}</span></td><td><div v-if="manageable(user)" class="table-actions"><button class="button secondary" type="button" @click="edit(user)">แก้ไข</button><button class="button table-delete" :class="deleteId === user.id ? 'primary' : 'secondary'" type="button" :disabled="busy || user.id === currentUser.id" @click="remove(user)">{{ deleteId === user.id ? 'ยืนยันลบ' : 'ลบ' }}</button></div><span v-else class="input-help">ดูได้เท่านั้น</span></td></tr>
      <tr v-if="!users.length"><td colspan="5" class="management-empty">ยังไม่มีรายการผู้ใช้</td></tr>
    </tbody></table></div>
  </section>
  <AccountModal v-if="showModal" :api-base="apiBase" :current-user="currentUser" :account="editing" @close="showModal = false" @saved="saved" />
</template>
