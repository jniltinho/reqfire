<script setup>
// Realtime: a WebSocket or Server-Sent Events session opened by the server for you (destination rules and secret
// bindings apply). The log shows every message with its direction, time and size, and why the session ended.
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Plug, PlugZap, Send, Trash2, Square, Radio } from 'lucide-vue-next'
import { api } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'
import { num } from '../../format'
import { cleanHeaders, loadEnvs, realtimeKey, store } from '../../clientStore'
import VarInput from '../../components/client/VarInput.vue'
import KeyValueTable from '../../components/client/KeyValueTable.vue'
import AuthEditor from '../../components/client/AuthEditor.vue'
import Tabs from '../../components/Tabs.vue'

const route = useRoute()
const router = useRouter()
const KEY = realtimeKey()
const saved = (() => {
  try {
    localStorage.removeItem('reqfire.client.realtime') // the shared key of earlier versions
    return JSON.parse(localStorage.getItem(KEY) || '{}')
  } catch {
    return {}
  }
})()
const mode = ref(saved.mode || 'websocket')
const url = ref(saved.url || '')
const protocols = ref(saved.protocols || '')
const headers = ref(cleanHeaders((saved.headers || []).filter((h) => !h.secret)))
const auth = ref({ type: 'none' })
const envId = ref(0)
const section = ref('message')
const message = ref('')
const asJSON = ref(true)
const log = ref([])
const state = ref('idle') // idle | connecting | open
const logEl = ref(null)
const filter = ref('')
let ws = null
let sseCtrl = null

onMounted(async () => {
  await loadEnvs().catch(() => {})
  if (route.query.history) {
    try {
      const h = await api.get('/client/history/' + route.query.history)
      mode.value = h.kind === 'sse' ? 'sse' : 'websocket'
      url.value = h.request?.url || h.url
      headers.value = (h.request?.headers || []).map((x) => ({ ...x, value: x.secret ? '' : x.value }))
    } catch (e) {
      toast.error(e)
    }
    router.replace({ query: {} })
  }
})
// leaving the page (reload, another address, the tab closed) ends the session: a page kept in the browser's
// back/forward cache would otherwise hold the relay, and the target, open
function onHide() {
  try {
    ws?.close(1000, 'page closed')
  } catch {
    /* already closed */
  }
  sseCtrl?.abort()
}
window.addEventListener('pagehide', onHide)
onUnmounted(() => {
  window.removeEventListener('pagehide', onHide)
  disconnect()
})

function remember() {
  try {
    localStorage.setItem(
      KEY,
      JSON.stringify({
        mode: mode.value,
        url: url.value,
        protocols: protocols.value,
        headers: cleanHeaders(JSON.parse(JSON.stringify(headers.value.filter((h) => !h.secret)))),
      }),
    )
  } catch {
    /* ignore */
  }
}
const known = computed(() => {
  const s = new Set()
  for (const e of store.envs) if (e.global || e.id === envId.value) for (const v of e.variables) s.add(v.name)
  return s
})
function add(entry) {
  log.value.push({ ...entry, t: entry.at ? new Date(entry.at) : new Date() })
  if (log.value.length > 2000) log.value.splice(0, log.value.length - 2000)
  nextTick(() => {
    const el = logEl.value
    if (el && el.scrollHeight - el.scrollTop - el.clientHeight < 120) el.scrollTop = el.scrollHeight
  })
}
const request = () => ({ kind: mode.value, method: 'GET', url: url.value.trim(), headers: headers.value, auth: auth.value })

function connect() {
  if (!url.value.trim()) return toast.warn(t('Type the URL.'))
  remember()
  if (mode.value === 'sse') return openSSE()
  state.value = 'connecting'
  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:'
  ws = new WebSocket(proto + '//' + location.host + '/api/client/ws')
  ws.onopen = () =>
    ws.send(
      JSON.stringify({
        type: 'connect',
        request: request(),
        environment_id: envId.value,
        protocols: protocols.value
          .split(',')
          .map((x) => x.trim())
          .filter(Boolean),
      }),
    )
  ws.onmessage = (ev) => {
    let m
    try {
      m = JSON.parse(ev.data)
    } catch {
      return
    }
    if (m.type === 'open') {
      state.value = 'open'
      add({ kind: 'open', text: t('Connected') + (m.protocol ? ' · ' + m.protocol : ''), at: m.at })
    } else if (m.type === 'msg') add({ kind: m.dir, text: m.data, binary: m.binary, size: m.size, at: m.at })
    else if (m.type === 'close') {
      add({ kind: 'close', text: closeText(m), at: m.at })
      state.value = 'idle'
    } else if (m.type === 'error') add({ kind: 'error', text: m.detail, at: m.at })
  }
  ws.onclose = (ev) => {
    if (state.value !== 'idle' && ev.code !== 1000) add({ kind: 'close', text: t('The relay closed ({code})', { code: ev.code }) })
    state.value = 'idle'
    ws = null
  }
  ws.onerror = () => {
    if (state.value === 'connecting')
      add({ kind: 'error', text: t('The relay refused the connection (check your role and the page address).') })
  }
}
const byText = { target: 'by the target', you: 'by you', limit: 'limit', server: 'by the server' }
function closeText(m) {
  const who = t(byText[m.by] || m.by || '')
  return [m.code ? t('Closed with code {code}', { code: m.code }) : t('Closed'), m.reason, who].filter(Boolean).join(' · ')
}
async function openSSE() {
  state.value = 'connecting'
  sseCtrl = new AbortController()
  try {
    const res = await fetch('/api/client/sse', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-Requested-With': 'XMLHttpRequest', Accept: 'application/x-ndjson' },
      credentials: 'same-origin',
      body: JSON.stringify({ request: request(), environment_id: envId.value }),
      signal: sseCtrl.signal,
    })
    if (!res.ok) {
      const p = await res.json().catch(() => ({}))
      throw new Error(p.detail || p.title || res.statusText)
    }
    const reader = res.body.getReader()
    const dec = new TextDecoder()
    let buf = ''
    for (;;) {
      const { value, done } = await reader.read()
      if (done) break
      buf += dec.decode(value, { stream: true })
      let nl
      while ((nl = buf.indexOf('\n')) >= 0) {
        const line = buf.slice(0, nl).trim()
        buf = buf.slice(nl + 1)
        if (!line) continue
        const m = JSON.parse(line)
        if (m.type === 'open') {
          state.value = 'open'
          add({ kind: 'open', text: t('Stream open') + ' · ' + m.status, at: m.at })
        } else if (m.type === 'event') add({ kind: 'in', event: m.event, id: m.id, text: m.data, size: m.size, at: m.at })
        else if (m.type === 'close') add({ kind: 'close', text: closeText(m), at: m.at })
        else if (m.type === 'error') add({ kind: 'error', text: m.detail, at: m.at })
      }
    }
  } catch (e) {
    if (e?.name === 'AbortError') add({ kind: 'close', text: t('Stopped') })
    else add({ kind: 'error', text: e.message })
  } finally {
    state.value = 'idle'
    sseCtrl = null
  }
}
function disconnect() {
  if (ws) {
    try {
      ws.send(JSON.stringify({ type: 'close' }))
    } catch {
      ws.close()
    }
  }
  sseCtrl?.abort()
}
function sendMsg() {
  if (!ws || state.value !== 'open') return
  let data = message.value
  if (asJSON.value) {
    try {
      data = JSON.stringify(JSON.parse(data))
    } catch (e) {
      return toast.error(t('Not valid JSON: {e}', { e: e.message }))
    }
  }
  ws.send(JSON.stringify({ type: 'send', data }))
}
const shown = computed(() => {
  const q = filter.value.toLowerCase()
  return q ? log.value.filter((x) => (x.text || '').toLowerCase().includes(q) || (x.event || '').toLowerCase().includes(q)) : log.value
})
const counts = computed(() => ({
  out: log.value.filter((x) => x.kind === 'out').length,
  in: log.value.filter((x) => x.kind === 'in').length,
}))
const time = (d) => d.toLocaleTimeString(undefined, { hour12: false }) + '.' + String(d.getMilliseconds()).padStart(3, '0')
const sections = computed(() => [
  ...(mode.value === 'websocket' ? [{ id: 'message', label: 'Message' }] : []),
  { id: 'headers', label: 'Headers', count: headers.value.filter((h) => !h.disabled && h.name).length || null },
  { id: 'auth', label: 'Authorization' },
])
function setMode(m) {
  if (state.value !== 'idle') return
  mode.value = m
  section.value = m === 'websocket' ? 'message' : 'headers'
  if (m === 'sse' && /^wss?:/.test(url.value)) url.value = url.value.replace(/^ws/, 'http')
  if (m === 'websocket' && /^https?:/.test(url.value)) url.value = url.value.replace(/^http/, 'ws')
}
</script>

<template>
  <div class="page">
    <div class="page-head">
      <h1>{{ t('Realtime') }}</h1>
      <span class="sub">{{ t('WebSocket and Server-Sent Events sessions, opened by the server to an authorized host.') }}</span>
    </div>
    <form class="card flex flex-wrap items-center gap-2 p-3" @submit.prevent="state === 'idle' ? connect() : disconnect()">
      <div class="flex gap-1" role="radiogroup" :aria-label="t('Protocol')">
        <button
          type="button"
          role="radio"
          class="preset"
          :class="{ on: mode === 'websocket' }"
          :aria-checked="mode === 'websocket'"
          @click="setMode('websocket')"
        >
          WebSocket
        </button>
        <button
          type="button"
          role="radio"
          class="preset"
          :class="{ on: mode === 'sse' }"
          :aria-checked="mode === 'sse'"
          @click="setMode('sse')"
        >
          SSE
        </button>
      </div>
      <VarInput
        v-model="url"
        class="flex-1"
        :known="known"
        label="URL"
        :placeholder="mode === 'websocket' ? 'wss://echo.example.org/socket' : 'https://api.example.org/events'"
        :disabled="state !== 'idle'"
      />
      <input
        v-if="mode === 'websocket'"
        v-model="protocols"
        class="inp w-44!"
        :placeholder="t('Subprotocols')"
        :disabled="state !== 'idle'"
        :aria-label="t('Subprotocols')"
      />
      <select v-model.number="envId" class="inp w-44!" :disabled="state !== 'idle'" :aria-label="t('Environment')">
        <option :value="0">{{ t('No environment') }}</option>
        <option v-for="e in store.envs.filter((x) => !x.global)" :key="e.id" :value="e.id">{{ e.name }}</option>
      </select>
      <button v-if="state === 'idle'" class="btn"><Plug :size="14" />{{ mode === 'sse' ? t('Open stream') : t('Connect') }}</button>
      <button v-else class="btn-danger"><Square :size="12" />{{ mode === 'sse' ? t('Stop') : t('Disconnect') }}</button>
      <span class="tag" :class="state === 'open' ? 'ok' : state === 'connecting' ? 'warn' : 'soft'" role="status">
        <PlugZap v-if="state === 'open'" :size="12" />{{
          t(state === 'open' ? 'connected' : state === 'connecting' ? 'connecting…' : 'not connected')
        }}
      </span>
    </form>
    <div class="rt-split">
      <div class="card rt-side">
        <Tabs v-model="section" :tabs="sections" />
        <div class="min-h-0 flex-1 overflow-auto pt-3">
          <template v-if="section === 'message' && mode === 'websocket'">
            <textarea
              v-model="message"
              class="inp code h-48!"
              spellcheck="false"
              :aria-label="t('Message')"
              placeholder='{ "ping": 1 }'
              @keydown.ctrl.enter.prevent="sendMsg"
            />
            <div class="mt-2 flex items-center gap-2">
              <label class="flex items-center gap-1 text-[12px]"><input v-model="asJSON" type="checkbox" />JSON</label>
              <button type="button" class="btn ml-auto" :disabled="state !== 'open' || !message" @click="sendMsg">
                <Send :size="14" />{{ t('Send') }}
              </button>
            </div>
            <p class="hint mt-2">{{ t('Messages of up to 1 MiB. Ctrl+Enter sends.') }}</p>
          </template>
          <KeyValueTable
            v-else-if="section === 'headers'"
            :rows="headers"
            :known="known"
            secrets
            name-placeholder="Header"
            :disabled="state !== 'idle'"
          />
          <AuthEditor v-else :auth="auth" :known="known" :inherit="false" :disabled="state !== 'idle'" />
        </div>
      </div>
      <div class="card rt-log-card">
        <div class="flex items-center gap-2 border-b border-line px-3 py-2 text-[12px]">
          <Radio :size="13" /><b>{{ t('Log') }}</b>
          <span class="text-fg-muted">↑ {{ counts.out }} · ↓ {{ counts.in }}</span>
          <input v-model="filter" class="inp ml-auto h-7! w-48!" :placeholder="t('Filter')" />
          <button type="button" class="btn-ghost" :title="t('Clear the log')" @click="log = []"><Trash2 :size="13" /></button>
        </div>
        <ol ref="logEl" class="rt-log" aria-live="polite">
          <li v-for="(x, i) in shown" :key="i" class="rt-row" :class="'rt-' + x.kind">
            <span class="rt-t">{{ time(x.t) }}</span>
            <span class="rt-d">{{ { out: '↑', in: '↓', open: '●', close: '■', error: '!' }[x.kind] }}</span>
            <span class="rt-x">
              <b v-if="x.event" class="mr-1"
                >{{ x.event }}<small v-if="x.id" class="text-fg-muted"> #{{ x.id }}</small></b
              >
              <span v-if="x.binary" class="tag soft mr-1">{{ t('binary') }}</span
              >{{ x.text }}
            </span>
            <span v-if="x.size != null" class="rt-s">{{ num(x.size) }} B</span>
          </li>
          <li v-if="!log.length" class="empty">{{ t('Connect to see the messages here.') }}</li>
        </ol>
      </div>
    </div>
  </div>
</template>

<style scoped>
.rt-split {
  flex: 1 1 auto;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(300px, 420px) minmax(0, 1fr);
  gap: 12px;
}
.rt-side,
.rt-log-card {
  display: flex;
  flex-direction: column;
  min-height: 0;
  padding: 8px 10px;
}
.rt-log-card {
  padding: 0;
}
.rt-log {
  flex: 1;
  overflow: auto;
  font-family: var(--font-mono, monospace);
  font-size: 12px;
  padding: 4px 0;
}
.rt-row {
  display: grid;
  grid-template-columns: 96px 18px minmax(0, 1fr) auto;
  gap: 6px;
  padding: 3px 10px;
  border-bottom: 1px solid color-mix(in srgb, var(--color-line) 50%, transparent);
}
.rt-t {
  color: var(--color-fg-muted);
}
.rt-x {
  white-space: pre-wrap;
  word-break: break-all;
}
.rt-s {
  color: var(--color-fg-muted);
}
.rt-out .rt-d {
  color: #2b6cb0;
}
.rt-in .rt-d {
  color: #1a8a4a;
}
.rt-open,
.rt-close {
  background: var(--color-surface-2);
}
.rt-error {
  color: var(--color-err);
}
@media (max-width: 1000px) {
  .rt-split {
    grid-template-columns: 1fr;
  }
}
</style>
