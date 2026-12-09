<script setup>
import { onMounted, onUnmounted, ref, useId } from 'vue'
const props = defineProps({ filename: String, busy: Boolean })
const emit = defineEmits(['confirm', 'cancel'])
const titleId = useId(), descriptionId = useId(), dialog = ref(null), cancelButton = ref(null)
let previousFocus, previousOverflow
function keydown(event) {
  if (event.key === 'Escape') { event.preventDefault(); if (!props.busy) emit('cancel') }
  if (event.key === 'Tab') {
    const buttons = [...dialog.value.querySelectorAll('button:not(:disabled)')]
    const first = buttons[0], last = buttons.at(-1)
    if (!first) { event.preventDefault(); return }
    if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last.focus() }
    if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus() }
  }
}
onMounted(() => { previousFocus = document.activeElement; previousOverflow = document.body.style.overflow; document.body.style.overflow = 'hidden'; cancelButton.value?.focus() })
onUnmounted(() => { document.body.style.overflow = previousOverflow; previousFocus?.focus?.() })
</script>
<template>
  <Teleport to="body">
    <div class="modal-overlay" @click.self="!busy && emit('cancel')">
      <section ref="dialog" class="account-modal overwrite-modal" role="alertdialog" aria-modal="true" :aria-labelledby="titleId" :aria-describedby="descriptionId" @keydown="keydown">
        <div class="modal-heading"><h2 :id="titleId">ยืนยันการเขียนทับไฟล์</h2></div>
        <div class="overwrite-body"><p :id="descriptionId">มีไฟล์ <strong>{{ filename }}</strong> อยู่แล้วใน Customer นี้ ต้องการแทนที่เนื้อหาเดิมด้วยเนื้อหาที่กำลังบันทึกหรือไม่?</p><p class="input-help">ไฟล์เดิมจะใช้ hash สำหรับ auth เดิมต่อไป</p></div>
        <div class="modal-actions overwrite-actions"><button ref="cancelButton" type="button" class="button secondary" :disabled="busy" @click="emit('cancel')">ยกเลิก</button><button type="button" class="button primary" :disabled="busy" @click="emit('confirm')">{{ busy ? 'กำลังเขียนทับ…' : 'ยืนยันเขียนทับ' }}</button></div>
      </section>
    </div>
  </Teleport>
</template>
