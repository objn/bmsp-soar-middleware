<script setup>
import { computed, onMounted, ref } from 'vue'
import { apiJSON, can, getCustomerScope, customerIDs, canManageUser } from '../lib/api.js'
import AccountModal from './AccountModal.vue'
const props = defineProps({ apiBase: String, currentUser: Object })
const emit = defineEmits(['updated-self', 'changed'])
const specialID = '00000000-0000-4000-8000-000000000001'
const customers = ref([]), users = ref([]), selected = ref(''), name = ref(''), editing = ref(null), formOpen = ref(false)
const error = ref(''), notice = ref(''), busy = ref(false), deleteId = ref(''), account = ref(null), accountOpen = ref(false)
const isAdmin = computed(() => props.currentUser.role === 'admin')
const globalAdmin = computed(() => isAdmin.value && props.currentUser.customer_id === specialID)
const canUsers = computed(() => can(props.currentUser.role, 'users'))
const members = computed(() => users.value.filter(user => customerIDs(user).includes(selected.value)))
async function load() {
  error.value = ''
  try {
    const [groups, accounts] = await Promise.all([apiJSON(props.apiBase, '/customers'), canUsers.value ? apiJSON(props.apiBase, '/users') : Promise.resolve([])])
    customers.value = groups; users.value = accounts
    if (!groups.some(customer => customer.id === selected.value)) {
      const preferred = getCustomerScope() || props.currentUser.customer_id
      selected.value = groups.some(customer => customer.id === preferred) ? preferred : groups[0]?.id || ''
    }
    emit('changed')
  }
  catch (cause) { error.value = cause.message }
}
function edit(customer = null) { editing.value = customer; name.value = customer?.name || ''; formOpen.value = true }
async function save() {
  busy.value = true; error.value = ''; notice.value = ''
  try { await apiJSON(props.apiBase, editing.value ? `/customers/${editing.value.id}` : '/customers', { method: editing.value ? 'PATCH' : 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name: name.value }) }); formOpen.value = false; notice.value = 'บันทึก Customer แล้ว'; await load() }
  catch (cause) { error.value = cause.message } finally { busy.value = false }
}
async function remove(customer) {
  if (deleteId.value !== customer.id) { deleteId.value = customer.id; return }
  busy.value = true; error.value = ''
  try { await apiJSON(props.apiBase, `/customers/${customer.id}`, { method: 'DELETE' }); deleteId.value = ''; if (selected.value === customer.id) selected.value = ''; notice.value = 'ลบ Customer แล้ว'; await load() }
  catch (cause) { error.value = cause.message } finally { busy.value = false }
}
function editMember(user = null) { account.value = user; accountOpen.value = true }
async function saved(user) { accountOpen.value = false; if (user.id === props.currentUser.id) emit('updated-self', user); notice.value = 'บันทึกสมาชิกแล้ว'; await load() }
onMounted(load)
</script>
<template>
  <div class="resource-page customer-management-page">
  <section class="panel webhook-management">
    <div class="panel-title"><h2>Customers <span class="management-count">{{ customers.length }}</span></h2><div class="configuration-actions"><button class="button secondary" :disabled="busy" @click="load">รีเฟรช</button><button v-if="globalAdmin" class="button primary" :disabled="busy" @click="edit()">เพิ่ม Customer</button></div></div>
    <div class="management-feedback"><p v-if="error" class="config-error" role="alert">{{ error }}</p><p v-if="notice" class="config-notice" role="status">{{ notice }}</p><p class="input-help">แต่ละ Customer เห็นข้อมูลเฉพาะกลุ่มตาม Role • BMSP Admin เห็นทุกกลุ่ม • การเพิ่มหรือย้ายสมาชิกเข้ากลุ่มพิเศษต้องใช้ BMSP Admin ที่มี Role Admin</p></div>
    <div class="webhook-table-scroll"><table class="webhook-table"><thead><tr><th>Customer</th><th>สมาชิก</th><th>จัดการ</th></tr></thead><tbody>
      <tr v-for="customer in customers" :key="customer.id" :class="{ 'customer-selected': selected === customer.id }"><td><div class="customer-identity"><strong>{{ customer.name }}</strong><span v-if="customer.special" class="role-badge admin">ทุกกลุ่ม</span></div></td><td>{{ customer.members }}</td><td><div class="table-actions"><button v-if="canUsers" class="button secondary" :disabled="busy" :aria-pressed="selected === customer.id" @click="selected = customer.id">ดูสมาชิก</button><button v-if="isAdmin && !customer.special && (globalAdmin || customerIDs(currentUser).includes(customer.id))" class="button secondary" :disabled="busy" @click="edit(customer)">แก้ไขชื่อ</button><button v-if="globalAdmin && !customer.special && customer.id !== '00000000-0000-4000-8000-000000000002'" class="button table-delete" :disabled="busy" @click="remove(customer)">{{ deleteId === customer.id ? 'ยืนยันลบ' : 'ลบ' }}</button><button v-if="deleteId === customer.id" class="button secondary" @click="deleteId = ''">ยกเลิก</button></div></td></tr>
      <tr v-if="!customers.length"><td colspan="3" class="management-empty">ไม่พบ Customer</td></tr>
    </tbody></table></div>
    <form v-if="formOpen" class="resource-form" @submit.prevent="save"><label class="input-label">ชื่อ Customer<input v-model="name" required maxlength="120" :disabled="busy" /></label><div class="configuration-actions"><button class="button primary" :disabled="busy">บันทึก</button><button type="button" class="button secondary" :disabled="busy" @click="formOpen = false">ยกเลิก</button></div></form>
  </section>
  <section v-if="canUsers && selected" class="panel webhook-management">
    <div class="panel-title"><h2>สมาชิก · {{ customers.find(c => c.id === selected)?.name }}</h2><button v-if="globalAdmin || customerIDs(currentUser).includes(selected) && selected !== specialID" class="button primary" @click="editMember()">เพิ่มสมาชิก</button></div>
    <p class="input-help management-feedback">สร้างสมาชิกใหม่ หรือแก้ไข Customer ของผู้ใช้เดิมใน User Management</p>
    <div class="webhook-table-scroll"><table class="webhook-table"><thead><tr><th>ชื่อ</th><th>Email</th><th>Role</th><th>จัดการ</th></tr></thead><tbody><tr v-for="user in members" :key="user.id"><td>{{ user.name }}</td><td>{{ user.email }}</td><td><span class="role-badge" :class="user.role">{{ user.role }}</span></td><td><button v-if="canManageUser(currentUser, user)" class="button secondary" @click="editMember(user)">แก้ไข</button></td></tr><tr v-if="!members.length"><td colspan="4" class="management-empty">ยังไม่มีสมาชิก</td></tr></tbody></table></div>
  </section>
  <AccountModal v-if="accountOpen" :api-base="apiBase" :current-user="currentUser" :account="account" :initial-customer-id="selected" @close="accountOpen = false" @saved="saved" />
  </div>
</template>
