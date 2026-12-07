<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { Bar } from 'vue-chartjs'
import { FlaskConical, Globe, Square } from 'lucide-vue-next'
import { api, stream } from '../api'
import { t } from '../i18n'
import { dt, num } from '../format'
import { toast } from '../toasts'
import { colors } from '../charts'

const route = useRoute()
const scenarios = ref([])
const f = ref({
  source: route.query.prepared ? 'prepared' : 'scenario',
  scenario: route.query.scenario || '',
  count: 1,
  method: 'GET',
  url: '',
  body: '',
})
const res = ref(null)
const busy = ref(false)
const sel = ref(0)
// a request prepared in the API client (secrets stay on the server and show masked)
const prepared = ref(null)
onMounted(async () => {
  scenarios.value = await api.get('/scenarios')
  if (route.query.prepared) {
    try {
      prepared.value = await api.get('/client/prepared/' + route.query.prepared)
    } catch (e) {
      toast.error(e)
      f.value.source = 'scenario'
    }
  }
})
// where the request goes, shown next to Send
const target = computed(() => {
  const u =
    f.value.source === 'prepared'
      ? prepared.value?.view.url
      : f.value.source === 'scenario'
        ? scenarios.value.find((s) => s.name === f.value.scenario)?.url
        : f.value.url
  try {
    return u ? new URL(u).host : ''
  } catch {
    return ''
  }
})
const canSend = computed(
  () =>
    !busy.value &&
    (f.value.source === 'prepared'
      ? !!prepared.value
      : f.value.source === 'scenario'
        ? !!f.value.scenario
        : /^https?:\/\/./.test(f.value.url)),
)

// live progress: each answer shows as soon as it arrives; Cancel closes the request and the server stops the probe
const total = ref(0)
const started = ref(0)
const now = ref(Date.now())
const picked = ref(false) // the user chose a request: stop following the newest one
let ctrl = null
let tick = null
const elapsed = computed(() => {
  const s = Math.max(0, Math.round((now.value - started.value) / 1000))
  return Math.floor(s / 60) + ':' + String(s % 60).padStart(2, '0')
})
const done = computed(() => results.value.length)
// the title follows the repetitions asked for (1 to 50)
const reqCount = computed(() => Math.min(50, Math.max(1, Math.floor(f.value.count) || 1)))
async function run() {
  const body =
    f.value.source === 'prepared'
      ? { prepared: route.query.prepared, count: f.value.count }
      : f.value.source === 'scenario'
        ? { scenario: f.value.scenario, count: f.value.count }
        : { url: f.value.url, method: f.value.method, body: f.value.body, count: f.value.count }
  busy.value = true
  picked.value = false
  total.value = Math.min(50, Math.max(1, f.value.count || 1))
  started.value = now.value = Date.now()
  tick = setInterval(() => (now.value = Date.now()), 1000)
  ctrl = new AbortController()
  res.value = { results: [], count: total.value }
  sel.value = 0
  try {
    await stream(
      '/probe?stream=1',
      body,
      (ev) => {
        if (ev.type === 'start') total.value = ev.count
        else if (ev.type === 'result') {
          res.value.results.push(ev.result)
          if (!picked.value) sel.value = res.value.results.length - 1
        } else if (ev.type === 'done') res.value = ev.result
        else if (ev.type === 'error') toast.error(ev.detail)
      },
      ctrl.signal,
    )
  } catch (e) {
    if (e?.name === 'AbortError') {
      res.value.cancelled = true
      toast.warn(t('Cancelled after {done} of {total} requests.', { done: done.value, total: total.value }))
    } else toast.error(e)
  } finally {
    busy.value = false
    clearInterval(tick)
    ctrl = null
    if (res.value && !res.value.results.length && !res.value.cancelled) res.value = null
  }
}
function cancel() {
  ctrl?.abort()
}
function pick(i) {
  picked.value = true
  sel.value = i
}
onUnmounted(() => {
  ctrl?.abort()
  clearInterval(tick)
})
const phases = ['dns_ms', 'connect_ms', 'tls_ms', 'ttfb_ms', 'transfer_ms']
const phaseNames = {
  dns_ms: 'DNS',
  connect_ms: t('Connection (TCP)'),
  tls_ms: 'TLS (HTTPS)',
  ttfb_ms: t('Server (TTFB)'),
  transfer_ms: 'Download',
}
const phaseHints = {
  dns_ms: t('Name lookup: turning the host into an IP address'),
  connect_ms: t('TCP connection to the server'),
  tls_ms: t('TLS handshake (HTTPS encryption)'),
  ttfb_ms: t('Waiting for the first byte: the server processing the request'),
  transfer_ms: t('Download of the answer'),
}
const phaseColor = (p) =>
  ({ dns_ms: colors.gray, connect_ms: colors.amber, tls_ms: colors.violet, ttfb_ms: colors.teal, transfer_ms: colors.navy })[p]
const results = computed(() => res.value?.results || [])
const stats = computed(() =>
  Object.fromEntries(
    phases.map((p) => {
      const v = results.value.map((r) => r[p] || 0)
      return [p, v.length ? { min: Math.min(...v), max: Math.max(...v), mean: v.reduce((a, x) => a + x, 0) / v.length } : {}]
    }),
  ),
)
const stat = (p) => stats.value[p] || {}
// share of each phase in the mean request: where the time goes
const meanTotal = computed(() => phases.reduce((a, p) => a + (stat(p).mean || 0), 0))
const share = (p) => (meanTotal.value > 0 ? ((stat(p).mean || 0) / meanTotal.value) * 100 : 0)
const pct = (v) => (v > 0 && v < 0.1 ? '<' + num(0.1, 1) : num(v, v < 10 ? 1 : 0)) + '%'
// seconds once a request takes 2 s or more: 23,4 s reads better than 23.456 ms
const unit = computed(() => (Math.max(0, ...results.value.map((r) => r.total_ms || 0)) >= 2000 ? 's' : 'ms'))
const conv = (ms) => (unit.value === 's' ? ms / 1000 : ms)
const fmt = (ms) => num(conv(ms), unit.value === 's' ? 2 : 1)
// one plain sentence: where the time went, and what that means
const insight = computed(() => {
  if (!meanTotal.value) return ''
  const top = phases.reduce((a, p) => (share(p) > share(a) ? p : a), phases[0])
  const net = share('dns_ms') + share('connect_ms') + share('tls_ms')
  const lead = t('{share} of the time is {phase}.', { share: pct(share(top)), phase: phaseNames[top] })
  if (top === 'ttfb_ms' && share(top) >= 80) return lead + ' ' + t('The bottleneck is the server processing the request, not the network.')
  if (net >= 30)
    return (
      lead +
      ' ' +
      t('The network (DNS, connection, TLS) weighs a lot: check the distance to the server and whether connections are reused.')
    )
  if (top === 'transfer_ms') return lead + ' ' + t('The answer is large or the link is slow: the download dominates.')
  return lead
})
const meanReq = computed(() => (results.value.length ? results.value.reduce((a, r) => a + (r.total_ms || 0), 0) / results.value.length : 0))
const rowLabel = (r, i) => `#${i + 1}${r.cold ? ' ❄' : ''}`
const chartHeight = computed(() => Math.max(110, results.value.length * 30 + 44) + 'px')
const chart = computed(() => ({
  labels: results.value.map(rowLabel),
  datasets: phases.map((p) => ({
    label: phaseNames[p],
    data: results.value.map((r) => conv(r[p] || 0)),
    backgroundColor: phaseColor(p),
    borderRadius: 2,
    borderSkipped: false,
    barPercentage: 0.72,
    categoryPercentage: 0.9,
    maxBarThickness: 22,
  })),
}))
const chartOpts = computed(() => ({
  indexAxis: 'y',
  responsive: true,
  maintainAspectRatio: false,
  interaction: { mode: 'index', axis: 'y', intersect: false },
  layout: { padding: { right: 64, top: 4 } },
  onClick: (_e, els) => {
    if (els.length) pick(els[0].index)
  },
  onHover: (e, els) => {
    if (e.native?.target) e.native.target.style.cursor = els.length ? 'pointer' : 'default'
  },
  plugins: {
    legend: { display: false },
    tooltip: {
      filter: (c) => c.raw > 0,
      callbacks: {
        title: (items) => {
          const r = results.value[items[0].dataIndex]
          return `${t('Request')} #${items[0].dataIndex + 1} · ${r.status || r.error_class || ''}${r.cold ? ' · ' + t('new connection') : ''}`
        },
        label: (c) => {
          const r = results.value[c.dataIndex]
          const ms = r[phases[c.datasetIndex]] || 0
          return ` ${c.dataset.label}: ${fmt(ms)} ${unit.value} (${pct(r.total_ms ? (ms / r.total_ms) * 100 : 0)})`
        },
        footer: (items) => `${t('Total')}: ${fmt(results.value[items[0].dataIndex].total_ms)} ${unit.value}`,
      },
    },
  },
  scales: {
    x: {
      stacked: true,
      beginAtZero: true,
      title: { display: true, text: unit.value },
      ticks: { maxTicksLimit: 8, callback: (v) => num(v, unit.value === 's' ? 1 : 0) },
    },
    y: {
      stacked: true,
      grid: { display: false },
      ticks: {
        color: (c) => (results.value[c.index]?.error ? colors.red : undefined),
        font: (c) => ({ weight: c.index === sel.value ? '700' : '400' }),
      },
    },
  },
}))
// the selected request gets a band behind its bar; every bar ends with its total
const probePlugins = [
  {
    id: 'probeBand',
    beforeDatasetsDraw(ch) {
      const y = ch.scales.y
      if (!y || results.value.length < 2 || sel.value >= results.value.length) return
      const step = y.getPixelForTick(1) - y.getPixelForTick(0) || 28
      const mid = y.getPixelForTick(sel.value)
      const { ctx, chartArea } = ch
      ctx.save()
      ctx.fillStyle = colors.teal + '1f'
      ctx.fillRect(chartArea.left - 4, mid - step / 2, chartArea.right - chartArea.left + 8, step)
      ctx.restore()
    },
  },
  {
    id: 'probeMean',
    afterDatasetsDraw(ch) {
      if (results.value.length < 2) return
      const x = ch.scales.x.getPixelForValue(conv(meanReq.value))
      const { ctx, chartArea } = ch
      ctx.save()
      ctx.strokeStyle = colors.red
      ctx.setLineDash([5, 4])
      ctx.lineWidth = 1.5
      ctx.beginPath()
      ctx.moveTo(x, chartArea.top)
      ctx.lineTo(x, chartArea.bottom)
      ctx.stroke()
      ctx.restore()
    },
  },
  {
    id: 'probeTotals',
    afterDatasetsDraw(ch) {
      const { ctx } = ch
      const last = ch.getDatasetMeta(ch.data.datasets.length - 1)
      ctx.save()
      ctx.font = `600 11px ${ch.options.font?.family || 'sans-serif'}`
      ctx.textBaseline = 'middle'
      ctx.fillStyle = getComputedStyle(ch.canvas).color || '#1d3c55'
      results.value.forEach((r, i) => {
        const bar = last.data[i]
        if (!bar) return
        const x = Math.max(...ch.data.datasets.map((_, d) => ch.getDatasetMeta(d).data[i]?.x ?? 0))
        ctx.fillText(`${fmt(r.total_ms)} ${unit.value}`, x + 6, bar.y)
      })
      ctx.restore()
    },
  },
]
// the TLS connection of the selected response, as label/value rows; the certificate's days left warn when short
const tlsRows = computed(() => {
  const x = cur.value?.tls
  if (!x) return []
  const days = Math.floor((new Date(x.not_after) - Date.now()) / 86400000)
  return [
    [t('Version'), x.version],
    [t('Cipher suite'), x.cipher],
    [t('Key exchange'), x.key_exchange],
    [t('Negotiated protocol (ALPN)'), x.alpn],
    [t('Server name (SNI)'), x.server_name],
    [t('Session resumed'), x.resumed ? t('yes') : t('no')],
    [t('Certificate issued to'), x.subject],
    [t('Issued by'), x.issuer],
    [t('Valid from'), dt(x.not_before)],
    [t('Valid until'), dt(x.not_after) + ' (' + (days < 0 ? t('expired') : t('{n} days left', { n: days })) + ')', days < 30],
    [t('Certificate public key'), x.public_key],
    [t('Certificate signature'), x.signature],
    [t('Alternative names'), (x.dns_names || []).join(', ')],
    [t('Certificates in the chain'), String(x.chain)],
  ].filter((r) => r[1])
})
const cur = computed(() => res.value?.results[sel.value])
const pretty = (b) => {
  try {
    return JSON.stringify(JSON.parse(b), null, 2)
  } catch {
    return b
  }
}
</script>

<template>
  <div class="page">
    <div class="page-head">
      <h1>{{ reqCount === 1 ? t('Quick test (1 request)') : t('Quick test ({n} requests)', { n: reqCount }) }}</h1>
    </div>
    <form class="card flex flex-wrap items-end gap-3 p-3" @submit.prevent="run">
      <p class="w-full text-[12px] text-fg-muted">
        {{
          t(
            'Sends one request (or a few in a row) and shows where the time went: DNS, connection, TLS, waiting for the first byte and transfer.',
          )
        }}
      </p>
      <div>
        <label class="lbl" for="pr-src">{{ t('Source') }}</label>
        <select id="pr-src" v-model="f.source" class="inp w-40!" :disabled="busy">
          <option value="scenario">{{ t('Scenario') }}</option>
          <option value="url">URL</option>
          <option v-if="prepared" value="prepared">{{ t('API client request') }}</option>
        </select>
      </div>
      <div v-if="f.source === 'prepared' && prepared" class="w-full">
        <pre class="code bg-surface-2 p-2 whitespace-pre-wrap break-all">{{
          [prepared.view.method + ' ' + prepared.view.url, ...prepared.view.headers.map((h) => h.name + ': ' + h.value)].join('\n')
        }}</pre>
        <p class="hint">{{ t('Prepared in the API client: secret values stay on the server. Open it again after 60 seconds.') }}</p>
      </div>
      <div v-if="f.source === 'scenario'" class="w-80">
        <label class="lbl" for="pr-sc">{{ t('Scenario') }}</label>
        <select id="pr-sc" v-model="f.scenario" class="inp" :disabled="busy">
          <option value="" disabled>{{ t('Select a scenario…') }}</option>
          <option v-for="s in scenarios" :key="s.id" :value="s.name">{{ s.name }}</option>
        </select>
      </div>
      <template v-else-if="f.source === 'url'">
        <div>
          <label class="lbl">{{ t('Method') }}</label
          ><select v-model="f.method" class="inp w-28!" :disabled="busy">
            <option v-for="x in ['GET', 'POST', 'HEAD']" :key="x">{{ x }}</option>
          </select>
        </div>
        <div class="min-w-96 flex-1">
          <label class="lbl">URL</label><input v-model="f.url" class="inp code" placeholder="https://" :disabled="busy" />
        </div>
      </template>
      <div>
        <label class="lbl" for="pr-n">{{ t('Repetitions') }}</label
        ><input id="pr-n" v-model.number="f.count" type="number" min="1" max="50" class="inp w-24!" :disabled="busy" />
      </div>
      <button v-if="!busy" class="btn" :disabled="!canSend"><FlaskConical :size="14" />{{ t('Send') }}</button>
      <button v-else type="button" class="btn-danger" @click="cancel"><Square :size="12" />{{ t('Cancel') }}</button>
      <div v-if="busy" class="pr-progress" role="status" aria-live="polite">
        <div class="pr-progress-t">
          <b>{{ t('{done} of {total}', { done, total }) }}</b>
          <span>· {{ elapsed }}</span>
          <span v-if="done < total" class="text-fg-muted">· {{ t('request {n} on its way…', { n: done + 1 }) }}</span>
        </div>
        <div class="pr-progress-bar"><span :style="{ width: (done / total) * 100 + '%' }" /></div>
      </div>
      <span v-if="target && !busy" class="flex h-(--control-h) items-center gap-1 text-[12px] text-fg-muted" :title="t('Destination')"
        ><Globe :size="13" />{{ t('to') }} <b class="text-fg">{{ target }}</b></span
      >
      <div v-if="f.source === 'url' && f.method === 'POST'" class="w-full">
        <label class="lbl">{{ t('Request body') }}</label
        ><textarea v-model="f.body" class="inp code h-24!" :disabled="busy" />
      </div>
    </form>
    <div v-if="res" class="page-fill pr-body">
      <div class="grid shrink-0 grid-cols-2 gap-3 md:grid-cols-5">
        <div v-for="p in phases" :key="p" class="kpi" :title="phaseHints[p]">
          <div class="k flex items-center gap-1.5"><span class="pr-sw" :style="{ background: phaseColor(p) }" />{{ phaseNames[p] }}</div>
          <div class="v">
            {{ num(stat(p).mean, 1) }} <small class="text-xs">ms · {{ t('mean') }}</small>
          </div>
          <div class="flex justify-between text-[11px] text-fg-muted">
            <span>{{ num(stat(p).min, 1) }} – {{ num(stat(p).max, 1) }}</span>
            <b class="text-fg">{{ pct(share(p)) }}</b>
          </div>
        </div>
      </div>
      <div class="chart-box shrink-0">
        <div class="mb-2 flex flex-wrap items-baseline gap-x-3 gap-y-1">
          <h3 class="mb-0!">{{ t('Time of each request by phase') }} ({{ unit }})</h3>
          <span class="text-[11px] text-fg-muted">❄ = {{ t('new connection') }} · {{ t('Click a bar to see that response.') }}</span>
        </div>
        <p v-if="!results.length" class="pr-wait">
          {{ t('Waiting for the first answer…') }} <span>{{ elapsed }}</span>
        </p>
        <p v-if="res.cancelled" class="pr-insight pr-cancelled">
          {{ t('Cancelled after {done} of {total} requests.', { done: results.length, total: res.count || total }) }}
        </p>
        <p v-if="insight" class="pr-insight">{{ insight }}</p>
        <div class="pr-mix" :aria-label="t('Where the time goes (mean)')">
          <span class="pr-mix-l">{{ t('Where the time goes (mean)') }}</span>
          <div class="pr-mix-bar">
            <span
              v-for="p in phases.filter((x) => share(x) > 0)"
              :key="p"
              :style="{ width: share(p) + '%', background: phaseColor(p) }"
              :title="phaseNames[p] + ': ' + pct(share(p))"
            />
          </div>
          <span class="pr-mix-legend">
            <span v-for="p in phases" :key="p" :title="phaseHints[p]"
              ><i :style="{ background: phaseColor(p) }" />{{ phaseNames[p] }} {{ pct(share(p)) }}</span
            >
            <span v-if="results.length > 1"><i class="pr-mean" />{{ t('mean') }} {{ fmt(meanReq) }} {{ unit }}</span>
          </span>
        </div>
        <div class="pr-chart-scroll">
          <div :style="{ height: chartHeight }"><Bar :data="chart" :options="chartOpts" :plugins="probePlugins" /></div>
        </div>
      </div>
      <div class="pr-bottom">
        <div class="table-box pr-pane">
          <table class="grid-t w-full">
            <thead>
              <tr>
                <th>#</th>
                <th>{{ t('Status') }}</th>
                <th class="num">{{ t('Total') }} (ms)</th>
                <th class="num">{{ t('Bytes') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(r, i) in res.results" :key="i" class="cursor-pointer" :class="{ 'bg-selection!': sel === i }" @click="pick(i)">
                <td>{{ i + 1 }}</td>
                <td>
                  <span class="tag" :class="r.error ? 'err' : 'ok'">{{ r.status || r.error_class }}</span>
                </td>
                <td class="num">{{ num(r.total_ms, 1) }}</td>
                <td class="num">{{ num(r.bytes) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-if="cur" class="card pr-pane flex flex-col xl:col-span-2">
          <div class="card-h">
            {{ [t('Response') + ' #' + (sel + 1), cur.proto, cur.tls_version, cur.remote_addr].filter(Boolean).join(' · ') }}
          </div>
          <div class="min-h-0 flex-1 space-y-2 overflow-auto p-3">
            <p v-if="cur.error" class="text-err">{{ cur.error }}</p>
            <div v-if="cur.outcomes" class="flex flex-wrap gap-1">
              <span v-for="(v, k) in cur.outcomes" :key="k" class="tag soft">{{ k }} = {{ v }}</span>
            </div>
            <details v-if="tlsRows.length">
              <summary class="cursor-pointer text-[12px]">{{ t('TLS connection') }} · {{ cur.tls.version }} · {{ cur.tls.cipher }}</summary>
              <dl class="pr-tls">
                <template v-for="r in tlsRows" :key="r[0]">
                  <dt>{{ r[0] }}</dt>
                  <dd :class="{ 'text-err font-semibold': r[2] }">{{ r[1] }}</dd>
                </template>
              </dl>
              <p class="hint">{{ t('The session keys are never shown: they are secret and discarded with the connection.') }}</p>
            </details>
            <details>
              <summary class="cursor-pointer text-[12px]">{{ t('Headers') }}</summary>
              <pre class="code whitespace-pre-wrap">{{
                Object.entries(cur.headers || {})
                  .map(([k, v]) => k + ': ' + v)
                  .join('\n')
              }}</pre>
            </details>
            <pre class="code bg-surface-2 p-2 whitespace-pre-wrap">{{ pretty(cur.body) }}</pre>
            <p v-if="cur.truncated" class="hint">{{ t('Body truncated at 64 KiB') }}</p>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
/* the cards on top keep their height; the table and the response share what is left and scroll inside */
.pr-body {
  display: flex;
  flex-direction: column;
  gap: 12px;
  overflow-y: auto;
  padding-right: 4px;
}
.pr-body > * {
  flex-shrink: 0;
}
.pr-body > .pr-bottom {
  display: grid;
  flex: 1 1 0;
  min-height: 360px;
  grid-template-columns: minmax(0, 1fr);
  grid-template-rows: minmax(0, 1fr) minmax(0, 1fr);
  gap: 12px;
}
@media (min-width: 1280px) {
  .pr-body > .pr-bottom {
    grid-template-columns: repeat(3, minmax(0, 1fr));
    grid-template-rows: minmax(0, 1fr);
    min-height: 180px;
  }
}
.pr-pane {
  min-height: 0;
  max-height: none;
  height: 100%;
  overflow: auto;
}
/* the table box is as tall as the response card: below the rows it shows the card surface, not the page */
.table-box.pr-pane {
  background: var(--color-surface);
  box-shadow: var(--shadow-card);
}
.card.pr-pane {
  overflow: hidden;
}
.pr-chart-scroll {
  max-height: 220px;
  overflow-y: auto;
}
.pr-sw {
  display: inline-block;
  width: 9px;
  height: 9px;
  border-radius: 2px;
  flex: none;
}
.pr-mix {
  display: grid;
  grid-template-columns: auto 1fr;
  align-items: center;
  gap: 4px 10px;
  margin-bottom: 10px;
  font-size: 11px;
}
.pr-mix-l {
  color: var(--color-fg-muted);
  white-space: nowrap;
}
.pr-mix-bar {
  display: flex;
  height: 8px;
  overflow: hidden;
  border-radius: 999px;
  background: var(--color-surface-2);
}
.pr-mix-bar span {
  min-width: 2px;
}
.pr-mix-legend {
  grid-column: 2;
  display: flex;
  flex-wrap: wrap;
  gap: 2px 14px;
  color: var(--color-fg-muted);
}
.pr-mix-legend > span {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  cursor: help;
}
.pr-progress {
  display: flex;
  min-width: 220px;
  height: var(--control-h);
  flex-direction: column;
  justify-content: center;
  gap: 4px;
  font-size: 12px;
}
.pr-progress-t {
  display: flex;
  gap: 4px;
  white-space: nowrap;
}
.pr-progress-bar {
  height: 4px;
  overflow: hidden;
  border-radius: 999px;
  background: var(--color-surface-2);
}
.pr-progress-bar span {
  display: block;
  height: 100%;
  background: var(--color-accent);
  transition: width 0.3s ease;
}
.pr-wait {
  padding: 18px 0;
  text-align: center;
  font-size: 12px;
  color: var(--color-fg-muted);
}
.pr-cancelled {
  border-left-color: var(--color-warn, #e69138) !important;
}
.pr-tls {
  display: grid;
  grid-template-columns: max-content 1fr;
  gap: 3px 14px;
  margin: 6px 0 4px;
  padding: 8px 10px;
  border-radius: 4px;
  background: var(--color-surface-2);
  font-size: 12px;
}
.pr-tls dt {
  color: var(--color-fg-muted);
}
.pr-tls dd {
  font-family: var(--font-mono, ui-monospace, monospace);
  overflow-wrap: anywhere;
}
.pr-insight {
  margin-bottom: 8px;
  padding: 6px 10px;
  border-left: 3px solid var(--color-accent, #2cb7c0);
  border-radius: 4px;
  background: var(--color-surface-2);
  font-size: 12px;
  color: var(--color-fg-strong);
}
.pr-mix-legend i.pr-mean {
  width: 14px;
  height: 0;
  border-radius: 0;
  border-top: 2px dashed var(--color-err, #c0392b);
}
.pr-mix-legend i {
  width: 8px;
  height: 8px;
  border-radius: 2px;
}
</style>
