<script setup>
import { computed, defineAsyncComponent, ref, useId, watch } from 'vue'
import { apiJSON } from '../lib/api.js'
import { sessionStatus, sessionStatusLabel } from '../lib/sessionPolicy.js'
import SearchSelect from './SearchSelect.vue'
const JsonTemplateEditor = defineAsyncComponent(() => import('./JsonTemplateEditor.vue'))
const props = defineProps({ apiBase: String, token: String, templates: { type: Array, default: () => [] }, endpoints: { type: Array, default: () => [] }, templateId: String, receivedMetadatas: String, sampleSession: String, disabled: Boolean })
const emit = defineEmits(['update:templateId', 'metadata'])
const tab = ref('metadata'), ownerID = ref(''), sessionID = ref(''), sessions = ref([]), snapshot = ref(false), loadedSession = ref(null), loading = ref(false), error = ref('')
const tabsID = useId()
let generation = 0, receivedFingerprint = ''
const template = computed(() => props.templates.find(item => item.id === props.templateId))
const owner = computed(() => props.endpoints.find(item => item.id === ownerID.value))
const ownerOptions = computed(() => props.endpoints.map(item => ({ id:item.id, name:item.name, description:item.description || `Token ••••${item.token.slice(-4)}` })))
const templateOptions = computed(() => [{ id:'', name:'ไม่ใช้ template' }, ...props.templates])
const sessionOptions = computed(() => {
  const items = sessions.value.map(item => ({ ...item, id:item.session, name:item.session, description:sessionStatusLabel(item), disabled:sessionStatus(item)!=='active' }))
  if (props.sampleSession && props.receivedMetadatas && owner.value?.token === props.token) {
    const index=items.findIndex(item => item.id === props.sampleSession)
    const captured={ id:props.sampleSession, name:props.sampleSession, description:'Snapshot ของ Session ที่รับล่าสุด', snapshot:true }
    if(index>=0) items[index]=captured; else items.unshift(captured)
  }
  return items
})
const metadatas = computed(() => tab.value === 'metadata' ? (template.value ? JSON.stringify(template.value.metadatas,null,2) : '') : snapshot.value ? props.receivedMetadatas || '' : loadedSession.value ? JSON.stringify(loadedSession.value.metadatas,null,2) : '')
watch(metadatas, value => emit('metadata',value), { immediate:true })
function chooseTemplate(item) { emit('update:templateId',item.id) }
async function loadSessions(selectedOwner) {
  const request=++generation
  loading.value=true; error.value=''
  try {
    const data=await apiJSON(props.apiBase,'/webhook-sessions?token='+encodeURIComponent(selectedOwner.token))
    if(request!==generation) return
    sessions.value=data.filter(item => item.token_key === selectedOwner.token_key)
  } catch(cause) { if(request===generation) { sessions.value=[]; error.value=cause.message } }
  finally { if(request===generation) loading.value=false }
}
function chooseOwner(item) {
  ownerID.value=item.id; sessionID.value=''; loadedSession.value=null; snapshot.value=false; sessions.value=[]
  if(owner.value) loadSessions(owner.value)
}
async function chooseSession(item) {
  if(item.disabled || !owner.value) return
  sessionID.value=''; snapshot.value=false; loadedSession.value=null
  if(item.snapshot) { ++generation; loading.value=false; sessionID.value=item.id; snapshot.value=true; return }
  const selectedOwner=owner.value, request=++generation
  loading.value=true; error.value=''
  try {
    const data=await apiJSON(props.apiBase,'/webhook-sessions/'+item.id+'?token='+encodeURIComponent(selectedOwner.token))
    if(request!==generation) return
    if(data.token_key!==selectedOwner.token_key) throw new Error('Session นี้ไม่ได้ผูกกับ token ของ Webhook ที่เลือก')
    sessionID.value=data.session; loadedSession.value=data
  } catch(cause) { if(request===generation) error.value=cause.message }
  finally { if(request===generation) loading.value=false }
}
function tabKey(event) {
  if(!['ArrowLeft','ArrowRight','Home','End'].includes(event.key)) return
  event.preventDefault(); tab.value=event.key==='Home' ? 'metadata' : event.key==='End' ? 'session' : tab.value==='metadata' ? 'session' : 'metadata'
  event.currentTarget.parentElement.querySelector(`[id="${tabsID}-${tab.value}"]`)?.focus()
}
watch(() => props.token, () => { ++generation; tab.value='metadata'; ownerID.value=''; sessionID.value=''; loadedSession.value=null; snapshot.value=false; sessions.value=[]; loading.value=false; error.value=''; receivedFingerprint=''; emit('metadata',metadatas.value) })
watch([() => props.receivedMetadatas, () => props.sampleSession, () => props.endpoints], () => {
  const fingerprint=`${props.sampleSession || ''}|${props.receivedMetadatas || ''}|${props.endpoints.find(item=>item.token===props.token)?.id || ''}`
  if(fingerprint===receivedFingerprint) return
  receivedFingerprint=fingerprint
  if(!props.receivedMetadatas) { if(snapshot.value) { snapshot.value=false; sessionID.value=''; loadedSession.value=null }; return }
  ++generation; tab.value='session'; snapshot.value=true; sessionID.value=props.sampleSession || ''; loadedSession.value=null
  const receivedOwner=props.endpoints.find(item=>item.token===props.token)
  ownerID.value=receivedOwner?.id || ''
  if(receivedOwner) loadSessions(receivedOwner)
}, { immediate:true })
</script>

<template>
  <section class="attach-metadata configuration-wide" aria-label="Attach metadata">
    <h3>Attach metadata</h3>
    <div class="tester-tabs" role="tablist" aria-label="แหล่ง Attach metadata">
      <button :id="`${tabsID}-metadata`" type="button" role="tab" :aria-selected="tab === 'metadata'" :aria-controls="`${tabsID}-metadata-panel`" :tabindex="tab === 'metadata' ? 0 : -1" :disabled="disabled" @click="tab='metadata'" @keydown="tabKey">Metadata</button>
      <button :id="`${tabsID}-session`" type="button" role="tab" :aria-selected="tab === 'session'" :aria-controls="`${tabsID}-session-panel`" :tabindex="tab === 'session' ? 0 : -1" :disabled="disabled" @click="tab='session'" @keydown="tabKey">Session</button>
    </div>
    <div v-show="tab === 'metadata'" :id="`${tabsID}-metadata-panel`" role="tabpanel" :aria-labelledby="`${tabsID}-metadata`">
      <SearchSelect :options="templateOptions" :model-value="templateId" :disabled="disabled" label="เลือก Metadata template" placeholder="ค้นหา template จากชื่อ" @select="chooseTemplate" />
      <p v-if="templateId && !template" class="input-help">ไม่พบ template ที่เคยเลือก กรุณาเลือกใหม่</p>
    </div>
    <div v-show="tab === 'session'" :id="`${tabsID}-session-panel`" role="tabpanel" :aria-labelledby="`${tabsID}-session`">
      <label class="input-label">ชื่อ Webhook / Token</label>
      <SearchSelect :options="ownerOptions" :model-value="ownerID" :disabled="disabled" label="เลือกชื่อ Webhook ของ Session" placeholder="ค้นหาจากชื่อ Webhook" @select="chooseOwner" />
      <label class="input-label">Session ที่ Register กับ Webhook นี้</label>
      <SearchSelect :options="sessionOptions" :model-value="sessionID" :disabled="disabled || !ownerID || loading" label="เลือก Session ของ Webhook" placeholder="เลือกชื่อ Webhook ก่อน แล้วค้นหา Session UUID" @select="chooseSession" />
      <p v-if="loading" class="input-help" role="status">กำลังโหลด Session…</p><p v-if="error" class="config-error" role="alert">{{ error }}</p>
      <p v-if="snapshot" class="input-help">Snapshot ของ Session ที่รับล่าสุด{{ sampleSession ? ': '+sampleSession : '' }}</p>
    </div>
    <JsonTemplateEditor v-if="metadatas" :model-value="metadatas" metadata-only disabled />
    <p class="input-help">ใช้ metadata ที่เลือกแสดงตัวแปรขาเข้าและ Preview การอ่าน Session ตรงนี้ไม่หักจำนวนครั้ง ส่วนคำขอจริงใช้ metadata ของ Session ที่ส่งมาพร้อม token</p>
  </section>
</template>
