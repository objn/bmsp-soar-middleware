import test from 'node:test'
import assert from 'node:assert/strict'
import { emptyRuleSet, migrateConditions, newRuleBlock, ruleFields, ruleValidation, pointerValue } from '../src/lib/ruleBuilder.js'

test('legacy rules retain missing-field guards and typed literals', () => {
  const rules=migrateConditions([{field:'customer.ip',equals:['a','b']},{field:'#/a~1b',equals:0}])
  assert.equal(ruleValidation(rules),'')
  assert.equal(rules.blocks[0].condition.children[0].operator,'exists')
  assert.equal(rules.blocks[0].condition.children[1].left.pointer,'/customer/ip')
  assert.deepEqual(rules.blocks[0].condition.children[1].right.value,['a','b'])
  assert.equal(rules.blocks[1].condition.children[1].left.pointer,'/a~1b')
})

test('rule fields expose body, metadata and array items with escaped pointers', () => {
  const fields=ruleFields({'a/b':[{ip:'a'}]},{blockip:['b']},{ip:'c'})
  assert.ok(fields.some(f=>f.source==='body' && f.pointer==='/a~1b' && f.type==='array'))
  assert.ok(fields.some(f=>f.source==='metadatas' && f.pointer==='/blockip'))
  assert.ok(fields.some(f=>f.source==='item' && f.pointer==='/ip'))
  assert.deepEqual(pointerValue({'a/b':[1]},'/a~1b'),[1])
  assert.equal(pointerValue({},'/absent'),undefined)
})

test('rule configuration rejects invalid types, duplicate IDs, scope and limits', () => {
  assert.equal(ruleValidation(emptyRuleSet()),'')
  const block=newRuleBlock(), rules={version:1,blocks:[block]}
  assert.equal(ruleValidation(rules),'')
  rules.blocks.push({...block});assert.ok(ruleValidation(rules));rules.blocks.pop()
  block.condition={kind:'comparison',operator:'eq',left:{kind:'field',source:'item',pointer:''},right:{kind:'literal',value:1}}
  assert.ok(ruleValidation(rules))
  block.target={kind:'array',source:'body',pointer:'/items'};assert.equal(ruleValidation(rules),'')
  block.condition.right.value=NaN;assert.ok(ruleValidation(rules))
  block.condition.right.value='x'.repeat(2049);assert.ok(ruleValidation(rules))
  block.condition.right.value=1
  block.condition={kind:'group',operator:'and',children:Array.from({length:101},()=>({...block.condition}))}
  assert.ok(ruleValidation(rules))
})
