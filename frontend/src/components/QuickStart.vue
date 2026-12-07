<script setup>
// Quick-start wizard of the dashboard: four steps in plain words (what, how, pass criteria, review) that start a run
// with ready-made profiles. The full form stays in "New run" (advanced).
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Activity, AlertTriangle, ArrowLeft, ArrowRight, Check, Gauge, Rocket, Search, Sparkles, TrendingUp, Upload } from 'lucide-vue-next'
import { api } from '../api'
import { t } from '../i18n'
import { toast } from '../toasts'
import { num } from '../format'

const router = useRouter()
const step = ref(0)
const steps = ['What to test', 'Kind of test', 'Pass criteria', 'Review and start']
const scenarios = ref([])
const types = ref({})
const presets = ref([10, 20, 30, 40, 50, 100, 200, 300, 400, 500])
const loaded = ref(false)
const busy = ref(false)
const q = ref('')

const picked = ref([])
const profile = ref('smoke')
const agents = ref([10])
const duration = ref('120s')
const useSlo = ref(true)
const slo = ref({ p50: 1, p95: 2, errors: 5, jitter: 1 }) // seconds (errors in %)
const label = ref('')

const profiles = [
  {
    id: 'smoke',
    icon: Gauge,
    title: 'Quick check',
    text: 'A light load for a short time: does the API answer well?',
    agents: [10],
    duration: '120s',
  },
  {
    id: 'ramp',
    icon: TrendingUp,
    title: 'Growing load',
    text: 'More users step by step, to find where the API starts to slow down.',
    agents: [10, 20, 30, 50],
    duration: '120s',
  },
  {
    id: 'latency',
    icon: Activity,
    title: 'Response time stability',
    text: 'One request per second, without load: how stable is the response time?',
    agents: [1],
    duration: '300s',
  },
]
const durations = ['60s', '120s', '300s', '600s']
const durLabel = (d) => ({ '60s': '1 min', '120s': '2 min', '300s': '5 min', '600s': '10 min' })[d]

onMounted(async () => {
  try {
    const [sc, ty, meta] = await Promise.all([api.get('/scenarios'), api.get('/scenario-types'), api.get('/meta')])
    scenarios.value = sc
    types.value = Object.fromEntries(ty.map((x) => [x.id, x]))
    presets.value = meta.presets || presets.value
  } finally {
    loaded.value = true
  }
})

const typeLabel = (id) => {
  return types.value[id]?.label || id || t('other')
}
const host = (u) => {
  try {
    return new URL(u).host
  } catch {
    return u
  }
}
const shown = computed(() => {
  const s = q.value.trim().toLowerCase()
  // by endpoint (host, then path, then name): the APIs of one environment sit together, and a test mixes one environment
  const cmp = (a, b) => a.localeCompare(b, undefined, { numeric: true, sensitivity: 'base' })
  const key = (x) => {
    try {
      const u = new URL(x.url)
      return [u.host, u.pathname]
    } catch {
      return [x.url || '', '']
    }
  }
  return scenarios.value
    .filter((x) => !s || (x.name + ' ' + x.url + ' ' + typeLabel(x.type)).toLowerCase().includes(s))
    .sort((a, b) => {
      const [ha, pa] = key(a)
      const [hb, pb] = key(b)
      return cmp(ha, hb) || cmp(pa, pb) || cmp(a.name, b.name)
    })
})
function pick(name) {
  const i = picked.value.indexOf(name)
  if (i >= 0) picked.value.splice(i, 1)
  else picked.value.push(name)
}
function choose(p) {
  profile.value = p.id
  agents.value = [...p.agents]
  duration.value = p.duration
}
function toggleAgents(n) {
  if (profile.value === 'smoke') return (agents.value = [n])
  const i = agents.value.indexOf(n)
  if (i >= 0 && agents.value.length > 1) agents.value.splice(i, 1)
  else if (i < 0) agents.value = [...agents.value, n].sort((a, b) => a - b)
}

const secsTxt = (sec) => num(sec, 1) + ' s'
const latency = computed(() => profile.value === 'latency')
const secsOf = (d) => parseInt(d, 10) * (d.endsWith('m') ? 60 : 1)
const estimate = computed(() => {
  const per = secsOf(duration.value) + (latency.value ? 0 : 3)
  const total = per * agents.value.length
  if (total < 90) return `${total} s`
  const m = Math.floor(total / 60),
    r = total % 60
  return r ? `${m} min ${r} s` : `${m} min`
})
const sloOk = computed(() => {
  if (!useSlo.value) return true
  const v = slo.value
  const pos = (x) => typeof x === 'number' && x > 0
  return (
    pos(v.p50) &&
    pos(v.p95) &&
    v.p50 <= v.p95 &&
    typeof v.errors === 'number' &&
    v.errors >= 0 &&
    v.errors <= 100 &&
    (!latency.value || pos(v.jitter))
  )
})
const can = computed(() => [picked.value.length > 0, agents.value.length > 0, sloOk.value, !busy.value][step.value])
const why = computed(
  () =>
    [
      t('Choose at least one API'),
      t('Choose the number of users'),
      t('Fill in the limits (the typical time cannot exceed the 95% time) or turn them off'),
      '',
    ][step.value],
)
const chosen = computed(() => scenarios.value.filter((x) => picked.value.includes(x.name)))
const local = (u) => ['localhost', '127.0.0.1', '[::1]'].includes(host(u).split(':')[0])
const remoteHosts = computed(() => [...new Set(chosen.value.filter((x) => !local(x.url)).map((x) => host(x.url)))])

function body() {
  const b = { levels: agents.value, duration: duration.value, label: label.value || t(profiles.find((p) => p.id === profile.value).title) }
  if (picked.value.length === 1) b.scenario = picked.value[0]
  else b.scenarios = picked.value.map((s) => ({ scenario: s, weight: 1 }))
  if (latency.value) Object.assign(b, { mode: 'latency', interval: '1s' })
  else Object.assign(b, { mode: 'load', rampUp: '3s' })
  if (useSlo.value) {
    b.slo = { p50: slo.value.p50 + 's', p95: slo.value.p95 + 's', errorRate: slo.value.errors / 100 }
    if (latency.value) b.slo.jitter = slo.value.jitter + 's'
  }
  return b
}
async function start() {
  busy.value = true
  try {
    const r = await api.post('/runs', body())
    toast.success(t('Run #{id} queued', { id: r.id }))
    router.push('/runs/' + r.id)
  } catch (e) {
    toast.error(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="card scroll-body qs self-start max-h-full">
    <div class="qs-head">
      <Sparkles :size="16" class="text-accent-strong" />
      <div>
        <div class="text-[14px] font-semibold text-fg-strong">{{ t('Test an API in 4 steps') }}</div>
        <div class="text-[12px] text-fg-muted">
          {{ t('Pick what to test and a ready-made profile; the results open as soon as it starts.') }}
        </div>
      </div>
    </div>

    <ol class="qs-steps">
      <li v-for="(s, i) in steps" :key="s" :class="{ on: i === step, done: i < step }">
        <button type="button" :disabled="i > step" @click="step = i">
          <span class="qs-dot"
            ><Check v-if="i < step" :size="13" /><template v-else>{{ i + 1 }}</template></span
          >
          <span class="qs-lbl">{{ t(s) }}</span>
        </button>
      </li>
    </ol>

    <div class="card-b qs-body">
      <!-- 1: what -->
      <template v-if="step === 0">
        <div v-if="loaded && !scenarios.length" class="qs-empty">
          <Upload :size="22" />
          <p>{{ t('No API registered yet. Import a request file (URL and JSON body) to start.') }}</p>
          <RouterLink to="/scenarios" class="btn">{{ t('Import requests') }}</RouterLink>
        </div>
        <template v-else>
          <div class="mb-3 flex flex-wrap items-center gap-3">
            <p class="text-[13px] text-fg">{{ t('Choose one or more APIs. Several are mixed in the same test, in equal parts.') }}</p>
            <label class="qs-search ml-auto">
              <Search :size="14" />
              <input v-model="q" class="inp" :placeholder="t('Search')" />
            </label>
          </div>
          <div class="qs-grid">
            <button
              v-for="s in shown"
              :key="s.name"
              type="button"
              role="checkbox"
              :aria-checked="picked.includes(s.name)"
              class="qs-opt"
              :class="{ on: picked.includes(s.name) }"
              :title="s.method + ' ' + s.url"
              @click="pick(s.name)"
            >
              <span class="qs-check square"><Check v-if="picked.includes(s.name)" :size="12" /></span>
              <span class="tag soft self-start">{{ typeLabel(s.type) }}</span>
              <span class="font-semibold text-fg-strong">{{ s.name }}</span>
              <span class="truncate text-[11px] text-fg-muted">{{ s.method }} · {{ host(s.url) }}</span>
            </button>
          </div>
          <p v-if="!shown.length" class="qs-none">{{ t('No API found for “{q}”.', { q }) }}</p>
        </template>
      </template>

      <!-- 2: how -->
      <template v-else-if="step === 1">
        <div class="qs-grid three">
          <button
            v-for="p in profiles"
            :key="p.id"
            type="button"
            role="radio"
            :aria-checked="profile === p.id"
            class="qs-opt big"
            :class="{ on: profile === p.id }"
            @click="choose(p)"
          >
            <span class="qs-check"><Check v-if="profile === p.id" :size="12" /></span>
            <component :is="p.icon" :size="18" class="text-accent-strong" />
            <span class="text-[14px] font-semibold text-fg-strong">{{ t(p.title) }}</span>
            <span class="text-[12px] text-fg-muted">{{ t(p.text) }}</span>
          </button>
        </div>
        <div class="qs-tune">
          <div v-if="!latency">
            <div class="lbl">{{ profile === 'smoke' ? t('Simultaneous users') : t('Simultaneous users in each step') }}</div>
            <p class="hint mb-1.5">
              {{ profile === 'smoke' ? t('Choose one.') : t('Choose one or more steps; they run one after the other.') }}
            </p>
            <div class="flex flex-wrap gap-1.5">
              <button
                v-for="n in presets"
                :key="n"
                type="button"
                class="preset"
                :aria-pressed="agents.includes(n)"
                :class="{ on: agents.includes(n) }"
                @click="toggleAgents(n)"
              >
                <Check v-if="agents.includes(n) && profile !== 'smoke'" :size="11" class="mr-0.5 inline" />{{ n }}
              </button>
            </div>
          </div>
          <div>
            <div class="lbl">{{ latency ? t('Duration') : t('Duration of each step') }}</div>
            <div class="flex flex-wrap gap-1.5">
              <button v-for="d in durations" :key="d" type="button" class="preset" :class="{ on: duration === d }" @click="duration = d">
                {{ durLabel(d) }}
              </button>
            </div>
          </div>
          <div class="qs-est">
            <div class="lbl">{{ t('Total time') }}</div>
            <div class="text-[15px] font-semibold text-fg-strong">≈ {{ estimate }}</div>
            <div v-if="agents.length > 1" class="hint">{{ t('{n} steps × {d}', { n: agents.length, d: durLabel(duration) }) }}</div>
          </div>
        </div>
      </template>

      <!-- 3: pass criteria -->
      <template v-else-if="step === 2">
        <label class="mb-3 flex items-center gap-2 text-[13px]">
          <input v-model="useSlo" type="checkbox" />{{ t('Approve or fail the test by these limits') }}
        </label>
        <div class="qs-grid three" :class="{ 'opacity-50': !useSlo }">
          <label class="qs-crit">
            <span class="font-semibold text-fg-strong">{{ t('Typical time') }}</span>
            <span class="text-[12px] text-fg-muted">{{ t('Half of the requests answer within') }}</span>
            <span class="flex items-center gap-2"
              ><input v-model.number="slo.p50" type="number" min="0.1" step="any" class="inp w-24" :disabled="!useSlo" />
              {{ t('seconds') }}</span
            >
          </label>
          <label class="qs-crit">
            <span class="font-semibold text-fg-strong">{{ t('Response time') }}</span>
            <span class="text-[12px] text-fg-muted">{{ t('95% of the requests answer within') }}</span>
            <span class="flex items-center gap-2"
              ><input v-model.number="slo.p95" type="number" min="0.1" step="any" class="inp w-24" :disabled="!useSlo" />
              {{ t('seconds') }}</span
            >
          </label>
          <label class="qs-crit">
            <span class="font-semibold text-fg-strong">{{ t('Errors') }}</span>
            <span class="text-[12px] text-fg-muted">{{ t('At most this share of failed answers') }}</span>
            <span class="flex items-center gap-2"
              ><input v-model.number="slo.errors" type="number" min="0" max="100" step="0.5" class="inp w-28" :disabled="!useSlo" /> %</span
            >
          </label>
          <label v-if="latency" class="qs-crit">
            <span class="font-semibold text-fg-strong">{{ t('Stability') }}</span>
            <span class="text-[12px] text-fg-muted">{{ t('Mean variation between one answer and the next') }}</span>
            <span class="flex items-center gap-2"
              ><input v-model.number="slo.jitter" type="number" min="0.1" step="any" class="inp w-24" :disabled="!useSlo" />
              {{ t('seconds') }}</span
            >
          </label>
        </div>
      </template>

      <!-- 4: review -->
      <template v-else>
        <div v-if="remoteHosts.length" class="qs-warn">
          <AlertTriangle :size="16" />
          <span>{{
            t('This test sends real load to {hosts}. Make sure the environment may receive it now.', { hosts: remoteHosts.join(', ') })
          }}</span>
        </div>
        <ul class="qs-review">
          <li>
            <b>{{ t('APIs') }}:</b> {{ picked.join(', ') }}
          </li>
          <li>
            <b>{{ t('Destination') }}:</b>
            <span v-for="x in chosen" :key="x.name" class="block break-all font-mono text-[12px]">{{ x.method }} {{ x.url }}</span>
          </li>
          <li>
            <b>{{ t('Test') }}:</b> {{ t(profiles.find((p) => p.id === profile).title) }}
          </li>
          <li v-if="!latency">
            <b>{{ t('Simultaneous users') }}:</b> {{ agents.join(' → ') }}
          </li>
          <li>
            <b>{{ t('Duration') }}:</b> {{ latency ? durLabel(duration) : t('{d} per step', { d: durLabel(duration) }) }} ·
            {{ t('about {t} in total', { t: estimate }) }}
          </li>
          <li>
            <b>{{ t('Pass criteria') }}:</b>&nbsp;
            <template v-if="useSlo"
              >{{ t('half within {v}', { v: secsTxt(slo.p50) }) }} · {{ t('95% within {v}', { v: secsTxt(slo.p95) }) }} ·
              {{ t('errors up to {v}%', { v: num(slo.errors, 1) })
              }}<template v-if="latency"> · {{ t('variation up to {v}', { v: secsTxt(slo.jitter) }) }}</template></template
            >
            <template v-else>{{ t('none, only measure') }}</template>
          </li>
        </ul>
        <label class="mt-3 block max-w-md">
          <span class="lbl">{{ t('Name of the test (optional)') }}</span>
          <input v-model="label" class="inp" :placeholder="t('e.g. release 2.4 sandbox')" />
        </label>
      </template>
    </div>

    <div class="qs-foot">
      <button v-if="step > 0" type="button" class="btn-ghost" @click="step--"><ArrowLeft :size="14" />{{ t('Back') }}</button>
      <span class="ml-auto text-[12px] text-fg-muted">
        <template v-if="step === 0 && picked.length">{{ t('{n} selected', { n: picked.length }) }} · </template
        >{{ t('Step {n} of {m}', { n: step + 1, m: steps.length }) }}
      </span>
      <button v-if="step < 3" type="button" class="btn" :disabled="!can" :title="can ? '' : why" @click="step++">
        {{ t('Next') }}<ArrowRight :size="14" />
      </button>
      <button v-else type="button" class="btn" :disabled="!can" @click="start">
        <Rocket :size="15" />{{ busy ? t('Please wait…') : t('Start the test') }}
      </button>
    </div>
  </section>
</template>

<style scoped>
.qs-head {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 14px;
  border-bottom: 1px solid var(--color-line-soft, var(--color-line));
}
.qs-steps {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  padding: 8px 14px 0;
}
.qs-steps li {
  position: relative;
}
.qs-steps li + li::before {
  content: '';
  position: absolute;
  top: 10px;
  left: calc(-50% + 15px);
  right: calc(50% + 15px);
  height: 2px;
  background: var(--color-line);
}
.qs-steps li.done::before,
.qs-steps li.on::before {
  background: var(--color-accent-strong);
}
.qs-steps button {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  width: 100%;
  cursor: pointer;
}
.qs-steps button:disabled {
  cursor: default;
}
.qs-dot {
  display: grid;
  place-items: center;
  width: 22px;
  height: 22px;
  border-radius: 50%;
  border: 2px solid var(--color-line);
  background: var(--color-surface);
  color: var(--color-fg-muted);
  font-size: 11px;
  font-weight: 700;
}
.qs-lbl {
  font-size: 11px;
  color: var(--color-fg-muted);
  text-align: center;
}
li.on .qs-dot {
  border-color: var(--color-accent-strong);
  color: var(--color-fg-strong);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--color-accent) 25%, transparent);
}
li.on .qs-lbl {
  color: var(--color-fg-strong);
  font-weight: 600;
}
li.done .qs-dot {
  background: var(--color-accent-strong);
  border-color: var(--color-accent-strong);
  color: var(--color-on-brand-action, #fff);
}
.qs-body {
  padding: 10px 14px;
}
.qs-head,
.qs-steps,
.qs-foot {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 7px 14px;
  border-top: 1px solid var(--color-line-soft, var(--color-line));
  background: var(--color-surface-2);
}
.qs-check.square {
  border-radius: 3px;
}
.qs-none {
  padding: 16px;
  text-align: center;
  color: var(--color-fg-muted);
}
.qs-est {
  margin-left: auto;
  text-align: right;
}
.qs-warn {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin-bottom: 12px;
  padding: 10px 12px;
  border-radius: var(--r);
  background: var(--color-warn-soft);
  color: var(--color-on-warn-soft, var(--color-warn));
  font-size: 13px;
}
.qs-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
  gap: 8px;
}
.qs-grid.three {
  grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
}
.qs-opt,
.qs-crit {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
  padding: 8px 12px;
  text-align: left;
  border: 1px solid var(--color-line);
  border-radius: var(--r-card, 5px);
  background: var(--color-surface);
  transition:
    border-color 0.12s,
    box-shadow 0.12s,
    background-color 0.12s;
}
.qs-opt {
  cursor: pointer;
}
.qs-opt.big {
  gap: 4px;
  padding: 10px 12px;
}
.qs-opt:hover {
  border-color: var(--color-accent-strong);
  background: var(--color-row-hover);
}
.qs-opt.on {
  border-color: var(--color-accent-strong);
  box-shadow: 0 0 0 2px color-mix(in srgb, var(--color-accent) 35%, transparent);
}
.qs-check {
  position: absolute;
  top: 10px;
  right: 10px;
  display: grid;
  place-items: center;
  width: 18px;
  height: 18px;
  border-radius: 50%;
  border: 1px solid var(--color-line);
  color: var(--color-on-brand-action, #fff);
}
.qs-opt.on .qs-check {
  background: var(--color-accent-strong);
  border-color: var(--color-accent-strong);
}
.qs-search {
  position: relative;
  display: flex;
  align-items: center;
  width: 220px;
}
.qs-search svg {
  position: absolute;
  left: 8px;
  color: var(--color-fg-muted);
}
.qs-search .inp {
  padding-left: 28px;
}
.qs-tune {
  display: flex;
  flex-wrap: wrap;
  gap: 20px;
  margin-top: 10px;
}
.qs-review {
  display: grid;
  gap: 6px;
  font-size: 13px;
}
.qs-review b {
  color: var(--color-fg-strong);
}
.qs-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  padding: 24px;
  color: var(--color-fg-muted);
  text-align: center;
}
.qs-foot {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px 16px;
  border-top: 1px solid var(--color-line-soft, var(--color-line));
  background: var(--color-surface-2);
}
@media (max-width: 720px) {
  .qs-lbl {
    display: none;
  }
}
</style>
