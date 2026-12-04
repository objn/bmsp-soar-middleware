<script setup>
import { ruleOperators } from '../lib/ruleBuilder.js'
defineProps({trace:Object,condition:Object})
const name=operand=>operand?.kind==='field' ? `${operand.source}${operand.pointer ? '#'+operand.pointer : ''}` : 'ค่าคงที่'
const value=entry=>JSON.stringify(entry) ?? '—'
</script>
<template>
  <div v-if="trace" class="rule-trace-condition">
    <p><strong>{{ ruleOperators[trace.operator] || trace.operator.toUpperCase() }}</strong> · {{ trace.note?.startsWith('short_circuit') ? 'ไม่ได้ประเมิน เพราะกลุ่มสรุปผลแล้ว' : trace.matched ? 'ตรงเงื่อนไข' : 'ไม่ตรงเงื่อนไข' }}</p>
    <template v-if="condition?.kind === 'comparison' && !trace.note?.startsWith('short_circuit')">
      <div><code>{{ name(condition.left) }}</code>: <code>{{ value(trace.left) }}</code><span v-if="trace.left_missing" class="input-help"> ไม่พบ field → ใช้ []</span></div>
      <div v-if="condition.right"><code>{{ name(condition.right) }}</code>: <code>{{ value(trace.right) }}</code><span v-if="trace.right_missing" class="input-help"> ไม่พบ field → ใช้ []</span></div>
    </template>
    <p v-if="trace.note && !trace.note.startsWith('short_circuit')" class="config-error">{{ trace.note }}</p>
    <RuleTraceView v-for="(child,index) in trace.children" :key="index" :trace="child" :condition="condition?.children?.[index]" />
  </div>
</template>
