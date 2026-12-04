<script setup>
import { comparison, ruleGroup, ruleOperators, unaryRuleOperator } from '../lib/ruleBuilder.js'
import RuleOperandEditor from './RuleOperandEditor.vue'
const props=defineProps({modelValue:Object,fields:Array,itemScope:Boolean,disabled:Boolean,depth:{type:Number,default:1},remaining:{type:Number,default:100}})
const emit=defineEmits(['update:modelValue'])
function update(value) { emit('update:modelValue',{...props.modelValue,...value}) }
function operator(event) {
 const op=event.target.value, next={...props.modelValue,operator:op}
 if(unaryRuleOperator(op)) { delete next.right; if(['exists','missing'].includes(op) && next.left.kind!=='field') next.left={kind:'field',source:'body',pointer:''} }
 else if(!next.right) next.right={kind:'literal',value:''}
 emit('update:modelValue',next)
}
function child(index,value) { const children=[...props.modelValue.children]; children[index]=value; update({children}) }
function add(group) { update({children:[...props.modelValue.children,group ? ruleGroup(props.itemScope ? 'item':'body') : comparison(props.itemScope ? 'item':'body')]}) }
</script>
<template>
  <div v-if="modelValue.kind==='group' && modelValue.children.length===1" class="rule-single-condition">
    <RuleConditionEditor :model-value="modelValue.children[0]" :fields="fields" :item-scope="itemScope" :disabled="disabled" :depth="depth+1" :remaining="remaining" @update:model-value="child(0,$event)" />
    <details class="rule-extra-conditions"><summary>เพิ่มเงื่อนไข AND/OR</summary><label class="input-label">รวมเงื่อนไข<select class="tester-select" :value="modelValue.operator" :disabled="disabled" @change="update({operator:$event.target.value})"><option value="and">AND</option><option value="or">OR</option></select></label><div class="configuration-actions"><button class="button secondary" type="button" :disabled="disabled || remaining<=0" @click="add(false)">เพิ่มข้อเปรียบเทียบ</button><button class="button secondary" type="button" :disabled="disabled || depth>=4 || remaining<=0" @click="add(true)">เพิ่มกลุ่ม</button></div></details>
  </div>
  <fieldset v-else-if="modelValue.kind==='group'" class="rule-condition-group" :disabled="disabled">
    <legend>กลุ่ม<select class="tester-select" :value="modelValue.operator" aria-label="รวมเงื่อนไขด้วย" @change="update({operator:$event.target.value})"><option value="and">AND — ทุกข้อ</option><option value="or">OR — อย่างน้อยหนึ่งข้อ</option></select></legend>
    <div v-for="(node,index) in modelValue.children" :key="index" class="rule-condition-child"><RuleConditionEditor :model-value="node" :fields="fields" :item-scope="itemScope" :disabled="disabled" :depth="depth+1" :remaining="remaining" @update:model-value="child(index,$event)" /><button class="button secondary" type="button" :disabled="disabled" @click="update({children:modelValue.children.filter((_,i)=>i!==index)})">ลบข้อ/กลุ่ม</button></div>
    <div class="configuration-actions"><button class="button secondary" type="button" :disabled="disabled || remaining<=0" @click="add(false)">เพิ่มข้อเปรียบเทียบ</button><button class="button secondary" type="button" :disabled="disabled || depth>=4 || remaining<=0" @click="add(true)">เพิ่มกลุ่ม AND/OR</button></div>
  </fieldset>
  <div v-else class="rule-comparison">
    <RuleOperandEditor :model-value="modelValue.left" :fields="fields" :disabled="disabled" label="ฝั่งซ้าย" @update:model-value="update({left:$event})" />
    <label class="input-label rule-operator">การเปรียบเทียบ<select class="tester-select" :value="modelValue.operator" :disabled="disabled" @change="operator"><option v-for="(label,value) in ruleOperators" :key="value" :value="value">{{ label }}</option></select></label>
    <RuleOperandEditor v-if="!unaryRuleOperator(modelValue.operator)" :model-value="modelValue.right" :fields="fields" :disabled="disabled" label="ฝั่งขวา" @update:model-value="update({right:$event})" />
  </div>
</template>
