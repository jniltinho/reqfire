// The API client's open tabs (REST and GraphQL): kept in this browser per user, never with a secret value, and
// forgotten on sign-out. Each tab holds a draft request (the shape the server prepares), where it came from
// (a saved request, a scenario), its environment and its cookie session.
import { reactive, watch } from 'vue'
import { api, session } from './api'

const MASK = '••••'
const key = () => (session.user ? 'reqfire.client.tabs.' + session.user.id : '')

export const emptyRequest = (kind = 'rest') => ({
  kind,
  method: kind === 'graphql' ? 'POST' : 'GET',
  url: '',
  params: [],
  headers: [],
  body: { type: 'none', raw: '', fields: [] },
  auth: { type: 'inherit' },
  graphql: kind === 'graphql' ? { query: '', variables: '', operation: '' } : undefined,
  timeout_ms: 0,
  follow_redirects: true,
  checks: [],
  captures: [],
})

const rid = () => Math.random().toString(36).slice(2, 10) + Date.now().toString(36)

export const store = reactive({ tabs: [], active: { rest: '', graphql: '' }, envs: [], loadedFor: null })

// headers whose value is a credential even when not marked secret (the server masks the same ones)
const SENSITIVE = new Set(['authorization', 'proxy-authorization', 'cookie', 'set-cookie', 'x-api-key', 'api-key', 'x-auth-token'])
const typed = (v) => v && !String(v).includes('{{')

// dropQuery empties the values of the named query parameters in a URL, leaving the rest as typed
function dropQuery(url, names) {
  if (!names.size || !url) return url
  const qi = url.indexOf('?')
  if (qi < 0) return url
  let rest = url.slice(qi + 1)
  let frag = ''
  const hi = rest.indexOf('#')
  if (hi >= 0) [rest, frag] = [rest.slice(0, hi), rest.slice(hi)]
  const parts = rest.split('&').map((p) => {
    const k = p.split('=')[0]
    let name = k
    try {
      name = decodeURIComponent(k.replace(/\+/g, ' '))
    } catch {
      /* keep */
    }
    return names.has(name) && typed(p.slice(k.length + 1)) ? k + '=' : p
  })
  return url.slice(0, qi + 1) + parts.join('&') + frag
}

// cleanHeaders empties secret and credential header values (not {{variables}}) and drops file contents
export function cleanHeaders(list) {
  for (const h of list || []) {
    if (
      (h.secret ||
        SENSITIVE.has(
          String(h.name || '')
            .trim()
            .toLowerCase(),
        )) &&
      !h.stored &&
      typed(h.value)
    )
      h.value = ''
    delete h.data
  }
  return list
}

// clean is a request without the secret values typed in it (what may be kept in the browser): auth values, secret
// and credential headers, secret fields, and secret query parameters (in their rows and in the URL)
export function clean(req) {
  const r = JSON.parse(JSON.stringify(req || {}))
  if (r.auth && !r.auth.stored) {
    for (const k of ['token', 'password', 'value']) if (typed(r.auth[k])) r.auth[k] = ''
  }
  cleanHeaders(r.headers)
  for (const f of r.body?.fields || []) {
    if (f.secret && !f.stored && typed(f.value)) f.value = ''
    delete f.data
  }
  const hide = new Set()
  for (const p of r.params || []) {
    if (p.secret && !p.stored) {
      hide.add(p.name)
      if (typed(p.value)) p.value = ''
    }
  }
  if (r.auth?.type === 'apikey' && r.auth.in === 'query' && r.auth.key && !r.auth.stored) hide.add(r.auth.key)
  r.url = dropQuery(r.url, hide)
  return r
}

function persist() {
  const k = key()
  if (!k) return
  const tabs = store.tabs.map((x) => ({
    id: x.id,
    kind: x.kind,
    name: x.name,
    itemId: x.itemId,
    parentId: x.parentId,
    scenarioId: x.scenarioId,
    envId: x.envId,
    sessionId: x.sessionId,
    cookiesOn: x.cookiesOn,
    saved: x.saved,
    request: clean(x.request),
  }))
  try {
    localStorage.setItem(k, JSON.stringify({ tabs, active: store.active }))
  } catch {
    /* private window or full */
  }
}

// load restores this user's tabs once per sign-in
export function loadTabs() {
  if (!session.user || store.loadedFor === session.user.id) return
  store.loadedFor = session.user.id
  store.tabs = []
  store.active = { rest: '', graphql: '' }
  try {
    const v = JSON.parse(localStorage.getItem(key()) || 'null')
    if (v?.tabs) {
      store.tabs = v.tabs.map((x) => ({ ...x, response: null, busy: false, preview: null }))
      store.active = { rest: '', graphql: '', ...v.active }
    }
  } catch {
    /* unreadable: start empty */
  }
}

let timer = null
watch(
  () => store.tabs.map((x) => [x.request, x.name, x.envId, x.saved, x.cookiesOn]),
  () => {
    clearTimeout(timer)
    timer = setTimeout(persist, 300)
  },
  { deep: true },
)
watch(() => ({ ...store.active }), persist)

// forgetClientTabs runs on sign-out: the tabs leave this browser with the session
export function forgetClientTabs() {
  const k = key()
  if (k) {
    try {
      localStorage.removeItem(k)
    } catch {
      /* ignore */
    }
  }
  try {
    if (session.user) localStorage.removeItem(realtimeKey())
    localStorage.removeItem('reqfire.client.realtime') // the shared key of earlier versions
  } catch {
    /* ignore */
  }
  store.tabs = []
  store.active = { rest: '', graphql: '' }
  store.loadedFor = null
}

// realtimeKey keeps the Realtime page's draft per user, like the tabs
export const realtimeKey = () => 'reqfire.client.realtime.' + (session.user?.id ?? '')

export function newTab(kind = 'rest', init = {}) {
  const t = {
    id: rid(),
    kind,
    name: '',
    itemId: 0,
    parentId: null,
    scenarioId: 0,
    envId: store.tabs.find((x) => x.id === store.active[kind])?.envId || 0,
    sessionId: rid(),
    cookiesOn: true,
    saved: '',
    request: emptyRequest(kind),
    response: null,
    busy: false,
    preview: null,
    ...init,
  }
  store.tabs.push(t)
  store.active[kind] = t.id
  return t
}

export const isDirty = (tab) => !!tab.itemId && JSON.stringify(clean(tab.request)) !== tab.saved
export const markSaved = (tab) => (tab.saved = JSON.stringify(clean(tab.request)))

export function closeTab(tab) {
  const i = store.tabs.indexOf(tab)
  if (i < 0) return
  store.tabs.splice(i, 1)
  if (store.active[tab.kind] === tab.id) {
    const rest = store.tabs.filter((x) => x.kind === tab.kind)
    store.active[tab.kind] = rest[Math.min(i, rest.length - 1)]?.id || ''
  }
}

// openRequest opens a saved request in a tab (or focuses the tab that already holds it)
export function openItem(item, path) {
  const kind = item.kind === 'graphql' ? 'graphql' : 'rest'
  const had = store.tabs.find((x) => x.itemId === item.id)
  if (had) {
    store.active[kind] = had.id
    return had
  }
  const req = { ...emptyRequest(kind), ...JSON.parse(JSON.stringify(item.request || {})), kind }
  const tab = newTab(kind, { name: item.name, itemId: item.id, parentId: item.parent_id, request: req, path })
  markSaved(tab)
  return tab
}

export async function loadEnvs() {
  store.envs = await api.get('/client/environments')
  return store.envs
}

// the body the server prepares or sends for a tab
export const sendBody = (tab, extra = {}) => ({
  request: tab.request,
  item_id: tab.itemId || 0,
  parent_id: tab.itemId ? null : tab.parentId || null,
  scenario_id: tab.scenarioId || 0,
  environment_id: tab.envId || 0,
  session_id: tab.cookiesOn ? tab.sessionId : '',
  ...extra,
})

export { MASK, rid }
