<script setup>
import { computed, onMounted, onUnmounted, ref, useId, watch } from 'vue'
import { apiJSON, getCustomerScope, customerIDs } from '../lib/api.js'
const props = defineProps({ apiBase: String, currentUser: Object, account: Object, profile: Boolean, initialCustomerId: String })
const emit = defineEmits(['close', 'saved'])
const target = props.profile ? props.currentUser : props.account
const name = ref(target?.name || ''), email = ref(target?.email || ''), role = ref(target?.role || 'user')
const password = ref(''), currentPassword = ref(''), confirmation = ref(''), busy = ref(false), error = ref(''), dialog = ref(null)
const titleId = useId()
const customers = ref([]), customerId = ref(target?.customer_id || props.initialCustomerId || getCustomerScope() || (props.currentUser.customer_id === '00000000-0000-4000-8000-000000000001' ? '00000000-0000-4000-8000-000000000002' : props.currentUser.customer_id))
const globalAdmin = props.currentUser.customer_id === '00000000-0000-4000-8000-000000000001' && props.currentUser.role === 'admin'
const accessCustomerIDs = ref(target ? customerIDs(target) : [customerId.value])
const accessCustomers = computed(() => customers.value.filter(customer => !customer.special))
watch(customerId, id => { accessCustomerIDs.value = [...new Set([...accessCustomerIDs.value.filter(value => value !== '00000000-0000-4000-8000-000000000001'), id])] })
onMounted(async () => { if (globalAdmin && !props.profile) { try { customers.value = await apiJSON(props.apiBase, '/customers', { headers: { 'X-Customer-ID': '' } }) } catch (cause) { error.value = cause.message } } })
let previousFocus, previousOverflow
function close() { if (!busy.value) emit('close') }
async function save() {
  if (busy.value) return
  error.value = ''
  if (password.value !== confirmation.value) { error.value = 'ยืนยันรหัสผ่านไม่ตรงกัน'; return }
  const input = { name: name.value, email: email.value }
  if (!props.profile) { input.role = role.value; input.customer_id = customerId.value }
  if (globalAdmin && !props.profile) input.customer_ids = [...new Set([...accessCustomerIDs.value, customerId.value])]
  if (password.value) { input.password = password.value; if (props.profile) input.current_password = currentPassword.value }
  busy.value = true
  try {
    const path = props.profile ? '/auth/profile' : props.account ? `/users/${props.account.id}` : '/users'
    const user = await apiJSON(props.apiBase, path, { method: props.profile || props.account ? 'PATCH' : 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(input) })
    password.value = ''; currentPassword.value = ''; confirmation.value = ''; emit('saved', user)
  } catch (cause) { error.value = cause.message } finally { busy.value = false }
}
function keydown(event) {
  if (event.key === 'Escape') { event.preventDefault(); close() }
  if (event.key === 'Tab') {
    const elements = [...dialog.value.querySelectorAll('button:not(:disabled),input:not(:disabled),select:not(:disabled)')]
    const first = elements[0], last = elements.at(-1)
    if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last?.focus() }
    if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first?.focus() }
  }
}
onMounted(() => { previousFocus = document.activeElement; previousOverflow = document.body.style.overflow; document.body.style.overflow = 'hidden'; dialog.value.querySelector('input')?.focus({ preventScroll: true }); document.addEventListener('keydown', keydown) })
onUnmounted(() => { document.body.style.overflow = previousOverflow; document.removeEventListener('keydown', keydown); previousFocus?.focus({ preventScroll: true }) })
</script>
<template>
  <Teleport to="body"><div class="modal-overlay" @click.self="close"><section ref="dialog" class="account-modal" role="dialog" aria-modal="true" :aria-labelledby="titleId">
    <div class="modal-heading"><div><span class="eyebrow">{{ profile ? 'MY ACCOUNT' : 'USER MANAGEMENT' }}</span><h2 :id="titleId">{{ profile ? 'Profile' : account ? 'แก้ไขผู้ใช้' : 'สร้างผู้ใช้' }}</h2></div><button class="button secondary" type="button" :disabled="busy" aria-label="ปิด" @click="close">×</button></div>
    <form @submit.prevent="save"><p v-if="error" class="config-error" role="alert">{{ error }}</p>
      <label class="input-label">ชื่อ<input v-model="name" required maxlength="120" autocomplete="name" :disabled="busy" /></label>
      <label class="input-label">Email<input v-model="email" type="email" required maxlength="254" autocomplete="off" :readonly="profile" :disabled="busy" /></label>
      <label class="input-label">Role<select v-model="role" :disabled="profile || currentUser.role !== 'admin' || busy"><option value="admin">Admin</option><option value="developer">Developer</option><option value="user">User</option><option value="visitor">Visitor</option></select></label>
      <label v-if="globalAdmin && !profile" class="input-label">Customer หลัก<select v-model="customerId" required :disabled="busy"><option v-for="customer in customers" :key="customer.id" :value="customer.id">{{ customer.name }}</option></select></label>
      <fieldset v-if="globalAdmin && !profile && customerId !== '00000000-0000-4000-8000-000000000001'" class="customer-access-fields" :disabled="busy">
        <legend>Customer ที่เข้าถึงได้</legend>
        <p class="input-help">เลือกได้มากกว่า 1 กลุ่ม โดยใช้ Role เดียวกันทุกกลุ่ม และรวม Customer หลักเสมอ</p>
        <label v-for="customer in accessCustomers" :key="customer.id" class="customer-access-choice"><input v-model="accessCustomerIDs" type="checkbox" :value="customer.id" :disabled="busy || customer.id === customerId" /><span>{{ customer.name }}<small v-if="customer.id === customerId">Customer หลัก</small></span></label>
      </fieldset>
      <p v-if="globalAdmin && !profile && customerId === '00000000-0000-4000-8000-000000000001'" class="input-help">สมาชิก BMSP Admin เข้าถึงทุก Customer ตาม Role โดยอัตโนมัติ</p>
      <p v-if="!profile && currentUser.role === 'developer'" class="input-help">Developer เปลี่ยนสิทธิ์ไม่ได้ ผู้ใช้ใหม่จะมี Role เป็น User</p>
      <label v-if="profile && password" class="input-label">Password ปัจจุบัน<input v-model="currentPassword" type="password" required maxlength="72" autocomplete="current-password" :disabled="busy" /></label>
      <label class="input-label">{{ target ? 'Password ใหม่ (เว้นว่างหากไม่เปลี่ยน)' : 'Password' }}<input v-model="password" type="password" :required="!target" minlength="12" maxlength="72" autocomplete="new-password" :disabled="busy" /></label>
      <label v-if="password || !target" class="input-label">ยืนยัน Password<input v-model="confirmation" type="password" required minlength="12" maxlength="72" autocomplete="new-password" :disabled="busy" /></label>
      <p class="input-help">รหัสผ่านอย่างน้อย 12 ตัวอักษร ไม่เกิน 72 bytes</p>
      <div class="modal-actions"><button class="button secondary" type="button" :disabled="busy" @click="close">ยกเลิก</button><button class="button primary" type="submit" :disabled="busy">{{ busy ? 'กำลังบันทึก…' : 'บันทึก' }}</button></div>
    </form>
  </section></div></Teleport>
</template>
