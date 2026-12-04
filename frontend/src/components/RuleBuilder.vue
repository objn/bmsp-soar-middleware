<script setup>
import { computed, onUnmounted, provide, ref, shallowRef, watch } from 'vue'
import { apiFetch } from '../lib/api.js'
import { emptyRuleSet, newRuleBlock, readRuleSample, pointerValue, ruleFields, countComparisons, ruleValidation } from '../lib/ruleBuilder.js'
import SearchSelect from './SearchSelect.vue'
import RuleConditionEditor from './RuleConditionEditor.vue'
import RuleTraceView from './RuleTraceView.vue'

const props=defineProps({modelValue:Object,apiBase:String,sampleBody:String,metadatas:String,contextKey:String,disabled:Boolean,applyResult:Boolean})
const emit=defineEmits(['update:modelValue','update:applyResult','result','validity'])
const blocks=computed(()=>props.modelValue?.blocks || [])
const body=computed(()=>readRuleSample(props.sampleBody)), metadata=computed(()=>readRuleSample(props.metadatas || '{}'))
const globalFields=computed(()=>ruleFields(body.value,metadata.value).filter(field=>field.source!=='item'))
const activeBlock=ref(''), activeOperand=ref(''), fieldSetter=shallowRef(null), fieldNotice=ref('')
provide('rule-field-picker',{active:activeOperand,activate:(id,setter)=>{activeOperand.value=id;fieldSetter.value=setter;fieldNotice.value=''},release:id=>{if(activeOperand.value===id){activeOperand.value='';fieldSetter.value=null}}})
const currentBlock=computed(()=>blocks.value.find(block=>block.id===activeBlock.value) || blocks.value[0])
function fieldsFor(block) {
  if(block?.target.kind!=='array') return globalFields.value
  const values=pointerValue(block.target.source==='metadatas' ? metadata.value : body.value,block.target.pointer)
  const merged=new Map()
  for(const sample of Array.isArray(values) && values.length ? values.slice(0,10) : [undefined]) for(const field of ruleFields(body.value,metadata.value,sample)) if(!merged.has(field.id)) merged.set(field.id,field)
  return [...merged.values()]
}
const displayedFields=computed(()=>props.applyResult && debug.value
  ? ruleFields(readRuleSample(debug.value.body),debug.value.metadatas).filter(field=>field.source!=='item')
  : fieldsFor(currentBlock.value))
const remaining=computed(()=>100-blocks.value.reduce((sum,block)=>sum+countComparisons(block.condition),0))
const validation=computed(()=>ruleValidation(props.modelValue || emptyRuleSet()))
const debug=ref(null), busy=ref(false), error=ref(''), playing=ref(false), step=ref(-1), dragging=ref('')
let generation=0, debounce=null, animation=null, controller=null
function stop() { clearInterval(animation); animation=null; playing.value=false }
function next() { if(!debug.value?.trace?.length) return; step.value=Math.min(step.value+1,debug.value.trace.length-1); if(step.value===debug.value.trace.length-1) stop() }
function play() {
  if(!debug.value?.trace?.length) return
  stop(); step.value=-1
  if(typeof window!=='undefined' && window.matchMedia?.('(prefers-reduced-motion: reduce)').matches) { step.value=debug.value.trace.length-1; return }
  playing.value=true; next(); if(playing.value) animation=setInterval(next,450)
}
function update(blockList) { emit('update:modelValue',{version:1,blocks:blockList}) }
function change(index,value) { const items=[...blocks.value]; items[index]={...items[index],...value}; update(items) }
function add() { const block=newRuleBlock(); activeBlock.value=block.id; update([...blocks.value,block]) }
function move(index,to) { if(to<0 || to>=blocks.value.length) return; const items=[...blocks.value]; const [item]=items.splice(index,1);items.splice(to,0,item);update(items) }
function drop(index) { const from=blocks.value.findIndex(block=>block.id===dragging.value); if(from>=0) move(from,index); dragging.value='' }
function targetKind(index,event) {
  const block=blocks.value[index], array=event.target.value==='array', field=globalFields.value.find(field=>field.type==='array')
  const target=array ? {kind:'array',source:field?.source || 'body',pointer:field?.pointer || ''} : {kind:'request'}
  const node=block.condition
  if(array && node.kind==='group' && node.children.length===1 && node.children[0].operator==='exists' && node.children[0].left.pointer==='') change(index,{target,condition:{...node,children:[{...node.children[0],left:{kind:'field',source:'item',pointer:''}}]}})
  else change(index,{target})
}
function arrayOptions(block) {
  const options=globalFields.value.filter(field=>field.type==='array')
  const id=JSON.stringify([block.target.source,block.target.pointer])
  if(!options.some(field=>field.id===id)) options.push({id,name:`${block.target.source}#${block.target.pointer}`,description:'ไม่พบ array นี้ในตัวอย่างปัจจุบัน',source:block.target.source,pointer:block.target.pointer})
  return options
}
function chooseField(field) { if(fieldSetter.value && !props.disabled) fieldSetter.value(field); else fieldNotice.value='เลือกฝั่งซ้ายหรือขวาใน Rule ก่อน แล้วคลิกตัวแปร' }
function traceFor(id) { return debug.value?.trace?.find(trace=>trace.id===id) }
const stepName=status=>({continue:'ไปต่อ',skipped:'หยุดส่ง',disabled:'ปิดใช้งาน',not_evaluated:'ไม่ได้ประเมิน',error:'ข้อมูลไม่ถูกต้อง'})[status] || status
async function evaluate() {
  clearTimeout(debounce); stop(); controller?.abort(); const request=++generation
  if(validation.value) { error.value=validation.value; return }
  busy.value=true; error.value=''; debug.value=null; emit('result',null); step.value=-1
  controller=new AbortController()
  try {
    const response=await apiFetch(props.apiBase+'/api/v1/webhook-rule-preview',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({rules:props.modelValue || emptyRuleSet(),sample_body:props.sampleBody || '',metadatas:metadata.value || {}}),signal:AbortSignal.any([controller.signal,AbortSignal.timeout(10000)])})
    const data=await response.json(); if(request!==generation) return
    if(!response.ok) { debug.value=data.result || null; error.value=data.error || 'ประเมิน Rule ไม่สำเร็จ' } else debug.value=data
    emit('result',debug.value)
  } catch(cause) { if(request===generation && cause.name!=='AbortError') error.value=cause.message }
  finally { if(request===generation) busy.value=false }
}
function invalidate() {
  ++generation; controller?.abort(); clearTimeout(debounce); stop(); debug.value=null; step.value=-1; error.value=''; busy.value=false; emit('result',null)
  emit('validity',!validation.value)
  if(!validation.value && props.sampleBody && props.apiBase) debounce=setTimeout(evaluate,400)
}
watch([()=>props.modelValue,()=>props.sampleBody,()=>props.metadatas],invalidate,{deep:true,immediate:true})
watch(()=>props.contextKey,()=>{emit('update:applyResult',false);activeBlock.value='';activeOperand.value='';fieldSetter.value=null;invalidate()})
onUnmounted(()=>{++generation;controller?.abort();clearTimeout(debounce);stop()})
</script>

<template>
  <section class="rule-builder configuration-wide" aria-label="Rule Builder">
    <div class="rule-heading"><div><h3>Rule</h3><p class="input-help">ต่อบล็อกจากซ้ายไปขวา · Pass เก็บค่าที่ตรง · Block ตัดค่าที่ตรง · ฟิลด์อื่นส่งผ่านตามเดิม</p></div><button class="button secondary" type="button" :disabled="disabled || blocks.length>=20 || remaining<=0" @click="add">เพิ่ม Rule</button></div>
    <div class="json-workspace rule-workspace">
      <aside class="variable-panel" aria-label="ตัวแปรสำหรับ Rule"><div class="json-panel-heading"><strong>{{ applyResult && debug ? 'ตัวแปรหลัง Rule' : 'ตัวแปรขาเข้า' }}</strong><span>เลือกฝั่งใน Rule แล้วคลิกตัวแปร</span></div><p v-if="fieldNotice" class="input-help">{{ fieldNotice }}</p><p v-if="!displayedFields.length" class="variable-empty">รับ JSON หรือเลือก Attach metadata เพื่อดูตัวอย่าง</p>
        <div class="variable-list"><div v-for="field in displayedFields" :key="field.id" class="variable-row" :style="{paddingLeft:`${12+Math.min(field.depth || 0,8)*12}px`}"><button class="variable-reference" type="button" :disabled="disabled" @click="chooseField(field)">{{ field.name }}</button><code class="variable-value">{{ field.description }}</code></div></div>
      </aside>
      <div class="rule-block-list">
        <p v-if="!blocks.length" class="variable-empty">ยังไม่มี Rule — ส่งทุกคำขอ</p>
        <article v-for="(block,index) in blocks" :key="block.id" class="rule-block" :class="{'rule-step-active':debug?.trace?.[step]?.id===block.id,'rule-block-disabled':block.enabled===false}" @focusin="activeBlock=block.id" @pointerdown="activeBlock=block.id" @dragover.prevent @drop.prevent="drop(index)">
          <div class="rule-block-heading"><button type="button" class="button secondary rule-drag" :draggable="!disabled" :disabled="disabled" aria-label="ลากจัดลำดับ Rule" @dragstart="dragging=block.id; $event.dataTransfer.setData('text/plain',block.id)" @dragend="dragging=''">⠿</button><strong>Rule {{ index+1 }}</strong><input :value="block.name" maxlength="120" :disabled="disabled" placeholder="ชื่อ Rule" @input="change(index,{name:$event.target.value})" /><label class="rule-enable"><input type="checkbox" :checked="block.enabled!==false" :disabled="disabled" @change="change(index,{enabled:$event.target.checked})" />เปิด</label></div>
          <div class="configuration-actions"><button class="button secondary" type="button" :disabled="disabled || index===0" @click="move(index,index-1)">ขึ้น</button><button class="button secondary" type="button" :disabled="disabled || index===blocks.length-1" @click="move(index,index+1)">ลง</button><button class="button secondary" type="button" :disabled="disabled" @click="update(blocks.filter((_,i)=>i!==index))">ลบ Rule</button></div>
          <details class="rule-target-options"><summary>ขอบเขตขั้นสูง · {{ block.target.kind==='array' ? 'กรอง array ที่เลือก' : 'อัตโนมัติจากตัวแปร' }}</summary>
          <label class="input-label">ทำกับ<select class="tester-select" :value="block.target.kind" :disabled="disabled" @change="targetKind(index,$event)"><option value="request">อัตโนมัติ — in / not in กรอง array ฝั่งซ้าย</option><option value="array">เลือก array และใช้ตัวแปร item</option></select></label>
          <SearchSelect v-if="block.target.kind==='array'" :options="arrayOptions(block)" :model-value="JSON.stringify([block.target.source,block.target.pointer])" :disabled="disabled" label="Array ที่ Rule จะกรอง" placeholder="เลือก array จาก body หรือ metadatas" @select="change(index,{target:{kind:'array',source:$event.source,pointer:$event.pointer}})" />
          </details>
          <div class="rule-sentence">
            <RuleConditionEditor :model-value="block.condition" :fields="fieldsFor(block)" :item-scope="block.target.kind==='array'" :disabled="disabled" :remaining="remaining" @update:model-value="change(index,{condition:$event})" />
            <label class="rule-action input-label">will<select class="tester-select" :value="block.action" :disabled="disabled" @change="change(index,{action:$event.target.value})"><option value="pass">Pass</option><option value="block">Block</option></select></label>
          </div>
          <p class="input-help">in / not in บน array กรองเฉพาะค่าฝั่งซ้าย ฟิลด์อื่นคงเดิม · เงื่อนไขค่าเดี่ยวหรือหลายข้อใช้ตัดสินทั้งคำขอ · ขอบเขต array ขั้นสูงหยุดส่งเมื่อไม่เหลือรายการ</p>
          <details v-if="traceFor(block.id)" class="rule-step-debug" :open="debug?.trace?.[step]?.id===block.id"><summary>{{ stepName(traceFor(block.id).status) }} · เข้า {{ traceFor(block.id).input_count }} → เหลือ {{ traceFor(block.id).output_count }} · ตรง {{ traceFor(block.id).matched_count }} · ตัด {{ traceFor(block.id).removed_count }}</summary><p>{{ traceFor(block.id).reason }}</p><div class="rule-debug-values"><div><strong>ก่อน Rule</strong><pre>{{ JSON.stringify(traceFor(block.id).input,null,2) }}</pre></div><div><strong>หลัง Rule</strong><pre>{{ JSON.stringify(traceFor(block.id).output,null,2) }}</pre></div></div><details v-for="item in traceFor(block.id).items" :key="item.index"><summary>{{ item.index<0 ? 'คำขอทั้งหมด' : 'รายการ '+item.index }} · {{ item.matched ? 'ตรงเงื่อนไข' : 'ไม่ตรง' }} → {{ item.kept ? 'เก็บ / ไปต่อ' : 'ตัดออก / หยุด' }}</summary><RuleTraceView :trace="item.condition" :condition="block.condition" /></details><p v-if="traceFor(block.id).truncated" class="input-help">แสดงตัวอย่างบางส่วน ดูจำนวนรวมจากสรุปด้านบน</p></details>
        </article>
      </div>
    </div>
    <p v-if="validation" class="config-error" role="alert">{{ validation }}</p><p v-if="error" class="config-error" role="alert">{{ error }}</p>
    <div class="rule-debug-controls configuration-actions"><button class="button secondary" type="button" :disabled="disabled || busy || !!validation" @click="evaluate">{{ busy ? 'กำลังประเมิน…' : 'ทดสอบ Rule' }}</button><button class="button secondary" type="button" :disabled="!debug?.trace?.length || playing" @click="play">เล่นลำดับ</button><button class="button secondary" type="button" :disabled="!playing" @click="stop">หยุด</button><button class="button secondary" type="button" :disabled="!debug?.trace?.length || playing" @click="next">ขั้นถัดไป</button><span v-if="debug" role="status">{{ debug.status==='pass' ? 'ผ่าน → ส่งต่อได้' : debug.status==='skipped' ? 'หยุดส่ง → ไม่มี JSON ส่งจริง' : 'ข้อมูลไม่ถูกต้อง' }}</span></div>
    <div v-if="debug?.trace?.length" class="rule-flow" :class="{'rule-flow-playing':playing}" aria-label="ลำดับผล Rule"><span>Input</span><template v-for="(trace,index) in debug.trace" :key="trace.id"><span class="rule-flow-arrow">→</span><button type="button" :class="{'rule-flow-current':index===step}" @click="stop();step=index">{{ trace.name || 'Rule '+(index+1) }} · {{ trace.output_count }} · {{ stepName(trace.status) }}</button></template></div>
    <label class="rule-preview-toggle"><input type="checkbox" :checked="applyResult" :disabled="disabled" @change="emit('update:applyResult',$event.target.checked)" />ใช้ผล Rule กับตัวอย่าง JSON ขาออก</label>
    <p class="input-help">{{ applyResult ? 'ตัวแปรและ Preview ใช้ข้อมูลหลัง Rule' : 'กำลังช่วย map จากข้อมูลก่อน Rule' }} · การยิง webhook จริงใช้ Rule เสมอ · Debug ไม่ส่งข้อมูลไปปลายทางและไม่หักจำนวนครั้งของ Session</p>
  </section>
</template>
