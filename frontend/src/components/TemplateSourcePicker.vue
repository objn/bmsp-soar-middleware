<script setup>
import { computed, onMounted, onUnmounted, ref, useId } from 'vue'

const props = defineProps({ options: { type: Array, default: () => [] }, modelValue: String, disabled: Boolean })
const emit = defineEmits(['select'])
const root = ref(null)
const open = ref(false)
const query = ref('')
const activeIndex = ref(-1)
const listId = useId()
const selectedLabel = computed(() => props.modelValue === 'custom' ? 'Custom' : props.options.find(item => item.id === props.modelValue)?.name || '')
const filtered = computed(() => {
  const search = query.value.trim().toLocaleLowerCase()
  return props.options.filter(item => `${item.name} ${item.description || ''}`.toLocaleLowerCase().includes(search))
})
const available = item => item?.body_mode === 'template'
function show() {
  if (props.disabled || open.value) return
  query.value = ''; activeIndex.value = -1; open.value = true
}
function close() { open.value = false; query.value = ''; activeIndex.value = -1 }
function search(event) { show(); query.value = event.target.value; activeIndex.value = -1 }
function choose(item) {
  if (!available(item) || props.disabled) return
  emit('select', item)
  close()
}
function keydown(event) {
  if (event.key === 'Escape' || event.key === 'Tab') { close(); return }
  if (!['ArrowDown', 'ArrowUp', 'Enter'].includes(event.key)) return
  event.preventDefault()
  if (event.key === 'Enter') {
    // Enter must not submit the surrounding webhook form.
    if (open.value && activeIndex.value >= 0) choose(filtered.value[activeIndex.value])
    else show()
    return
  }
  show()
  const direction = event.key === 'ArrowDown' ? 1 : -1
  let index = activeIndex.value < 0 && direction < 0 ? 0 : activeIndex.value
  for (let count = 0; count < filtered.value.length; count++) {
    index = (index + direction + filtered.value.length) % filtered.value.length
    if (available(filtered.value[index])) { activeIndex.value = index; return }
  }
}
function outside(event) { if (!root.value?.contains(event.target)) close() }
onMounted(() => document.addEventListener('pointerdown', outside))
onUnmounted(() => document.removeEventListener('pointerdown', outside))
</script>

<template>
  <div ref="root" class="template-source-picker" @focusout="event => { if (!root?.contains(event.relatedTarget)) close() }">
    <div class="source-picker-input">
      <input :value="open ? query : selectedLabel" placeholder="Copy from" aria-label="Copy from — ค้นหา Webhook" role="combobox" aria-autocomplete="list" :aria-expanded="open" :aria-controls="listId" :aria-activedescendant="open && activeIndex >= 0 ? `${listId}-${activeIndex}` : undefined" :disabled="disabled" autocomplete="off" @focus="show" @input="search" @keydown="keydown" />
      <button type="button" class="source-picker-toggle" :disabled="disabled" aria-label="เปิดรายการ Copy from" @mousedown.prevent @click="open ? close() : show()">⌄</button>
    </div>
    <div v-if="open" :id="listId" class="source-picker-options" role="listbox" aria-label="Webhook ที่บันทึกไว้">
      <p v-if="!filtered.length" class="source-picker-empty">{{ options.length ? 'ไม่พบ Webhook' : 'ยังไม่มี Webhook ที่บันทึกไว้' }}</p>
      <button v-for="(item,index) in filtered" :id="`${listId}-${index}`" :key="item.id" type="button" role="option" :aria-selected="modelValue === item.id" :disabled="!available(item)" :class="{ 'source-option-active': activeIndex === index }" @mousedown.prevent @click="choose(item)"><strong>{{ item.name }}</strong><small>{{ available(item) ? item.description || 'คัดลอก JSON ขาออก' : 'ใช้ body เดิม — ไม่มี JSON ขาออกให้คัดลอก' }}</small></button>
    </div>
  </div>
</template>
