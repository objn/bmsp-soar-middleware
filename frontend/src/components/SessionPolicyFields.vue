<script setup>
import { policyLabels } from '../lib/sessionPolicy.js'
const props = defineProps({ modelValue: { type: Object, default: () => ({ expiration_mode: 'unlimited' }) }, disabled: Boolean })
const emit = defineEmits(['update:modelValue'])
function change(name, value) { emit('update:modelValue', { ...props.modelValue, [name]: value }) }
</script>
<template>
  <div class="session-policy-fields">
    <label class="input-label">อายุ Session<select class="tester-select" aria-label="อายุ Session" :value="modelValue.expiration_mode || 'unlimited'" :disabled="disabled" @change="change('expiration_mode', $event.target.value)"><option v-for="(label,mode) in policyLabels" :key="mode" :value="mode">{{ label }}</option></select></label>
    <label v-if="modelValue.expiration_mode === 'expires_at'" class="input-label">หมดอายุเมื่อ<input type="datetime-local" aria-label="เวลาหมดอายุ Session" :value="modelValue.expires_at || ''" required :disabled="disabled" @input="change('expires_at', $event.target.value)" /></label>
    <label v-if="modelValue.expiration_mode === 'max_uses'" class="input-label">จำนวนครั้งที่ใช้ได้<input type="number" aria-label="จำนวนครั้งที่ใช้ Session" :value="modelValue.max_uses ?? 1" min="1" max="1000000000" step="1" required :disabled="disabled" @input="change('max_uses', $event.target.value)" /></label>
    <p class="input-help">นับเฉพาะเมื่อส่งต่อสำเร็จ (HTTP 2xx) หากส่งต่อไม่สำเร็จ เงื่อนไขไม่ตรง รับเป็นตัวอย่าง หรือ Preview จะไม่หักจำนวนครั้ง</p>
  </div>
</template>
