<script setup>
import { apiFetch } from '../lib/api.js'
import { computed, defineAsyncComponent, onMounted, ref, watch } from 'vue'
import { apiJSON } from '../lib/api.js'
import { parseMetadata, metadataDiagnostics } from '../lib/session.js'
import { buildSessionPolicy } from '../lib/sessionPolicy.js'
import SearchSelect from './SearchSelect.vue'
import SessionPolicyFields from './SessionPolicyFields.vue'
const JsonTemplateEditor = defineAsyncComponent(() => import('./JsonTemplateEditor.vue'))
const props = defineProps({ apiBase: String, initialToken: String, initialMetadataTemplateId: String })
const emit = defineEmits(['registered', 'use-session'])
const token = ref(props.initialToken || ''), metadata = ref('{}'), policy = ref({ expiration_mode: 'unlimited', max_uses: 1 })
const templates = ref([]), templateID = ref(''), busy = ref(false), error = ref(''), loadError = ref(''), result = ref(null), registered = ref(null)
let generation = 0
watch(() => props.initialToken, value => { token.value = value || '' })
watch([token, metadata, policy], () => { ++generation; registered.value = null; result.value = null }, { deep: true })
function chooseTemplate(item) { templateID.value = item.id; metadata.value = JSON.stringify(item.metadatas,null,2) }
async function loadTemplates() {
  loadError.value = ''
  try { templates.value = await apiJSON(props.apiBase,'/session-templates'); const item=templates.value.find(t=>t.id===props.initialMetadataTemplateId); if (item && metadata.value==='{}') chooseTemplate(item) }
  catch (cause) { loadError.value=cause.message }
}
const validationError = computed(() => {
  if (metadataDiagnostics(metadata.value).length) return 'กรุณาตรวจ Metadata JSON'
  try { buildSessionPolicy(policy.value); return '' } catch (cause) { return cause.message }
})
const payload = computed(() => { try { return { metadatas: parseMetadata(metadata.value), ...buildSessionPolicy(policy.value) } } catch { return null } })
const displayURL = computed(() => `${props.apiBase}/webhook/sessions?token=••••`)
async function submit() {
  if (busy.value) return
  error.value = ''; result.value = null; registered.value = null
  if (!token.value.trim()) { error.value='ต้องระบุ Webhook token ก่อน Register Session'; return }
  if (validationError.value) { error.value=validationError.value; return }
  if (!props.apiBase) { error.value='กรุณากำหนด API URL'; return }
  busy.value = true
  const requestGeneration=generation, ownerToken=token.value.trim(), started=performance.now()
  try {
    const response=await apiFetch(`${props.apiBase}/webhook/sessions?${new URLSearchParams({token:ownerToken})}`, { method:'POST', headers:{'Content-Type':'application/json',Accept:'application/json'}, body:JSON.stringify(payload.value), signal:AbortSignal.timeout(15000) })
    const text=await response.text(); let data=null, body=text
    try { data=JSON.parse(text); body=JSON.stringify(data,null,2) } catch { /* Preserve raw responses. */ }
    if (requestGeneration!==generation) return
    result.value={ status:response.status, ok:response.ok, body, duration:Math.round(performance.now()-started) }
    if (response.ok && data?.session) { registered.value={...data,token:ownerToken}; emit('registered',registered.value) }
  } catch(cause) { error.value=cause.name==='TimeoutError' ? 'หมดเวลารอการตอบกลับจาก Backend' : 'เชื่อมต่อ Backend ไม่สำเร็จ' }
  finally { busy.value=false }
}
watch([templates, () => props.initialMetadataTemplateId], () => { const item=templates.value.find(t=>t.id===props.initialMetadataTemplateId); if(item && !templateID.value && metadata.value==='{}') chooseTemplate(item) })
onMounted(loadTemplates)
</script>
<template>
  <div class="session-register">
    <div class="info-note tester-intro"><span class="info-symbol">i</span><p>ทดสอบ POST JSON เพื่อ Register Session กับ token ของ Webhook ที่บันทึกแล้ว จะได้ UUID กลับมาโดยไม่ส่งข้อมูลไปปลายทาง</p></div>
    <div class="console-grid">
      <section class="panel request-panel"><div class="panel-title"><h2>Session Register</h2><span class="muted-label">REQUEST</span></div>
        <form @submit.prevent="submit">
          <label class="input-label" for="register-token">Webhook token</label><input id="register-token" v-model="token" required :disabled="busy" autocomplete="off" placeholder="Token ของ Webhook ที่บันทึกแล้ว" />
          <p class="input-help">ต้องมี token ผูกกับ Session เสมอ ไม่สามารถ Register Session ลอยได้</p>
          <SearchSelect :options="templates" :model-value="templateID" :disabled="busy" label="ค้นหา Template สำหรับ Session Register" placeholder="ค้นหา Metadata Template จากชื่อ" @select="chooseTemplate" />
          <p v-if="loadError" class="config-error" role="alert">{{ loadError }}</p>
          <JsonTemplateEditor v-model="metadata" metadata-only :disabled="busy" />
          <SessionPolicyFields v-model="policy" :disabled="busy" />
          <p v-if="validationError" class="config-error" role="status">{{ validationError }}</p>
          <div class="request-destination"><span>POST</span><code>{{ displayURL }}</code></div>
          <details v-if="payload"><summary>JSON ที่จะส่ง Register</summary><pre class="details-json">{{ JSON.stringify(payload,null,2) }}</pre></details>
          <button class="button primary send-button" type="submit" :disabled="busy || !token.trim() || !!validationError">{{ busy ? 'กำลัง Register…' : 'Register Session' }}</button>
        </form>
      </section>
      <section class="panel response-panel" aria-live="polite" :aria-busy="busy"><div class="panel-title"><h2>ผลการ Register</h2><span class="muted-label">RESPONSE</span></div>
        <div v-if="error" class="request-error" role="alert">{{ error }}</div>
        <template v-else-if="result"><div class="result-meta"><span class="status-badge" :class="{failure:!result.ok}">HTTP {{ result.status }}</span><span>{{ result.duration }} ms</span></div><pre class="response-code">{{ result.body }}</pre><button v-if="registered" class="button secondary use-registered-session" type="button" @click="emit('use-session',registered)">ใช้ Session นี้ในแท็บ Webhook</button></template>
        <div v-else class="empty-response"><h3>{{ busy ? 'กำลังรอผล Register' : 'พร้อม Register Session' }}</h3><p>เลือก token, Metadata JSON และอายุ Session แล้วกด Register</p></div>
      </section>
    </div>
  </div>
</template>
