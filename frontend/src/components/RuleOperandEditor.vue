<script setup>
import { computed, inject, onUnmounted, useId } from 'vue'
import SearchSelect from './SearchSelect.vue'
import RuleLiteralEditor from './RuleLiteralEditor.vue'
const props=defineProps({modelValue:Object,fields:Array,disabled:Boolean,label:String})
const emit=defineEmits(['update:modelValue'])
const id=useId(), picker=inject('rule-field-picker',null)
const selected=computed(()=>JSON.stringify([props.modelValue?.source || 'body',props.modelValue?.pointer || '']))
const options=computed(()=>{
 const fields=[...(props.fields || [])]
 if(props.modelValue?.kind==='field' && !fields.some(field=>field.id===selected.value)) fields.push({id:selected.value,name:`${props.modelValue.source}#${props.modelValue.pointer}`,source:props.modelValue.source,pointer:props.modelValue.pointer,description:'ไม่พบ field นี้ในตัวอย่างปัจจุบัน'})
 return fields
})
function choose(field) { if(!props.disabled) emit('update:modelValue',{kind:'field',source:field.source,pointer:field.pointer}) }
function activate() { if(!props.disabled) picker?.activate(id,choose) }
function changeKind(event) { emit('update:modelValue',event.target.value==='field' ? {kind:'field',source:'body',pointer:''} : {kind:'literal',value:''}) }
onUnmounted(()=>picker?.release(id))
</script>
<template>
  <div class="rule-operand" :class="{'rule-operand-active':picker?.active.value===id}" @focusin="activate" @pointerdown="activate">
    <label class="input-label">{{ label }}<select class="tester-select" :value="modelValue?.kind || 'field'" :disabled="disabled" @change="changeKind"><option value="field">ตัวแปร</option><option value="literal">ค่าคงที่</option></select></label>
    <SearchSelect v-if="modelValue?.kind !== 'literal'" :options="options" :model-value="selected" :disabled="disabled" :label="'เลือกตัวแปร '+label" placeholder="เลือกตัวแปร หรือคลิกจากแถบซ้าย" @select="choose" />
    <RuleLiteralEditor v-else :model-value="modelValue.value" :disabled="disabled" @update:model-value="emit('update:modelValue',{kind:'literal',value:$event})" />
    <button class="rule-pick-field" type="button" :disabled="disabled" @click="activate">รับค่าจากแถบซ้าย</button>
  </div>
</template>
