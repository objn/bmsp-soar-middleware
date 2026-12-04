import { listFields } from './bodyMapping.js'
import { generateRouteToken } from './routeToken.js'

export const ruleOperators = {
  eq:'equal', ne:'not equal', in:'in — อยู่ในรายการ', not_in:'not in — ไม่อยู่ในรายการ',
  contains:'contains — มีค่า/ข้อความ', not_contains:'not contains — ไม่มีค่า/ข้อความ',
  gt:'มากกว่า', gte:'มากกว่าหรือเท่ากับ', lt:'น้อยกว่า', lte:'น้อยกว่าหรือเท่ากับ',
  overlaps:'array มีค่าร่วมกัน', not_overlaps:'array ไม่มีค่าร่วมกัน', all_in:'array ซ้ายอยู่ในขวาครบทุกค่า',
  exists:'มี field', missing:'ไม่มี field', is_empty:'ว่าง', not_empty:'ไม่ว่าง',
}
export const unaryRuleOperator = op => ['exists','missing','is_empty','not_empty'].includes(op)
export const emptyRuleSet = () => ({ version:1, blocks:[] })
export const comparison = (source='body') => ({ kind:'comparison', operator:'exists', left:{kind:'field',source,pointer:''} })
export const ruleGroup = (source='body') => ({kind:'group',operator:'and',children:[comparison(source)]})
export const newRuleBlock = () => ({id:generateRouteToken(),name:'',enabled:true,target:{kind:'request'},action:'pass',condition:ruleGroup()})
export function migrateConditions(conditions=[]) {
  return {version:1,blocks:conditions.map((condition,index)=>{
    const pointer=condition.field.startsWith('#') ? condition.field.slice(1) : '/'+condition.field.split('.').join('/')
    const left={kind:'field',source:'body',pointer}
    return {id:`legacy-${index}`,name:condition.field,enabled:true,target:{kind:'request'},action:'pass',condition:{kind:'group',operator:'and',children:[{kind:'comparison',operator:'exists',left},{kind:'comparison',operator:'eq',left:{...left},right:{kind:'literal',value:condition.equals}}]}}
  })}
}
export function readRuleSample(text) { try { return JSON.parse(text) } catch { return undefined } }
export function pointerValue(root,pointer) {
  if(!pointer) return root
  let value=root
  for(const part of pointer.slice(1).split('/').map(part=>part.replace(/~1/g,'/').replace(/~0/g,'~'))) {
    if(value===null || typeof value!=='object' || !Object.hasOwn(value,part)) return undefined
    value=value[part]
  }
  return value
}
export function ruleFields(body,metadata,item) {
  const fields=[]
  for(const [source,value] of [['body',body],['metadatas',metadata],['item',item]]) {
    if(value===undefined && source!=='item') continue
    const available=value===undefined ? [{pointer:'',reference:'item',type:'unknown',value:undefined}] : listFields(value,'',source,[],source)
    for(const field of available) {
      const description=field.type==='array' ? `array (${field.value.length})` : field.type==='object' ? `object (${Object.keys(field.value).length})` : `${field.type} · ${String(JSON.stringify(field.value) ?? 'ยังไม่มีตัวอย่าง').slice(0,120)}`
      fields.push({...field,id:JSON.stringify([source,field.pointer]),name:field.reference,source,description})
    }
  }
  return fields
}
export function countComparisons(node) { return node?.kind==='group' ? (node.children || []).reduce((sum,child)=>sum+countComparisons(child),0) : 1 }
const pointerPattern=/^(?:\/(?:[^~]|~[01])*)*$/
export function ruleValidation(rules) {
  if(!rules || rules.version!==1 || !Array.isArray(rules.blocks) || rules.blocks.length>20) return 'Rule ต้องมีไม่เกิน 20 blocks'
  if(new TextEncoder().encode(JSON.stringify(rules)).byteLength>65536) return 'Rule configuration ต้องไม่เกิน 64 KiB'
  let count=0; const ids=new Set()
  const operand=(value,item)=>{
    if(!value) return false
    if(value.kind==='literal') return Object.hasOwn(value,'value') && validLiteral(value.value) && new TextEncoder().encode(JSON.stringify(value.value)).byteLength<=2048
    return value.kind==='field' && ['body','metadatas',...(item?['item']:[])].includes(value.source) && typeof value.pointer==='string' && value.pointer.length<=512 && pointerPattern.test(value.pointer)
  }
  const condition=(node,item,depth)=>{
    if(!node || depth>5) return false
    if(node.kind==='group') return depth<=4 && ['and','or'].includes(node.operator) && node.children?.length>0 && node.children.every(child=>condition(child,item,depth+1))
    count++
    return node.kind==='comparison' && Object.hasOwn(ruleOperators,node.operator) && operand(node.left,item) && (unaryRuleOperator(node.operator) ? !node.right && (!['exists','missing'].includes(node.operator) || node.left.kind==='field') : operand(node.right,item))
  }
  for(const block of rules.blocks) {
    if(!/^[a-zA-Z0-9_-]{1,64}$/.test(block.id) || ids.has(block.id) || Array.from(block.name || '').length>120) return 'ชื่อ/ID ของ Rule ไม่ถูกต้อง'
    ids.add(block.id)
    if(!['pass','block'].includes(block.action)) return 'เลือก Pass หรือ Block'
    const array=block.target?.kind==='array'
    if(!array && block.target?.kind!=='request' || array && (!['body','metadatas'].includes(block.target.source) || typeof block.target.pointer!=='string' || block.target.pointer.length>512 || !pointerPattern.test(block.target.pointer))) return 'เลือกขอบเขตและ array ที่จะกรอง'
    if(!condition(block.condition,array,1)) return 'ตรวจข้อเปรียบเทียบ/กลุ่ม AND OR (ซ้อนได้ 4 ชั้น และค่าคงที่ไม่เกิน 2 KiB)'
  }
  return count>100 ? 'Rule ต้องมีข้อเปรียบเทียบรวมไม่เกิน 100 ข้อ' : ''
}
function validLiteral(value) {
  if(typeof value==='number') return Number.isFinite(value)
  if(Array.isArray(value)) return value.every(validLiteral)
  if(value && typeof value==='object') return Object.values(value).every(validLiteral)
  return value===null || ['string','boolean'].includes(typeof value)
}
