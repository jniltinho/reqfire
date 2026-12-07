<script setup>
// Advanced form of a run: one scenario, a weighted mix or a plan; load, pass criteria and identification. Durations
// are typed the way people write them ("30s", "2min", "1 min 30 s") and sent as Go durations.
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { AlertTriangle, ChevronRight, Gauge, Play, Plus, ShieldCheck, Tag, Target, Trash2 } from 'lucide-vue-next'
import Tabs from '../components/Tabs.vue'
import { api } from '../api'
import { t } from '../i18n'
import { toast } from '../toasts'
import { askConfirm } from '../dialogs'
import { dur, fieldErr, goDur, secs } from '../format'

const router = useRouter()
const route = useRoute()
const scenarios = ref([])
const plans = ref([])
const conns = ref([])
const presets = ref([10, 20, 30, 40, 50, 100, 200, 300, 400, 500])
const maxAgents = ref(500)
const ratePresets = ref([1, 5, 10, 20, 50, 100, 200, 500, 1000])
const maxRate = ref(5000)
const profiles = ref(['smoke', 'load', 'stress', 'spike', 'soak'])
// a profile can give ordered levels with repeats (spike 20 → 100 → 20); toggling a preset returns to a sorted set
const ordered = ref(false)
const tab = ref('what')
const busy = ref(false)
const err = ref(null)

const src = ref('scenario') // scenario | mix | plan
const f = ref({
  scenario: '',
  mix: [{ scenario: '', weight: 1 }],
  plan: '',
  mode: 'load',
  levels: [10],
  custom: '',
  stop: 'duration',
  duration: '1 min',
  requests: 1000,
  rampUp: '5 s',
  think: '',
  interval: '1 s',
  timeout: '1 min',
  keepAlive: true,
  maxAgents: '',
  abortPct: 50,
  // pass criteria in seconds; empty = not checked
  slo: { p50: '', p95: '2', p99: '', jitter: '', errorRate: '5', minRps: '', maxDropped: '' },
  logConnection: '',
  label: '',
  notes: '',
})

// human text for a duration coming from the server ("1m0s" → "1 min"); '' stays ''
const human = (v) => (v ? dur(v) : '')
// toGo turns typed text ("2min", "1 min 30 s", "1,5 s", "90") into a Go duration ("150s"); '' stays ''
function toGo(v) {
  const s = String(v ?? '').trim()
  if (!s) return ''
  if (/^\d+([.,]\d+)?$/.test(s)) return s.replace(',', '.') + 's'
  const sec = goDur(s.replace(/\s+/g, '').replace(/,/g, '.').replace(/min/g, 'm'))
  if (sec === 0 && /^0+([.,]0+)?[a-zµ]*$/i.test(s.replace(/\s+/g, ''))) return '0s' // "0 s": an explicit zero
  if (!sec) return s
  return sec < 1 ? Math.round(sec * 1000) + 'ms' : +sec.toFixed(3) + 's'
}

onMounted(async () => {
  const [sc, pl, st, meta] = await Promise.all([api.get('/scenarios'), api.get('/plans'), api.get('/settings'), api.get('/meta')])
  scenarios.value = sc
  plans.value = pl
  presets.value = meta.presets
  maxAgents.value = meta.max_agents || 500
  if (meta.rate_presets) ratePresets.value = meta.rate_presets
  if (meta.max_rate) maxRate.value = meta.max_rate
  if (meta.profiles) profiles.value = meta.profiles
  try {
    conns.value = await api.get('/connections')
  } catch {
    conns.value = []
  }
  const d = st.defaults
  Object.assign(f.value, {
    mode: d.mode || 'load',
    levels: d.levels?.length ? [...d.levels] : [10],
    duration: human(d.duration) || '1 min',
    rampUp: human(d.ramp_up),
    think: human(d.think),
    interval: human(d.interval) || '1 s',
    timeout: human(d.timeout) || '1 min',
    keepAlive: d.keep_alive,
    abortPct: d.abort_error_rate != null ? Math.round(d.abort_error_rate * 1000) / 10 : 50,
    logConnection: d.log_connection || '',
  })
  if (d.requests && !d.duration) {
    f.value.stop = 'requests'
    f.value.requests = d.requests
  }
  // nothing is chosen for the user: a load test must be a deliberate choice
  f.value.scenario = route.query.scenario || ''
  if (route.query.plan) {
    src.value = 'plan'
    f.value.plan = route.query.plan
  }
})

const isRate = computed(() => f.value.mode === 'rate')
const levelPresets = computed(() => (isRate.value ? ratePresets.value : presets.value))
const levelMax = computed(() => (isRate.value ? maxRate.value : maxAgents.value))
// switching between agents and a rate keeps the levels only when they still fit
watch(
  () => f.value.mode,
  () => {
    if (f.value.levels.some((n) => n > levelMax.value)) f.value.levels = [10]
  },
)

function toggle(n) {
  if (ordered.value) {
    f.value.levels = [...new Set(f.value.levels)].sort((a, b) => a - b)
    ordered.value = false
  }
  const l = f.value.levels
  const i = l.indexOf(n)
  if (i >= 0) l.splice(i, 1)
  else l.push(n)
  l.sort((a, b) => a - b)
}
function addCustom() {
  const n = parseInt(f.value.custom, 10)
  if (n >= 1 && n <= levelMax.value && !f.value.levels.includes(n)) toggle(n)
  f.value.custom = ''
}
// a profile fills levels, duration and ramp-up from the first level (or 10); every field stays editable
const profileOn = ref('')
async function applyProfile(name) {
  const base = f.value.levels[0] || 10
  try {
    const list = await api.get(`/profiles?base=${base}&mode=${f.value.mode}`)
    const p = list.find((x) => x.name === name)
    if (!p) return
    f.value.levels = [...p.levels]
    ordered.value = true
    f.value.stop = 'duration'
    f.value.duration = human(p.duration)
    f.value.rampUp = p.ramp_up === '0s' ? '0 s' : human(p.ramp_up)
    profileOn.value = name
  } catch (e) {
    toast.error(e)
  }
}
const profileHints = {
  smoke: 'Smoke: 1 level of 1, for 30 s, to check that the scenario works.',
  load: 'Load: the expected load for 5 min.',
  stress: 'Stress: half, 1×, 2×, 3× and 4× the value, 2 min each, to find the limit.',
  spike: 'Spike: the value, a sudden 5× and back, 1 min each, without ramp-up.',
  soak: 'Soak: the expected load for 30 min, to find degradation and leaks.',
}
const totalWeight = computed(() => f.value.mix.reduce((a, m) => a + (Number(m.weight) || 0), 0))

const host = (u) => {
  try {
    return new URL(u).hostname
  } catch {
    return ''
  }
}
const chosen = computed(() => {
  if (src.value === 'scenario') return f.value.scenario ? [f.value.scenario] : []
  if (src.value === 'mix') return f.value.mix.map((m) => m.scenario).filter(Boolean)
  return []
})
// the hosts that will receive the load, when they are not this machine
const remoteHosts = computed(() => {
  const hs = new Set()
  for (const n of chosen.value) {
    const h = host(scenarios.value.find((s) => s.name === n)?.url)
    if (h && h !== 'localhost' && h !== '127.0.0.1' && h !== '::1') hs.add(h)
  }
  return [...hs]
})
const sloCount = computed(() => Object.values(f.value.slo).filter((x) => x !== '' && x != null).length)
const tabs = computed(() => {
  const l = [{ id: 'what', label: t('What to test'), icon: Target, done: src.value === 'plan' ? !!f.value.plan : chosen.value.length > 0 }]
  if (src.value !== 'plan') {
    l.push({ id: 'load', label: t('Load'), icon: Gauge, count: f.value.levels.length || null })
    l.push({ id: 'slo', label: t('Pass criteria'), icon: ShieldCheck, count: sloCount.value || null })
  }
  l.push({ id: 'ident', label: t('Identification and logs'), icon: Tag, done: !!(f.value.label || f.value.notes) })
  return l
})
// a plan has no load or criteria tab: go back to the first one
watch(src, (v) => {
  if (v === 'plan' && (tab.value === 'load' || tab.value === 'slo')) tab.value = 'what'
})
const canStart = computed(() => {
  if (busy.value) return false
  if (src.value === 'plan') return !!f.value.plan
  return chosen.value.length > 0 && f.value.levels.length > 0
})
const summary = computed(() => {
  if (src.value === 'plan') return f.value.plan ? t('Plan {name}', { name: f.value.plan }) : t('Choose a plan')
  if (!chosen.value.length) return t('Choose what to test')
  const per = f.value.stop === 'duration' ? secs(goDur(toGo(f.value.duration))) : t('{n} requests', { n: f.value.requests })
  if (isRate.value)
    return t('{what} · {rate} requests per second · {per} per level', {
      what: chosen.value.join(' + '),
      rate: f.value.levels.join(' → '),
      per,
    })
  return t('{what} · {users} simultaneous users · {per} per level', {
    what: chosen.value.join(' + '),
    users: f.value.levels.join(' → '),
    per,
  })
})

function body() {
  const v = f.value
  const b = {
    mode: v.mode,
    levels: v.levels,
    think: toGo(v.think),
    timeout: toGo(v.timeout),
    keepAlive: v.keepAlive,
    abortErrorRate: (Number(v.abortPct) || 0) / 100,
    logConnection: v.logConnection,
    label: v.label,
    notes: v.notes,
  }
  // an empty ramp-up takes the default of Settings; "0 s" means none (a spike)
  if (toGo(v.rampUp) !== '') b.rampUp = toGo(v.rampUp)
  if (v.mode === 'latency') b.interval = toGo(v.interval)
  if (v.mode === 'rate') {
    delete b.think
    if (v.maxAgents !== '' && v.maxAgents != null) b.maxAgents = Number(v.maxAgents)
  }
  if (v.stop === 'duration') b.duration = toGo(v.duration)
  else b.requests = Number(v.requests)
  const slo = {}
  for (const k of ['p50', 'p95', 'p99', 'jitter'])
    if (v.slo[k] !== '' && v.slo[k] != null) slo[k] = Number(String(v.slo[k]).replace(',', '.')) + 's'
  if (v.slo.errorRate !== '') slo.errorRate = Number(v.slo.errorRate) / 100
  if (v.slo.minRps !== '') slo.minRps = Number(v.slo.minRps)
  if (v.mode === 'rate' && v.slo.maxDropped !== '' && v.slo.maxDropped != null) slo.maxDropped = Number(v.slo.maxDropped)
  if (Object.keys(slo).length) b.slo = slo
  if (src.value === 'scenario') b.scenario = v.scenario
  else b.scenarios = v.mix.filter((m) => m.scenario).map((m) => ({ scenario: m.scenario, weight: Number(m.weight) }))
  return b
}

async function start() {
  if (!canStart.value) return
  if (!f.value.levels.length && src.value !== 'plan') return toast.warn(t('Choose at least one level'))
  const lines = [summary.value]
  if (remoteHosts.value.length) lines.push('', t('This test will send load to {host}.', { host: remoteHosts.value.join(', ') }))
  if (!(await askConfirm(lines.join('\n'), { title: t('Start the test?'), ok: t('Start') }))) return
  busy.value = true
  err.value = null
  try {
    if (src.value === 'plan') {
      const p = plans.value.find((x) => x.name === f.value.plan)
      const res = await api.post(`/plans/${p.id}/run`, { notes: f.value.notes })
      toast.success(t('{n} runs queued', { n: res.runs.length }))
      router.push(res.runs.length === 1 ? '/runs/' + res.runs[0].id : '/runs?group=' + res.group)
    } else {
      const r = await api.post('/runs', body())
      toast.success(t('Run #{id} queued', { id: r.id }))
      router.push('/runs/' + r.id)
    }
  } catch (e) {
    err.value = e
    if (fieldErr(e, 'levels') || fieldErr(e, 'duration') || fieldErr(e, 'requests') || fieldErr(e, 'maxAgents')) tab.value = 'load'
    toast.error(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <form class="page" @submit.prevent="start">
    <div class="page-head">
      <h1>{{ t('New run') }}</h1>
      <span class="sub">{{ t('Advanced form: every option of a test.') }}</span>
    </div>

    <section class="page-fill card scroll-body nr-card">
      <div class="nr-tabs"><Tabs v-model="tab" :tabs="tabs" /></div>
      <div class="card-b">
        <div v-show="tab === 'what'" class="nr-pane">
          <div class="space-y-3 p-3">
            <div class="flex gap-2">
              <button
                v-for="s in ['scenario', 'mix', 'plan']"
                :key="s"
                type="button"
                class="preset"
                :class="{ on: src === s }"
                :aria-pressed="src === s"
                @click="src = s"
              >
                {{ t({ scenario: 'One scenario', mix: 'Mixed scenarios', plan: 'Plan' }[s]) }}
              </button>
            </div>
            <div v-if="src === 'scenario'" class="max-w-xl">
              <label class="lbl" for="nr-sc">{{ t('Scenario') }}</label>
              <select id="nr-sc" v-model="f.scenario" class="inp">
                <option value="" disabled>{{ t('Select a scenario…') }}</option>
                <option v-for="s in scenarios" :key="s.id" :value="s.name">{{ s.name }} — {{ s.method }} {{ s.url }}</option>
              </select>
              <p v-if="!scenarios.length" class="hint">{{ t('No scenario yet: register one in Scenarios.') }}</p>
            </div>
            <div v-else-if="src === 'mix'" class="space-y-2">
              <div v-for="(m, i) in f.mix" :key="i" class="flex items-end gap-2">
                <div class="w-72">
                  <label v-if="i === 0" class="lbl">{{ t('Scenario') }}</label>
                  <select v-model="m.scenario" class="inp" :aria-label="t('Scenario')">
                    <option value="">{{ t('Select a scenario…') }}</option>
                    <option v-for="s in scenarios" :key="s.id" :value="s.name">{{ s.name }}</option>
                  </select>
                </div>
                <div class="w-24">
                  <label v-if="i === 0" class="lbl" :title="t('share of the requests of this scenario')">{{ t('Weight') }}</label>
                  <input v-model.number="m.weight" type="number" min="1" class="inp" :aria-label="t('Weight')" />
                </div>
                <span class="flex h-(--control-h) w-14 items-center text-[12px] text-fg-muted tabular-nums"
                  >{{ totalWeight ? Math.round((m.weight / totalWeight) * 100) : 0 }}%</span
                >
                <button
                  type="button"
                  class="btn-ghost"
                  :disabled="f.mix.length === 1"
                  :title="t('Remove scenario')"
                  :aria-label="t('Remove scenario')"
                  @click="f.mix.splice(i, 1)"
                >
                  <Trash2 :size="14" />
                </button>
              </div>
              <p class="hint">{{ t('Weight: share of the requests of this scenario.') }}</p>
              <button type="button" class="btn-ghost" @click="f.mix.push({ scenario: '', weight: 1 })">
                <Plus :size="14" />{{ t('Add scenario') }}
              </button>
            </div>
            <div v-else class="max-w-md">
              <label class="lbl" for="nr-plan">{{ t('Plan') }}</label>
              <select id="nr-plan" v-model="f.plan" class="inp">
                <option value="" disabled>{{ t('Select a plan…') }}</option>
                <option v-for="p in plans" :key="p.id" :value="p.name">{{ p.name }}</option>
              </select>
              <p class="hint">{{ t('The plan sets its own levels, durations and SLO; one run per entry.') }}</p>
            </div>
            <div v-if="remoteHosts.length" class="nr-warn" role="note">
              <AlertTriangle :size="16" aria-hidden="true" />
              <span>{{ t('This test will send load to {host}.', { host: remoteHosts.join(', ') }) }}</span>
            </div>
          </div>
        </div>
        <div v-if="src !== 'plan'" v-show="tab === 'load'" class="nr-pane">
          <div class="grid grid-cols-1 items-start gap-4 p-3 md:grid-cols-2">
            <div class="md:col-span-2">
              <label class="lbl">{{ t('Test profile') }}</label>
              <div class="flex flex-wrap items-center gap-2">
                <button
                  v-for="p in profiles"
                  :key="p"
                  type="button"
                  class="preset"
                  :class="{ on: profileOn === p && ordered }"
                  :title="t(profileHints[p])"
                  @click="applyProfile(p)"
                >
                  {{ t(p) }}
                </button>
              </div>
              <p class="hint">
                {{ t('Fills levels, duration and ramp-up from the first level chosen (or 10); everything stays editable.') }}
              </p>
            </div>
            <div class="md:col-span-2">
              <label class="lbl">{{ isRate ? t('Requests per second per level') : t('Simultaneous users (agents) per level') }}</label>
              <div v-if="ordered" class="flex flex-wrap items-center gap-2">
                <span v-for="(n, i) in f.levels" :key="'o' + i" class="preset on" aria-pressed="true">{{ n }}</span>
                <span class="text-[12px] text-fg-muted">{{ t('in this order') }}</span>
              </div>
              <div class="flex flex-wrap items-center gap-2" :class="{ 'mt-2': ordered }">
                <button
                  v-for="n in levelPresets"
                  :key="n"
                  type="button"
                  class="preset"
                  :class="{ on: !ordered && f.levels.includes(n) }"
                  :aria-pressed="!ordered && f.levels.includes(n)"
                  @click="toggle(n)"
                >
                  {{ n }}
                </button>
                <button
                  v-for="n in ordered ? [] : f.levels.filter((x) => !levelPresets.includes(x))"
                  :key="'c' + n"
                  type="button"
                  class="preset on"
                  aria-pressed="true"
                  @click="toggle(n)"
                >
                  {{ n }}
                </button>
                <input
                  v-model="f.custom"
                  class="inp w-24!"
                  type="number"
                  min="1"
                  :max="levelMax"
                  :placeholder="t('other')"
                  :aria-label="t('other')"
                  @keydown.enter.prevent="addCustom"
                  @blur="addCustom"
                />
              </div>
              <p class="hint">
                {{
                  isRate
                    ? t(
                        'Each level runs after the previous one. Requests start at fixed instants, however slow the answers: a request that finds every agent busy is dropped and counted.',
                      )
                    : t(
                        'Each level runs after the previous one, with its own statistics. Each user (agent) sends requests at the same time as the others.',
                      )
                }}
              </p>
              <p v-if="fieldErr(err, 'levels')" class="err-text">{{ fieldErr(err, 'levels') }}</p>
            </div>
            <div>
              <label class="lbl" for="nr-mode">{{ t('Mode') }}</label>
              <select id="nr-mode" v-model="f.mode" class="inp">
                <option value="load">{{ t('Load: each user sends one request after the other') }}</option>
                <option value="latency">{{ t('Latency: one request per interval (jitter)') }}</option>
                <option value="rate">{{ t('Rate: requests per second, however slow the answers') }}</option>
              </select>
            </div>
            <div v-if="isRate">
              <label class="lbl" for="nr-maxag">{{ t('Maximum agents') }}</label>
              <input
                id="nr-maxag"
                v-model="f.maxAgents"
                type="number"
                min="1"
                :max="maxAgents"
                class="inp"
                :placeholder="String(maxAgents)"
              />
              <p class="hint">{{ t('Most requests in flight at once; above it, requests are dropped.') }}</p>
              <p v-if="fieldErr(err, 'maxAgents')" class="err-text">{{ fieldErr(err, 'maxAgents') }}</p>
            </div>
            <div v-if="f.mode === 'latency'">
              <label class="lbl" for="nr-int">{{ t('Interval') }}</label>
              <input id="nr-int" v-model="f.interval" class="inp" placeholder="1 s" />
              <p class="hint">{{ t('e.g. 30s, 2min') }}</p>
            </div>
            <div>
              <label class="lbl">{{ t('Stop each level after') }}</label>
              <div class="flex gap-2">
                <select v-model="f.stop" class="inp w-44!" :aria-label="t('Stop each level after')">
                  <option value="duration">{{ t('a duration') }}</option>
                  <option value="requests">{{ t('a number of requests') }}</option>
                </select>
                <input v-if="f.stop === 'duration'" v-model="f.duration" class="inp" placeholder="1 min" :aria-label="t('Duration')" />
                <input v-else v-model.number="f.requests" type="number" min="1" class="inp" :aria-label="t('Requests')" />
              </div>
              <p v-if="f.stop === 'duration'" class="hint">{{ t('e.g. 30s, 2min') }}</p>
              <p v-if="fieldErr(err, 'duration') || fieldErr(err, 'requests')" class="err-text">
                {{ fieldErr(err, 'duration') || fieldErr(err, 'requests') }}
              </p>
            </div>
            <div>
              <label class="lbl" for="nr-ramp">{{ t('Ramp-up') }}</label>
              <input id="nr-ramp" v-model="f.rampUp" class="inp" placeholder="10 s" />
              <p class="hint">
                {{
                  isRate ? t('Time to raise the rate from 0 to the target.') : t('Time to bring all the users of a level in, gradually.')
                }}
              </p>
            </div>
            <div v-if="!isRate">
              <label class="lbl" for="nr-think">{{ t('Think time') }}</label>
              <input id="nr-think" v-model="f.think" class="inp" placeholder="0 s" />
              <p class="hint">{{ t('Pause of each user between two requests.') }}</p>
            </div>
            <div>
              <label class="lbl" for="nr-to">{{ t('Request timeout') }}</label>
              <input id="nr-to" v-model="f.timeout" class="inp" placeholder="1 min" />
              <p class="hint">{{ t('e.g. 30s, 2min') }}</p>
            </div>
            <div>
              <label class="lbl" for="nr-abort">{{ t('Stop the test if the errors pass (%)') }}</label>
              <input id="nr-abort" v-model.number="f.abortPct" type="number" min="0" max="100" step="1" class="inp" />
              <p class="hint">{{ t('Measured over 10 s; 0 never stops.') }}</p>
            </div>
            <label class="flex items-center gap-2 text-[13px]">
              <input v-model="f.keepAlive" type="checkbox" />{{ t('Reuse connections (keep-alive)') }}
            </label>
          </div>
        </div>
        <div v-if="src !== 'plan'" v-show="tab === 'slo'" class="nr-pane">
          <div class="p-3">
            <p class="hint mb-3">
              {{ t('Optional limits: the test is approved when every limit filled in is met. Empty fields are not checked.') }}
            </p>
            <div class="grid grid-cols-1 items-start gap-3 sm:grid-cols-2 lg:grid-cols-3">
              <div v-for="k in ['p50', 'p95', 'p99', 'jitter']" :key="k">
                <label class="lbl" :for="'nr-slo-' + k"
                  >{{
                    t({ p50: 'Typical time (p50)', p95: 'Time of 95% (p95)', p99: 'Time of 99% (p99)', jitter: 'Variation (jitter)' }[k])
                  }}
                  ≤ {{ t('seconds') }}</label
                >
                <input :id="'nr-slo-' + k" v-model="f.slo[k]" type="number" min="0.1" step="any" class="inp" />
                <p class="hint">
                  {{
                    t(
                      {
                        p50: 'Half of the answers arrive within this time.',
                        p95: '95% of the answers arrive within this time.',
                        p99: '99% of the answers arrive within this time.',
                        jitter: 'Mean difference between one answer time and the next.',
                      }[k],
                    )
                  }}
                </p>
              </div>
              <div>
                <label class="lbl" for="nr-slo-err">{{ t('Errors') }} ≤ %</label>
                <input id="nr-slo-err" v-model="f.slo.errorRate" type="number" min="0" max="100" step="0.1" class="inp" />
                <p class="hint">{{ t('Share of failed answers.') }}</p>
              </div>
              <div>
                <label class="lbl" for="nr-slo-rps">{{ t('Requests per second') }} ≥</label>
                <input id="nr-slo-rps" v-model="f.slo.minRps" type="number" min="0" class="inp" />
                <p class="hint">{{ t('Minimum throughput expected.') }}</p>
              </div>
              <div v-if="isRate">
                <label class="lbl" for="nr-slo-drop">{{ t('Dropped requests') }} ≤</label>
                <input id="nr-slo-drop" v-model="f.slo.maxDropped" type="number" min="0" step="1" class="inp" />
                <p class="hint">{{ t('Per level; 0 = the target rate must be reached.') }}</p>
              </div>
            </div>
          </div>
        </div>
        <div v-show="tab === 'ident'" class="nr-pane">
          <div class="grid grid-cols-1 gap-3 p-3 md:grid-cols-2">
            <div v-if="src !== 'plan'">
              <label class="lbl" for="nr-label">{{ t('Label') }}</label>
              <input id="nr-label" v-model="f.label" class="inp" :placeholder="t('e.g. release 2.4 sandbox')" />
            </div>
            <div v-if="src !== 'plan'">
              <label class="lbl" for="nr-conn">{{ t('Log connection') }}</label>
              <select id="nr-conn" v-model="f.logConnection" class="inp">
                <option value="">{{ t('scenario default / none') }}</option>
                <option v-for="c in conns" :key="c.id" :value="c.name">{{ c.name }}</option>
              </select>
            </div>
            <div class="md:col-span-2">
              <label class="lbl" for="nr-notes">{{ t('Notes') }}</label>
              <textarea id="nr-notes" v-model="f.notes" class="inp h-16!" />
            </div>
          </div>
        </div>
      </div>
      <div class="nr-foot">
        <span class="min-w-0 truncate text-[12px] text-fg-muted" :title="summary">{{ summary }}</span>
        <button
          v-if="tabs.findIndex((x) => x.id === tab) < tabs.length - 1"
          type="button"
          class="btn-ghost ml-auto shrink-0"
          @click="tab = tabs[tabs.findIndex((x) => x.id === tab) + 1].id"
        >
          {{ t('Next') }}<ChevronRight :size="14" />
        </button>
        <button
          class="btn shrink-0"
          :class="{ 'ml-auto': tabs.findIndex((x) => x.id === tab) === tabs.length - 1 }"
          :disabled="!canStart"
          :title="canStart ? '' : t('Choose what to test')"
        >
          <Play :size="14" />{{ busy ? t('Please wait…') : t('Start') }}
        </button>
      </div>
    </section>
  </form>
</template>

<style scoped>
.nr-warn {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  border: 1px solid color-mix(in srgb, var(--color-warn-fill) 60%, transparent);
  border-radius: var(--r);
  background: var(--color-warn-soft);
  color: var(--color-warn);
  font-size: 13px;
}
/* one card with tabs: the tabs stay, the active pane scrolls; the page itself never scrolls */
.nr-card {
  max-width: 72rem;
}
.nr-tabs {
  flex: none;
  padding: 6px 16px 0;
}
.nr-foot {
  flex: none;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 16px;
  border-top: 1px solid var(--color-line);
  background: var(--color-surface-2);
}
.nr-pane {
  max-width: 64rem;
}
</style>
