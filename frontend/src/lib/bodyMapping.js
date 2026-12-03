const escapePart = value => String(value).replace(/~/g, '~0').replace(/\//g, '~1')
const unescapePart = value => value.replace(/~1/g, '/').replace(/~0/g, '~')

export function listFields(value, pointer = '', label = 'body', fields = [], root = 'body') {
  if (fields.length >= 300) return fields
  const parts = pointer ? pointer.slice(1).split('/').map(unescapePart) : []
  const reference = parts.every(part => /^[a-zA-Z0-9_-]+$/.test(part)) ? [root, ...parts].join('.') : `${root}#${pointer}`
  fields.push({ pointer, label, reference, value, depth: parts.length, type: value === null ? 'null' : Array.isArray(value) ? 'array' : typeof value, placeholder: `{{${root}#${pointer}}}` })
  if (pointer.split('/').length > 20 || value === null || typeof value !== 'object') return fields
  for (const key of Object.keys(value)) {
    listFields(value[key], `${pointer}/${escapePart(key)}`, Array.isArray(value) ? `${label}[${key}]` : `${label}[${JSON.stringify(key)}]`, fields, root)
    if (fields.length >= 300) break
  }
  return fields
}

export function mapTemplateField(template, outputPointer, sourcePointer) {
  const value = `{{body#${sourcePointer}}}`
  if (!outputPointer) return JSON.stringify(value, null, 2)
  const result = JSON.parse(template)
  const parts = outputPointer.slice(1).split('/').map(unescapePart)
  let parent = result
  for (const key of parts.slice(0, -1)) {
    if (parent === null || typeof parent !== 'object' || !Object.hasOwn(parent, key)) throw new Error('ไม่พบ field ขาออกที่เลือก')
    parent = parent[key]
  }
  const key = parts.at(-1)
  if (parent === null || typeof parent !== 'object' || !Object.hasOwn(parent, key)) throw new Error('ไม่พบ field ขาออกที่เลือก')
  Object.defineProperty(parent, key, { value, enumerable: true, configurable: true, writable: true })
  return JSON.stringify(result, null, 2)
}
