<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { basicSetup } from 'codemirror'
import { EditorView, MatchDecorator, ViewPlugin, Decoration } from '@codemirror/view'
import { Compartment } from '@codemirror/state'
import { json } from '@codemirror/lang-json'
import { linter } from '@codemirror/lint'
import { HighlightStyle, syntaxHighlighting } from '@codemirror/language'
import { tags } from '@lezer/highlight'
import { listFields } from '../lib/bodyMapping.js'
import TemplateSourcePicker from './TemplateSourcePicker.vue'
import { parseTemplate, templateDiagnostics, commentRanges } from '../lib/jsonTemplate.js'
import { theme } from '../lib/theme.js'
import { parseMetadata, metadataDiagnostics } from '../lib/session.js'

const props = defineProps({ modelValue: String, metadataOnly: Boolean, afterRule: Boolean, sample: String, metadatas: { type: String, default: '' }, disabled: Boolean, sources: { type: Array, default: () => [] }, contextKey: String })
const emit = defineEmits(['update:modelValue'])
const host = ref(null)
const copied = ref('')
const parseError = ref('')
const selectedSource = ref('')
const editable = new Compartment()
const editorTheme = new Compartment()
const codeTheme = () => EditorView.theme({
  '&': { color: 'var(--text)', backgroundColor: 'var(--editor-bg)' },
  '.cm-content': { caretColor: 'var(--text)' },
  '.cm-cursor, .cm-dropCursor': { borderLeftColor: 'var(--text)' },
  '.cm-gutters': { backgroundColor: 'var(--surface-muted)', color: 'var(--text-muted)', borderColor: 'var(--border)' },
  '.cm-activeLine, .cm-activeLineGutter': { backgroundColor: 'var(--editor-active)' },
  // Selection is drawn behind the text; active-line and variable backgrounds
  // must remain translucent so dragging a range stays visible.
  '.cm-selectionBackground, &.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground': { backgroundColor: 'var(--editor-selection)' },
  '.cm-content ::selection': { backgroundColor: 'var(--editor-selection)' },
}, { dark: theme.value === 'dark' })
let editor
let copyTimer
let syncing = false
function copyFrom(item) {
  selectedSource.value = item.id
  emit('update:modelValue', item.body_template_source || JSON.stringify(item.body_template, null, 2))
}
const bodyFields = computed(() => { try { return listFields(JSON.parse(props.sample)) } catch { return [] } })
const fields = computed(() => {
 let metadataFields=[]
 try { if(props.metadatas) metadataFields=listFields(JSON.parse(props.metadatas), '', 'metadatas', [], 'metadatas') } catch { /* Invalid metadata has its own validation. */ }
 return [...bodyFields.value, ...metadataFields]
})
const sampleError = computed(() => props.sample && !bodyFields.value.length)
function valueText(field) {
  if (field.type === 'array') return `Array (${field.value.length})`
  if (field.type === 'object') return `Object (${Object.keys(field.value).length})`
  return JSON.stringify(field.value)
}
function validate(value) {
  try { (props.metadataOnly ? parseMetadata : parseTemplate)(value); parseError.value = '' } catch (cause) { parseError.value = cause.message }
}
async function copy(field) {
  try {
    await navigator.clipboard.writeText(`{{${field.reference}}}`)
    copied.value = field.reference
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => { copied.value = '' }, 2000)
  } catch { copied.value = ''; /* References remain selectable for manual copying. */ }
}
const matcher = new MatchDecorator({ regexp: /\{\{(?:body|metadatas)(?:[^{}]*)\}\}/g, decoration: Decoration.mark({ class: 'cm-body-variable' }) })
const variables = ViewPlugin.fromClass(class {
  constructor(view) { this.decorations = matcher.createDeco(view) }
  update(update) { this.decorations = matcher.updateDeco(update, this.decorations) }
}, { decorations: instance => instance.decorations })
const commentMarks = view => Decoration.set(commentRanges(view.state.doc.toString()).map(range => Decoration.mark({ class: 'cm-json-comment' }).range(range.from, range.to)))
const comments = ViewPlugin.fromClass(class {
  constructor(view) { this.decorations = commentMarks(view) }
  update(update) { if (update.docChanged) this.decorations = commentMarks(update.view) }
}, { decorations: instance => instance.decorations })
onMounted(() => {
  validate(props.modelValue)
  editor = new EditorView({ parent: host.value, doc: props.modelValue, extensions: [
    basicSetup, json(), linter(view => (props.metadataOnly ? metadataDiagnostics : templateDiagnostics)(view.state.doc.toString())),
    ...(props.metadataOnly ? [] : [variables, comments]),
    editable.of(EditorView.editable.of(!props.disabled)),
    editorTheme.of(codeTheme()),
    syntaxHighlighting(HighlightStyle.define([
      { tag: tags.propertyName, color: 'var(--syntax-property)' }, { tag: tags.string, color: 'var(--syntax-string)' },
      { tag: tags.number, color: 'var(--syntax-number)' }, { tag: [tags.bool, tags.null], color: 'var(--syntax-literal)' },
      { tag: tags.punctuation, color: 'var(--syntax-punctuation)' },
    ])),
    EditorView.lineWrapping,
    EditorView.contentAttributes.of({ 'aria-label': props.metadataOnly ? 'Metadata JSON' : 'JSON ขาออก', spellcheck: 'false' }),
    EditorView.updateListener.of(update => {
      if (update.docChanged) {
        const value = update.state.doc.toString()
        validate(value)
        if (!syncing) selectedSource.value = 'custom'
        if (value !== props.modelValue) emit('update:modelValue', value)
      }
    }),
  ] })
})
watch(() => props.modelValue, value => {
  validate(value)
  if (editor && value !== editor.state.doc.toString()) {
    syncing = true
    try { editor.dispatch({ changes: { from: 0, to: editor.state.doc.length, insert: value } }) }
    finally { syncing = false }
  }
})
watch(() => props.contextKey, () => { selectedSource.value = '' })
watch(() => props.disabled, value => editor?.dispatch({ effects: editable.reconfigure(EditorView.editable.of(!value)) }))
watch(theme, () => editor?.dispatch({ effects: editorTheme.reconfigure(codeTheme()) }))
onUnmounted(() => { editor?.destroy(); clearTimeout(copyTimer) })
</script>

<template>
  <div class="json-workspace" :class="{ 'metadata-json-workspace': metadataOnly }">
    <aside v-if="!metadataOnly" class="variable-panel" aria-label="ตัวแปรขาเข้า">
      <div class="json-panel-heading"><strong>{{ afterRule ? 'ตัวแปรหลัง Rule' : 'ตัวแปรขาเข้า' }}</strong><span>คลิก reference เพื่อคัดลอก{{ afterRule ? ' · แสดงค่าที่เหลือหลังกรอง' : '' }}</span></div>
      <p v-if="!fields.length" class="variable-empty">{{ sampleError ? 'JSON ขาเข้าไม่ถูกต้อง ตรวจข้อมูลในขั้นที่ 3' : 'ทดสอบรับค่าหรือวาง JSON ในขั้นที่ 3 เพื่อดูตัวแปรและค่า' }}</p>
      <div v-else class="variable-list">
        <div v-for="field in fields" :key="field.reference" class="variable-row" :style="{ paddingLeft: `${12 + Math.min(field.depth, 8) * 12}px` }">
          <div class="variable-meta"><span>{{ field.type }}</span><span v-if="copied === field.reference" role="status">คัดลอกแล้ว</span></div>
          <button type="button" class="variable-reference" :title="`คัดลอก {{${field.reference}}}`" @click="copy(field)">{{ field.reference }}</button>
          <code class="variable-value">{{ valueText(field) }}</code>
        </div>
      </div>
      <p v-if="fields.length === 300" class="input-help">แสดงสูงสุด 300 ตัวแปร</p>
    </aside>
    <div class="template-panel">
      <div class="json-panel-heading template-panel-heading"><div><strong>{{ metadataOnly ? 'Metadata JSON' : 'JSON ขาออก' }}</strong><template v-if="!metadataOnly"><span v-pre>อ้างอิงค่า เช่น "{{body.event}}" หรือ "{{metadatas.customer}}"</span></template></div><TemplateSourcePicker v-if="!metadataOnly" :options="sources" :model-value="selectedSource" :disabled="disabled" @select="copyFrom" /></div>
      <div ref="host" class="json-editor"></div>
      <p v-if="parseError" class="json-validation invalid" role="status">{{ parseError }}</p><p v-else class="json-validation" role="status">รูปแบบ JSON ถูกต้อง</p>
      <p v-if="metadataOnly" class="json-editor-help">ใช้ JSON object เช่น {"customer":"Acme"} ขนาดไม่เกิน 64 KiB ไม่รองรับ comment หรือ comma ตัวสุดท้าย</p>
      <template v-else><p class="json-editor-help" v-pre>วาง reference ภายใน "…" เช่น "{{body.event}}" ระบบแทนค่าพร้อมชนิดข้อมูลเดิม ชื่อที่มีช่องว่างใช้ body#/path ตามแถบซ้าย ใส่ // comment หรือ /* comment */ ได้ ระบบเก็บ comment ไว้และตัดออกก่อนส่ง</p></template>
    </div>
  </div>
</template>
