<script setup>
import { computed, ref, useId, watch } from 'vue'
const props = defineProps({ options: { type: Array, default: () => [] }, modelValue: String, disabled: Boolean, label: String, placeholder: String })
const emit = defineEmits(['select'])
const open = ref(false), query = ref(''), active = ref(-1), root = ref(null), listID = useId()
const selected = computed(() => props.options.find(item => item.id === props.modelValue))
const filtered = computed(() => props.options.filter(item => `${item.name} ${item.description || ''}`.toLocaleLowerCase().includes(query.value.trim().toLocaleLowerCase())))
function close() { open.value = false; query.value = ''; active.value = -1 }
function show() { if (!props.disabled) open.value = true }
function search(event) { show(); query.value = event.target.value; active.value = -1 }
function choose(item) { if (!item || item.disabled || props.disabled) return; emit('select', item); close() }
function keydown(event) {
  if (event.key === 'Escape' || event.key === 'Tab') { close(); return }
  if (!['ArrowDown', 'ArrowUp', 'Enter'].includes(event.key)) return
  event.preventDefault(); show()
  if (event.key === 'Enter') { if (active.value >= 0) choose(filtered.value[active.value]); return }
  const direction = event.key === 'ArrowDown' ? 1 : -1
  let index = active.value < 0 && direction < 0 ? 0 : active.value
  for (let i = 0; i < filtered.value.length; i++) {
    index = (index + direction + filtered.value.length) % filtered.value.length
    if (!filtered.value[index].disabled) { active.value = index; return }
  }
}
watch(() => props.disabled, value => { if (value) close() })
watch(() => props.options, () => { active.value = -1 })
</script>

<template>
  <div ref="root" class="template-source-picker session-search-select" @focusout="event => { if (!root?.contains(event.relatedTarget)) close() }">
    <div class="source-picker-input"><input :value="open ? query : selected?.name || ''" :placeholder="placeholder" :aria-label="label" role="combobox" aria-autocomplete="list" :aria-expanded="open" :aria-controls="listID" :aria-activedescendant="open && active >= 0 ? `${listID}-${active}` : undefined" :disabled="disabled" autocomplete="off" @focus="show" @input="search" @keydown="keydown" /><button class="source-picker-toggle" type="button" :disabled="disabled" :aria-label="`เปิดรายการ ${label}`" @mousedown.prevent @click="open ? close() : show()">⌄</button></div>
    <div v-if="open" :id="listID" class="source-picker-options" role="listbox" :aria-label="label">
      <p v-if="!filtered.length" class="source-picker-empty">{{ options.length ? 'ไม่พบรายการที่ค้นหา' : 'ยังไม่มีรายการ' }}</p>
      <button v-for="(item,index) in filtered" :id="`${listID}-${index}`" :key="item.id" type="button" role="option" :aria-selected="modelValue === item.id" :disabled="item.disabled" :class="{ 'source-option-active': active === index }" @mousedown.prevent @click="choose(item)"><strong>{{ item.name }}</strong><small v-if="item.description">{{ item.description }}</small></button>
    </div>
  </div>
</template>
