<script setup>
import { computed, ref } from 'vue'
import { apiJSON } from '../lib/api.js'
const props = defineProps({ apiBase: String, setupRequired: Boolean, setupAuthorized: Boolean, error: String })
const emit = defineEmits(['authenticated', 'refresh', 'verified', 'setup-expired'])
const name = ref(''), email = ref(''), password = ref(''), confirmPassword = ref(''), busy = ref(false), loginError = ref('')
const secret = ref('')
const needsSecret = computed(() => props.setupRequired && !props.setupAuthorized)
async function verifySecret() {
  if (busy.value) return
  busy.value = true; loginError.value = ''
  try {
    await apiJSON(props.apiBase, '/auth/setup/verify', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ secret: secret.value }) })
    secret.value = ''; emit('verified')
  } catch (cause) { loginError.value = cause.message; if (cause.status === 409) emit('refresh') }
  finally { busy.value = false }
}
async function submit() {
  if (busy.value || needsSecret.value) return
  loginError.value = ''
  if (props.setupRequired && password.value !== confirmPassword.value) { loginError.value = 'ยืนยันรหัสผ่านไม่ตรงกัน'; return }
  busy.value = true
  try {
    const input = props.setupRequired ? { name: name.value, email: email.value, password: password.value } : { email: email.value, password: password.value }
    const user = await apiJSON(props.apiBase, props.setupRequired ? '/auth/setup' : '/auth/login', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(input) })
    password.value = ''; confirmPassword.value = ''; emit('authenticated', user)
  } catch (cause) { loginError.value = cause.message; if (cause.status === 409 && props.setupRequired) emit('refresh'); if (cause.status === 403 && props.setupRequired) { password.value = ''; confirmPassword.value = ''; emit('setup-expired') } }
  finally { busy.value = false }
}
</script>
<template>
  <main class="login-page">
    <section class="login-brand"><a class="brand" href="#"><span class="brand-mark">B</span><span>BMSP<span class="brand-sub">SOAR MIDDLEWARE</span></span></a><div><div class="eyebrow">INTEGRATION WORKSPACE</div><h1>Connect.<br>Receive.<br><span>Automate.</span></h1><p>จัดการ Webhook และการเชื่อมต่อระบบ</p></div><small>BMSP SOAR Middleware</small></section>
    <section class="login-form-panel"><div class="login-form-content"><div class="eyebrow">WELCOME TO BMSP</div><h2>{{ needsSecret ? 'Verify SECRET' : setupRequired ? 'Register' : 'Login' }}</h2><p>{{ needsSecret ? 'กรอก SECRET จาก .env เพื่อเข้า Register' : setupRequired ? 'ตั้งค่าบัญชีผู้ดูแลระบบเพื่อเริ่มใช้งาน' : 'เข้าสู่ระบบเพื่อใช้งานพื้นที่ทำงานของคุณ' }}</p>
      <p v-if="error || loginError" class="config-error" role="alert">{{ loginError || error }}</p>
      <form v-if="needsSecret" @submit.prevent="verifySecret"><label class="input-label">SECRET<input v-model="secret" type="password" required maxlength="512" autocomplete="off" :disabled="busy" /></label><button class="button primary" type="submit" :disabled="busy || !!error">{{ busy ? 'กำลังตรวจสอบ…' : 'ยืนยัน SECRET' }}</button><button v-if="error" class="button secondary" type="button" @click="emit('refresh')">ลองเชื่อมต่ออีกครั้ง</button></form>
      <form v-else @submit.prevent="submit">
        <label v-if="setupRequired" class="input-label">ชื่อ<input v-model="name" required maxlength="120" autocomplete="name" :disabled="busy" /></label>
        <label class="input-label">Email<input v-model="email" type="email" required maxlength="254" autocomplete="username" :disabled="busy" /></label>
        <label class="input-label">Password<input v-model="password" type="password" required :minlength="setupRequired ? 12 : undefined" maxlength="72" :autocomplete="setupRequired ? 'new-password' : 'current-password'" :disabled="busy" /></label>
        <label v-if="setupRequired" class="input-label">ยืนยัน Password<input v-model="confirmPassword" type="password" required minlength="12" maxlength="72" autocomplete="new-password" :disabled="busy" /></label>
        <p v-if="setupRequired" class="input-help">รหัสผ่านอย่างน้อย 12 ตัวอักษร ไม่เกิน 72 bytes</p>
        <button class="button primary" type="submit" :disabled="busy || !!error">{{ busy ? 'กำลังดำเนินการ…' : setupRequired ? 'Register' : 'เข้าสู่ระบบ' }}</button>
        <button v-if="error" class="button secondary" type="button" @click="emit('refresh')">ลองเชื่อมต่ออีกครั้ง</button>
      </form>
    </div></section>
  </main>
</template>
