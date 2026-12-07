<script setup>
// Create or edit a scenario: request, authentication (none, bearer token, basic user/password, cookies), headers,
// bodies (variants), checks (status, assertions, outcomes, correlation) and log settings.
// Secret values are never shown: an empty field keeps the stored one.
import { computed, ref } from 'vue'
import LogFilterPreview from '../LogFilterPreview.vue'
import LogFilterCheck from '../LogFilterCheck.vue'
import { FileJson, Globe, KeyRound, ListChecks, Plus, ScrollText, Trash2 } from 'lucide-vue-next'
import Modal from '../Modal.vue'
import Tabs from '../Tabs.vue'
import { api } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'
import { fieldErr } from '../../format'

const props = defineProps({ scenario: Object, types: Array, conns: Array })
const emit = defineEmits(['close', 'saved'])
const m = ref(null)
const busy = ref(false)
const err = ref(null)
const tab = ref('request')
const s = props.scenario
const f = ref({
  name: s?.name || '',
  type: s?.type || '',
  description: s?.description || '',
  method: s?.method || 'POST',
  url: s?.url || '',
  auth_type: s?.auth_type || 'none',
  auth_user: s?.auth_user || '',
  token: '',
  password: '',
  cookies: '',
  replaceCookies: false,
  headers: [
    ...(s?.headers || []).map((h) => ({ ...h, secret: false })),
    ...(s?.secret_headers || []).map((n) => ({ name: n, value: '', secret: true, keep: true })),
  ],
  variants: (s?.variants || []).map((v) => ({ name: v.name, body: '', keep: true, bytes: v.bytes })),
  variant_mode: s?.variant_mode || 'rotate',
  expect: s?.expect || '2xx',
  body_contains: s?.body_contains || '',
  assertions: (s?.assertions || []).map((a) => ({ ...a, value: a.value === undefined ? '' : JSON.stringify(a.value) })),
  outcomes: (s?.outcomes || []).join('\n'),
  correlate: s?.correlate || '',
  timeout_s: (s?.timeout_ms ?? 60000) / 1000,
  follow_redirects: !!s?.follow_redirects,
  log_connection: s?.log_connection || '',
  log_query: s?.log_query || '',
})
if (!s) {
  f.value.headers = [{ name: 'Content-Type', value: 'application/json', secret: false }]
  f.value.variants = [{ name: 'v1', body: '', keep: false }]
}

// the stored bodies are loaded on demand (they may hold personal data: the read is audited)
const bodiesLoaded = ref(!s)
async function loadBodies() {
  try {
    const vs = await api.get(`/scenarios/${s.id}/variants`)
    f.value.variants = vs.map((v) => ({ name: v.name, body: pretty(v.body), keep: false }))
    bodiesLoaded.value = true
  } catch (e) {
    toast.error(e)
  }
}
const pretty = (b) => {
  try {
    return JSON.stringify(JSON.parse(b), null, 2)
  } catch {
    return b
  }
}

function parseValue(v) {
  if (v === '') return undefined
  try {
    return JSON.parse(v)
  } catch {
    return v
  }
}

async function save() {
  busy.value = true
  err.value = null
  const v = f.value
  for (const x of v.variants) {
    if (x.body.trim() && v.headers.some((h) => /content-type/i.test(h.name) && /json/.test(h.value))) {
      try {
        JSON.parse(x.body)
      } catch (e) {
        busy.value = false
        tab.value = 'bodies'
        return toast.error(t('Body {name} is not valid JSON: {msg}', { name: x.name, msg: e.message }))
      }
    }
  }
  const body = {
    ...v,
    cookies: v.auth_type === 'cookie' && (v.replaceCookies || !s) ? v.cookies : null,
    variants: v.variants.map((x) => ({
      name: x.name,
      body: x.body.trim() ? JSON.stringify(JSON.parse(x.body)) : x.body,
      keep: x.keep && !x.body,
    })),
    assertions: v.assertions.filter((a) => a.path).map((a) => ({ path: a.path, op: a.op, value: parseValue(a.value) })),
    outcomes: v.outcomes
      .split('\n')
      .map((x) => x.trim())
      .filter(Boolean),
    timeout_ms: Math.round((Number(v.timeout_s) || 0) * 1000),
  }
  delete body.timeout_s
  if (!v.headers.some((h) => /content-type/i.test(h.name) && /json/.test(h.value)))
    body.variants = v.variants.map((x) => ({ name: x.name, body: x.body, keep: x.keep && !x.body }))
  delete body.replaceCookies
  try {
    const r = s ? await api.put('/scenarios/' + s.id, body) : await api.post('/scenarios', body)
    for (const w of r.warnings || []) toast.warn(w)
    toast.success(t('Scenario {name} saved', { name: r.scenario.name }))
    emit('saved')
    busy.value = false
    m.value.close()
  } catch (e) {
    err.value = e
    toast.error(e)
    busy.value = false
    const fields = Object.keys(e.fields || {})
    if (fields.some((x) => ['token', 'password', 'cookies', 'auth_user', 'auth_type'].includes(x))) tab.value = 'auth'
    else if (fields.some((x) => x.startsWith('variants'))) tab.value = 'bodies'
    else if (fields.some((x) => x.startsWith('assertions') || x === 'expect')) tab.value = 'checks'
    else if (fields.length) tab.value = 'request'
  }
}
const E = (k) => fieldErr(err.value, k)
// the placeholders a body may use, each replaced on every request
const placeholders = [
  ['{{seq}}', 'a sequential number (1, 2, 3…)'],
  ['{{uuid}}', 'a new unique id (UUID)'],
  ['{{agent}}', 'the number of the simultaneous user sending it'],
  ['{{now}}', 'the current date and time'],
  ['{{randInt 1 100}}', 'a random whole number between the two values'],
]
const bearerHint = computed(() => t('Sent as Authorization: Bearer <token>.'))
const tabs = computed(() => [
  { id: 'request', label: 'Request', icon: Globe },
  { id: 'auth', label: 'Authentication', icon: KeyRound, done: f.value.auth_type && f.value.auth_type !== 'none' },
  { id: 'bodies', label: 'Request body', icon: FileJson, count: f.value.variants.length },
  {
    id: 'checks',
    label: 'Response checks',
    icon: ListChecks,
    count: (f.value.assertions?.length || 0) + (f.value.outcomes || '').split('\n').filter((x) => x.trim()).length || null,
  },
  { id: 'logs', label: 'Logs', icon: ScrollText, done: !!f.value.log_connection },
])
</script>

<template>
  <Modal
    ref="m"
    :title="s ? t('Edit scenario {name}', { name: s.name }) : t('New scenario')"
    size="lg"
    fixed
    :busy="busy"
    @close="emit('close')"
    @submit="save"
  >
    <template #tabs><Tabs v-model="tab" :tabs="tabs" /></template>
    <div>
      <div v-show="tab === 'request'" class="grid grid-cols-12 gap-x-3 gap-y-2.5">
        <div class="col-span-5">
          <label class="lbl">{{ t('Name') }}</label>
          <input v-model="f.name" class="inp" :class="{ invalid: E('name') }" />
          <p v-if="E('name')" class="err-text">{{ E('name') }}</p>
        </div>
        <div class="col-span-7">
          <label class="lbl">{{ t('Description') }}</label>
          <input v-model="f.description" class="inp" />
        </div>
        <div class="col-span-2">
          <label class="lbl">{{ t('Method') }}</label>
          <select v-model="f.method" class="inp">
            <option v-for="x in ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS']" :key="x">{{ x }}</option>
          </select>
        </div>
        <div class="col-span-10">
          <label class="lbl">URL</label>
          <input v-model="f.url" class="inp code" :class="{ invalid: E('url') }" placeholder="https://api.example.com/auth/v1" />
          <p v-if="E('url')" class="err-text">{{ E('url') }}</p>
        </div>
        <div class="col-span-5">
          <label class="lbl">{{ t('Type') }}</label>
          <input v-model="f.type" class="inp" list="scenario-types" placeholder="checkout" />
          <datalist id="scenario-types"><option v-for="ty in types" :key="ty.id" :value="ty.id" /></datalist>
        </div>
        <div class="col-span-3">
          <label class="lbl">{{ t('Timeout (seconds)') }}</label>
          <input
            v-model.number="f.timeout_s"
            type="number"
            min="0"
            step="0.5"
            class="inp"
            :title="t('0 uses the default of Settings')"
            :placeholder="t('default')"
          />
        </div>
        <label class="col-span-4 mt-5 flex items-center gap-2 text-[13px]"
          ><input v-model="f.follow_redirects" type="checkbox" />{{ t('Follow redirects (same host only)') }}</label
        >
        <div class="col-span-12">
          <label class="lbl">{{ t('Headers') }}</label>
          <div v-for="(h, i) in f.headers" :key="i" class="mb-1 flex items-center gap-2">
            <input v-model="h.name" class="inp code w-56!" placeholder="X-Header" />
            <input
              v-model="h.value"
              class="inp code"
              :type="h.secret ? 'password' : 'text'"
              :placeholder="h.secret && h.keep ? t('stored — empty keeps it') : ''"
            />
            <label class="flex items-center gap-1 text-[11px] whitespace-nowrap"
              ><input v-model="h.secret" type="checkbox" />{{ t('secret') }}</label
            >
            <button
              type="button"
              class="btn-ghost"
              :title="t('Remove header')"
              :aria-label="t('Remove header')"
              @click="f.headers.splice(i, 1)"
            >
              <Trash2 :size="13" />
            </button>
          </div>
          <button type="button" class="btn-ghost" @click="f.headers.push({ name: '', value: '', secret: false })">
            <Plus :size="13" />{{ t('Header') }}
          </button>
          <p class="hint">{{ t('Secret headers are encrypted and never shown again. Authentication has its own tab.') }}</p>
        </div>
      </div>

      <div v-show="tab === 'auth'" class="space-y-3">
        <div>
          <label class="lbl">{{ t('Authentication of the tested URL') }}</label>
          <div class="flex flex-wrap gap-2">
            <button
              v-for="a in ['none', 'bearer', 'basic', 'cookie']"
              :key="a"
              type="button"
              class="preset"
              :class="{ on: f.auth_type === a }"
              @click="f.auth_type = a"
            >
              {{ t({ none: 'No authentication', bearer: 'Bearer token', basic: 'Username and password (Basic)', cookie: 'Cookies' }[a]) }}
            </button>
          </div>
        </div>
        <div v-if="f.auth_type === 'bearer'" class="max-w-xl">
          <label class="lbl">{{ t('Token') }}</label>
          <input
            v-model="f.token"
            type="password"
            class="inp code"
            autocomplete="off"
            :placeholder="s?.has_token ? t('stored — empty keeps it') : 'eyJhbGciOi…'"
          />
          <p class="hint">{{ bearerHint }}</p>
          <p v-if="E('token')" class="err-text">{{ E('token') }}</p>
        </div>
        <div v-if="f.auth_type === 'basic'" class="grid max-w-xl grid-cols-2 gap-3">
          <div>
            <label class="lbl">{{ t('Username') }}</label>
            <input v-model="f.auth_user" class="inp" autocomplete="off" />
            <p v-if="E('auth_user')" class="err-text">{{ E('auth_user') }}</p>
          </div>
          <div>
            <label class="lbl">{{ t('Password') }}</label>
            <input
              v-model="f.password"
              type="password"
              class="inp"
              autocomplete="new-password"
              :placeholder="s?.has_password ? t('stored — empty keeps it') : ''"
            />
            <p v-if="E('password')" class="err-text">{{ E('password') }}</p>
          </div>
          <p class="hint col-span-2">{{ t('Sent as Authorization: Basic base64(username:password).') }}</p>
        </div>
        <div v-if="f.auth_type === 'cookie'">
          <div v-if="s?.cookies?.length && !f.replaceCookies" class="mb-2 text-[12px]">
            {{ t('Stored cookies') }}: <span v-for="c in s.cookies" :key="c.name" class="tag soft mr-1">{{ c.name }}</span>
            <button type="button" class="btn-ghost ml-2" @click="f.replaceCookies = true">{{ t('Replace') }}</button>
          </div>
          <template v-else>
            <label class="lbl">{{ t('Cookies') }}</label>
            <textarea
              v-model="f.cookies"
              class="inp code h-36!"
              :placeholder="t('Paste a browser export (JSON array) or name=value; name2=value2')"
            />
            <p v-if="E('cookies')" class="err-text">{{ E('cookies') }}</p>
          </template>
        </div>
        <p class="hint">
          {{ t('Credentials are encrypted in the database, never shown again, never exported and masked in run snapshots and reports.') }}
        </p>
      </div>

      <div v-show="tab === 'bodies'" class="space-y-3">
        <div v-if="!bodiesLoaded" class="flex items-center gap-3 text-[12px]">
          <span>{{ f.variants.map((v) => `${v.name} (${v.bytes} bytes)`).join(', ') || t('No body') }}</span>
          <button type="button" class="btn-ghost" @click="loadBodies">{{ t('Show and edit the bodies') }}</button>
        </div>
        <template v-else>
          <div class="flex items-center gap-3">
            <label class="lbl mb-0!">{{ t('With several bodies, each request sends one') }}</label>
            <select v-model="f.variant_mode" class="inp w-48!">
              <option value="rotate">{{ t('in turn') }}</option>
              <option value="random">{{ t('at random') }}</option>
            </select>
          </div>
          <div v-for="(v, i) in f.variants" :key="i" class="border border-line p-2" style="border-radius: 4px">
            <div class="mb-1 flex items-center gap-2">
              <input v-model="v.name" class="inp w-40!" />
              <button
                type="button"
                class="btn-ghost ml-auto"
                :title="t('Remove body')"
                :aria-label="t('Remove body')"
                @click="f.variants.splice(i, 1)"
              >
                <Trash2 :size="13" />
              </button>
            </div>
            <textarea v-model="v.body" class="inp code" spellcheck="false" />
          </div>
          <button type="button" class="btn-ghost" @click="f.variants.push({ name: 'v' + (f.variants.length + 1), body: '' })">
            <Plus :size="13" />{{ t('Add body') }}
          </button>
          <div class="rounded border border-line bg-surface-2 p-2 text-[12px]">
            <div class="mb-1 font-semibold text-fg-strong">{{ t('Placeholders') }}</div>
            <p class="mb-1 text-fg-muted">{{ t('Write them in the body; each request replaces them with a new value:') }}</p>
            <ul class="grid gap-0.5 sm:grid-cols-2">
              <li v-for="[k, d] in placeholders" :key="k"><code class="code" v-text="k" /> — {{ t(d) }}</li>
            </ul>
          </div>
        </template>
      </div>

      <div v-show="tab === 'checks'" class="space-y-2.5">
        <div class="grid grid-cols-3 gap-3">
          <div>
            <label class="lbl">{{ t('Expected status') }}</label>
            <input v-model="f.expect" class="inp" placeholder="2xx, 200, 200-299" />
            <p v-if="E('expect')" class="err-text">{{ E('expect') }}</p>
          </div>
          <div>
            <label class="lbl">{{ t('The body must contain') }}</label>
            <input v-model="f.body_contains" class="inp" />
          </div>
          <div>
            <label class="lbl" :title="t('Joins each request to its server log document (client vs server time).')">{{
              t('Correlation id field')
            }}</label>
            <input
              v-model="f.correlate"
              class="inp code"
              placeholder="result.id"
              :title="t('Joins each request to its server log document (client vs server time).')"
            />
          </div>
        </div>
        <div>
          <label class="lbl">{{ t('Response validation rules') }}</label>
          <p class="hint mt-0! mb-1">
            {{ t('A field of the JSON answer and the value it must have; a request that breaks a rule counts as an error.') }}
          </p>
          <div v-for="(a, i) in f.assertions" :key="i" class="mb-1 flex gap-2">
            <input v-model="a.path" class="inp code" placeholder="success" />
            <select v-model="a.op" class="inp w-36!">
              <option v-for="o in ['equals', 'not_equals', 'exists', 'contains']" :key="o" :value="o">{{ t(o) }}</option>
            </select>
            <input v-model="a.value" class="inp code w-40!" :disabled="a.op === 'exists'" placeholder="true" />
            <button
              type="button"
              class="btn-ghost"
              :title="t('Remove rule')"
              :aria-label="t('Remove rule')"
              @click="f.assertions.splice(i, 1)"
            >
              <Trash2 :size="13" />
            </button>
          </div>
          <button type="button" class="btn-ghost" @click="f.assertions.push({ path: '', op: 'equals', value: '' })">
            <Plus :size="13" />{{ t('Add rule') }}
          </button>
        </div>
        <div>
          <label class="lbl">{{ t('Outcome fields (counted per value)') }}</label>
          <textarea v-model="f.outcomes" rows="2" class="inp code" style="height: 56px; min-height: 0" placeholder="result.status" />
          <p class="hint">{{ t('One field per line; the report counts each value (e.g. approved, denied).') }}</p>
        </div>
      </div>

      <div v-show="tab === 'logs'" class="grid grid-cols-2 gap-3">
        <div>
          <label class="lbl">{{ t('Log connection') }}</label>
          <p class="hint mb-1">{{ t('The Kibana console where the server logs of this API are read after a test.') }}</p>
          <select v-model="f.log_connection" class="inp">
            <option value="">{{ t('None') }}</option>
            <option v-for="c in conns" :key="c.id" :value="c.name">{{ c.name }}</option>
          </select>
        </div>
        <div>
          <label class="lbl">{{ t('Log filter') }}</label>
          <input v-model="f.log_query" class="inp code" placeholder="operation:CHECKOUT" />
          <p class="hint">
            {{ t('Which server log documents belong to this API (Kibana search syntax).') }}
            {{ t('Also: field = value with spaces, "," for several values, ";" for several filters.') }}
          </p>
          <LogFilterPreview :query="f.log_query" />
          <div class="mt-2 flex items-center gap-2">
            <LogFilterCheck :connection="f.log_connection" :query="f.log_query" :disabled="!f.log_connection" />
            <span v-if="!f.log_connection" class="hint">{{ t('Choose a log connection to check the filter.') }}</span>
          </div>
        </div>
      </div>
    </div>
  </Modal>
</template>
