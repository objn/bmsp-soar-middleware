<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import WebhookSetup from './components/WebhookSetup.vue'
import WebhookTester from './components/WebhookTester.vue'
import SessionManagement from './components/SessionManagement.vue'
import MetadataTemplates from './components/MetadataTemplates.vue'
import LoginView from './components/LoginView.vue'
import UserManagement from './components/UserManagement.vue'
import RawFiles from './components/RawFiles.vue'
import CustomerManagement from './components/CustomerManagement.vue'
import AccountModal from './components/AccountModal.vue'
import ThemeToggle from './components/ThemeToggle.vue'
import { apiFetch as fetch, apiJSON, can, setCustomerScope, customerIDs } from './lib/api.js'
const apiBase = (import.meta.env.VITE_API_BASE_URL || '').replace(/\/+$/, '')
const prefixDomain = import.meta.env.PREFIX_DOMAIN || ''
const sessionUser = ref(null), authChecking = ref(true), setupRequired = ref(false), authError = ref(''), showProfile = ref(false), loggingOut = ref(false)
const setupAuthorized = ref(false)
const customerScope = ref(''), customers = ref([])
const globalMember = computed(() => sessionUser.value?.customer_id === '00000000-0000-4000-8000-000000000001')
const canChooseCustomer = computed(() => globalMember.value || customerIDs(sessionUser.value).length > 1)
const accessKey = computed(() => JSON.stringify([sessionUser.value?.id, sessionUser.value?.customer_id, sessionUser.value?.customer_ids]))
async function loadCustomers() { if (!canChooseCustomer.value) return; try { customers.value = await apiJSON(apiBase, '/customers', { headers: { 'X-Customer-ID': '' } }); if (customerScope.value && !customers.value.some(c => c.id === customerScope.value)) changeCustomer('') } catch (cause) { authError.value = cause.message } }
function changeCustomer(id) { setCustomerScope(id); customerScope.value = id; token.value = ''; selectedName.value = ''; testMetadataTemplateId.value = ''; refreshSignal.value++; loadCustomers() }
const canWrite = computed(() => can(sessionUser.value?.role, 'write'))
const canTest = computed(() => can(sessionUser.value?.role, 'test'))
const canUsers = computed(() => can(sessionUser.value?.role, 'users'))
const token = ref('')
const selectedName = ref('')
const testMethod = ref('POST')
const testMetadataTemplateId = ref('')
const refreshSignal = ref(0)
const health = ref('unchecked')
const checking = ref(false)
const setupForm = ref(null)
const healthLabel = computed(() => ({ unchecked: 'ยังไม่ได้ตรวจสอบ', online: 'พร้อมใช้งาน', offline: 'เชื่อมต่อไม่ได้' })[health.value])
const activePage = ref('management')
const pageTitle = computed(() => ({ create: 'Webhook Create', management: 'Webhook Managment', test: 'Webhook Tester', sessions: 'Session Management', metadata: 'Metadata Templates', users: 'User Management', rawFiles: 'Raw Files', customers: 'Customer Management' })[activePage.value])
const pageDescription = computed(() => ({ rawFiles: 'จัดการไฟล์ข้อความและ token สำหรับ API', customers: 'จัดกลุ่มผู้ใช้และสิทธิ์เข้าถึงข้อมูลแยกตาม Customer', create: 'สร้าง token ตั้งค่าปลายทาง และกำหนด body ที่ส่งต่อ', management: 'จัดการรายการ Webhook สร้าง แก้ไข ลบ และเปิดทดสอบ', test: 'กำหนด method, query parameters และ body เพื่อทดสอบ webhook', metadata: 'สร้างและจัดการ Metadata Template สำหรับ Webhook', sessions: 'ค้นหา ตรวจสอบ และจัดการ Session ที่ Register กับ Webhook token', users: 'จัดการบัญชีผู้ใช้และสิทธิ์การใช้งาน' })[activePage.value])
function enforcePage() {
  if (!sessionUser.value) return
  if ((activePage.value === 'create' && !canWrite.value) || (activePage.value === 'test' && !canTest.value) || (activePage.value === 'users' && !canUsers.value)) { activePage.value = 'management'; window.location.hash = '/webhooks' }
}
function syncPage() {
  const [path, query] = window.location.hash.slice(1).split('?')
  activePage.value = path === '/raw-files' ? 'rawFiles' : path === '/customers' ? 'customers' : path === '/metadata-templates' ? 'metadata' : path === '/sessions' ? 'sessions' : path === '/test' ? 'test' : path === '/users' ? 'users' : ['/create', '/settings'].includes(path) ? 'create' : 'management'
  if (path === '/test' && query) {
    const params = new URLSearchParams(query)
    token.value = params.get('token') || ''
    selectedName.value = params.get('name') || ''
    testMethod.value = params.get('method') === 'GET' ? 'GET' : 'POST'
    testMetadataTemplateId.value = params.get('metadata_template_id') || ''
  }
  enforcePage()
}
syncPage()
function openCreate() { if (!canWrite.value) return; activePage.value = 'create'; window.location.hash = '/create' }
function createWebhook() { setupForm.value?.reset(); openCreate() }
function testKey(item) {
  if (!canTest.value) return
  const url = new URL(window.location.href)
  url.hash = '/test?' + new URLSearchParams({ token: item.token || '', name: item.name || '', method: item.method || 'POST', metadata_template_id: item.metadata_template_id || '' })
  window.open(url.href, '_blank', 'noopener,noreferrer')
}
function authenticated(user) { sessionUser.value = user; setupRequired.value = false; authChecking.value = false; authError.value = ''; syncPage(); checkHealth() }
function expired() { sessionUser.value = null; showProfile.value = false; customerScope.value = ''; setCustomerScope(); customers.value = [] }
async function boot() {
  authChecking.value = true; authError.value = ''
  try { authenticated(await apiJSON(apiBase, '/auth/me')) }
  catch (cause) {
    if (cause.status !== 401) authError.value = cause.message
    try { const status = await apiJSON(apiBase, '/auth/status'); setupRequired.value = status.setup_required; setupAuthorized.value = status.setup_authorized } catch (error) { authError.value = error.message }
  } finally { authChecking.value = false }
}
async function refreshSession() {
  if (!sessionUser.value) return
  try { sessionUser.value = await apiJSON(apiBase, '/auth/me') } catch (cause) { if (cause.status === 401) expired() }
}
async function logout() {
  if (loggingOut.value) return
  loggingOut.value = true
  try { await apiJSON(apiBase, '/auth/logout', { method: 'POST' }); expired() } catch (cause) { authError.value = cause.message } finally { loggingOut.value = false }
}
function profileSaved(user) { sessionUser.value = user; showProfile.value = false }
watch(() => sessionUser.value?.role, enforcePage)
watch(accessKey, () => { if (customerScope.value && !globalMember.value && !customerIDs(sessionUser.value).includes(customerScope.value)) { setCustomerScope(); customerScope.value = '' }; customers.value = []; loadCustomers() })
async function checkHealth() {
  if (checking.value) return
  checking.value = true
  try {
    if (!apiBase) throw new Error('Missing API URL')
    const response = await fetch(`${apiBase}/health`, { signal: AbortSignal.timeout(8000) })
    const data = await response.json()
    health.value = response.ok && data.status === 'ok' ? 'online' : 'offline'
  } catch {
    health.value = 'offline'
  } finally {
    checking.value = false
  }
}


onMounted(() => { boot(); window.addEventListener('hashchange', syncPage); window.addEventListener('session-expired', expired); window.addEventListener('focus', refreshSession) })
onUnmounted(() => { window.removeEventListener('hashchange', syncPage); window.removeEventListener('session-expired', expired); window.removeEventListener('focus', refreshSession) })
</script>
<template>
  <ThemeToggle />
  <div v-if="authChecking" class="auth-loading" role="status">กำลังตรวจสอบการเข้าสู่ระบบ…</div>
  <LoginView v-else-if="!sessionUser" :api-base="apiBase" :setup-required="setupRequired" :setup-authorized="setupAuthorized" :error="authError" @authenticated="authenticated" @refresh="boot" @verified="setupAuthorized = true" @setup-expired="setupAuthorized = false" />
  <div v-else :key="accessKey + sessionUser.role + customerScope" class="app-shell">
    <aside class="sidebar">
      <a class="brand" href="#/webhooks"><span class="brand-mark">B</span><span>BMSP<span class="brand-sub">SOAR MIDDLEWARE</span></span></a>
      <label v-if="canChooseCustomer" class="workspace-customer">Customer<select :value="customerScope" @change="changeCustomer($event.target.value)"><option value="">{{ globalMember ? 'ทุก Customer' : 'ทุก Customer ที่เข้าถึงได้' }}</option><option v-for="customer in customers" :key="customer.id" :value="customer.id">{{ customer.name }}</option></select></label>
      <div class="workspace-label">WORKSPACE</div>
      <a v-if="canWrite" class="nav-item" :class="{ active: activePage === 'create' }" href="#/create" :aria-current="activePage === 'create' ? 'page' : undefined" @click.prevent="createWebhook">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><path d="m8 7-5 5 5 5m8-10 5 5-5 5m-3-13-2 16"/></svg>
        Webhook Create
      </a>
      <a class="nav-item" :class="{ active: activePage === 'management' }" href="#/webhooks" :aria-current="activePage === 'management' ? 'page' : undefined"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 10h18M9 10v10"/></svg>Webhook Managment</a>
      <a v-if="canTest" class="nav-item" :class="{ active: activePage === 'test' }" href="#/test" :aria-current="activePage === 'test' ? 'page' : undefined"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><path d="M9 3h6m-5 0v6l-5 9a2 2 0 0 0 2 3h10a2 2 0 0 0 2-3l-5-9V3M8 15h8"/></svg>Webhook Tester</a>
      <a class="nav-item" :class="{ active: activePage === 'sessions' }" href="#/sessions" :aria-current="activePage === 'sessions' ? 'page' : undefined"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="2"/><path d="M7 9h10M7 13h4M7 17h7"/></svg>Session Management</a>
      <a class="nav-item" :class="{ active: activePage === 'metadata' }" href="#/metadata-templates" :aria-current="activePage === 'metadata' ? 'page' : undefined"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><path d="M7 3H4v18h3m10-18h3v18h-3M10 8h4m-4 4h4m-4 4h4"/></svg>Metadata Templates</a>
      <a class="nav-item" :class="{ active: activePage === 'rawFiles' }" href="#/raw-files"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><path d="M14 3H5v18h14V8zM14 3v6h5M8 13h8m-8 4h8"/></svg>Raw Files</a>
      <a class="nav-item" :class="{ active: activePage === 'customers' }" href="#/customers"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><path d="M3 21V7h12v14M7 7V3h14v18M6 11h6m-6 4h6m5-8h1m-1 4h1m-1 4h1M9 18v3"/></svg>Customer Management</a>
      <a v-if="canUsers" class="nav-item" :class="{ active: activePage === 'users' }" href="#/users"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><circle cx="9" cy="8" r="3"/><path d="M3 21v-3a6 6 0 0 1 12 0v3m1-16a3 3 0 0 1 0 6m2 3a5 5 0 0 1 3 4v3"/></svg>User Management</a>
      <div class="sidebar-footer account-footer"><button class="profile-trigger" type="button" @click="showProfile = true"><span class="avatar">{{ sessionUser.name.slice(0,2).toUpperCase() }}</span><span>{{ sessionUser.name }}<small>{{ sessionUser.role }} · Profile</small></span></button><button class="logout-button" type="button" :disabled="loggingOut" @click="logout">{{ loggingOut ? 'กำลังออก…' : 'ออกจากระบบ' }}</button></div>
    </aside>

    <div class="main-shell">
      <header class="topbar"><div><span class="breadcrumb">Workspace</span><span class="slash">/</span>{{ pageTitle }}</div><span class="version">v0.1.0</span></header>
      <main id="webhook">
        <p v-if="authError" class="config-error" role="alert">{{ authError }}</p>
        <div class="page-heading"><div><div class="eyebrow">INTEGRATION TOOLS</div><h1>{{ pageTitle }}<span>.</span></h1><p>{{ pageDescription }}</p></div><span class="stack-tag">Vue 3 + Go</span></div>

        <section v-if="activePage === 'test'" class="connection-card" aria-label="Backend connection">
          <div class="connection-icon"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true"><rect x="4" y="3" width="16" height="7" rx="2"/><rect x="4" y="14" width="16" height="7" rx="2"/><path d="M7 6.5h2m-2 11h2"/></svg></div>
          <div class="connection-info"><span class="field-label">BACKEND CONNECTION</span><code>{{ apiBase || 'ยังไม่ได้กำหนด API URL' }}</code></div>
          <span class="connection-status" :class="health" role="status"><i></i>{{ checking ? 'กำลังตรวจสอบ…' : healthLabel }}</span>
          <button class="button secondary" type="button" :disabled="checking" @click="checkHealth">{{ checking ? 'กำลังตรวจสอบ…' : 'ตรวจสอบการเชื่อมต่อ' }}</button>
        </section>

        <WebhookSetup ref="setupForm" :user-role="sessionUser.role" :view="activePage" :api-base="apiBase" :prefix-domain="prefixDomain" :active="activePage === 'create'" :refresh-signal="refreshSignal" @test-key="testKey" @edit-key="openCreate" @create-key="openCreate" />
        <WebhookTester v-if="canTest" v-show="activePage === 'test'" :api-base="apiBase" :initial-token="token" :initial-method="testMethod" :initial-metadata-template-id="testMetadataTemplateId" :selected-name="selectedName" @received="refreshSignal++" />
        <MetadataTemplates v-if="activePage === 'metadata'" :api-base="apiBase" :user-role="sessionUser.role" />
        <SessionManagement v-if="activePage === 'sessions'" :api-base="apiBase" :user-role="sessionUser.role" />
        <UserManagement v-if="activePage === 'users' && canUsers" :api-base="apiBase" :current-user="sessionUser" @updated-self="sessionUser = $event" />
        <RawFiles v-if="activePage === 'rawFiles'" :api-base="apiBase" :prefix-domain="prefixDomain" :user-role="sessionUser.role" />
        <CustomerManagement v-if="activePage === 'customers'" :api-base="apiBase" :current-user="sessionUser" @updated-self="sessionUser = $event" @changed="loadCustomers" />
        <footer class="page-footer"><span>BMSP SOAR Middleware</span><span>Integration starts here.</span></footer>
      </main>
    </div>
  </div>
  <AccountModal v-if="showProfile && sessionUser" profile :api-base="apiBase" :current-user="sessionUser" @close="showProfile = false" @saved="profileSaved" />
</template>
