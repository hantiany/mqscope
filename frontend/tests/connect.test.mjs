import assert from 'node:assert/strict'
import test from 'node:test'
import {
  isVpcEndpoint, loadProfiles, newProfile, profileIssue, saveProfiles, snapshot, startRequest,
} from '../src/connect.ts'

function profile(overrides = {}) {
  return {
    ...newProfile(), name: 'Sample', endpoint: 'proxy.example.invalid:8081',
    group: 'MQSCOPE_sample', subscriptions: [{ topic: 'events', tag: 'ready' }],
    ...overrides,
  }
}

function issue(overrides) {
  return profileIssue(snapshot(profile(overrides)))?.key
}

test('each draft starts with TLS and a fresh, empty topic', () => {
  const p = newProfile()
  assert.equal(p.tls, true)
  assert.equal(p.endpoint, '')
  p.subscriptions[0].topic = 'events'
  assert.deepEqual(newProfile().subscriptions, [{ topic: '', tag: '' }])
})

test('the proxy address must contain one host and one valid port', () => {
  for (const endpoint of ['localhost:1', '127.0.0.1:65535', '[::1]:8081', 'proxy.example.invalid:443']) {
    assert.equal(issue({ endpoint }), undefined, endpoint)
  }
  for (const endpoint of [
    '', 'host', 'host:0', 'host:65536', 'https://host:443', 'host:80/path',
    'user@host:80', 'a:1,b:2', 'bad_host:1', '-host:1', '[:::]:80', '::1:80',
  ]) {
    assert.equal(issue({ endpoint }), 'invalidEndpoint', endpoint)
  }
})

test('cloud profiles derive the namespace and enforce TLS', () => {
  const p = snapshot(profile({ cloud: true, namespace: 'old', tls: false }))
  assert.equal(p.namespace, 'proxy')
  assert.equal(p.tls, true)
  for (const endpoint of ['localhost:8081', '[::1]:8081', '127.0.0.1:8081']) {
    assert.equal(issue({ cloud: true, endpoint }), 'invalidCloud')
  }
  assert.equal(snapshot(profile({ namespace: ' manual ' })).namespace, 'manual')
  assert.equal(issue({ namespace: 'bad name' }), 'invalidNamespace')
})

test('cloud connection distinguishes VPC routing suffixes from the instance ID', () => {
  const p = profile({ cloud: true, endpoint: 'rmq-example-vpc.region.example.invalid:8080' })
  assert.equal(isVpcEndpoint(p.endpoint), true)
  assert.equal(snapshot(p).namespace, 'rmq-example')
  assert.equal(snapshot({ ...p, cloud: false, namespace: 'manual-vpc' }).namespace, 'manual-vpc')
  assert.equal(isVpcEndpoint('rmq-example.region-vpc.example.invalid:8080'), false)
  assert.equal(snapshot({ ...p, endpoint: 'rmq-example.region.example.invalid:8080' }).namespace, 'rmq-example')
})

test('a live group is dedicated and subscription errors identify the row', () => {
  for (const group of ['', 'shared', 'MQSCOPE_', 'MQSCOPE_bad.name', 'MQSCOPE_' + 'a'.repeat(120)]) {
    assert.equal(issue({ group }), 'invalidGroup', group)
  }
  assert.equal(issue({ group: 'MQSCOPE_' + 'a'.repeat(119) }), undefined)
  assert.equal(issue({ subscriptions: [{ topic: 'a', tag: '' }] }), undefined)
  assert.equal(issue({ subscriptions: [{ topic: 'a', tag: 'one||two' }] }), 'invalidTag')
  assert.equal(issue({ subscriptions: [{ topic: 'a'.repeat(128), tag: '' }] }), 'invalidTopic')
  const p = profile()
  p.subscriptions.push({ topic: ' events ', tag: 'other' })
  assert.deepEqual(profileIssue(snapshot(p)), { field: 'topic-1', key: 'duplicateTopic' })
})

test('watch strips group and tags and leaves the original draft untouched', () => {
  const p = profile({ name: '' })
  const req = startRequest('watch', p, 'user', 'secret')
  assert.equal(req.name, p.endpoint)
  assert.equal(req.config.group, '')
  assert.deepEqual(req.config.subscriptions, [{ topic: 'events', tag: '' }])
  assert.equal(p.group, 'MQSCOPE_sample')
  assert.equal(p.subscriptions[0].tag, 'ready')
})

test('plaintext, tap and demo requests never carry credentials', () => {
  const p = profile({ tls: false })
  const live = startRequest('live', p, 'user', 'secret')
  assert.equal(live.config.username, '')
  assert.equal(live.config.password, '')
  p.tls = true
  const secure = startRequest('live', p, 'user', 'secret')
  assert.equal(secure.config.username, 'user')
  assert.equal(secure.config.password, 'secret')
  for (const mode of ['tap', 'demo']) {
    const req = startRequest(mode, p, 'user', 'secret')
    assert.equal(req.mode, mode)
    assert.deepEqual(req.config, {
      endpoint: '', namespace: '', username: '', password: '', group: '', subscriptions: [], tls: true,
    })
  }
})

// Use an isolated storage stub, including on Node versions with Web Storage.
function storage(t) {
  const previous = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')
  const entries = new Map()
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    value: {
      getItem: key => entries.get(key) ?? null,
      setItem: (key, value) => entries.set(key, value),
      removeItem: key => entries.delete(key),
    },
  })
  t.after(() => {
    if (previous) Object.defineProperty(globalThis, 'localStorage', previous)
    else delete globalThis.localStorage
  })
  return entries
}

test('saving, reading and deleting named profiles only persists allowlisted fields', t => {
  const entries = storage(t)
  const first = profile({ username: 'user', password: 'secret', ack: true })
  first.subscriptions[0].extra = 'unexpected'
  const second = profile({ name: 'Another' })
  assert.deepEqual(loadProfiles(), [])
  saveProfiles([first, second])
  const [raw] = entries.values()
  assert.deepEqual(JSON.parse(raw), [profile(), second])
  assert.deepEqual(loadProfiles(), [profile(), second])
  saveProfiles([second])
  assert.deepEqual(loadProfiles(), [second])
  saveProfiles([])
  assert.equal(entries.size, 0)
})

test('malformed stored profiles are rejected without rewriting storage', t => {
  const entries = storage(t)
  saveProfiles([profile()])
  const [key] = entries.keys()
  for (const raw of [
    '{', 'null', '[{}]', JSON.stringify([profile({ subscriptions: [] })]),
    JSON.stringify([profile({ subscriptions: Array(9).fill({ topic: 'a', tag: '' }) })]),
  ]) {
    entries.set(key, raw)
    assert.throws(() => loadProfiles())
    assert.equal(entries.get(key), raw)
  }
})
