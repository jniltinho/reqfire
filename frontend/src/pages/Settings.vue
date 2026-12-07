<script setup>
import { computed, onMounted, ref } from 'vue'
import { CheckCircle2, Download, Globe, Pencil, Plus, Save, ScrollText, SearchCheck, Trash2, Upload, Wifi } from 'lucide-vue-next'
import { api, can, download, session } from '../api'
import { t } from '../i18n'
import { ago } from '../format'
import { toast } from '../toasts'
import { askConfirm, showAlert } from '../dialogs'
import Tabs from '../components/Tabs.vue'
import EmptyState from '../components/EmptyState.vue'
import ConnectionDialog from '../components/dialogs/ConnectionDialog.vue'
import LogSearchModal from '../components/LogSearchModal.vue'
import TargetDialog from '../components/dialogs/TargetDialog.vue'
import NetworkSettings from '../components/NetworkSettings.vue'

const tab = ref('general')
const st = ref(null)
const conns = ref([])
// the connection whose filters are being searched (null: dialog closed)
const searchConn = ref(null)
const targets = ref([])
const editConn = ref(undefined)
const addTarget = ref(false)
const testing = ref(0)
const busy = ref(false)
const logoV = ref(Date.now())
const admin = can('admin')

async function load() {
  st.value = await api.get('/settings')
  // Go writes durations as "1m0s"/"1h0m0s": show them the short way people type them ("1m", "1h")
  const short = (v) =>
    typeof v === 'string'
      ? v.replace(
          /^(\d+h)?(\d+m)?(\d+s)?$/,
          (all, h, m, sec) => [h, m === '0m' ? '' : m, sec === '0s' ? '' : sec].filter(Boolean).join('') || all,
        )
      : v
  for (const o of [st.value.defaults, st.value.limits])
    if (o) for (const k of Object.keys(o)) if (/^\d+h|\d+m\d+s$|^\d+m$|^\d+s$/.test(o[k] ?? '')) o[k] = short(o[k])
  st.value.defaults.levels_text = st.value.defaults.levels.join(', ')
  conns.value = await api.get('/connections')
  targets.value = await api.get('/targets')
}
onMounted(load)

const fieldErr = ref({})
async function save() {
  busy.value = true
  const s = JSON.parse(JSON.stringify(st.value))
  s.defaults.levels = s.defaults.levels_text
    .split(',')
    .map((x) => parseInt(x, 10))
    .filter((x) => x > 0)
  delete s.defaults.levels_text
  try {
    st.value = await api.put('/settings', s)
    st.value.defaults.levels_text = st.value.defaults.levels.join(', ')
    toast.success(t('Settings saved'))
    fieldErr.value = {}
  } catch (e) {
    fieldErr.value = e.fields || {}
    toast.error(e)
  } finally {
    busy.value = false
  }
}
async function test(c) {
  testing.value = c.id
  try {
    const r = await api.post(`/connections/${c.id}/test`)
    toast.success(srvMsg(r.message))
  } catch (e) {
    toast.error(e)
  } finally {
    testing.value = 0
    conns.value = await api.get('/connections')
  }
}
async function delConn(c) {
  if (!(await askConfirm(t('Delete the log connection {name}?', { name: c.name }), { ok: t('Delete'), danger: true }))) return
  try {
    await api.del('/connections/' + c.id)
    toast.success(t('Connection deleted'))
    load()
  } catch (e) {
    toast.error(e)
  }
}
async function delTarget(x) {
  if (!(await askConfirm(t('Remove the authorization of {host}?', { host: x.host }), { ok: t('Remove'), danger: true }))) return
  try {
    await api.del('/targets/' + x.id)
    load()
  } catch (e) {
    toast.error(e)
  }
}
async function uploadLogo(e) {
  const file = e.target.files[0]
  if (!file) return
  try {
    await api.put('/settings/logo', file)
    logoV.value = Date.now()
    toast.success(t('Logo saved'))
    load()
  } catch (err) {
    toast.error(err)
  }
}
async function removeLogo() {
  await api.del('/settings/logo')
  logoV.value = Date.now()
  load()
}
async function importCfg(e) {
  const file = e.target.files[0]
  if (!file) return
  try {
    const r = await api.post('/settings/import', JSON.parse(await file.text()))
    toast.success(t('Configuration imported'))
    if (r.missing?.length) await showAlert(t('Fill in these secrets, they are never exported:') + '\n\n' + r.missing.join('\n'))
    load()
  } catch (err) {
    toast.error(err)
  }
  e.target.value = ''
}
const stateClass = (s) => ({ ok: 'ok', error: 'err', 'auth-expired': 'warn' })[s] || 'soft'
const tabs = computed(() => [
  { id: 'general', label: 'Defaults and limits' },
  { id: 'connections', label: 'Log connections', count: conns.value.length },
  { id: 'targets', label: 'Authorized targets', count: targets.value.length },
  { id: 'report', label: 'Report' },
  { id: 'retention', label: 'Retention' },
  { id: 'backup', label: 'Export / import' },
  // the desktop window only (a browser, the window's network address included, is not told it is one)
  ...(admin && session.health?.desktop ? [{ id: 'network', label: 'Network' }] : []),
])
// the error limit is kept as a fraction (0..1) and shown as a percentage
const abortPct = computed({
  get: () => Math.round((st.value?.defaults.abort_error_rate || 0) * 1000) / 10,
  set: (v) => (st.value.defaults.abort_error_rate = Math.min(100, Math.max(0, Number(v) || 0)) / 100),
})
const authLabel = {
  login: 'Username and password',
  cookie: 'Cookies',
  basic: 'Basic',
  bearer: 'Bearer token',
  apikey: 'API key',
  none: 'None',
}
// messages the server writes in English (connection tests, log fetches) in the console's language
const msgRules = [
  [/^logs of run #(\d+) fetched$/, (m) => t('logs of run #{id} fetched', { id: m[1] })],
  [/^signed in$/, () => t('signed in')],
  [/^the index pattern matched no document in the last hour$/, () => t('the index pattern matched no document in the last hour')],
  [/^(\d+) documents in the last hour$/, (m) => t('{n} documents in the last hour', { n: Number(m[1]).toLocaleString() })],
  [/^the duration field (.+) was not found$/, (m) => t('the duration field {f} was not found', { f: m[1] })],
  [
    /^authentication expired or refused: the console refused the username or password$/,
    () => t('the console refused the username or password'),
  ],
  [/^authentication expired or refused$/, () => t('authentication expired or refused')],
  [/^login failed: (.*)$/, (m) => t('sign-in failed: {d}', { d: m[1] })],
  [/^login answered without a session cookie$/, () => t('the sign-in answered without a session cookie')],
  [/^this console only offers single sign-on/, () => t('this console only offers single sign-on: use a session cookie or a token')],
]
function srvMsg(text) {
  if (!text) return ''
  return text
    .split('; ')
    .map((part) => {
      for (const [re, fn] of msgRules) {
        const m = re.exec(part)
        if (m) return fn(m)
      }
      return part
    })
    .join('; ')
}
</script>

<template>
  <div v-if="st" class="page">
    <div class="page-head">
      <h1>{{ t('Settings') }}</h1>
    </div>
    <Tabs v-model="tab" :tabs="tabs" />

    <!-- defaults and limits -->
    <form v-if="tab === 'general'" class="card scroll-body page-fill" @submit.prevent="save">
      <div class="card-b space-y-5 p-4">
        <section>
          <h2 class="sec-t">{{ t('Console') }}</h2>
          <div class="grid grid-cols-1 items-end gap-3 md:grid-cols-3">
            <div>
              <label class="lbl">{{ t('Name of the console') }}</label
              ><input v-model="st.app_name" class="inp" :disabled="!admin" />
            </div>
            <div>
              <label class="lbl">{{ t('Default language') }}</label>
              <select v-model="st.default_lang" class="inp" :disabled="!admin">
                <option value="pt-BR">Português</option>
                <option value="en">English</option>
              </select>
            </div>
          </div>
        </section>
        <section>
          <h2 class="sec-t">{{ t('Run defaults') }}</h2>
          <p class="hint mb-2">{{ t('Times as 30s, 2m or 1h. These values fill the new-run form; each run can change them.') }}</p>
          <div class="grid grid-cols-2 items-start gap-3 md:grid-cols-4">
            <div>
              <label class="lbl">{{ t('Mode') }}</label>
              <select v-model="st.defaults.mode" class="inp" :disabled="!admin">
                <option value="load">{{ t('load') }}</option>
                <option value="latency">{{ t('latency') }}</option>
                <option value="rate">{{ t('rate') }}</option>
              </select>
            </div>
            <div>
              <label class="lbl">{{ st.defaults.mode === 'rate' ? t('Requests per second per level') : t('Agents per level') }}</label
              ><input v-model="st.defaults.levels_text" class="inp" :disabled="!admin" />
              <p class="hint">{{ t('Comma separated, e.g. 10, 20, 30') }}</p>
            </div>
            <div>
              <label class="lbl">{{ t('Duration') }}</label
              ><input v-model="st.defaults.duration" class="inp" :disabled="!admin" />
            </div>
            <div>
              <label class="lbl">{{ t('Ramp-up') }}</label
              ><input v-model="st.defaults.ramp_up" class="inp" :disabled="!admin" />
              <p class="hint">{{ t('Time to bring all agents in') }}</p>
            </div>
            <div>
              <label class="lbl">{{ t('Think time') }}</label
              ><input v-model="st.defaults.think" class="inp" :disabled="!admin" />
              <p class="hint">{{ t('Pause of an agent between requests') }}</p>
            </div>
            <div>
              <label class="lbl">{{ t('Interval (latency mode)') }}</label
              ><input v-model="st.defaults.interval" class="inp" :disabled="!admin" />
            </div>
            <div>
              <label class="lbl">{{ t('Request timeout') }}</label
              ><input v-model="st.defaults.timeout" class="inp" :disabled="!admin" />
            </div>
            <div>
              <label class="lbl">{{ t('Expected status') }}</label
              ><input v-model="st.defaults.expect" class="inp" :disabled="!admin" />
              <p class="hint">{{ t('e.g. 2xx or 200,201') }}</p>
            </div>
            <div>
              <label class="lbl">{{ t('Error limit (%)') }}</label>
              <input v-model.number="abortPct" type="number" step="5" min="0" max="100" class="inp" :disabled="!admin" />
              <p class="hint">{{ t('The run stops when the errors of the last 10 s pass this share; 0 never stops.') }}</p>
            </div>
            <div>
              <label class="lbl">{{ t('Log connection') }}</label>
              <select v-model="st.defaults.log_connection" class="inp" :disabled="!admin">
                <option value="">{{ t('None') }}</option>
                <option v-for="c in conns" :key="c.id" :value="c.name">{{ c.name }}</option>
              </select>
            </div>
            <div class="md:col-span-2">
              <label class="mt-5 flex items-center gap-2 text-[13px]"
                ><input v-model="st.defaults.keep_alive" type="checkbox" :disabled="!admin" />{{ t('Reuse connections') }}</label
              >
              <p class="hint">
                {{
                  t(
                    'Keep-alive: each agent keeps its connection open, like a browser. Off, every request opens a new connection (DNS, TCP and TLS each time).',
                  )
                }}
              </p>
            </div>
          </div>
        </section>
        <section>
          <h2 class="sec-t">{{ t('Limits') }}</h2>
          <div class="grid grid-cols-2 items-start gap-3 md:grid-cols-4">
            <div>
              <label class="lbl">{{ t('Most agents per level') }}</label
              ><input v-model.number="st.limits.max_agents" type="number" min="1" max="500" class="inp" :disabled="!admin" />
            </div>
            <div>
              <label class="lbl">{{ t('Longest level') }}</label
              ><input v-model="st.limits.max_duration" class="inp" :disabled="!admin" />
            </div>
            <div>
              <label class="lbl">{{ t('Most requests per level') }}</label
              ><input v-model.number="st.limits.max_requests" type="number" class="inp" :disabled="!admin" />
            </div>
            <div>
              <label class="lbl">{{ t('Runs at the same time') }}</label>
              <input v-model.number="st.limits.worker_concurrency" type="number" min="1" max="8" class="inp" :disabled="!admin" />
              <p class="hint">{{ t('Applies after the executor restarts') }}</p>
            </div>
          </div>
        </section>
        <section v-if="st.client">
          <h2 class="sec-t">{{ t('API client') }}</h2>
          <p class="hint mb-2">{{ t('Bounds for the manual requests of the API Client pages (each user).') }}</p>
          <label class="mb-3 flex items-start gap-2">
            <input v-model="st.client.any_host" type="checkbox" class="mt-1" :disabled="!admin" />
            <span>
              <span class="font-medium">{{ t('Let the API client reach any host') }}</span>
              <span class="hint block">{{
                t(
                  'Requests go to any address typed, without authorizing the host first. The server sends them: localhost, link-local and cloud metadata addresses stay refused unless authorized. Load runs, and probes of a scenario or a URL, still need authorized targets.',
                )
              }}</span>
            </span>
          </label>
          <div class="grid grid-cols-2 items-start gap-3 md:grid-cols-4">
            <div>
              <label class="lbl">{{ t('Response read (MiB)') }}</label
              ><input
                :value="st.client.response_bytes / 1048576"
                type="number"
                min="1"
                max="50"
                class="inp"
                :disabled="!admin"
                @input="st.client.response_bytes = Math.round($event.target.value * 1048576)"
              />
              <p v-if="fieldErr['client.response_bytes']" class="err-text">{{ fieldErr['client.response_bytes'] }}</p>
            </div>
            <div>
              <label class="lbl">{{ t('Request body and uploads (MiB)') }}</label
              ><input
                :value="st.client.request_bytes / 1048576"
                type="number"
                min="1"
                max="100"
                class="inp"
                :disabled="!admin"
                @input="st.client.request_bytes = Math.round($event.target.value * 1048576)"
              />
              <p v-if="fieldErr['client.request_bytes']" class="err-text">{{ fieldErr['client.request_bytes'] }}</p>
            </div>
            <div>
              <label class="lbl">{{ t('Longest request timeout') }}</label
              ><input v-model="st.client.max_timeout" class="inp" :disabled="!admin" />
              <p v-if="fieldErr['client.max_timeout']" class="err-text">{{ fieldErr['client.max_timeout'] }}</p>
            </div>
            <div>
              <label class="lbl">{{ t('Requests waiting at once') }}</label
              ><input v-model.number="st.client.in_flight" type="number" min="1" class="inp" :disabled="!admin" />
            </div>
            <div>
              <label class="lbl">{{ t('Requests in one collection run') }}</label
              ><input v-model.number="st.client.run_requests" type="number" min="1" class="inp" :disabled="!admin" />
            </div>
            <div>
              <label class="lbl">{{ t('Longest realtime session') }}</label
              ><input v-model="st.client.realtime_duration" class="inp" :disabled="!admin" />
            </div>
            <div>
              <label class="lbl">{{ t('Messages per realtime session') }}</label
              ><input v-model.number="st.client.realtime_messages" type="number" min="1" class="inp" :disabled="!admin" />
            </div>
            <div>
              <label class="lbl">{{ t('Realtime sessions at once') }}</label
              ><input v-model.number="st.client.realtime_sessions" type="number" min="1" class="inp" :disabled="!admin" />
            </div>
          </div>
        </section>
      </div>
      <div v-if="admin" class="form-foot">
        <button class="btn" :disabled="busy"><Save :size="14" />{{ busy ? t('Please wait…') : t('Save') }}</button>
      </div>
    </form>

    <!-- log connections -->
    <div v-else-if="tab === 'connections'" class="card scroll-body page-fill">
      <div class="card-h flex items-center gap-3">
        <span class="text-[12px] font-normal text-fg-muted">{{
          t('Kibana or OpenSearch Dashboards consoles: the logs of a run window are fetched and compared with the client times.')
        }}</span>
        <button v-if="can('manage')" class="btn ml-auto" @click="editConn = null"><Plus :size="14" />{{ t('New connection') }}</button>
      </div>
      <div class="card-b">
        <table v-if="conns.length" class="grid-t w-full">
          <thead>
            <tr>
              <th>{{ t('Name') }}</th>
              <th>{{ t('Console and sign-in') }}</th>
              <th class="col-2xl">{{ t('Index') }}</th>
              <th>{{ t('Server time field') }}</th>
              <th class="min-w-[10rem]">{{ t('State') }}</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="c in conns" :key="c.id">
              <td class="col-name">
                {{ c.name }}
                <div class="code text-[11px] font-normal text-fg-muted">{{ c.base_url }}</div>
              </td>
              <td>
                {{ c.kind === 'kibana' ? 'Kibana' : 'OpenSearch' }}
                <div class="text-[11px] text-fg-muted">
                  {{ t(authLabel[c.auth_type] || c.auth_type) }}<span v-if="c.username"> · {{ c.username }}</span>
                </div>
              </td>
              <td class="code col-2xl">{{ c.index }}</td>
              <td class="code">
                {{ c.duration_field || '—' }}<span v-if="c.duration_field" class="muted"> ({{ c.duration_unit }})</span>
              </td>
              <td class="wrap min-w-[10rem] max-w-72">
                <span class="tag" :class="stateClass(c.state)">{{ t(c.state || 'untested') }}</span>
                <span class="ml-1 text-[11px] text-fg-muted">{{ ago(c.checked_at) }}</span>
                <div v-if="c.state_detail" class="text-[11px] text-fg-muted">{{ srvMsg(c.state_detail) }}</div>
              </td>
              <td class="acts">
                <button
                  v-if="can('operate')"
                  class="btn-ghost"
                  :disabled="testing === c.id"
                  :title="t('Test the connection')"
                  @click="test(c)"
                >
                  <Wifi :size="13" />{{ testing === c.id ? t('Testing…') : t('Test') }}
                </button>
                <button
                  v-if="can('operate')"
                  class="btn-ghost"
                  :title="t('Search and check log filters')"
                  :aria-label="t('Check filters') + ' ' + c.name"
                  @click="searchConn = c"
                >
                  <SearchCheck :size="13" />{{ t('Check filters') }}
                </button>
                <button
                  v-if="can('manage')"
                  class="btn-ghost"
                  :title="t('Edit')"
                  :aria-label="t('Edit') + ' ' + c.name"
                  @click="editConn = c"
                >
                  <Pencil :size="13" />
                </button>
                <button
                  v-if="can('manage')"
                  class="btn-ghost text-err"
                  :title="t('Delete')"
                  :aria-label="t('Delete') + ' ' + c.name"
                  @click="delConn(c)"
                >
                  <Trash2 :size="13" />
                </button>
              </td>
            </tr>
          </tbody>
        </table>
        <EmptyState v-else :icon="ScrollText" :text="t('No log connection yet: add one to compare the client times with the server logs.')">
          <button v-if="can('manage')" class="btn" @click="editConn = null"><Plus :size="14" />{{ t('New connection') }}</button>
        </EmptyState>
      </div>
    </div>

    <!-- authorized targets -->
    <div v-else-if="tab === 'targets'" class="card scroll-body page-fill">
      <div class="card-h flex items-center gap-3">
        <span class="text-[12px] font-normal text-fg-muted">{{
          t('Only these hosts receive load or probes. Redirects to other hosts are refused.')
        }}</span>
        <button v-if="admin" class="btn ml-auto" @click="addTarget = true"><Plus :size="14" />{{ t('Authorize host') }}</button>
      </div>
      <div class="card-b">
        <table v-if="targets.length" class="grid-t w-full">
          <thead>
            <tr>
              <th>{{ t('Host') }}</th>
              <th>{{ t('Note') }}</th>
              <th>{{ t('Authorized by') }}</th>
              <th>{{ t('When') }}</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="x in targets" :key="x.id">
              <td class="code col-name"><CheckCircle2 :size="13" class="mr-1 inline text-ok" />{{ x.host }}</td>
              <td>{{ x.note || '—' }}</td>
              <td>{{ x.authorized_by || '—' }}</td>
              <td :title="x.created_at">{{ ago(x.created_at) }}</td>
              <td class="acts">
                <button
                  v-if="admin"
                  class="btn-ghost text-err"
                  :title="t('Remove the authorization')"
                  :aria-label="t('Remove the authorization') + ' ' + x.host"
                  @click="delTarget(x)"
                >
                  <Trash2 :size="13" />
                </button>
              </td>
            </tr>
          </tbody>
        </table>
        <EmptyState v-else :icon="Globe" :text="t('No host authorized: no test can run.')">
          <button v-if="admin" class="btn" @click="addTarget = true"><Plus :size="14" />{{ t('Authorize host') }}</button>
        </EmptyState>
      </div>
    </div>

    <!-- report -->
    <form v-else-if="tab === 'report'" class="card scroll-body page-fill fit-content" @submit.prevent="save">
      <div class="card-b space-y-4 p-4">
        <div class="grid grid-cols-1 items-start gap-3 md:grid-cols-2">
          <div>
            <label class="lbl">{{ t('Company') }}</label
            ><input v-model="st.report.company" class="inp" :disabled="!admin" />
          </div>
          <div>
            <label class="lbl">{{ t('Title') }}</label
            ><input v-model="st.report.title" class="inp" :disabled="!admin" :placeholder="t('Load test report')" />
          </div>
          <div>
            <label class="lbl">{{ t('Footer') }}</label
            ><input v-model="st.report.footer" class="inp" :disabled="!admin" :placeholder="t('Generated at …')" />
          </div>
          <div>
            <label class="lbl">{{ t('Language of the reports') }}</label>
            <select v-model="st.report.lang" class="inp" :disabled="!admin">
              <option value="pt-BR">Português</option>
              <option value="en">English</option>
            </select>
          </div>
        </div>
        <div>
          <label class="lbl">{{ t('Logo (PNG or JPEG, up to 512 KB)') }}</label>
          <div class="flex items-center gap-3">
            <div class="flex h-14 w-48 items-center justify-center bg-header p-2" style="border-radius: 4px">
              <img v-if="st.report.has_logo" :src="'/api/branding/logo?v=' + logoV" class="max-h-10" alt="logo" />
              <span v-else class="text-[11px] text-on-header-muted">{{ t('no logo') }}</span>
            </div>
            <label v-if="admin" class="btn-ghost cursor-pointer"
              ><Upload :size="14" />{{ t('Upload') }}<input type="file" accept="image/png,image/jpeg" class="hidden" @change="uploadLogo"
            /></label>
            <button
              v-if="admin && st.report.has_logo"
              type="button"
              class="btn-ghost text-err"
              :title="t('Remove the logo')"
              :aria-label="t('Remove the logo')"
              @click="removeLogo"
            >
              <Trash2 :size="14" />
            </button>
          </div>
        </div>
      </div>
      <div v-if="admin" class="form-foot">
        <button class="btn" :disabled="busy"><Save :size="14" />{{ busy ? t('Please wait…') : t('Save') }}</button>
      </div>
    </form>

    <!-- retention -->
    <form v-else-if="tab === 'retention'" class="card scroll-body page-fill fit-content" @submit.prevent="save">
      <div class="card-b space-y-3 p-4">
        <div class="grid grid-cols-2 items-start gap-3 md:grid-cols-6">
          <div>
            <label class="lbl">{{ t('Raw requests (days)') }}</label
            ><input v-model.number="st.retention.samples_days" type="number" min="0" class="inp" :disabled="!admin" />
          </div>
          <div>
            <label class="lbl">{{ t('Runs (days)') }}</label
            ><input v-model.number="st.retention.runs_days" type="number" min="0" class="inp" :disabled="!admin" />
          </div>
          <div>
            <label class="lbl">{{ t('Fetched logs (days)') }}</label
            ><input v-model.number="st.retention.logs_days" type="number" min="0" class="inp" :disabled="!admin" />
          </div>
          <div>
            <label class="lbl">{{ t('Audit (days)') }}</label
            ><input v-model.number="st.retention.audit_days" type="number" min="0" class="inp" :disabled="!admin" />
          </div>
          <div>
            <label class="lbl">{{ t('API client history (days)') }}</label
            ><input v-model.number="st.retention.client_history_days" type="number" min="0" class="inp" :disabled="!admin" />
          </div>
          <div>
            <label class="lbl">{{ t('Requests kept per run') }}</label
            ><input v-model.number="st.retention.max_samples" type="number" min="1000" class="inp" :disabled="!admin" />
          </div>
        </div>
        <p class="hint">
          {{ t('0 keeps forever. Above the per-run limit an even sample of the requests is kept; statistics always use every request.') }}
        </p>
      </div>
      <div v-if="admin" class="form-foot">
        <button class="btn" :disabled="busy"><Save :size="14" />{{ busy ? t('Please wait…') : t('Save') }}</button>
      </div>
    </form>

    <NetworkSettings v-else-if="tab === 'network'" />

    <!-- export / import -->
    <div v-else class="card scroll-body page-fill fit-content">
      <div class="card-b space-y-3 p-4 text-[13px]">
        <p>
          {{
            t(
              'Export the settings, scenarios (with their bodies), plans, log connections and authorized hosts as JSON. Credentials and cookies are never exported.',
            )
          }}
        </p>
      </div>
      <div v-if="admin" class="form-foot">
        <label class="btn-ghost cursor-pointer"
          ><Upload :size="14" />{{ t('Import') }}<input type="file" accept=".json" class="hidden" @change="importCfg"
        /></label>
        <button class="btn" @click="download('/settings/export', 'reqfire-export.json').catch(toast.error)">
          <Download :size="14" />{{ t('Export') }}
        </button>
      </div>
    </div>

    <ConnectionDialog v-if="editConn !== undefined" :conn="editConn" @close="editConn = undefined" @saved="load" />
    <LogSearchModal v-if="searchConn" :connection-id="searchConn.id" @close="searchConn = null" />
    <TargetDialog v-if="addTarget" @close="addTarget = false" @saved="load" />
  </div>
</template>
