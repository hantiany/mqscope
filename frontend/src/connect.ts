type Subscription = { topic: string; tag: string }
type Config = {
  endpoint: string
  namespace: string
  username: string
  password: string
  group: string
  subscriptions: Subscription[]
  tls: boolean
}

export type Request = {
  mode: 'live' | 'watch' | 'tap' | 'demo'
  name: string
  config: Config
}

// Credentials and ACK consent exist only in the open dialog.
export type Profile = Omit<Config, 'username' | 'password'> & {
  mode: 'live' | 'watch'
  name: string
  cloud: boolean
}

export function newProfile(): Profile {
  return {
    mode: 'live', name: '', cloud: false, endpoint: '', namespace: '',
    group: '', subscriptions: [{ topic: '', tag: '' }], tls: true,
  }
}

export function isVpcEndpoint(endpoint: string): boolean {
  return /^[^.]+-vpc[.]/i.test(endpoint.trim())
}

export function namespaceFor(p: Profile): string {
  if (!p.cloud) return p.namespace.trim()
  const label = p.endpoint.trim().split(/[.:]/)[0] ?? ''
  return isVpcEndpoint(p.endpoint) ? label.slice(0, -4) : label
}

// Allowlist every field, including the fields inside each subscription.
// This also prevents unknown keys in older stored data from being written back.
export function snapshot(p: Profile): Profile {
  return {
    mode: p.mode,
    name: p.name.trim(),
    cloud: p.cloud,
    endpoint: p.endpoint.trim(),
    namespace: namespaceFor(p),
    group: p.mode === 'live' ? p.group.trim() : '',
    subscriptions: p.subscriptions.map(({ topic, tag }) => ({
      topic: topic.trim(),
      tag: p.mode === 'live' ? tag.trim() : '',
    })),
    tls: p.cloud || p.tls,
  }
}

function validEndpoint(value: string, cloud: boolean): boolean {
  const parts = /^(\[[\da-fA-F.:]+\]|[\w.-]+):(\d+)$/.exec(value)
  if (!parts || !parts[1] || !(Number(parts[2]) >= 1 && Number(parts[2]) <= 65535)) return false
  const host = parts[1]
  if (host.startsWith('[')) {
    if (cloud) return false
    try {
      new URL('https://' + host)
      return true
    } catch {
      return false
    }
  }
  if (cloud && (!host.includes('.') || /^[\d.]+$/.test(host))) return false
  const dnsLabel = /^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$/
  return host.length <= 253 && host.split('.').every(part => dnsLabel.test(part))
}

export function profileIssue(p: Profile) {
  const resource = /^[A-Za-z0-9_.-]{1,127}$/
  if (!validEndpoint(p.endpoint, p.cloud)) {
    return { field: 'endpoint', key: p.cloud ? 'invalidCloud' : 'invalidEndpoint' } as const
  }
  if (p.namespace && !resource.test(p.namespace)) {
    return { field: 'namespace', key: 'invalidNamespace' } as const
  }
  if (p.mode === 'live' && !/^MQSCOPE_[A-Za-z0-9_-]{1,119}$/.test(p.group)) {
    return { field: 'group', key: 'invalidGroup' } as const
  }
  const seen = new Set<string>()
  for (const [i, { topic, tag }] of p.subscriptions.entries()) {
    if (!resource.test(topic)) return { field: 'topic-' + i, key: 'invalidTopic' } as const
    if (seen.has(topic)) return { field: 'topic-' + i, key: 'duplicateTopic' } as const
    if (tag && !resource.test(tag)) return { field: 'tag-' + i, key: 'invalidTag' } as const
    seen.add(topic)
  }
}

const storageKey = 'mqscope.profiles.v1'

function isProfile(value: unknown): value is Profile {
  if (!value || typeof value !== 'object') return false
  const p = value as Partial<Profile>
  return (p.mode === 'live' || p.mode === 'watch') &&
    typeof p.name === 'string' && !!p.name.trim() && p.name.length <= 64 &&
    typeof p.cloud === 'boolean' && typeof p.tls === 'boolean' &&
    typeof p.endpoint === 'string' && typeof p.namespace === 'string' &&
    typeof p.group === 'string' && Array.isArray(p.subscriptions) &&
    p.subscriptions.length >= 1 && p.subscriptions.length <= 8 &&
    p.subscriptions.every(s => typeof s?.topic === 'string' && typeof s?.tag === 'string')
}

export function loadProfiles(): Profile[] {
  const data: unknown = JSON.parse(localStorage.getItem(storageKey) ?? '[]')
  if (!Array.isArray(data) || !data.every(isProfile)) throw new Error('Invalid connection profiles')
  return data.map(snapshot)
}

export function saveProfiles(profiles: Profile[]) {
  if (!profiles.length) localStorage.removeItem(storageKey)
  else localStorage.setItem(storageKey, JSON.stringify(profiles.map(snapshot)))
}

export function startRequest(mode: Request['mode'], draft: Profile, username: string, password: string): Request {
  if (mode === 'demo' || mode === 'tap') {
    return {
      mode, name: mode === 'demo' ? 'Demo' : 'Go tap',
      config: { endpoint: '', namespace: '', username: '', password: '', group: '', subscriptions: [], tls: true },
    }
  }
  const { name, endpoint, namespace, group, subscriptions, tls } = snapshot({ ...draft, mode })
  return {
    mode, name: name || endpoint,
    config: {
      endpoint, namespace, group, subscriptions, tls,
      username: tls ? username : '',
      password: tls ? password : '',
    },
  }
}
