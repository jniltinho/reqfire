<script setup>
// The API client's REST (and GraphQL) page: request tabs, the request editor, Send / Cancel, the preview of what
// will be sent, the tab's cookie session, saving to a collection, and the response.
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Plus, X, Send, Square, Eye, Save, Cookie, FlaskConical, Code2, Layers, ChevronDown } from 'lucide-vue-next'
import { api, can } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'
import { askConfirm } from '../../dialogs'
import { store, loadTabs, loadEnvs, newTab, closeTab, isDirty, markSaved, sendBody, emptyRequest } from '../../clientStore'
import Tabs from '../../components/Tabs.vue'
import VarInput from '../../components/client/VarInput.vue'
import KeyValueTable from '../../components/client/KeyValueTable.vue'
import AuthEditor from '../../components/client/AuthEditor.vue'
import BodyEditor from '../../components/client/BodyEditor.vue'
import ChecksEditor from '../../components/client/ChecksEditor.vue'
import ResponseViewer from '../../components/client/ResponseViewer.vue'
import PreviewDialog from '../../components/client/PreviewDialog.vue'
import CookiesDialog from '../../components/client/CookiesDialog.vue'
import SaveRequestDialog from '../../components/client/SaveRequestDialog.vue'
import SnippetDialog from '../../components/client/SnippetDialog.vue'
import ScenarioFromRequestDialog from '../../components/client/ScenarioFromRequestDialog.vue'
import GraphQLEditor from '../../components/client/GraphQLEditor.vue'

const route = useRoute()
const router = useRouter()
const kind = computed(() => (route.meta.kind === 'graphql' ? 'graphql' : 'rest'))
const tabs = computed(() => store.tabs.filter((x) => x.kind === kind.value))
const tab = computed(() => store.tabs.find((x) => x.id === store.active[kind.value]))
const section = ref('params')
const limits = ref({ request_bytes: 10 << 20 })
const showPreview = ref(false)
const showCookies = ref(false)
const showSave = ref(false)
const showSnippet = ref(false)
const showScenario = ref(false)
const moreOpen = ref(false)
const methods = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS']
const customMethod = ref(false)
const ctrls = new Map()

onMounted(async () => {
  loadTabs()
  if (!tabs.value.length) newTab(kind.value)
  else if (!tab.value) store.active[kind.value] = tabs.value[0].id
  section.value = kind.value === 'graphql' ? 'query' : 'params'
  try {
    await loadEnvs()
  } catch (e) {
    toast.error(e)
  }
  api
    .get('/settings')
    .then((s) => (limits.value = s.client || limits.value))
    .catch(() => {})
  openFromQuery()
})
watch(kind, () => {
  if (!tabs.value.length) newTab(kind.value)
  section.value = kind.value === 'graphql' ? 'query' : 'params'
})
onUnmounted(() => {
  for (const c of ctrls.values()) c.abort()
})

// /client/rest?scenario=ID opens a scenario as a tab; ?history=ID reopens a history entry
async function openFromQuery() {
  const q = route.query
  try {
    if (q.scenario) {
      const v = await api.get('/client/scenario-request/' + q.scenario)
      newTab('rest', { name: v.name, scenarioId: v.scenario_id, request: { ...emptyRequest('rest'), ...v.request } })
    } else if (q.history) {
      const h = await api.get('/client/history/' + q.history)
      const k = h.kind === 'graphql' ? 'graphql' : 'rest'
      newTab(k, { name: h.method + ' ' + h.url, request: { ...emptyRequest(k), ...h.request, kind: k } })
      if (k !== kind.value) router.replace('/client/' + k)
    }
  } catch (e) {
    toast.error(e)
  }
  if (q.scenario || q.history) router.replace({ query: {} })
}

// variables the active and the global environment define (for the marks in the fields)
const known = computed(() => {
  const names = new Set()
  for (const e of store.envs) if (e.global || e.id === tab.value?.envId) for (const v of e.variables) names.add(v.name)
  return names
})
const undefinedVars = computed(() => {
  if (!tab.value) return []
  const r = tab.value.request
  const texts = [
    r.url,
    r.body?.raw,
    r.graphql?.query,
    r.graphql?.variables,
    ...(r.headers || []).map((h) => h.value),
    r.auth?.token,
    r.auth?.user,
  ]
  const out = new Set()
  const builtins = new Set(['uuid', 'seq', 'agent', 'now', 'randInt'])
  for (const s of texts)
    for (const m of String(s || '').matchAll(/\{\{([^}]*)\}\}/g)) {
      const n = m[1].trim()
      if (!builtins.has(n.split(/\s+/)[0]) && !known.value.has(n)) out.add(n)
    }
  return [...out]
})
const hostBlocked = computed(() => {
  const u = tab.value?.request.url || ''
  const m = /^\s*(?:[a-z]+:\/\/)?([^/?#]*)/i.exec(u)
  return undefinedVars.value.some((n) => (m?.[1] || '').includes('{{' + n) || u.trim().startsWith('{{' + n))
})

// URL ↔ params, both ways
let syncing = false
function parseQuery(url) {
  const i = url.indexOf('?')
  if (i < 0) return []
  return url
    .slice(i + 1)
    .split('#')[0]
    .split('&')
    .filter(Boolean)
    .map((p) => {
      const [k, ...v] = p.split('=')
      const dec = (s) => {
        try {
          return decodeURIComponent(s.replace(/\+/g, ' '))
        } catch {
          return s
        }
      }
      return { name: dec(k), value: dec(v.join('=')) }
    })
}
const enc = (s) => encodeURIComponent(s).replace(/%7B/gi, '{').replace(/%7D/gi, '}')
watch(
  () => tab.value?.request.url,
  (u) => {
    if (syncing || !tab.value || u == null) return
    syncing = true
    const off = (tab.value.request.params || []).filter((p) => p.disabled)
    tab.value.request.params = [...parseQuery(u), ...off]
    syncing = false
  },
)
watch(
  () => JSON.stringify(tab.value?.request.params),
  () => {
    if (syncing || !tab.value) return
    syncing = true
    const r = tab.value.request
    const base = r.url.split('?')[0]
    const hash = r.url.includes('#') ? '#' + r.url.split('#')[1] : ''
    const q = (r.params || [])
      .filter((p) => !p.disabled && p.name)
      .map((p) => enc(p.name) + (p.value !== '' ? '=' + enc(p.value) : ''))
      .join('&')
    r.url = base + (q ? '?' + q : '') + hash
    syncing = false
  },
)

const sections = computed(() => {
  const r = tab.value?.request
  if (!r) return []
  const on = (a) => (a?.filter((x) => !x.disabled).length ? a.filter((x) => !x.disabled).length : null)
  return [
    ...(kind.value === 'graphql' ? [{ id: 'query', label: 'Query' }] : [{ id: 'params', label: 'Params', count: on(r.params) }]),
    { id: 'headers', label: 'Headers', count: on(r.headers) },
    ...(kind.value === 'rest' ? [{ id: 'body', label: 'Body', done: r.body?.type && r.body.type !== 'none' }] : []),
    { id: 'auth', label: 'Authorization', done: r.auth?.type && !['none', 'inherit'].includes(r.auth.type) },
    { id: 'tests', label: 'Tests', count: (r.checks?.length || 0) + (r.captures?.length || 0) || null },
    { id: 'options', label: 'Options' },
  ]
})

const label = (x) => x.name || (x.request.url ? x.request.method + ' ' + x.request.url.replace(/^https?:\/\//, '') : t('New request'))

async function send() {
  const tb = tab.value
  if (!tb || tb.busy) return
  if (!tb.request.url.trim()) return toast.warn(t('Type the URL.'))
  if (hostBlocked.value) return toast.error(t('The URL host uses undefined variables: {v}.', { v: undefinedVars.value.join(', ') }))
  await doSend(tb, sendBody(tb))
}
async function doSend(tb, body) {
  const c = new AbortController()
  ctrls.set(tb.id, c)
  tb.busy = true
  tb.response = null
  try {
    const res = await fetch('/api/client/send', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-Requested-With': 'XMLHttpRequest', Accept: 'application/json' },
      credentials: 'same-origin',
      body: JSON.stringify(body),
      signal: c.signal,
    })
    const j = await res.json().catch(() => ({}))
    if (!res.ok) throw new Error(j.detail || j.title || res.statusText)
    tb.response = j
    if (j.captures?.some((x) => x.saved)) loadEnvs().catch(() => {})
  } catch (e) {
    if (e?.name === 'AbortError') {
      tb.response = { error: t('Cancelled'), error_class: 'cancelled', timing: {} }
    } else toast.error(e)
  } finally {
    tb.busy = false
    ctrls.delete(tb.id)
  }
}
function cancel() {
  ctrls.get(tab.value?.id)?.abort()
}
async function sendPrepared(id) {
  showPreview.value = false
  await doSend(tab.value, sendBody(tab.value, { prepared_id: id }))
}
async function close(x) {
  if (isDirty(x) && !(await askConfirm(t('This request has unsaved changes. Close it anyway?'), { danger: true, ok: t('Close') }))) return
  ctrls.get(x.id)?.abort()
  closeTab(x)
  if (!tabs.value.length) newTab(kind.value)
}
function saved(item) {
  const tb = tab.value
  tb.itemId = item.id
  tb.parentId = item.parent_id
  tb.name = item.name
  tb.request = { ...emptyRequest(kind.value), ...item.request }
  markSaved(tb)
  showSave.value = false
}
async function saveQuick() {
  const tb = tab.value
  if (!tb.itemId) return (showSave.value = true)
  try {
    const cur = await api.get('/client/items/' + tb.itemId)
    const item = await api.put('/client/items/' + tb.itemId, { name: tb.name, request: tb.request, updated_at: cur.updated_at })
    saved(item)
    toast.success(t('Saved'))
  } catch (e) {
    toast.error(e)
  }
}
async function openInProbe() {
  moreOpen.value = false
  try {
    const p = await api.post('/client/prepare', sendBody(tab.value))
    router.push({ path: '/probe', query: { prepared: p.id } })
  } catch (e) {
    toast.error(e)
  }
}
function pickMethod(v) {
  if (v === '__custom') {
    customMethod.value = true
    return
  }
  tab.value.request.method = v
}
function keys(e) {
  if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
    e.preventDefault()
    send()
  }
  if ((e.ctrlKey || e.metaKey) && e.key === 's') {
    e.preventDefault()
    if (can('manage')) saveQuick()
  }
}
onMounted(() => window.addEventListener('keydown', keys))
onUnmounted(() => window.removeEventListener('keydown', keys))
</script>

<template>
  <div class="page cl-page">
    <div class="page-head">
      <h1>{{ kind === 'graphql' ? 'GraphQL' : 'REST' }}</h1>
      <span class="sub">{{ t('Build and send one request at a time; it is sent by the server to an authorized host.') }}</span>
    </div>
    <div class="cl-tabs" role="tablist" :aria-label="t('Open requests')">
      <div v-for="x in tabs" :key="x.id" class="cl-tab" :class="{ on: x.id === tab?.id }">
        <button type="button" role="tab" :aria-selected="x.id === tab?.id" class="cl-tab-b" @click="store.active[kind] = x.id">
          <span class="cl-m" :data-m="x.request.method">{{ x.request.method }}</span>
          <span class="truncate">{{ label(x) }}</span>
          <span v-if="isDirty(x)" class="cl-dirty" :title="t('Unsaved changes')">●</span>
        </button>
        <button type="button" class="cl-tab-x" :aria-label="t('Close')" @click="close(x)"><X :size="12" /></button>
      </div>
      <button type="button" class="btn-ghost" :title="t('New request')" @click="newTab(kind)"><Plus :size="14" /></button>
    </div>
    <template v-if="tab">
      <form class="card cl-bar" @submit.prevent="send">
        <select
          v-if="!customMethod && methods.includes(tab.request.method)"
          :value="tab.request.method"
          class="inp w-28! font-semibold"
          :aria-label="t('Method')"
          @change="pickMethod($event.target.value)"
        >
          <option v-for="m in methods" :key="m">{{ m }}</option>
          <option value="__custom">{{ t('Other…') }}</option>
        </select>
        <input
          v-else
          v-model="tab.request.method"
          class="inp w-28! font-semibold uppercase"
          :aria-label="t('Method')"
          @blur="customMethod = !methods.includes(tab.request.method.toUpperCase())"
        />
        <VarInput
          v-model="tab.request.url"
          class="flex-1"
          :known="known"
          :label="'URL'"
          :placeholder="kind === 'graphql' ? 'https://api.example.org/graphql' : 'https://api.example.org/items or {{base_url}}/items'"
        />
        <select v-model.number="tab.envId" class="inp w-44!" :aria-label="t('Environment')" :title="t('Environment')">
          <option :value="0">{{ t('No environment') }}</option>
          <option v-for="e in store.envs.filter((x) => !x.global)" :key="e.id" :value="e.id">{{ e.name }}</option>
        </select>
        <button v-if="!tab.busy" class="btn" :title="t('Send') + ' (Ctrl+Enter)'"><Send :size="14" />{{ t('Send') }}</button>
        <button v-else type="button" class="btn-danger" @click="cancel"><Square :size="12" />{{ t('Cancel') }}</button>
        <button type="button" class="btn-ghost" :title="t('See the request as it will be sent')" @click="showPreview = true">
          <Eye :size="14" />{{ t('Preview') }}
        </button>
        <button v-if="can('manage')" type="button" class="btn-ghost" :title="t('Save') + ' (Ctrl+S)'" @click="saveQuick">
          <Save :size="14" />
        </button>
        <div class="relative">
          <button type="button" class="btn-ghost" :aria-expanded="moreOpen" @click="moreOpen = !moreOpen">
            {{ t('More') }}<ChevronDown :size="13" />
          </button>
          <div v-if="moreOpen" class="select-pop cl-more" @click="moreOpen = false">
            <button v-if="can('manage')" type="button" @click="showSave = true"><Save :size="13" />{{ t('Save as…') }}</button>
            <button type="button" @click="showSnippet = true"><Code2 :size="13" />{{ t('Copy as code') }}</button>
            <button type="button" @click="showCookies = true"><Cookie :size="13" />{{ t('Cookies of this tab') }}</button>
            <button v-if="kind === 'rest'" type="button" @click="openInProbe"><FlaskConical :size="13" />{{ t('Open in Probe') }}</button>
            <button v-if="kind === 'rest' && can('manage')" type="button" @click="showScenario = true">
              <Layers :size="13" />{{ t('Save as scenario') }}
            </button>
          </div>
        </div>
        <p v-if="undefinedVars.length" class="w-full text-[12px]" :class="hostBlocked ? 'text-err' : 'text-fg-muted'">
          {{ t('Not defined: {v}', { v: undefinedVars.join(', ') }) }} ·
          {{ hostBlocked ? t('the host cannot be resolved, the request cannot be sent') : t('sent as typed') }}
        </p>
      </form>
      <div class="cl-split">
        <div class="card cl-req">
          <Tabs v-model="section" :tabs="sections" />
          <div class="cl-req-b">
            <GraphQLEditor v-if="section === 'query' && kind === 'graphql'" :tab="tab" :known="known" />
            <KeyValueTable v-else-if="section === 'params'" :rows="tab.request.params" :known="known" />
            <KeyValueTable v-else-if="section === 'headers'" :rows="tab.request.headers" :known="known" secrets name-placeholder="Header" />
            <BodyEditor v-else-if="section === 'body'" :body="tab.request.body" :known="known" :max-file="limits.request_bytes" />
            <AuthEditor v-else-if="section === 'auth'" :auth="tab.request.auth" :known="known" />
            <ChecksEditor v-else-if="section === 'tests'" :checks="tab.request.checks" :captures="tab.request.captures" />
            <div v-else-if="section === 'options'" class="grid max-w-[480px] gap-3">
              <div>
                <label class="lbl">{{ t('Timeout (ms, 0 = default)') }}</label
                ><input v-model.number="tab.request.timeout_ms" type="number" min="0" class="inp w-40!" />
              </div>
              <label class="flex items-center gap-2"
                ><input v-model="tab.request.follow_redirects" type="checkbox" />{{ t('Follow redirects (to the same host only)') }}</label
              >
              <label class="flex items-center gap-2"
                ><input v-model="tab.cookiesOn" type="checkbox" />{{ t('Keep the cookies the answers set (cookie session)') }}</label
              >
              <div>
                <label class="lbl">{{ t('Tab name') }}</label
                ><input v-model="tab.name" class="inp" />
              </div>
            </div>
          </div>
        </div>
        <div class="card cl-res">
          <ResponseViewer v-if="tab.response" :res="tab.response" />
          <div v-else-if="tab.busy" class="empty">{{ t('Waiting for the answer…') }}</div>
          <div v-else class="empty">{{ t('Send the request to see the answer here.') }}</div>
        </div>
      </div>
    </template>
    <PreviewDialog v-if="showPreview && tab" :tab="tab" @close="showPreview = false" @send="sendPrepared" />
    <CookiesDialog v-if="showCookies && tab" :tab="tab" @close="showCookies = false" />
    <SaveRequestDialog v-if="showSave && tab" :tab="tab" @close="showSave = false" @saved="saved" />
    <SnippetDialog v-if="showSnippet && tab" :tab="tab" @close="showSnippet = false" />
    <ScenarioFromRequestDialog v-if="showScenario && tab" :tab="tab" @close="showScenario = false" />
  </div>
</template>

<style scoped>
.cl-tabs {
  display: flex;
  gap: 4px;
  overflow-x: auto;
  border-bottom: 1px solid var(--color-line);
  padding-bottom: 4px;
}
.cl-tab {
  display: flex;
  align-items: center;
  max-width: 260px;
  border: 1px solid var(--color-line);
  border-radius: var(--r);
  background: var(--color-surface-2);
}
.cl-tab.on {
  background: var(--color-surface);
  border-color: var(--color-accent);
}
.cl-tab-b {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 4px 8px;
  min-width: 0;
  font-size: 12px;
  cursor: pointer;
}
.cl-tab-x {
  padding: 4px 6px;
  cursor: pointer;
  opacity: 0.6;
}
.cl-tab-x:hover {
  opacity: 1;
}
.cl-m {
  font-weight: 700;
  font-size: 10px;
}
.cl-m[data-m='GET'] {
  color: #1a8a4a;
}
.cl-m[data-m='POST'] {
  color: #b7791f;
}
.cl-m[data-m='PUT'],
.cl-m[data-m='PATCH'] {
  color: #2b6cb0;
}
.cl-m[data-m='DELETE'] {
  color: #c53030;
}
.cl-dirty {
  color: var(--color-accent);
}
.cl-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
  padding: 10px;
  overflow: visible;
}
.cl-split {
  flex: 1 1 auto;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 12px;
}
@media (max-width: 1200px) {
  .cl-split {
    grid-template-columns: 1fr;
    grid-auto-rows: minmax(320px, auto);
    overflow: auto;
  }
}
.cl-req,
.cl-res {
  display: flex;
  flex-direction: column;
  min-height: 0;
  padding: 8px 10px;
}
.cl-req-b {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 10px 2px;
}
.cl-more {
  position: absolute;
  right: 0;
  top: calc(100% + 4px);
  z-index: 20;
  display: flex;
  flex-direction: column;
  min-width: 220px;
  padding: 4px;
}
.cl-more button {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  text-align: left;
  font-size: 12px;
  cursor: pointer;
  border-radius: var(--r);
}
.cl-more button:hover {
  background: var(--color-row-hover);
}
</style>
