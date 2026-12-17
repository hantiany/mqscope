<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import {
  isVpcEndpoint, loadProfiles, namespaceFor, newProfile, profileIssue, saveProfiles, snapshot, startRequest,
  type Profile, type Request,
} from './connect'

const props = defineProps<{ lang?: 'en' | 'zh'; initialMode?: Request['mode'] }>()
const emit = defineEmits<{ close: []; start: [request: Request] }>()

const en = {
  title: 'Connect to RocketMQ', close: 'Close', profiles: 'Saved connections', fresh: 'New connection',
  remove: 'Delete connection', deletePrompt: 'Delete this saved connection?', cancel: 'Cancel', confirm: 'Delete',
  live: 'Consumer', watch: 'Watch', tap: 'Go tap', demo: 'Demo',
  name: 'Connection name', optional: 'Optional', deployment: 'Deployment', self: 'Self-hosted', cloud: 'Alibaba Cloud',
  endpoint: '5.x gRPC proxy endpoint', namespace: 'Namespace', inferred: 'From hostname',
  user: 'Username', pass: 'Password', key: 'Instance username', secret: 'Instance password',
  privacy: 'Enter both credentials or leave both blank. Credentials are never saved.',
  cloudPrivacy: 'Use the RocketMQ 5.x instance credentials. For VPC identity authentication, leave both fields blank.',
  insecure: 'TLS is off. Only anonymous connections are allowed.',
  group: 'Consumer group', groupHint: 'Create a dedicated group with the MQSCOPE_ prefix first.',
  topic: 'Topic', tag: 'Tag', all: 'All tags', add: 'Add topic', drop: 'Remove topic',
  ack: 'I understand MQScope will acknowledge messages for this consumer group.',
  readOnly: 'Read-only access', watchInfo: 'View routes and queue offsets when available. Watch uses no consumer group and cannot read message bodies.',
  tapTitle: 'Inspect messages from a local Go service',
  tapInfo: 'Start the listener, then set MQSCOPE_TAP to the socket path shown in MQScope. Run your instrumented Go service as the same user on this machine.',
  tapNote: 'Call mqtap.Observe in your consumer callback to forward a copy of each message. The service controls acknowledgements.',
  demoTitle: 'Explore with sample messages',
  demoInfo: 'Inspect generated messages and try the filters. The demo runs entirely on this device without a network connection.',
  save: 'Save connection', update: 'Update connection', saved: 'Connection saved locally.', removed: 'Connection deleted.',
  storage: 'Cannot access saved connections on this device. You can still connect.',
  needName: 'Enter a name to save this connection.',
  duplicateName: 'Choose a different name or select the saved connection to update it.',
  invalidCloud: 'Enter the instance hostname and port, without a protocol.',
  invalidEndpoint: 'Enter one gRPC proxy as host:port, without a protocol. Use a port from 1 to 65535.',
  invalidNamespace: 'Use up to 127 letters, digits, periods, underscores or hyphens for the namespace.',
  invalidGroup: 'Use MQSCOPE_ followed by 1–119 letters, digits, underscores or hyphens.',
  invalidTopic: 'Enter a topic using 1–127 letters, digits, periods, underscores or hyphens.',
  duplicateTopic: 'Each topic can appear only once.',
  invalidTag: 'Enter one tag using letters, digits, periods, underscores or hyphens, or leave it blank.',
  invalidUser: 'Enter a valid username without spaces, commas or slashes.',
  invalidPass: 'Enter a password for this connection.',
  needAck: 'Confirm that MQScope may acknowledge messages for the group.',
  actions: { live: 'Start consumer', watch: 'Start watching', tap: 'Start listener', demo: 'Open demo' },
}
const zh: typeof en = {
  title: '连接到 RocketMQ', close: '关闭', profiles: '已保存的连接', fresh: '新建连接',
  remove: '删除连接', deletePrompt: '要删除当前保存的连接吗？', cancel: '取消', confirm: '删除',
  live: '消费', watch: '只读', tap: 'Go 旁路', demo: '演示',
  name: '连接名称', optional: '选填', deployment: '部署方式', self: '自建', cloud: '阿里云',
  endpoint: '5.x gRPC 代理地址', namespace: '命名空间', inferred: '从域名自动提取',
  user: '用户名', pass: '密码', key: '实例用户名', secret: '实例密码',
  privacy: '用户名和密码请同时填写或同时留空。凭据不会保存。',
  cloudPrivacy: '请填写 RocketMQ 5.x 实例用户名和密码。VPC 已启用免密身份识别时可同时留空。',
  insecure: 'TLS 已关闭，仅允许匿名连接。',
  group: '消费组', groupHint: '请先创建以 MQSCOPE_ 开头的专用消费组。',
  topic: '主题', tag: '标签', all: '全部标签', add: '添加主题', drop: '移除主题',
  ack: '我已了解 MQScope 会为该消费组确认消息（ACK）。',
  readOnly: '只读访问', watchInfo: '查看主题路由和可获取的队列位点。此模式不使用消费组，无法查看消息正文。',
  tapTitle: '查看本机 Go 服务收到的消息',
  tapInfo: '启动监听后，将环境变量 MQSCOPE_TAP 设为界面显示的套接字路径。在本机以相同用户运行已接入 SDK 的 Go 服务。',
  tapNote: '在消费回调中调用 mqtap.Observe 转发消息副本。消息确认仍由原服务控制。',
  demoTitle: '通过示例消息体验 MQScope',
  demoInfo: '查看本机生成的示例消息并试用筛选功能。演示模式无需联网。',
  save: '保存连接', update: '更新连接', saved: '连接已保存到本机。', removed: '连接已删除。',
  storage: '无法访问本机保存的连接，仍可直接连接。',
  needName: '请填写要保存的连接名称。',
  duplicateName: '请更换名称，或选择已保存的同名连接进行更新。',
  invalidCloud: '请填写实例域名和端口，不含协议前缀。',
  invalidEndpoint: '请按 host:port 格式填写一个 gRPC 代理地址，不含协议前缀。端口范围为 1 至 65535。',
  invalidNamespace: '命名空间最多 127 个字符，仅限英文字母、数字、点、下划线或短横线。',
  invalidGroup: '请以 MQSCOPE_ 开头，后接 1 至 119 个英文字母、数字、下划线或短横线。',
  invalidTopic: '请输入 1 至 127 个字符的主题，仅限英文字母、数字、点、下划线或短横线。',
  duplicateTopic: '每个主题只能添加一次。',
  invalidTag: '请填写单个标签或留空。标签仅限英文字母、数字、点、下划线或短横线。',
  invalidUser: '请填写有效的用户名，不能包含空格、逗号或斜线。',
  invalidPass: '请填写连接密码。',
  needAck: '请确认允许 MQScope 为该消费组确认消息。',
  actions: { live: '开始消费', watch: '开始观察', tap: '启动监听', demo: '打开演示' },
}
const t = computed(() => props.lang === 'zh' ? zh : en)

const modes = ['live', 'watch', 'tap', 'demo'] as const
const icons = {
  live: 'M2 12h5l3-8 4 16 3-8h5',
  watch: 'M2 12s3.6-7 10-7 10 7 10 7-3.6 7-10 7S2 12 2 12Zm13 0a3 3 0 1 1-6 0 3 3 0 1 1 6 0Z',
  tap: 'M9 3v5m6-5v5M5 8h14M7 8v4a5 5 0 0 0 10 0V8m-5 9v4',
  demo: 'M6 4.5v15L19 12 6 4.5Z',
}
const mode = ref(props.initialMode ?? 'live')
const remote = computed(() => mode.value === 'live' || mode.value === 'watch')
const dialog = ref<HTMLDialogElement>()
const body = ref<HTMLElement>()
const draft = ref(newProfile())
const profiles = ref<Profile[]>([])
const selected = ref('')
const updating = computed(() => !!selected.value && selected.value === draft.value.name.trim())
const deleting = ref(false)
const storageAvailable = ref(true)
const username = ref('')
const password = ref('')
const ack = ref(false)
const errorField = ref('')
const notice = ref<Exclude<keyof typeof en, 'actions'> | ''>('')

function resetNotice() {
  deleting.value = false
  errorField.value = ''
  notice.value = ''
}

function clearAuth() {
  username.value = ''
  password.value = ''
  ack.value = false
}

watch([draft, username, password, ack], resetNotice, { deep: true, flush: 'sync' })
watch([() => draft.value.tls, () => draft.value.endpoint, () => draft.value.cloud], clearAuth, { flush: 'sync' })
watch(() => draft.value.group, () => { ack.value = false })

function switchMode(next: Request['mode']) {
  if (next === mode.value) return
  mode.value = next
  if (next === 'live' || next === 'watch') draft.value.mode = next
  else clearAuth()
  ack.value = false
  resetNotice()
  if (body.value) body.value.scrollTop = 0
}

function chooseProfile(name: string) {
  const stored = profiles.value.find(p => p.name === name)
  draft.value = stored ? snapshot(stored) : newProfile()
  if (stored) switchMode(stored.mode)
  else if (mode.value === 'watch') draft.value.mode = 'watch'
  selected.value = name
  clearAuth()
  resetNotice()
  if (body.value) body.value.scrollTop = 0
}

function changeDeployment() {
  if (draft.value.cloud) draft.value.tls = true
  draft.value.namespace = ''
}

function focusField(field: string) {
  nextTick(() => {
    const el = dialog.value?.querySelector<HTMLInputElement>('[name="' + field + '"]')
    el?.focus({ preventScroll: true })
    el?.scrollIntoView({ block: 'nearest' })
  })
}

function addTopic() {
  const rows = draft.value.subscriptions
  if (rows.length >= 8) return
  rows.push({ topic: '', tag: '' })
  focusField('topic-' + (rows.length - 1))
}

function invalid(field: string, key: typeof notice.value) {
  errorField.value = field
  notice.value = key
  focusField(field)
}

function persist(next: Profile[]) {
  try {
    saveProfiles(next)
    profiles.value = next
    return true
  } catch {
    invalid('', 'storage')
    return false
  }
}

function removeProfile() {
  if (!deleting.value || !selected.value) return
  if (persist(profiles.value.filter(p => p.name !== selected.value))) {
    chooseProfile('')
    notice.value = 'removed'
  }
}

function save() {
  resetNotice()
  const p = snapshot(draft.value)
  if (!p.name) return invalid('name', 'needName')
  if (!updating.value && profiles.value.some(other => other.name === p.name)) {
    return invalid('name', 'duplicateName')
  }
  const issue = profileIssue(p)
  if (issue) return invalid(issue.field, issue.key)
  const next = updating.value
    ? profiles.value.map(old => old.name === selected.value ? p : old)
    : [...profiles.value, p]
  if (persist(next)) {
    selected.value = p.name
    notice.value = 'saved'
  }
}

function start() {
  if (deleting.value) return
  resetNotice()
  const p = snapshot(draft.value)
  if (remote.value) {
    const issue = profileIssue(p)
    if (issue) return invalid(issue.field, issue.key)
    const requiresAuth = p.cloud && !isVpcEndpoint(p.endpoint)
    if (p.tls && (requiresAuth || username.value || password.value)) {
      if (!/^[!-~]+$/.test(username.value) || /[,/]/.test(username.value)) return invalid('username', 'invalidUser')
      if (!password.value.trim() || /[\r\n\x00]/.test(password.value)) return invalid('password', 'invalidPass')
    }
    if (mode.value === 'live' && !ack.value) return invalid('ack', 'needAck')
  }
  const request = startRequest(mode.value, p, username.value, password.value)
  clearAuth()
  emit('start', request)
}

onMounted(() => {
  if (mode.value === 'watch') draft.value.mode = 'watch'
  try {
    profiles.value = loadProfiles()
  } catch {
    storageAvailable.value = false
  }
  dialog.value?.showModal()
  if (remote.value) focusField('endpoint')
})
</script>

<template>
  <dialog ref="dialog" class="connect" aria-labelledby="connection-title" :lang="lang ?? 'en'" @cancel.prevent="emit('close')">
    <form autocomplete="off" autocapitalize="off" spellcheck="false" novalidate @submit.prevent="start">
      <div class="top">
        <h2 id="connection-title">{{ t.title }}</h2>
        <template v-if="remote && profiles.length">
          <select class="profiles" :aria-label="t.profiles" :value="selected" @change="chooseProfile(($event.target as HTMLSelectElement).value)">
            <option value="">{{ t.fresh }}</option>
            <optgroup :label="t.profiles">
              <option v-for="p in profiles" :key="p.name" :value="p.name">{{ p.name }}</option>
            </optgroup>
          </select>
          <button v-if="selected" type="button" class="icon remove" :aria-label="t.remove" :title="t.remove" @click="deleting = !deleting">
            <svg viewBox="0 0 24 24"><path d="M3 6h18M9 6V3h6v3M6 6l1 15h10l1-15m-8 4v7m4-7v7"/></svg>
          </button>
        </template>
        <button type="button" class="icon" :aria-label="t.close" :title="t.close" @click="emit('close')">
          <svg viewBox="0 0 24 24"><path d="m6 6 12 12M6 18 18 6"/></svg>
        </button>
      </div>
      <div class="modes">
        <button v-for="item in modes" :key="item" type="button" :aria-pressed="mode === item" @click="switchMode(item)">
          <svg viewBox="0 0 24 24"><path :d="icons[item]"/></svg>
          {{ t[item] }}
        </button>
      </div>

      <div v-if="deleting" class="confirm" role="alert">
        <span>{{ t.deletePrompt }} <strong>{{ selected }}</strong></span>
        <button type="button" class="btn" @click="deleting = false">{{ t.cancel }}</button>
        <button type="button" class="btn danger" @click="removeProfile">{{ t.confirm }}</button>
      </div>

      <div ref="body" class="body">
        <div v-if="remote" class="fields">
          <div class="row">
            <label>{{ t.name }}
              <input v-model="draft.name" name="name" maxlength="64" :placeholder="t.optional" :aria-invalid="errorField === 'name'">
            </label>
            <label>{{ t.deployment }}
              <select v-model="draft.cloud" name="deployment" @change="changeDeployment">
                <option :value="false">{{ t.self }}</option>
                <option :value="true">{{ t.cloud }}</option>
              </select>
            </label>
            <label class="security">TLS
              <span><input v-model="draft.tls" type="checkbox" name="tls" role="switch" :disabled="draft.cloud"></span>
            </label>
          </div>

          <div class="row">
            <label class="wide">{{ t.endpoint }}
              <input v-model="draft.endpoint" name="endpoint" placeholder="host:port" :aria-invalid="errorField === 'endpoint'" class="mono">
            </label>
            <label>{{ t.namespace }}
              <input v-if="draft.cloud" name="namespace" :value="namespaceFor(draft)" :placeholder="t.inferred" readonly>
              <input v-else v-model="draft.namespace" name="namespace" :placeholder="t.optional" :aria-invalid="errorField === 'namespace'">
            </label>
          </div>

          <div>
            <div v-if="draft.tls" class="row">
              <label>{{ draft.cloud ? t.key : t.user }}
                <input v-model="username" name="username" autocomplete="off" :aria-invalid="errorField === 'username'">
              </label>
              <label>{{ draft.cloud ? t.secret : t.pass }}
                <input v-model="password" name="password" type="password" autocomplete="off" :aria-invalid="errorField === 'password'">
              </label>
            </div>
            <p class="privacy" :class="{ warning: !draft.tls }">
              <svg viewBox="0 0 24 24">
                <rect x="5" y="10" width="14" height="11" rx="2"/>
                <path :d="draft.tls ? 'M8 10V7a4 4 0 0 1 8 0v3' : 'M8 10V7a4 4 0 0 1 8 0'"/>
              </svg>
              {{ !draft.tls ? t.insecure : draft.cloud ? t.cloudPrivacy : t.privacy }}
            </p>
          </div>

          <label v-if="mode === 'live'" class="group">
            <span>{{ t.group }} <small>{{ t.groupHint }}</small></span>
            <input v-model="draft.group" name="group" placeholder="MQSCOPE_" :aria-invalid="errorField === 'group'" class="mono">
          </label>

          <div class="topics">
            <div v-for="(row, i) in draft.subscriptions" :key="i" class="row">
              <label>
                <span v-if="i === 0">{{ t.topic }}</span>
                <input v-model="row.topic" :name="'topic-' + i" :aria-label="t.topic + ' ' + (i + 1)" :aria-invalid="errorField === 'topic-' + i">
              </label>
              <label v-if="mode === 'live'">
                <span v-if="i === 0">{{ t.tag }}</span>
                <input v-model="row.tag" :name="'tag-' + i" :aria-label="t.tag + ' ' + (i + 1)" :aria-invalid="errorField === 'tag-' + i" :placeholder="t.all">
              </label>
              <button v-if="draft.subscriptions.length > 1" class="icon remove" type="button"
                :aria-label="t.drop + ' ' + (i + 1)" :title="t.drop" @click="draft.subscriptions.splice(i, 1)">
                <svg viewBox="0 0 24 24"><path d="M5 12h14"/></svg>
              </button>
            </div>
            <button type="button" class="add" :disabled="draft.subscriptions.length === 8" @click="addTopic">
              <svg viewBox="0 0 24 24"><path d="M5 12h14m-7-7v14"/></svg>
              {{ t.add }} <span>{{ draft.subscriptions.length }}/8</span>
            </button>
          </div>

          <label v-if="mode === 'live'" class="ack">
            <input v-model="ack" name="ack" type="checkbox" :aria-invalid="errorField === 'ack'">
            {{ t.ack }}
          </label>
          <div v-else class="readonly">
            <svg viewBox="0 0 24 24"><path :d="icons.watch"/></svg>
            <div><strong>{{ t.readOnly }}</strong><p>{{ t.watchInfo }}</p></div>
          </div>
        </div>

        <div v-else class="offline">
          <div class="badge"><svg viewBox="0 0 24 24"><path :d="icons[mode]"/></svg></div>
          <div>
            <h3>{{ mode === 'tap' ? t.tapTitle : t.demoTitle }}</h3>
            <p>{{ mode === 'tap' ? t.tapInfo : t.demoInfo }}</p>
            <p v-if="mode === 'tap'">{{ t.tapNote }}</p>
          </div>
        </div>
      </div>

      <div v-if="remote && (!storageAvailable || notice)" class="notice" role="status"
        :class="{ error: errorField || !storageAvailable || notice === 'storage' }">
        {{ notice ? t[notice] : t.storage }}
      </div>

      <div class="actions">
        <button v-if="remote" type="button" class="btn save" :disabled="!storageAvailable || deleting" @click="save">
          <svg viewBox="0 0 24 24"><path d="M5 3h11l4 4v14H4V3Zm3 0v6h7V3m-7 18v-8h8v8"/></svg>
          {{ updating ? t.update : t.save }}
        </button>
        <button type="button" class="btn" @click="emit('close')">{{ t.cancel }}</button>
        <button type="submit" class="btn primary" :disabled="deleting">{{ t.actions[mode] }}</button>
      </div>
    </form>
  </dialog>
</template>

<style scoped>
.connect {
  --ink: #152238;
  --muted: #63748a;
  --accent: #205bdb;
  --edge: #e2e8ef;
  --teal: #008374;
  --red: #b73342;
  --gutter: 24px;
  width: min(680px, calc(100vw - 32px));
  max-width: none;
  max-height: none;
  margin: auto;
  padding: 0;
  overflow: hidden;
  color: var(--ink);
  background: #fff;
  color-scheme: light;
  border: 1px solid #dfe5ed;
  border-radius: 16px;
  box-shadow: 0 30px 80px #11274430, 0 4px 18px #11274413;
  font: 13px/1.4 -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
  letter-spacing: normal;
  text-align: left;
  -webkit-app-region: no-drag;
  --wails-draggable: no-drag;
}
.connect::backdrop { background: #12213b52; }
.connect *, .connect { box-sizing: border-box; }
.connect form { display: flex; flex-direction: column; margin: 0; max-height: calc(100vh - 32px); }
.connect h2, .connect h3, .connect p { margin: 0; }
.connect h2 { flex: 1; color: var(--ink); font-weight: 650; font-size: 18px; letter-spacing: -.35px; }
.connect svg {
  flex: none;
  width: 16px;
  height: 16px;
  fill: none;
  stroke: currentColor;
  stroke-linecap: round;
  stroke-linejoin: round;
  stroke-width: 1.8;
}
.connect button, .connect input, .connect select { margin: 0; font: inherit; color: inherit; }
.connect button {
  display: inline-flex;
  justify-content: center;
  align-items: center;
  gap: 7px;
  height: auto;
  min-width: 0;
  padding: 0;
  border: 0;
  border-radius: 7px;
  background: none;
  box-shadow: none;
  font-weight: 550;
  white-space: nowrap;
  cursor: pointer;
}
.connect button:disabled { opacity: .5; cursor: default; }
.connect button:focus-visible, .connect input[type=checkbox]:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}
.top, .modes, .actions, .confirm, .row { display: flex; align-items: center; }
.top { gap: 7px; padding: 16px var(--gutter) 8px; }
.connect .icon { width: 32px; height: 32px; color: var(--muted); }
.connect .icon:hover { color: var(--ink); background: #eff3f8; }
.connect .remove:hover { color: var(--red); background: #fff0f1; }
.connect .profiles { width: 200px; font-size: 12px; }
.modes { flex-shrink: 0; padding: 0 var(--gutter); gap: 22px; border-bottom: 1px solid var(--edge); }
.modes button { position: relative; height: 42px; color: var(--muted); padding: 0 4px; }
.modes button:hover { color: var(--ink); }
.modes button[aria-pressed=true] { color: var(--accent); }
.modes button[aria-pressed=true]::after {
  position: absolute;
  right: 0;
  bottom: -1px;
  left: 0;
  height: 2px;
  background: currentColor;
  content: "";
}
.body { overflow-y: auto; overscroll-behavior: contain; padding: 18px var(--gutter); scroll-padding: 22px; }
.fields, .topics { display: grid; gap: 14px; }
.row { align-items: end; gap: 14px; }
.fields label {
  display: grid;
  gap: 5px;
  min-width: 0;
  flex: 1;
  color: #33435a;
  font-size: 12px;
  font-weight: 550;
}
.row .wide { flex: 1.6; }
.connect input:not([type=checkbox]), .connect select {
  min-width: 0;
  width: 100%;
  height: 34px;
  padding: 0 10px;
  border: 1px solid #d0d9e5;
  border-radius: 7px;
  background: white;
  color: var(--ink);
  box-shadow: 0 1px 2px #15223806;
  text-overflow: ellipsis;
  font-weight: normal;
  font-size: 13px;
  user-select: text;
}
.connect select { cursor: pointer; appearance: auto; }
.connect input.mono { font: 12.5px ui-monospace, SFMono-Regular, Consolas, monospace; }
.connect input::placeholder { color: #8a98ac; }
.connect input[readonly] { background: #f5f7fa; color: var(--muted); }
.connect input:not([type=checkbox]):focus, .connect select:focus {
  outline: 0;
  border-color: #5182ec;
  box-shadow: 0 0 0 3px #205bdb15;
}
.connect input[aria-invalid=true] { outline: 1.5px solid var(--red) !important; outline-offset: 0; }
.row .security { flex: none; align-content: end; padding: 0 6px; }
.security span { display: flex; align-items: center; height: 34px; }
.security input {
  appearance: none;
  width: 32px;
  height: 18px;
  padding: 0;
  border-radius: 18px;
  border: 0;
  background: #a4b1c2;
  cursor: pointer;
}
.security input:checked { background: var(--teal); }
.security input:disabled { opacity: .66; cursor: default; }
.security input::after {
  content: "";
  display: block;
  width: 14px;
  height: 14px;
  margin: 2px;
  border-radius: 50%;
  background: white;
  box-shadow: 0 1px 3px #15223833;
}
.security input:checked::after { transform: translateX(14px); }
.connect .privacy, .group small { font-size: 12px; font-weight: 400; color: var(--muted); }
.connect .privacy { display: flex; align-items: center; gap: 5px; margin-top: 7px; }
.privacy svg { width: 14px; height: 14px; color: var(--teal); }
.connect .warning, .warning svg { color: #935408; margin: 0; }
.group small { margin-left: 10px; }
.topics { position: relative; gap: 8px; }
.topics .add {
  position: absolute;
  top: -2px;
  right: 0;
  height: 20px;
  font-size: 12px;
  gap: 4px;
  color: var(--accent);
}
.add svg { width: 14px; height: 14px; }
.add span { color: var(--muted); margin-left: 4px; font-variant-numeric: tabular-nums; }
.add:hover:not(:disabled) { text-decoration: underline; }
.fields .ack {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 10px 12px;
  border-radius: 8px;
  color: #67512e;
  background: #fff8e9;
  cursor: pointer;
  font-weight: 450;
}
.ack input { width: 15px; height: 15px; flex: none; accent-color: var(--accent); cursor: pointer; }
.readonly, .offline { display: flex; gap: 12px; line-height: 1.55; }
.readonly { padding: 12px; border-radius: 8px; background: #eff9f7; color: #285f55; }
.readonly svg { margin-top: 2px; }
.readonly p { margin-top: 2px; }
.offline { padding: 16px 8px 18px 0; gap: 16px; }
.offline .badge {
  display: grid;
  place-items: center;
  width: 42px;
  height: 42px;
  flex: none;
  border-radius: 12px;
  background: #edf3ff;
  color: var(--accent);
}
.badge svg { width: 22px; height: 22px; }
.offline h3 { font-size: 16px; font-weight: 600; }
.offline p { color: var(--muted); margin-top: 8px; line-height: 1.65; user-select: text; }
.notice { padding: 10px var(--gutter); background: #eff9f7; color: #116353; font-size: 12px; }
.confirm, .notice.error { background: #fff2f3; color: var(--red); }
.confirm { gap: 8px; padding: 10px var(--gutter); }
.confirm span { margin-right: auto; min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.actions { flex: none; justify-content: flex-end; gap: 10px; border-top: 1px solid var(--edge); padding: 14px var(--gutter); }
.connect .btn {
  height: 34px;
  padding: 0 14px;
  color: #33435a;
  background: white;
  border: 1px solid #d0d9e5;
  box-shadow: 0 1px 2px #15223808;
}
.connect .save { margin-right: auto; }
.connect .btn:hover:not(:disabled) { background: #f5f8fc; }
.connect .primary { color: white; border-color: var(--accent); background: var(--accent); }
.connect .danger { color: white; border-color: var(--red); background: var(--red); }
.connect .primary:hover:not(:disabled) { background: #174bc1; }
.connect .danger:hover:not(:disabled) { background: #972635; }
@media (max-height: 710px) {
  .connect form { max-height: calc(100vh - 24px); }
  .top { padding-top: 10px; padding-bottom: 4px; }
  .modes button { height: 36px; }
  .body { padding-block: 12px; }
  .fields { gap: 10px; }
  .actions { padding-block: 10px; }
}
</style>
