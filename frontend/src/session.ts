import { computed, onUnmounted, ref, shallowRef } from 'vue'
import type { Request } from './connect'
import { demoEntry, demoTopics, type Entry } from './stream'

type API = {
  Start(mode: string, config: Request['config'], acknowledge: boolean): Promise<number>
  Poll(id: number): Promise<Entry[] | null>
  Stop(): Promise<void>
}

declare global {
  interface Window {
    go?: { main: { App: API } }
    runtime?: { ClipboardSetText(text: string): Promise<boolean> }
  }
}

export type Row = Entry & { seq: number }

export function useSession() {
  const mode = ref<Request['mode']>('demo')
  const state = ref('demo')
  const detail = ref('')
  const name = ref('')
  const topics = ref<string[]>(demoTopics)
  const busy = ref(false)
  const running = computed(() => !['error', 'stopped'].includes(state.value))
  const data = shallowRef<Row[]>([])
  const frozen = shallowRef<Row[] | null>(null)
  const rows = computed(() => frozen.value ?? data.value)
  const now = ref(Date.now())
  const freezeTime = ref(0)
  const displayTime = computed(() => frozen.value ? freezeTime.value : now.value)
  const clock = setInterval(() => { now.value = Date.now() }, 1000)
  let generation = 0
  let sequence = 0
  let timer: ReturnType<typeof setTimeout>

  function append(entries: Entry[]) {
    const incoming: Row[] = []
    for (const e of entries) {
      if (e.kind === 'status') {
        state.value = e.state || 'error'
        detail.value = e.detail || ''
      } else {
        incoming.push({ ...e, seq: ++sequence })
      }
    }
    if (!incoming.length) return
    now.value = Date.now()
    const next = incoming.reverse().concat(data.value).slice(0, 500)
    let remaining = 4 * 1024 * 1024
    for (let i = 0; i < next.length; i++) {
      remaining -= next[i].body?.length || 0
      if (remaining < 0) { next.length = i; break }
    }
    data.value = next
  }

  function pause() {
    freezeTime.value = Date.now()
    frozen.value = frozen.value ? null : data.value
  }

  function clear() {
    data.value = []
    frozen.value = null
  }

  function demo() {
    let i = 0
    const samples: Entry[] = []
    const time = Date.now()
    function burst(t: number) {
      const n = [2, 4, 3, 1, 0, 2, 7, 5, 2, 3, 4, 2, 1, 4, 3, 5, 2, 1, 3][Math.floor(t / 1000) % 19]
      for (let j = 0; j < n; j++) samples.push(demoEntry(i++, t - (n - j) * 105))
    }
    for (let j = 59; j >= 0; j--) burst(time - j * 1000)
    function tick() {
      append(samples.splice(0))
      timer = setTimeout(() => { burst(Date.now()); tick() }, 1000)
    }
    tick()
  }

  async function stop() {
    generation++
    clearTimeout(timer)
    busy.value = true
    try {
      if (mode.value !== 'demo') await window.go?.main.App.Stop()
      state.value = 'stopped'
      detail.value = ''
      frozen.value = null
    } catch (err) {
      state.value = 'error'
      detail.value = String(err)
    } finally {
      busy.value = false
    }
  }

  async function start(r: Request) {
    await stop()
    if (state.value === 'error') return
    clear()
    const current = generation
    mode.value = r.mode
    name.value = r.name
    topics.value = r.mode === 'demo' ? demoTopics : r.config.subscriptions.map(s => s.topic)
    if (r.mode === 'demo') {
      state.value = 'demo'
      demo()
      return
    }
    busy.value = true
    state.value = 'connecting'
    try {
      const api = window.go?.main.App
      if (!api) throw new Error('Open the MQScope desktop application to connect.')
      const id = await api.Start(r.mode, r.config, r.mode === 'live')
      void poll(api, id, current)
    } catch (err) {
      state.value = 'error'
      detail.value = String(err)
    } finally {
      busy.value = false
    }
  }

  // Keep polling outside start so the callback never captures connection credentials.
  async function poll(api: API, id: number, current: number) {
    try {
      const result = await api.Poll(id)
      if (generation !== current) return
      if (result) append(result)
      if (running.value) timer = setTimeout(() => poll(api, id, current), 140)
    } catch (err) {
      if (generation !== current) return
      await stop()
      state.value = 'error'
      detail.value = String(err)
    }
  }

  demo()
  onUnmounted(() => { clearInterval(clock); void stop() })
  return { mode, state, detail, name, topics, running, busy, rows, frozen,
    displayTime, start, stop, pause, clear }
}
