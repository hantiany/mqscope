import test from 'node:test'
import assert from 'node:assert/strict'
import { demoEntry, highlight, searchable, rawBody } from '../src/stream.ts'

test('formatted JSON preserves integer precision, escapes, and HTML as text',()=>{
  const data = String.raw`{"total":90071992547409931234,"value":"<i>\\ \"hello\"</i>","ok":false}`
  const result=highlight(data).map(t=>t.value).join('')
  assert.match(result,/90071992547409931234/)
  assert.deepEqual(JSON.parse(result), JSON.parse(data))
  assert.equal(highlight('raw text')[0].value,'raw text')
})
test('search includes keys, IDs, and tags without changing source text',()=>{
 const row=demoEntry(1,1760000000000)
 assert.ok(searchable(row,' ORD-20840 '))
 assert.ok(searchable(row,'CARD'))
 assert.ok(searchable(row,'sample-0000002'))
 assert.equal(JSON.parse(rawBody(row)).orderId,row.keys)
 assert.equal(searchable(row,'missing'),false)
})
test('unavailable queue counters stay missing',()=>{
 const row={kind:'route',topic:'orders',detail:'unavailable'}
 assert.equal(JSON.parse(rawBody(row)).routes,null)
})
