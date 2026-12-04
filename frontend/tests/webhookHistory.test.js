import test from 'node:test'
import assert from 'node:assert/strict'
import { readWebhookHistory, saveWebhookHistory } from '../src/lib/webhookHistory.js'

const input = {method:'POST',queryMode:'rows',queryRows:[{id:8,enabled:true,name:'tag',value:'one'},{id:9,enabled:false,name:'tag',value:'two'}],rawQuery:'tag=one',bodyMode:'json',body:'{"event":"last"}',contentType:'application/json',session:'550e8400-e29b-41d4-a716-446655440000'}
test('last requests survive reload, remain separate by token and backend, and never store raw token', async () => {
  const previous=globalThis.localStorage, values={}
  globalThis.localStorage={getItem:k=>values[k]??null,setItem:(k,v)=>values[k]=v,removeItem:k=>delete values[k]}
  try {
    assert.equal(await saveWebhookHistory('http://api/','secret-token-a',input),true)
    await saveWebhookHistory('http://api','secret-token-b',{...input,method:'GET',body:'different'})
    const saved=await readWebhookHistory('http://api','secret-token-a')
    assert.equal(saved.body,input.body);assert.equal(saved.session,input.session)
    assert.deepEqual(saved.queryRows,input.queryRows.map(({id,...row})=>row))
    assert.equal((await readWebhookHistory('http://api','secret-token-b')).method,'GET')
    assert.equal(await readWebhookHistory('http://other','secret-token-a'),null)
    await saveWebhookHistory('http://api','secret-token-a',{...input,body:'newest'})
    assert.equal((await readWebhookHistory('http://api','secret-token-a')).body,'newest')
    assert.ok(!JSON.stringify(values).includes('secret-token'))
    values[Object.keys(values)[0]]='broken'
    assert.equal(await readWebhookHistory('http://api','secret-token-a'),null)
  } finally {globalThis.localStorage=previous}
})

test('storage denial does not prevent requests or leak errors', async () => {
  const previous=Object.getOwnPropertyDescriptor(globalThis,'localStorage')
  Object.defineProperty(globalThis,'localStorage',{configurable:true,get(){throw new Error('denied')}})
  try {
    assert.equal(await saveWebhookHistory('http://api','token',input),false)
    assert.equal(await readWebhookHistory('http://api','token'),null)
  } finally {if(previous) Object.defineProperty(globalThis,'localStorage',previous);else delete globalThis.localStorage}
})
