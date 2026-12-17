<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import logo from '../../docs/icon.svg'
import ConnectDialog from './ConnectDialog.vue'
import Icon from './Icon.vue'
import { useSession } from './session'
import { clock, highlight, rawBody, searchable } from './stream'
import type { Request } from './connect'

const { mode, state, detail, name, topics, running, busy, rows, frozen, displayTime, start, stop, pause, clear } = useSession()
const lang = ref<'en'|'zh'>(navigator.language.startsWith('zh') ? 'zh' : 'en')
const t = (en:string, zh:string) => lang.value === 'en' ? en : zh
const dialog = ref(false)
const watchMode = computed(() => mode.value === 'watch')
const labels = computed<Record<string,string>>(() => ({
  live:t('Consumer','消费中'), demo:t('Demo','演示'), tap:t('Go tap','Go 旁路'),
  watch:t('Read only','只读观察'), error:t('Error','错误'), connecting:t('Connecting','正在连接'),
  stopped:t('Stopped','已停止'), retrying:t('Retrying','正在重试'),
}))
const description = computed(() => {
  if (!running.value || state.value === 'retrying') return detail.value
  if (frozen.value) return t('Display paused. Incoming events continue to replace older rows.','已暂停显示，新数据仍会覆盖旧记录。')
  if (mode.value === 'demo') return t('Generated locally · No broker connection','本机模拟数据 · 未连接消息服务器')
  if (mode.value === 'tap') return t('Local previews · Your service controls ACKs','本机消息副本 · 由原服务确认消息')
  if (mode.value === 'live') return t('Dedicated group · Messages are acknowledged on receipt','独立消费组 · 接收消息后自动确认')
  return t('No consumer group · No message bodies','未加入消费组 · 无消息正文')
})

const topic = ref('')
const query = ref('')
const tag = ref('')
const key = ref('')
const pin = ref(0)
const raw = ref(false)
const list = ref<HTMLElement>()
const topicCounts = computed(() => {
  const counts = new Map(topics.value.map(item => [item,0]))
  // Use arrival order so an alternating tap stream keeps the same legend.
  for (let i = rows.value.length - 1; i >= 0; i--) {
    const e = rows.value[i]
    if (e.topic) counts.set(e.topic, (counts.get(e.topic) || 0) + 1)
  }
  return counts
})
const names = computed(() => [...topicCounts.value.keys()])
const palette = ['#3679ee','#0baf93','#9060e3','#e99235','#df5897','#5486a0','#c59d1e','#5660cb']
function color(s = '') {
  if (mode.value !== 'tap') return palette[Math.max(0, names.value.indexOf(s)) % palette.length]
  // New topics may outlive the first event for an existing one in the buffer.
  let hash = 0
  for (let i = 0; i < s.length; i++) hash = (hash * 31 + s.charCodeAt(i)) >>> 0
  return palette[((hash ^ (hash >>> 16)) >>> 0) % palette.length]
}
const tags = computed(() => [...new Set(rows.value.map(e => e.tag).filter(Boolean) as string[])].sort())
const matches = computed(() => rows.value.filter(e =>
  (!topic.value || topic.value === e.topic) && (!tag.value || e.tag === tag.value) &&
  (!key.value || key.value === e.keys) && searchable(e, query.value)))
const selected = computed(() => matches.value.find(m => m.seq === pin.value) || matches.value[0])
const body = computed(() => selected.value ? rawBody(selected.value) : '')
const tokens = computed(() => highlight(body.value))
const chart = computed(() => {
  const bins = Array.from({length:60}, () => new Map<string,number>())
  let count = 0
  for (const e of matches.value) {
    const pos = 59 - Math.floor((displayTime.value-e.at)/1000)
    if (!bins[pos]) continue
    const s = e.topic || ''
    bins[pos].set(s,(bins[pos].get(s) || 0)+1)
    count++
  }
  const sums = bins.map(bin => [...bin.values()].reduce((a,b) => a+b,0))
  return {bins, count, sums, max: Math.max(1,...sums)}
})

function follow() {
  pin.value = 0
  if (list.value) list.value.scrollTop = 0
}
watch([topic, query, tag, key], follow)
function resetFilters() { topic.value = ''; tag.value = ''; query.value = ''; key.value = ''; follow() }
function reset() { clear(); resetFilters(); raw.value = false }
function connect(r:Request) {
  dialog.value = false
  resetFilters()
  raw.value = false
  void start(r)
}
function related(value:string) {
  resetFilters()
  key.value = value
}
const copied = ref('')
let messageTimeout: ReturnType<typeof setTimeout>
async function copy(value:string) {
  try {
    if (window.runtime) {
      if (!await window.runtime.ClipboardSetText(value)) throw new Error()
    } else await navigator.clipboard.writeText(value)
    copied.value = t('Copied','已复制')
  } catch { copied.value = t('Clipboard unavailable','无法访问剪贴板') }
  clearTimeout(messageTimeout)
  messageTimeout = setTimeout(() => { copied.value = '' },1600)
}
</script>

<template>
  <main class="scope" :lang="lang">
    <header class="topbar">
      <img :src="logo" width="33" height="33" alt="" />
      <h1>MQScope</h1><i class="divider"></i>
      <strong class="clip">{{ mode==='demo' ? t('Local sandbox','本地沙盒') : name }}</strong>
      <span class="status" :class="state"><i></i>{{ labels[state] || state }}</span>
      <div class="spacer"></div>
      <button @click="lang=lang==='en'?'zh':'en'"><Icon name="locale"/>{{ t('中文','English') }}</button>
      <button class="box" :disabled="busy||!running" @click="stop"><Icon name="stop"/>{{ t('Stop','停止') }}</button>
      <button class="primary" :disabled="busy" @click="dialog=true"><Icon name="add"/>{{ t('Connect','连接') }}</button>
    </header>

    <div v-if="detail" class="banner" :class="state">
      <span class="clip" :title="detail">{{ state==='tap'?'MQSCOPE_TAP=':'' }}{{ detail }}</span>
      <button v-if="state==='tap'" @click="copy(detail)"><Icon name="copy"/>{{ t('Copy path','复制路径') }}</button>
    </div>

    <div class="workbench">
      <section class="activity panel">
        <div class="summary">
          <span><Icon name="pulse"/>{{ t('Last 60 seconds','最近 60 秒') }}</span>
          <div><b>{{ chart.count }}</b> {{ watchMode?t('samples','次采样'):t('messages','条消息') }}</div>
        </div>
        <div class="graph">
          <div class="bars">
            <div v-for="(bin,i) in chart.bins" :key="i" class="bar" :title="(59-i)+'s · '+chart.sums[i]">
              <div v-for="[s,n] in bin" :key="s" :style="{background:color(s),height:(100*n/chart.max)+'%'}"></div>
            </div>
          </div>
          <div class="ticks"><span>−60s</span><span>−45s</span><span>−30s</span><span>−15s</span><span>{{ frozen?t('Paused','已暂停'):t('Now','现在') }}</span></div>
        </div>
      </section>

      <section class="feed panel">
        <div class="heading">
          <h2>{{ watchMode?t('Queue samples','队列采样'):t('Message stream','消息流') }}</h2>
          <span class="count">{{ matches.length }}</span>
          <div class="spacer"></div>
          <button v-if="pin" @click="follow"><Icon name="up"/>{{ t('Follow latest','跟随最新') }}</button>
          <button :disabled="!running" :class="{active:frozen}" @click="pause"
            :title="t('Pause display only. Consumption continues.','仅暂停显示，消费仍会继续。')">
            <Icon :name="frozen?'play':'pause'"/>{{ frozen?t('Resume','恢复'):t('Pause view','暂停显示') }}
          </button>
          <button class="square" :aria-label="t('Clear buffer','清空缓存')" :title="t('Clear buffer','清空缓存')" @click="reset"><Icon name="clear"/></button>
        </div>
        <div class="topics">
          <button :class="{chosen:!topic}" @click="topic=''">{{ t('All topics','全部主题') }} <small>{{ rows.length }}</small></button>
          <button v-for="[s,n] in topicCounts" :key="s" :class="{chosen:s===topic}" @click="topic=s===topic?'':s" :title="s">
            <i class="dot" :style="{background:color(s)}"></i><span class="clip">{{ s }}</span><small>{{ n }}</small>
          </button>
        </div>
        <div class="filters">
          <label class="search"><Icon name="search"/>
            <input type="search" spellcheck="false" v-model="query" :placeholder="watchMode?t('Search topics or offsets','搜索主题或位点'):t('Search message ID, key, topic or body','搜索消息 ID、Key、主题或正文')" />
          </label>
          <button class="chip" v-if="key" @click="key=''"><span class="clip">{{ key }}</span><Icon name="close"/></button>
          <select v-if="!watchMode" v-model="tag" :aria-label="t('Filter by tag','按标签过滤')">
            <option value="">{{ t('All tags','全部标签') }}</option>
            <option v-for="v in tags" :key="v">{{ v }}</option>
          </select>
        </div>
        <div class="columns columns-title">
          <span>{{ t('Received','接收时间') }}</span><span>Topic</span>
          <span>{{ watchMode?t('Routes','路由数'):'Tag' }}</span><span>{{ watchMode?t('End Δ','末位点变化'):'Key' }}</span>
        </div>
        <div ref="list" class="stream">
          <button v-for="m in matches" :key="m.seq" class="columns" @click="pin=m.seq" :class="{selected:selected===m}">
            <span class="mono">{{ clock(m.at) }}</span>
            <span class="topic-name" :title="m.topic"><i class="dot" :style="{background:color(m.topic)}"></i><span class="clip">{{ m.topic }}</span></span>
            <span v-if="watchMode">{{ m.routes ?? '—' }}</span>
            <span v-else class="tag clip" :title="m.tag">{{ m.tag || '—' }}</span>
            <span class="mono clip" :title="m.keys">{{ watchMode ? (m.delta==null?'—':'+'+m.delta) : (m.keys || '—') }}</span>
          </button>
          <div v-if="!matches.length" class="empty">
            <Icon name="list"/>
            {{ rows.length?t('No matching events','没有匹配的记录'):running?t('Waiting for events','等待数据'):t('No events','暂无数据') }}
            <button v-if="topic||tag||key||query" @click="resetFilters">{{ t('Reset filters','清除筛选') }}</button>
          </div>
        </div>
      </section>

      <section class="inspector panel">
        <div class="heading">
          <h2>{{ watchMode?t('Sample details','采样详情'):t('Message details','消息详情') }}</h2>
          <div class="spacer"></div>
          <span v-if="selected" class="mono">{{ clock(selected.at) }}</span>
        </div>
        <template v-if="selected">
          <dl :key="selected.seq" class="metadata">
            <dt>Topic</dt><dd><i class="dot" :style="{background:color(selected.topic)}"></i>{{ selected.topic }}</dd>
            <template v-if="watchMode">
              <dt>{{ t('Routes','路由数') }}</dt><dd>{{ selected.routes??'—' }}</dd>
              <dt>{{ t('Result','结果') }}</dt><dd>{{ selected.detail }}</dd>
            </template>
            <template v-else>
              <dt>{{ t('Message ID','消息 ID') }}</dt>
              <dd class="mono">{{ selected.id || '—' }} <button v-if="selected.id" class="square" :aria-label="t('Copy ID','复制 ID')" @click="copy(selected.id)"><Icon name="copy"/></button></dd>
              <dt>Tag</dt><dd><span class="tag">{{ selected.tag || '—' }}</span></dd>
              <dt>Key</dt><dd>
                <button v-if="selected.keys" class="related" :title="t('Show events with the same key','关联相同 Key 的消息')" @click="related(selected.keys)">
                  <Icon name="link"/>{{ selected.keys }}
                </button><span v-else>—</span>
              </dd>
              <dt v-if="selected.attempt">{{ t('Attempt','投递次数') }}</dt><dd v-if="selected.attempt">{{ selected.attempt }}</dd>
            </template>
          </dl>
          <div class="body-tools">
            <Icon name="code"/><strong>{{ watchMode?t('Snapshot','快照'):t('Body','正文') }}</strong>
            <div class="spacer"></div>
            <div class="toggle">
              <button :class="{on:!raw}" @click="raw=false">{{ t('Pretty','格式化') }}</button>
              <button :class="{on:raw}" @click="raw=true">{{ t('Raw','原文') }}</button>
            </div>
            <button class="square" :aria-label="t('Copy body','复制正文')" @click="copy(body)"><Icon name="copy"/></button>
          </div>
          <div v-if="selected.truncated||(!watchMode&&selected.detail)" class="warning">{{ selected.detail || t('Truncated preview','预览已截断') }}</div>
          <pre :key="selected.seq"><template v-if="raw">{{ body }}</template><template v-else><span v-for="(token,i) in tokens" :key="i" :class="token.type">{{ token.value }}</span></template></pre>
        </template>
        <div v-else class="empty"><Icon name="code"/>{{ t('Select an event to inspect','选择记录查看详情') }}</div>
      </section>
    </div>

    <footer><i class="dot"></i><span class="clip">{{ description || labels[state] }}</span><div class="spacer"></div>{{ t('In memory','内存缓存') }} · {{ rows.length }} / 500</footer>
    <div v-if="copied" class="toast" role="status">{{ copied }}</div>
  </main>
  <ConnectDialog v-if="dialog" :lang="lang" initial-mode="watch" @close="dialog=false" @start="connect"/>
</template>
