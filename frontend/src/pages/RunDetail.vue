<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Line, Bar } from 'vue-chartjs'
import LatencyTimeline from '../components/LatencyTimeline.vue'
import { Check, ChevronDown, ChevronRight, CircleStop, FileDown, FileText, ScrollText, SearchX, Trash2, Repeat, X } from 'lucide-vue-next'
import { api, can, download } from '../api'
import { t, lang, locale } from '../i18n'
import { ms, num, pct, dt, dur, goDur, secs } from '../format'
import { askConfirm } from '../dialogs'
import { toast } from '../toasts'
import { baseOptions, colors, palette } from '../charts'
import RunTag from '../components/RunTag.vue'
import Tabs from '../components/Tabs.vue'
import EmptyState from '../components/EmptyState.vue'

const route = useRoute()
const router = useRouter()
const id = Number(route.params.id)
const d = ref(null)
const seconds = ref([])
const tab = ref('overview')
const advanced = ref(false)
const scenarioSel = ref('')
const fetching = ref(false)
let timer

const live = computed(() => d.value && (d.value.run.status === 'queued' || d.value.run.status === 'running'))

async function load() {
  d.value = await api.get('/runs/' + id)
  seconds.value = d.value.seconds || []
  if (live.value) timer = setTimeout(poll, 1000)
}
async function poll() {
  try {
    const last = seconds.value.length ? seconds.value[seconds.value.length - 1].s : -1
    const l = await api.get(`/runs/${id}/live?after=${last}`)
    seconds.value = seconds.value.concat(l.seconds || [])
    d.value.run = l.run
    d.value.queue_position = l.queue_position
    if (l.levels?.length) d.value.levels = l.levels
    if (l.run.status === 'queued' || l.run.status === 'running') timer = setTimeout(poll, 1000)
    else await load()
  } catch {
    timer = setTimeout(poll, 3000)
  }
}
onMounted(load)
onUnmounted(() => clearTimeout(timer))

const multi = computed(() => (d.value?.config.scenarios?.length || 0) > 1)
// a rate run's levels are requests per second, not simultaneous users
const isRate = computed(() => d.value?.config.mode === 'rate')
const lvlHead = computed(() => (isRate.value ? t('Rate (req/s)') : t('Agents')))
const lvlLabel = (n) => (isRate.value ? `${n} req/s` : `${n} ${t('agents')}`)
const anyDropped = computed(() => seconds.value.some((x) => !x.sc && x.dr > 0))
const totals = computed(() => (d.value?.levels || []).filter((l) => !l.scenario))
const levelsShown = computed(() =>
  (d.value?.levels || []).filter((l) => (scenarioSel.value ? l.scenario === scenarioSel.value : !l.scenario)),
)
const series = computed(() => seconds.value.filter((s) => (scenarioSel.value ? s.sc === scenarioSel.value : !s.sc)))
const bands = computed(() => {
  const out = []
  let last = null
  for (const s of series.value) {
    if (s.l !== last) out.push({ s: s.s, a: s.a })
    last = s.l
  }
  return out
})

const latencyData = computed(() => ({
  labels: series.value.map((s) => s.s),
  datasets: [
    {
      label: 'p50',
      data: series.value.map((s) => (s.n ? s.p50 / 1000 : null)),
      borderColor: colors.teal,
      backgroundColor: colors.teal,
      pointRadius: 2,
      borderWidth: 2,
    },
    {
      label: 'p95',
      data: series.value.map((s) => (s.n ? s.p95 / 1000 : null)),
      borderColor: colors.navy,
      backgroundColor: colors.navy,
      pointRadius: 2,
      borderWidth: 2,
    },
    {
      label: 'p99',
      data: series.value.map((s) => (s.n ? s.p99 / 1000 : null)),
      borderColor: colors.red,
      backgroundColor: colors.red,
      pointRadius: 2,
      borderWidth: 1.5,
      borderDash: [4, 3],
    },
    {
      label: 'jitter',
      data: series.value.map((s) => (s.n ? s.j / 1000 : null)),
      borderColor: colors.amber,
      backgroundColor: colors.amber,
      pointRadius: 0,
      borderWidth: 1.5,
      hidden: true,
    },
  ],
}))
const throughputData = computed(() => ({
  labels: series.value.map((s) => s.s),
  datasets: [
    {
      type: 'line',
      label: t('requests/s'),
      data: series.value.map((s) => s.n),
      borderColor: colors.navy,
      backgroundColor: 'rgba(29,60,85,.08)',
      fill: true,
      pointRadius: 0,
      borderWidth: 2,
      yAxisID: 'y',
    },
    { type: 'bar', label: t('Errors'), data: series.value.map((s) => s.e), backgroundColor: colors.red, yAxisID: 'y' },
    ...(anyDropped.value
      ? [{ type: 'bar', label: t('Dropped'), data: series.value.map((s) => s.dr || 0), backgroundColor: colors.amber, yAxisID: 'y' }]
      : []),
    {
      type: 'line',
      label: lvlHead.value,
      data: series.value.map((s) => s.a),
      borderColor: colors.teal,
      pointRadius: 0,
      borderWidth: 1.5,
      stepped: true,
      yAxisID: 'y2',
    },
  ],
}))
// a ms axis reads in the console's language and switches to seconds past 10 000 ms; points without answers stay gaps
const msTick = (v) => (Math.abs(v) >= 10000 ? num(v / 1000, 1) + ' s' : num(v))
const msTickU = (v) => (Math.abs(v) >= 10000 ? num(v / 1000, 1) + ' s' : num(v) + ' ms')
function msOpts(x) {
  const o = baseOptions('', x)
  o.scales.y.ticks = { ...o.scales.y.ticks, callback: msTickU }
  o.spanGaps = false
  o.plugins.tooltip = { callbacks: { label: (c) => `${c.dataset.label}: ${c.raw == null ? '—' : msTickU(c.raw)}` } }
  return o
}
const latencyOpts = computed(() => (lang.value, msOpts(t('seconds since the start'))))
const pctOpts = computed(() => (lang.value, msOpts('')))
const throughputOpts = computed(() => {
  const o = baseOptions('', t('seconds since the start'))
  o.scales.y2 = { position: 'right', beginAtZero: true, grid: { display: false }, title: { display: true, text: lvlHead.value } }
  return o
})
const pctData = computed(() => ({
  labels: levelsShown.value.map((l) => lvlLabel(l.agents)),
  datasets: ['p50', 'p90', 'p95', 'p99'].map((k, i) => ({
    label: k,
    data: levelsShown.value.map((l) => l.stats[k] / 1000),
    backgroundColor: palette[i],
  })),
}))
const histData = computed(() => {
  const l = levelsShown.value[levelsShown.value.length - 1]
  const h = l?.stats.histogram || []
  return {
    labels: h.map((b) => '≤' + num(b.le / 1000)),
    datasets: [{ label: l ? lvlLabel(l.agents) : '', data: h.map((b) => b.count), backgroundColor: colors.teal }],
  }
})
const outcomes = computed(() => {
  const rows = []
  for (const l of d.value?.levels || []) {
    if (multi.value ? !l.scenario : false) continue
    for (const [field, vals] of Object.entries(l.stats.outcomes || {})) rows.push({ agents: l.agents, scenario: l.scenario, field, vals })
  }
  return rows
})
// while a run is live its numbers come from the per-second rows; afterwards from the stored run
// one chip per criterion (and scenario) over all levels: it passes when every level passed and shows the worst level;
// the tooltip lists each level
const checkGroups = computed(() => {
  const m = new Map()
  for (const c of d.value?.checks || []) {
    const key = `${c.metric}|${c.scenario || ''}|${c.threshold}`
    if (!m.has(key)) m.set(key, [])
    m.get(key).push(c)
  }
  return [...m].map(([key, cs]) => {
    const low = /rps/i.test(cs[0].metric) // throughput: the lowest value is the worst
    const v = (c) => parseFloat(String(c.measured).replace(/[^\d.-]/g, '')) || 0
    const pool = cs.some((c) => !c.passed) ? cs.filter((c) => !c.passed) : cs
    const c = pool.reduce((a, b) => ((low ? v(b) < v(a) : v(b) > v(a)) ? b : a))
    const title = cs
      .map((x) => `${lvlLabel(x.agents)}${x.scenario ? ' · ' + x.scenario : ''}: ${checkVal(x.measured)} ${x.passed ? '✓' : '✗'}`)
      .join('\n')
    return { key, c, n: cs.length, passed: cs.every((x) => x.passed), title }
  })
})
const kpi = computed(() => {
  const r = d.value.run
  const rows = seconds.value.filter((x) => !x.sc)
  if (!live.value || !rows.length) return { n: r.requests, e: r.errors, p95: r.p95_us, rps: r.rps }
  const n = rows.reduce((a, x) => a + x.n, 0)
  const last = rows[rows.length - 1]
  return { n, e: rows.reduce((a, x) => a + x.e, 0), p95: Math.max(...rows.map((x) => x.p95)), rps: last.n }
})
const logs = computed(() => d.value?.logs)
const logData = computed(() => {
  const b = logs.value?.buckets || []
  return {
    labels: b.map((x) => new Date(x.t).toLocaleTimeString(locale())),
    datasets: [
      { type: 'bar', label: t('Log documents'), data: b.map((x) => x.n), backgroundColor: 'rgba(29,60,85,.35)', yAxisID: 'y' },
      {
        type: 'line',
        label: t('Server time (s)'),
        data: b.map((x) => (x.srv_n ? x.srv_mean / 1000 : null)),
        borderColor: colors.teal,
        pointRadius: 2,
        borderWidth: 2,
        yAxisID: 'y2',
        spanGaps: true,
      },
      {
        type: 'line',
        label: 'p95 (s)',
        data: b.map((x) => (x.srv_n ? x.srv_p95 / 1000 : null)),
        borderColor: colors.red,
        pointRadius: 0,
        borderWidth: 1.5,
        borderDash: [4, 3],
        yAxisID: 'y2',
        spanGaps: true,
      },
    ],
  }
})
const logOpts = computed(() => {
  const o = baseOptions(t('documents'), '')
  o.scales.y2 = { position: 'right', beginAtZero: true, grid: { display: false }, title: { display: true, text: 's' } }
  return o
})

async function cancel() {
  if (!(await askConfirm(t('Stop this run? The results so far are kept.'), { ok: t('Stop'), danger: true }))) return
  try {
    await api.post(`/runs/${id}/cancel`)
    toast.warn(t('Stopping the run…'))
  } catch (e) {
    toast.error(e)
  }
}
async function remove() {
  if (!(await askConfirm(t('Delete run #{id} and all its results?', { id }), { ok: t('Delete'), danger: true }))) return
  try {
    await api.del('/runs/' + id)
    toast.success(t('Run deleted'))
    router.push('/runs')
  } catch (e) {
    toast.error(e)
  }
}
async function fetchLogs() {
  fetching.value = true
  try {
    const r = await api.post(`/runs/${id}/logs`)
    d.value.logs = r.logs
    d.value.logs_meta = r.logs_meta
    toast.success(t('Logs fetched'))
    tab.value = 'logs'
  } catch (e) {
    toast.error(e)
  } finally {
    fetching.value = false
  }
}
async function rerun() {
  const c = d.value.config
  const body = {
    mode: c.mode,
    levels: c.levels,
    duration: c.duration,
    requests: c.requests,
    rampUp: c.ramp_up,
    think: c.think,
    interval: c.interval,
    abortErrorRate: c.abort_error_rate,
    keepAlive: c.keep_alive,
    maxAgents: c.max_agents || undefined,
    slo: c.slo,
    logConnection: c.log_connection,
    label: d.value.run.label,
    notes: t('Repeat of run #{id}', { id }),
  }
  if (c.scenarios.length === 1) body.scenario = c.scenarios[0].name
  else body.scenarios = c.scenarios.map((s) => ({ scenario: s.name, weight: s.weight }))
  try {
    const r = await api.post('/runs', body)
    toast.success(t('Run #{id} queued', { id: r.id }))
    router.push('/runs/' + r.id)
  } catch (e) {
    toast.error(e)
  }
}
// kind: 'summary' (verdict, criteria, key findings) or 'full' (every section and the technical appendix)
const pdf = (kind) =>
  download(`/runs/${id}/report.pdf?lang=${lang.value}&kind=${kind}`, kind === 'summary' ? `run-${id}-summary.pdf` : `run-${id}.pdf`).catch(
    toast.error,
  )
const csv = (part) => download(`/runs/${id}/report.csv?part=${part}`, `run-${id}-${part}.csv`).catch(toast.error)
const junit = () => download(`/runs/${id}/report.xml`, `run-${id}.xml`).catch(toast.error)
// one Export menu for every download: PDF reports, CSV data and JUnit for CI
const exportMenu = ref(null)
const exportGroups = computed(() => [
  {
    title: t('PDF report'),
    items: [
      {
        key: 'pdf-summary',
        label: t('PDF summary'),
        hint: t('Verdict, criteria, key findings and the main charts'),
        run: () => pdf('summary'),
      },
      {
        key: 'pdf-full',
        label: t('Full PDF'),
        hint: t('Every table and chart, server logs and the technical appendix'),
        run: () => pdf('full'),
      },
    ],
  },
  {
    title: t('Data (CSV)'),
    items: [
      {
        key: 'csv-summary',
        label: t('Summary per level'),
        hint: t('One line per level and scenario'),
        run: () => csv('summary'),
      },
      { key: 'csv-seconds', label: t('Per second'), hint: t('One line per second'), run: () => csv('seconds') },
      { key: 'csv-samples', label: t('Per request'), hint: t('One line per request'), run: () => csv('samples') },
    ],
  },
  {
    title: t('CI'),
    items: [{ key: 'junit', label: 'JUnit XML', hint: t('Pass criteria as JUnit XML, for CI pipelines'), run: junit }],
  },
])
function closeExport() {
  if (exportMenu.value) exportMenu.value.open = false
}
function exportPick(item) {
  closeExport()
  item.run()
}
function onDocClick(e) {
  if (exportMenu.value?.open && !exportMenu.value.contains(e.target)) closeExport()
}
function onDocKey(e) {
  if (e.key === 'Escape') closeExport()
}
onMounted(() => {
  document.addEventListener('click', onDocClick)
  document.addEventListener('keydown', onDocKey)
})
onUnmounted(() => {
  document.removeEventListener('click', onDocClick)
  document.removeEventListener('keydown', onDocKey)
})
const kv = (m) => Object.entries(m || {}).sort((a, b) => b[1] - a[1])

// ---- words for people: error classes, check messages, SLO metrics, outcome values ----
const yesNo = (v) => (v === 'true' ? t('Yes') : v === 'false' ? t('No') : v === '(missing)' ? t('(missing)') : v)
const errClassNames = {
  dns: 'Name resolution (DNS)',
  connect: 'Connection',
  tls: 'Secure connection (TLS)',
  timeout: 'Timeout',
  status: 'Unexpected HTTP status',
  assertion: 'Check failed',
  body: 'Unexpected body',
  read: 'Reading the answer',
  other: 'Other error',
  cancelled: 'Cancelled',
}
const errClass = (c) => t(errClassNames[c] || c)
function errDetail(d) {
  if (!d) return ''
  let m
  if ((m = /^(.+) is (.+), expected (.+)$/.exec(d)))
    return t('Check failed: {f} was {got} (expected {want})', { f: m[1], got: yesNo(m[2]), want: yesNo(m[3]) })
  if ((m = /^(.+) is missing$/.exec(d))) return t('{f} is missing from the answer', { f: m[1] })
  if ((m = /^(.+) does not contain (.+)$/.exec(d))) return t('{f} does not contain {want}', { f: m[1], want: m[2] })
  if ((m = /^(\S+) is (.+)$/.exec(d))) return t('{f} has the value {got}', { f: m[1], got: yesNo(m[2]) })
  if (d === 'response is not JSON') return t('The answer is not JSON')
  if (d === 'body does not contain the expected text') return t('The body does not contain the expected text')
  return d
}
const metricNames = {
  p50: 'p50',
  p90: 'p90',
  p95: 'p95',
  p99: 'p99',
  jitter: 'Jitter',
  error_rate: 'Error rate',
  rps: 'Minimum throughput',
  dropped: 'Dropped requests',
}
const metric = (m) => t(metricNames[m] || m)
// "≤ 800.0 ms", "5.00%", "≥ 1.5" (Go, en-US) → the console's language; ms past 10 000 as seconds
function checkVal(v) {
  const m = /^([≤≥]\s*)?(-?[\d.]+)\s*(ms|%)?$/.exec(String(v || '').trim())
  if (!m) return v
  const n = parseFloat(m[2])
  const body = m[3] === 'ms' ? (n >= 10000 ? num(n / 1000, 1) + ' s' : num(n, 1) + ' ms') : m[3] === '%' ? num(n, 2) + '%' : num(n, 1)
  return (m[1] || '') + body
}
const outcomeTone = {
  ok: ['approved', 'ok', 'success', 'true'],
  err: ['denied', 'rejected', 'error', 'failed', 'false'],
  warn: ['pending', 'review'],
}
const outcomeClass = (v) => Object.keys(outcomeTone).find((k) => outcomeTone[k].includes(String(v).toLowerCase())) || 'soft'
const logNote = (n) => {
  if (!n) return ''
  if (n === 'no server timing found') return t('No server time found in the logs')
  let m
  if ((m = /^the duration field (.+) was not found in (.+)$/.exec(n)))
    return t('The time field {f} was not found in {i}', { f: m[1], i: m[2] })
  if ((m = /^server timing: (.+)$/.exec(n))) return t('Server time: {e}', { e: m[1] })
  return n
}
const warning = (w) => {
  let m = /^some results could not be stored: (.+)$/.exec(w)
  if (m) return t('Some results could not be stored: {e}', { e: m[1] })
  m = /^the target rate was not reached: (\d+) requests were dropped because all (\d+) agents were busy$/.exec(w)
  if (m)
    return t('The target rate was not reached: {n} requests were dropped because all {a} agents were busy.', { n: num(+m[1]), a: m[2] })
  m = /^the generator could not keep the schedule: (\d+) requests were dropped late$/.exec(w)
  if (m) return t('The generator could not keep the schedule: {n} requests were dropped late.', { n: num(+m[1]) })
  return w
}
const authNames = { none: 'No authentication', bearer: 'Bearer token', basic: 'Username and password (Basic)', cookie: 'Cookies' }
function bodies(vs) {
  if (!vs?.length) return '—'
  const b = vs.reduce((a, v) => a + (v.bytes || 0), 0)
  return vs.length === 1 ? t('1 template ({b} bytes)', { b: num(b) }) : t('{n} templates ({b} bytes in total)', { n: vs.length, b: num(b) })
}
const jsonVal = (v) => (v === true ? t('Yes') : v === false ? t('No') : JSON.stringify(v))

// ---- time: per level, the total, and live progress ----
const sloP95Ms = computed(() => (goDur(d.value?.config.slo?.p95) || 0) * 1000)
const perLevel = computed(() => goDur(d.value?.config.duration) || 0)
const ramp = computed(() => (d.value?.config.mode === 'latency' ? 0 : goDur(d.value?.config.ramp_up) || 0))
const plannedTotal = computed(() => (d.value?.config.levels?.length || 0) * (perLevel.value + ramp.value))
const actualTotal = computed(() => {
  const r = d.value?.run
  return r?.started_at && r?.ended_at ? (new Date(r.ended_at) - new Date(r.started_at)) / 1000 : null
})
const mmss = (s) => `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, '0')}`
const progress = computed(() => {
  if (!d.value || d.value.run.status !== 'running') return null
  const lv = d.value.config.levels || []
  const rows = seconds.value.filter((x) => !x.sc)
  const last = rows[rows.length - 1]
  const elapsed = last ? last.s + 1 : 0
  let step = last ? lv.indexOf(last.a) : 0
  if (step < 0) step = Math.min(last?.l || 0, lv.length - 1)
  const total = plannedTotal.value
  return {
    step: step + 1,
    steps: lv.length,
    agents: lv[step] ?? lv[0],
    elapsed,
    total,
    pct: total ? Math.min(100, (elapsed / total) * 100) : 0,
  }
})
const tabs = computed(() => [
  { id: 'overview', label: 'Charts' },
  { id: 'levels', label: 'Levels', count: d.value?.levels?.length },
  { id: 'errors', label: 'Errors and outcomes' },
  { id: 'logs', label: 'Server logs' },
  { id: 'config', label: 'Configuration' },
])
const failedChecks = computed(() => (d.value?.checks || []).filter((c) => !c.passed).length)
const tips = {
  p50: 'Half of the answers came within this time (median).',
  p90: '90% of the answers came within this time.',
  p95: '95% of the answers came within this time.',
  p99: '99% of the answers came within this time; only 1 in 100 was slower.',
  jitter: 'Mean difference between consecutive answers of the same user: how much the time varies.',
  cv: 'Coefficient of variation: std dev / mean. Above 1, the time varies a lot.',
  ttfb: 'Time to the first byte of the answer (95% within).',
  net: 'Mean time to resolve the name, open the connection and negotiate TLS.',
}
</script>

<template>
  <div v-if="d" class="page">
    <nav class="flex items-center gap-1 text-[12px] text-fg-muted" :aria-label="t('Breadcrumb')">
      <RouterLink to="/runs" class="text-link hover:underline">{{ t('Runs') }}</RouterLink>
      <ChevronRight :size="12" aria-hidden="true" /><span>#{{ d.run.id }}</span>
    </nav>
    <div class="page-head">
      <h1 class="min-w-0 truncate">#{{ d.run.id }} · {{ d.run.plan_name ? d.run.plan_name + ' / ' : '' }}{{ d.run.entry_name }}</h1>
      <RunTag :status="d.run.status" :verdict="d.run.verdict" />
      <span v-if="d.run.label" class="tag soft">{{ d.run.label }}</span>
      <div class="acts">
        <button v-if="live && can('operate')" class="btn-danger" @click="cancel"><CircleStop :size="14" />{{ t('Stop') }}</button>
        <template v-if="!live">
          <details ref="exportMenu" class="export-menu">
            <summary class="btn-ghost" :title="t('Download reports and data')">
              <FileDown :size="14" />{{ t('Export') }}<ChevronDown :size="12" class="chev" aria-hidden="true" />
            </summary>
            <div role="menu" :aria-label="t('Export')">
              <template v-for="g in exportGroups" :key="g.title">
                <div class="grp">{{ g.title }}</div>
                <button v-for="it in g.items" :key="it.key" type="button" role="menuitem" :title="it.hint" @click="exportPick(it)">
                  {{ it.label }}
                </button>
              </template>
            </div>
          </details>
          <button v-if="d.run.log_connection && can('operate')" class="btn-ghost" :disabled="fetching" @click="fetchLogs">
            <ScrollText :size="14" />{{ fetching ? t('Please wait…') : t('Fetch logs') }}
          </button>
          <button v-if="can('operate')" class="btn-ghost" @click="rerun"><Repeat :size="14" />{{ t('Run again') }}</button>
          <template v-if="can('admin')">
            <span class="mx-1 w-px self-stretch bg-line" aria-hidden="true" />
            <button class="btn-ghost text-err" :title="t('Delete run')" :aria-label="t('Delete run')" @click="remove">
              <Trash2 :size="14" />
            </button>
          </template>
        </template>
      </div>
    </div>

    <div v-if="progress" class="card px-3 py-2" aria-live="polite">
      <div class="flex flex-wrap items-center gap-x-3 text-[12px]">
        <b class="text-fg-strong">{{ t('Step {x} of {n}', { x: progress.step, n: progress.steps }) }}</b>
        <span>{{ lvlLabel(progress.agents) }}</span>
        <span class="ml-auto tabular-nums text-fg-muted">{{ mmss(progress.elapsed) }} {{ t('of') }} ~{{ mmss(progress.total) }}</span>
      </div>
      <div class="mt-1.5 h-1.5 overflow-hidden rounded-full bg-surface-2">
        <div class="h-full rounded-full bg-accent-strong transition-[width] duration-700" :style="{ width: progress.pct + '%' }" />
      </div>
    </div>
    <div v-if="d.run.status === 'queued'" class="card p-3 text-[13px]">
      {{ t('Queued: position {n}. It starts when the executor is free.', { n: d.queue_position || 1 }) }}
    </div>
    <div v-if="d.run.reason" class="card border-l-4! border-l-warn! p-3 text-[13px]">{{ d.run.reason }}</div>

    <div class="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
      <div class="kpi">
        <div class="k">{{ t('Requests') }}</div>
        <div class="v">{{ kpi.n ? num(kpi.n) : '—' }}</div>
        <div
          v-if="!live && d.warmup"
          class="mt-0.5 text-[11px] text-fg-muted"
          :title="t('The server also received the warm-up requests: compare its logs with the requests sent.')"
        >
          {{ t('{n} sent, {w} in warm-up', { n: num(d.run.requests + d.warmup), w: num(d.warmup) }) }}
        </div>
      </div>
      <div class="kpi">
        <div class="k">{{ t('Error rate') }}</div>
        <div class="v">{{ kpi.n ? pct(kpi.e / kpi.n) : '—' }}</div>
      </div>
      <div class="kpi" :title="t(tips.p95)">
        <div class="k">p95 ({{ t('worst level') }})</div>
        <div class="v">{{ kpi.p95 ? msTick(kpi.p95 / 1000) : '—' }} <small v-if="kpi.p95 && kpi.p95 < 1e7" class="text-xs">ms</small></div>
      </div>
      <div class="kpi">
        <div class="k">{{ live ? t('Throughput now') : t('Best throughput') }}</div>
        <div class="v">{{ kpi.n ? num(kpi.rps, 1) : '—' }} <small v-if="kpi.n" class="text-xs">req/s</small></div>
      </div>
      <div class="kpi" :title="d.config.levels?.join(' → ')">
        <div class="k">{{ lvlHead }}</div>
        <template v-if="(d.config.levels?.length || 0) > 1">
          <div class="v">{{ Math.min(...d.config.levels) }}<span class="mx-1 text-fg-muted">→</span>{{ Math.max(...d.config.levels) }}</div>
          <div class="truncate text-[11px] text-fg-muted">
            {{ t('{n} levels', { n: d.config.levels.length }) }}: {{ d.config.levels.join(' · ') }}
          </div>
        </template>
        <div v-else class="v">{{ d.config.levels?.[0] }}</div>
      </div>
      <div class="kpi">
        <div class="k">{{ t('Duration per level') }}</div>
        <div class="v text-base!">{{ d.config.requests ? num(d.config.requests) + ' req' : secs(perLevel) }} · {{ t(d.config.mode) }}</div>
        <div v-if="!d.config.requests" class="text-[11px] text-fg-muted">
          {{ actualTotal != null ? t('total {t}', { t: secs(actualTotal) }) : t('total ≈ {t}', { t: secs(plannedTotal) }) }}
        </div>
      </div>
    </div>

    <div v-if="d.checks?.length" class="card px-3 py-2">
      <div class="flex flex-wrap items-center gap-2 text-[12px]">
        <b class="text-fg-strong">{{ t('Pass criteria') }}:</b>
        <span class="verdict" :class="failedChecks ? 'failed' : 'passed'">{{ failedChecks ? t('failed') : t('passed') }}</span>
        <span v-for="g in checkGroups" :key="g.key" class="slo-chip" :class="g.passed ? 'ok' : 'err'" :title="g.title">
          <Check v-if="g.passed" :size="12" aria-hidden="true" /><X v-else :size="12" aria-hidden="true" /> {{ metric(g.c.metric) }}
          {{ checkVal(g.c.threshold) }} · {{ g.n > 1 ? t('worst') : t('measured') }} {{ checkVal(g.c.measured) }}
          <span class="opacity-70">({{ isRate ? g.c.agents + ' req/s' : g.c.agents }}{{ g.c.scenario ? ' · ' + g.c.scenario : '' }})</span>
        </span>
      </div>
    </div>

    <Tabs v-model="tab" :tabs="tabs">
      <template v-if="multi" #extra>
        <select v-model="scenarioSel" class="inp w-48!" :aria-label="t('Scenario')">
          <option value="">{{ t('All scenarios') }}</option>
          <option v-for="s in d.config.scenarios" :key="s.name" :value="s.name">{{ s.name }}</option>
        </select>
      </template>
    </Tabs>

    <div v-if="tab === 'overview'" class="page-fill" role="tabpanel">
      <div class="grid grid-cols-1 gap-3 xl:grid-cols-2">
        <div class="chart-box xl:col-span-2">
          <h3>{{ t('Answer time during the test') }}</h3>
          <LatencyTimeline
            :run-id="id"
            :live="live"
            :seconds="series"
            :scenario="scenarioSel"
            :bands="bands"
            :slo-ms="sloP95Ms"
            :rate="isRate"
          />
        </div>
        <div class="chart-box xl:col-span-2">
          <h3>{{ t('Throughput and errors per second') }}</h3>
          <div class="h-56"><Bar :data="throughputData" :options="throughputOpts" /></div>
        </div>
        <div v-if="levelsShown.length" class="chart-box">
          <h3>{{ t('Latency percentiles per level') }}</h3>
          <div class="h-64"><Bar :data="pctData" :options="pctOpts" /></div>
        </div>
        <div v-if="levelsShown.length" class="chart-box">
          <h3>{{ t('Latency distribution') }} (ms)</h3>
          <div class="h-64"><Bar :data="histData" :options="baseOptions(t('requests'))" /></div>
        </div>
        <div v-if="d.warnings?.length" class="card p-3 text-[12px] xl:col-span-2">
          <p v-for="w in d.warnings" :key="w" class="text-warn">⚠ {{ warning(w) }}</p>
        </div>
      </div>
    </div>

    <div v-if="tab === 'levels'" class="page-fill table-box" role="tabpanel">
      <div class="flex items-center gap-3 border-b border-line px-3 py-2 text-[12px]">
        <label class="flex cursor-pointer items-center gap-2"
          ><input v-model="advanced" type="checkbox" />{{ t('Show advanced metrics') }}</label
        >
        <span class="ml-auto text-fg-muted">{{ t('Times in ms. Warm-up requests excluded.') }}</span>
      </div>
      <table class="grid-t w-full">
        <thead>
          <tr>
            <th>{{ lvlHead }}</th>
            <th>{{ t('Scenario') }}</th>
            <th class="num">{{ t('Requests') }}</th>
            <th class="num">{{ t('Errors') }}</th>
            <th class="num">req/s</th>
            <template v-if="isRate">
              <th class="num" :title="t('Requests not sent: every agent was busy at the cap, or the generator fell behind.')">
                {{ t('Dropped') }}
              </th>
              <th class="num" :title="t('Most agents sending at once during the level.')">{{ t('Peak agents') }}</th>
            </template>
            <template v-if="advanced"
              ><th class="num">{{ t('min (ms)') }}</th>
              <th class="num">{{ t('mean (ms)') }}</th></template
            >
            <th class="num" :title="t(tips.p50)">p50 (ms)</th>
            <th v-if="advanced" class="num" :title="t(tips.p90)">p90 (ms)</th>
            <th class="num" :title="t(tips.p95)">p95 (ms)</th>
            <th class="num" :title="t(tips.p99)">p99 (ms)</th>
            <th v-if="advanced || d.config.mode === 'latency'" class="num" :title="t(tips.jitter)">jitter (ms)</th>
            <template v-if="advanced">
              <th class="num">{{ t('max (ms)') }}</th>
              <th class="num">{{ t('std dev (ms)') }}</th>
              <th class="num" :title="t(tips.cv)">CV</th>
              <th class="num" :title="t(tips.ttfb)">TTFB p95 (ms)</th>
              <th class="num" :title="t(tips.net)">DNS / TCP / TLS (ms)</th>
            </template>
          </tr>
        </thead>
        <tbody>
          <tr v-for="l in d.levels" :key="l.level + l.scenario" :class="{ 'font-semibold': !l.scenario && multi }">
            <td>{{ l.agents }}</td>
            <td>{{ l.scenario || (multi ? t('all') : d.config.scenarios[0]?.name) }}</td>
            <td class="num">{{ num(l.stats.requests) }}</td>
            <td class="num">{{ pct(l.stats.error_rate) }}</td>
            <td class="num">{{ num(l.stats.rps, 1) }}</td>
            <template v-if="isRate">
              <td class="num" :class="{ 'text-err': l.stats.dropped > 0 }">{{ l.scenario ? '' : num(l.stats.dropped || 0) }}</td>
              <td class="num">{{ l.scenario ? '' : l.stats.peak_agents || '' }}</td>
            </template>
            <template v-if="advanced"
              ><td class="num">{{ ms(l.stats.min) }}</td>
              <td class="num">{{ ms(l.stats.mean) }}</td></template
            >
            <td class="num">{{ ms(l.stats.p50) }}</td>
            <td v-if="advanced" class="num">{{ ms(l.stats.p90) }}</td>
            <td class="num">{{ ms(l.stats.p95) }}</td>
            <td class="num">{{ ms(l.stats.p99) }}</td>
            <td v-if="advanced || d.config.mode === 'latency'" class="num">{{ ms(l.stats.jitter) }}</td>
            <template v-if="advanced">
              <td class="num">{{ ms(l.stats.max) }}</td>
              <td class="num">{{ ms(l.stats.stddev) }}</td>
              <td class="num">{{ num(l.stats.cv, 2) }}</td>
              <td class="num">{{ ms(l.stats.ttfb_p95) }}</td>
              <td class="num">{{ ms(l.stats.dns_mean) }} / {{ ms(l.stats.connect_mean) }} / {{ ms(l.stats.tls_mean) }}</td>
            </template>
          </tr>
          <tr v-if="!d.levels?.length">
            <td colspan="20" class="cell-empty">{{ live ? t('The levels appear as each one ends.') : t('No level finished.') }}</td>
          </tr>
        </tbody>
      </table>
    </div>

    <div v-if="tab === 'errors'" class="page-fill" role="tabpanel">
      <div class="grid grid-cols-1 gap-3 xl:grid-cols-2">
        <div v-for="l in totals" :key="l.level" class="card">
          <div class="card-h">{{ lvlLabel(l.agents) }}</div>
          <div class="space-y-2 p-3 text-[12px]">
            <div>
              <b>{{ t('Status codes') }}:</b>
              <span v-for="[k, v] in kv(l.stats.statuses)" :key="k" class="tag soft mr-1">{{ k }}: {{ num(v) }}</span>
            </div>
            <div v-if="Object.keys(l.stats.errors_by || {}).length">
              <b>{{ t('Errors by class') }}:</b>
              <span v-for="[k, v] in kv(l.stats.errors_by)" :key="k" class="tag err mr-1">{{ errClass(k) }}: {{ num(v) }}</span>
            </div>
            <table v-if="l.stats.top_errors?.length" class="grid-t w-full">
              <thead>
                <tr>
                  <th>{{ t('Kind') }}</th>
                  <th>{{ t('Detail') }}</th>
                  <th class="num">{{ t('Times') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(e, i) in l.stats.top_errors" :key="i">
                  <td class="whitespace-nowrap">{{ errClass(e.class) }}</td>
                  <td class="wrap">{{ errDetail(e.detail) }}</td>
                  <td class="num">{{ num(e.count) }}</td>
                </tr>
              </tbody>
            </table>
            <p v-if="!Object.keys(l.stats.errors_by || {}).length" class="text-ok">✓ {{ t('No errors in this level.') }}</p>
          </div>
        </div>
        <div v-if="outcomes.length" class="card xl:col-span-2">
          <div class="card-h">{{ t('Business outcomes (response fields)') }}</div>
          <table class="grid-t w-full">
            <thead>
              <tr>
                <th>{{ lvlHead }}</th>
                <th>{{ t('Scenario') }}</th>
                <th>{{ t('Field') }}</th>
                <th>{{ t('Values') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(o, i) in outcomes" :key="i">
                <td>{{ o.agents }}</td>
                <td>{{ o.scenario || '—' }}</td>
                <td class="code">{{ o.field }}</td>
                <td>
                  <span v-for="[k, v] in kv(o.vals)" :key="k" class="tag mr-1" :class="outcomeClass(k)">{{ yesNo(k) }}: {{ num(v) }}</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <EmptyState
          v-if="!totals.length && !outcomes.length"
          class="xl:col-span-2"
          :icon="SearchX"
          :text="live ? t('The errors appear as each level ends.') : t('No data.')"
        />
      </div>
    </div>

    <div v-if="tab === 'logs'" class="page-fill" role="tabpanel">
      <div class="space-y-3">
        <EmptyState v-if="!d.run.log_connection" :icon="ScrollText" :text="t('This run has no log connection.')" />
        <template v-else-if="!logs || !logs.total">
          <EmptyState
            :icon="SearchX"
            :text="
              live
                ? t('The logs are fetched when the run ends.')
                : logs
                  ? t('No server log found in this period.')
                  : t('No logs fetched yet.')
            "
          >
            <p v-if="d.logs_meta?.detail && d.logs_meta.status !== 'ok'" class="text-[12px]">
              {{ d.logs_meta.connection }}: <span class="tag err">{{ t(d.logs_meta.status) }}</span> {{ d.logs_meta.detail }}
            </p>
            <p v-if="logs?.note" class="text-[12px]">{{ logNote(logs.note) }}</p>
            <button v-if="!live && can('operate')" class="btn" :disabled="fetching" @click="fetchLogs">
              <ScrollText :size="14" />{{ fetching ? t('Please wait…') : t('Fetch logs') }}
            </button>
          </EmptyState>
        </template>
        <template v-else>
          <div class="grid grid-cols-2 gap-3 md:grid-cols-6">
            <div class="kpi">
              <div class="k">{{ t('Log documents') }}</div>
              <div class="v">{{ num(logs.total) }}</div>
            </div>
            <div class="kpi" :title="t('Measured requests plus the warm-up ones: everything the server received from the test.')">
              <div class="k">{{ t('Requests sent') }}</div>
              <div class="v">{{ num(d.run.requests + (d.warmup || 0)) }}</div>
            </div>
            <div v-if="logs.server" class="kpi">
              <div class="k">{{ t('Server') }} p50</div>
              <div class="v">{{ num(logs.server.p50 / 1000, 1) }} s</div>
            </div>
            <div v-if="logs.server" class="kpi">
              <div class="k">{{ t('Server') }} p95</div>
              <div class="v">{{ num(logs.server.p95 / 1000, 1) }} s</div>
            </div>
            <div v-if="logs.matched" class="kpi">
              <div class="k">{{ t('Correlated requests') }}</div>
              <div class="v">{{ num(logs.matched.found) }} / {{ num(logs.matched.requests) }}</div>
            </div>
            <div v-if="logs.matched" class="kpi">
              <div class="k">{{ t('Overhead (client − server)') }}</div>
              <div class="v">{{ num(logs.matched.overhead_mean / 1000, 2) }} s</div>
            </div>
          </div>
          <div class="chart-box">
            <h3>
              {{ t('Server logs during the run') }}
              <a :href="logs.discover_url" target="_blank" rel="noopener" class="ml-2 text-[12px] font-normal text-link"
                >{{ t('open in the console') }} ↗</a
              >
            </h3>
            <div class="h-60"><Bar :data="logData" :options="logOpts" /></div>
            <p class="mt-1 text-[11px] text-fg-muted">
              {{ t('Index') }}: <span class="code">{{ logs.index }}</span> · {{ t('Filter') }}: <span class="code">{{ logs.query }}</span>
              <span v-if="logs.note">· {{ logNote(logs.note) }}</span>
            </p>
          </div>
          <div v-if="logs.matched" class="card">
            <div class="card-h">{{ t('Client vs server (same request, joined by id)') }}</div>
            <table class="grid-t w-full">
              <thead>
                <tr>
                  <th class="num">{{ t('client') }} p50</th>
                  <th class="num">{{ t('client') }} p95</th>
                  <th class="num">{{ t('server') }} p50</th>
                  <th class="num">{{ t('server') }} p95</th>
                  <th class="num">{{ t('overhead') }} p95</th>
                </tr>
              </thead>
              <tbody>
                <tr>
                  <td class="num">{{ num(logs.matched.client_p50 / 1000, 2) }} s</td>
                  <td class="num">{{ num(logs.matched.client_p95 / 1000, 2) }} s</td>
                  <td class="num">{{ num(logs.matched.server_p50 / 1000, 2) }} s</td>
                  <td class="num">{{ num(logs.matched.server_p95 / 1000, 2) }} s</td>
                  <td class="num">{{ num(logs.matched.overhead_p95 / 1000, 2) }} s</td>
                </tr>
              </tbody>
            </table>
          </div>
          <div class="grid grid-cols-1 gap-3 xl:grid-cols-2">
            <div class="card">
              <div class="card-h">{{ t('Top errors') }}</div>
              <table class="grid-t w-full">
                <tbody>
                  <tr v-for="(m, i) in logs.top_errors" :key="i">
                    <td class="wrap">{{ m.message }}</td>
                    <td class="num">{{ num(m.count) }}</td>
                  </tr>
                  <tr v-if="!logs.top_errors?.length">
                    <td class="cell-empty">{{ t('No errors in the logs.') }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
            <div class="card">
              <div class="card-h">{{ t('Log levels') }}</div>
              <div class="p-3">
                <span v-for="[k, v] in kv(logs.levels)" :key="k" class="tag soft mr-1">{{ k }}: {{ num(v) }}</span
                ><span v-if="!Object.keys(logs.levels || {}).length" class="text-fg-muted">—</span>
              </div>
            </div>
          </div>
          <div v-if="logs.entries?.length" class="card">
            <div class="card-h">{{ t('Entries') }} ({{ logs.entries.length }})</div>
            <div class="max-h-96 overflow-auto">
              <table class="grid-t w-full">
                <thead>
                  <tr>
                    <th>{{ t('Time') }}</th>
                    <th>{{ t('Level') }}</th>
                    <th>{{ t('Service') }}</th>
                    <th class="num">s</th>
                    <th>id</th>
                    <th>{{ t('Message') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="(e, i) in logs.entries" :key="i">
                    <td class="col-date">{{ dt(e.time) }}</td>
                    <td>{{ e.level || '—' }}</td>
                    <td class="col-trunc">{{ e.service || '—' }}</td>
                    <td class="num">{{ e.duration_ms != null ? num(e.duration_ms / 1000, 1) : '—' }}</td>
                    <td class="code">{{ e.id || '—' }}</td>
                    <td class="wrap">{{ e.message }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </template>
      </div>
    </div>

    <div v-if="tab === 'config'" class="page-fill" role="tabpanel">
      <div class="grid grid-cols-1 gap-3 xl:grid-cols-2">
        <div class="card">
          <div class="card-h">{{ t('Run') }}</div>
          <table class="grid-t props w-full">
            <tbody>
              <tr>
                <td>{{ t('Created') }}</td>
                <td>{{ dt(d.run.created_at) }}</td>
              </tr>
              <tr>
                <td>{{ t('Started') }}</td>
                <td>{{ dt(d.run.started_at) }}</td>
              </tr>
              <tr>
                <td>{{ t('Ended') }}</td>
                <td>{{ dt(d.run.ended_at) }}</td>
              </tr>
              <tr>
                <td>{{ t('Started by') }}</td>
                <td>{{ d.run.started_by }} ({{ { cli: t('command line'), api: 'API', web: 'web' }[d.run.origin] || d.run.origin }})</td>
              </tr>
              <tr>
                <td>{{ t('Ramp-up') }}</td>
                <td>{{ dur(d.config.ramp_up) }}</td>
              </tr>
              <tr v-if="!isRate">
                <td>{{ t('Think time') }}</td>
                <td>{{ dur(d.config.think) }}</td>
              </tr>
              <tr v-if="isRate">
                <td>{{ t('Maximum agents') }}</td>
                <td>{{ d.config.max_agents || '—' }}</td>
              </tr>
              <tr v-if="d.config.mode === 'latency'">
                <td>{{ t('Interval') }}</td>
                <td>{{ dur(d.config.interval) }}</td>
              </tr>
              <tr>
                <td>{{ t('Reuse connections (keep-alive)') }}</td>
                <td>{{ d.config.keep_alive ? t('yes') : t('no') }}</td>
              </tr>
              <tr>
                <td>{{ t('Log connection') }}</td>
                <td>
                  {{ d.config.log_connection || '—' }} <span v-if="d.config.log_query" class="code">{{ d.config.log_query }}</span>
                </td>
              </tr>
              <tr>
                <td>{{ t('Notes') }}</td>
                <td class="wrap">{{ d.run.notes || '—' }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-for="s in d.config.scenarios" :key="s.name" class="card">
          <div class="card-h">
            {{ s.name }} <span v-if="multi" class="tag soft">{{ t('weight') }} {{ s.weight }}</span>
          </div>
          <table class="grid-t props w-full">
            <tbody>
              <tr>
                <td>URL</td>
                <td class="code wrap">{{ s.method }} {{ s.url }}</td>
              </tr>
              <tr>
                <td>{{ t('Authentication') }}</td>
                <td>{{ t(authNames[s.auth_type] || s.auth_type) }}</td>
              </tr>
              <tr>
                <td>{{ t('Headers') }}</td>
                <td class="code wrap">
                  <div v-for="h in s.headers" :key="h.name">{{ h.name }}: {{ h.value }}</div>
                  <span v-if="!s.headers?.length" class="font-sans">—</span>
                </td>
              </tr>
              <tr>
                <td>{{ t('Request body') }}</td>
                <td>{{ bodies(s.variants) }}</td>
              </tr>
              <tr>
                <td>{{ t('Expected status') }}</td>
                <td>{{ s.expect || '2xx' }}</td>
              </tr>
              <tr>
                <td>{{ t('Assertions') }}</td>
                <td class="wrap">
                  <div v-for="(a, i) in s.assertions" :key="i">
                    <span class="code">{{ a.path }}</span> {{ t(a.op) }} <b>{{ jsonVal(a.value) }}</b>
                  </div>
                  <span v-if="!s.assertions?.length">—</span>
                </td>
              </tr>
              <tr>
                <td>{{ t('Timeout') }}</td>
                <td>{{ secs(s.timeout_ms / 1000) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.export-menu {
  position: relative;
}
.export-menu > summary {
  list-style: none;
}
.export-menu > summary::-webkit-details-marker {
  display: none;
}
.export-menu > summary .chev {
  transition: transform 0.15s;
}
.export-menu[open] > summary .chev {
  transform: rotate(180deg);
}
.export-menu > div {
  position: absolute;
  right: 0;
  z-index: 40;
  margin-top: 4px;
  min-width: 190px;
  padding: 4px 0;
  background: var(--color-surface);
  border: 1px solid var(--color-pop-line, var(--color-line));
  border-radius: var(--r-card, 5px);
  box-shadow: var(--shadow-pop);
}
.export-menu .grp {
  padding: 6px 12px 2px;
  font-size: 10px;
  letter-spacing: 0.05em;
  text-transform: uppercase;
  color: var(--color-fg-muted);
}
.export-menu .grp:not(:first-child) {
  margin-top: 4px;
  border-top: 1px solid var(--color-line);
  padding-top: 8px;
}
.export-menu button {
  display: block;
  width: 100%;
  padding: 5px 12px;
  text-align: left;
  font-size: 13px;
  white-space: nowrap;
  cursor: pointer;
  color: var(--color-fg);
}
.export-menu button:hover,
.export-menu button:focus-visible {
  background: var(--color-row-hover);
  outline: none;
}
.slo-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 1px 8px;
  border-radius: 10px;
  font-size: 11px;
  border: 1px solid var(--color-line);
}
.slo-chip.ok {
  color: var(--color-ok);
  background: var(--color-ok-soft);
}
.slo-chip.err {
  color: var(--color-on-err-soft);
  background: var(--color-err-soft);
  font-weight: 600;
}
</style>
