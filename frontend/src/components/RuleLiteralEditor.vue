<script setup>
import { computed, ref } from 'vue'
const props=defineProps({modelValue:null,disabled:Boolean,depth:{type:Number,default:0}})
const emit=defineEmits(['update:modelValue'])
const error=ref('')
const type=computed(()=>props.modelValue===null ? 'null' : Array.isArray(props.modelValue) ? 'array' : typeof props.modelValue)
function changeType(event) { const value=event.target.value; emit('update:modelValue',value==='array' ? [] : value==='object' ? {} : value==='number' ? 0 : value==='boolean' ? false : value==='null' ? null : '') }
function setEntry(key,value) { const next=Array.isArray(props.modelValue) ? [...props.modelValue] : {...props.modelValue}; next[key]=value; emit('update:modelValue',next) }
function remove(key) { const next=Array.isArray(props.modelValue) ? props.modelValue.filter((_,index)=>index!==key) : Object.fromEntries(Object.entries(props.modelValue).filter(([name])=>name!==key)); emit('update:modelValue',next) }
function add() {
 if(type.value==='array') emit('update:modelValue',[...props.modelValue,''])
 else { let index=1; while(Object.hasOwn(props.modelValue,'field'+index)) index++; emit('update:modelValue',{...props.modelValue,['field'+index]:''}) }
}
function rename(key,event) { const value=event.target.value; error.value=''; if(value!==key && Object.hasOwn(props.modelValue,value)) { error.value='ชื่อ field ต้องไม่ซ้ำ'; return }; emit('update:modelValue',Object.fromEntries(Object.entries(props.modelValue).map(([name,valueEntry])=>[name===key ? value : name,valueEntry]))) }
</script>
<template>
  <div class="rule-literal">
    <select class="tester-select" :value="type" :disabled="disabled" aria-label="ชนิดค่าคงที่" @change="changeType"><option>string</option><option>number</option><option>boolean</option><option>null</option><option :disabled="depth >= 4">array</option><option :disabled="depth >= 4">object</option></select>
    <input v-if="type==='string'" :value="modelValue" :disabled="disabled" aria-label="ค่าข้อความ" @input="emit('update:modelValue',$event.target.value)" />
    <input v-else-if="type==='number'" type="number" step="any" :value="Number.isFinite(modelValue) ? modelValue : ''" :disabled="disabled" aria-label="ค่าตัวเลข" @input="emit('update:modelValue',$event.target.value==='' ? NaN : Number($event.target.value))" />
    <select v-else-if="type==='boolean'" class="tester-select" :value="String(modelValue)" :disabled="disabled" aria-label="ค่าบูลีน" @change="emit('update:modelValue',$event.target.value==='true')"><option>true</option><option>false</option></select>
    <template v-else-if="type==='array' || type==='object'">
      <div v-for="(value,key) in modelValue" :key="key" class="rule-literal-entry">
        <input v-if="type==='object'" :value="key" :disabled="disabled" aria-label="ชื่อ field ค่าคงที่" @change="rename(key,$event)" />
        <span v-else class="input-help">รายการ {{ key+1 }}</span>
        <RuleLiteralEditor :model-value="value" :depth="depth+1" :disabled="disabled" @update:model-value="setEntry(key,$event)" /><button class="button secondary" type="button" :disabled="disabled" @click="remove(key)">ลบค่า</button>
      </div>
      <button class="button secondary" type="button" :disabled="disabled" @click="add">เพิ่มค่า</button>
    </template>
    <p v-if="error" class="config-error">{{ error }}</p>
  </div>
</template>
