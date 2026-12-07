<script setup>
// "How long did each answer take, over the test": every request is a dot (green ok, red failed, grey warm-up),
// a smooth line is the typical time (rolling median), the shaded band reaches where 95% of the answers stay
// (rolling p95), the dashed line is the pass limit and thin vertical lines mark where more users came in.
// After the run it draws the stored requests; while it runs (or when none were kept) it uses the per-second rows.
import { computed, ref, watch } from 'vue'
import { Scatter } from 'vue-chartjs'
import { Chart, ScatterController } from 'chart.js'
import { api } from '../api'
import { t, lang } from '../i18n'
import { num } from '../format'
import { colors } from '../charts'

Chart.register(ScatterController)

const props = defineProps({
  runId: { type: Number, required: true },
  live: Boolean,
  seconds: { type: Array, default: () => [] }, // rows of the selected scenario (or totals)
  scenario: { type: String, default: '' },
  bands: { type: Array, default: () => [] }, // [{ s, a }]: second where a level of a users starts
  sloMs: { type: Number, default: 0 }, // p95 limit of the pass criteria, 0 = none
  rate: Boolean, // the levels are requests per second (mode rate)
})

const samples = ref([])
async function load() {
  if (props.live) return
  try {
    samples.value = await api.get(`/runs/${props.runId}/samples?limit=5000`)
  } catch {
    samples.value = []
  }
}
watch(() => [props.runId, props.live], load, { immediate: true })

// the points: [{ x: seconds, y: ms, ok, warm, sc, status }]
const points = computed(() => {
  const s = samples.value.filter((r) => !props.scenario || r.scenario === props.scenario)
  return s.map((r) => ({ x: r.at / 1000, y: r.total / 1000, ok: !r.err, warm: r.warmup, sc: r.scenario, status: r.status, err: r.err }))
})
const fromSamples = computed(() => !props.live && points.value.length > 0)

const q = (arr, p) => {
  if (!arr.length) return null
  const a = [...arr].sort((x, y) => x - y)
  const i = (a.length - 1) * p
  const lo = Math.floor(i),
    hi = Math.ceil(i)
  return a[lo] + (a[hi] - a[lo]) * (i - lo)
}

// typical (median) and 95% lines: a rolling window over the requests, or the per-second rows while live
const lines = computed(() => {
  if (fromSamples.value) {
    const pts = points.value.filter((p) => !p.warm && p.ok)
    if (pts.length < 2) return { mid: [], top: [] }
    // each point of the lines uses the k requests nearest in time (k grows with the test): smooth with few requests,
    // still local with many
    const xs = pts.map((p) => p.x)
    const x0 = Math.min(...xs),
      x1 = Math.max(...xs)
    const k = Math.max(3, Math.min(40, Math.round(pts.length / 5)))
    const steps = Math.min(80, Math.max(12, pts.length * 2))
    const mid = [],
      top = []
    for (let i = 0; i <= steps; i++) {
      const x = x0 + ((x1 - x0) * i) / steps
      const near = [...pts]
        .sort((p1, p2) => Math.abs(p1.x - x) - Math.abs(p2.x - x))
        .slice(0, k)
        .map((p) => p.y)
      mid.push({ x, y: q(near, 0.5) })
      top.push({ x, y: q(near, 0.95) })
    }
    return { mid, top }
  }
  const rows = props.seconds.filter((r) => r.n)
  return { mid: rows.map((r) => ({ x: r.s, y: r.p50 / 1000 })), top: rows.map((r) => ({ x: r.s, y: r.p95 / 1000 })) }
})

// seconds when the largest value passes 10 s: the axis reads "15 s" instead of "15.000 ms"
const maxY = computed(() => Math.max(props.sloMs || 0, ...lines.value.top.map((p) => p.y), ...points.value.map((p) => p.y), 1))
const inS = computed(() => maxY.value >= 10000)
const u = (ms) => (inS.value ? ms / 1000 : ms)
const fmt = (ms) => (ms >= 10000 ? num(ms / 1000, 1) + ' s' : num(ms) + ' ms')

const xMax = computed(() => Math.max(...points.value.map((p) => p.x), ...props.seconds.map((r) => r.s), 1))

const data = computed(() => {
  const ds = [
    {
      type: 'line',
      label: t('Where 95% of the answers stay'),
      data: lines.value.top.map((p) => ({ x: p.x, y: u(p.y) })),
      borderColor: 'transparent',
      backgroundColor: hexA(colors.teal, 0.16),
      fill: '+1',
      pointRadius: 0,
      tension: 0.4,
      order: 3,
    },
    {
      type: 'line',
      label: t('Typical time (median)'),
      data: lines.value.mid.map((p) => ({ x: p.x, y: u(p.y) })),
      borderColor: colors.navy,
      backgroundColor: colors.navy,
      borderWidth: 2.5,
      pointRadius: 0,
      tension: 0.4,
      order: 1,
    },
  ]
  if (fromSamples.value) {
    const pt = (f) => points.value.filter(f).map((p) => ({ x: p.x, y: u(p.y), raw: p }))
    ds.push(
      {
        label: t('Each request (ok)'),
        data: pt((p) => p.ok && !p.warm),
        backgroundColor: hexA(colors.green, 0.55),
        borderColor: colors.green,
        pointRadius: 3.5,
        order: 2,
      },
      {
        label: t('Failed request'),
        data: pt((p) => !p.ok),
        backgroundColor: colors.red,
        borderColor: colors.red,
        pointRadius: 5,
        pointStyle: 'triangle',
        order: 0,
      },
      {
        label: t('Warm-up (not counted)'),
        data: pt((p) => p.warm && p.ok),
        backgroundColor: hexA(colors.gray, 0.35),
        borderColor: hexA(colors.gray, 0.6),
        pointRadius: 3,
        order: 2,
      },
    )
  }
  if (props.sloMs) {
    ds.push({
      type: 'line',
      label: t('Pass limit ({v})', { v: fmt(props.sloMs) }),
      data: [
        { x: 0, y: u(props.sloMs) },
        { x: xMax.value, y: u(props.sloMs) },
      ],
      borderColor: colors.red,
      borderDash: [6, 4],
      borderWidth: 1.5,
      pointRadius: 0,
      order: 4,
    })
  }
  return { datasets: ds.filter((d) => d.data.length) }
})

function hexA(hex, a) {
  const m = /^#?([\da-f]{2})([\da-f]{2})([\da-f]{2})$/i.exec(hex || '')
  return m ? `rgba(${parseInt(m[1], 16)},${parseInt(m[2], 16)},${parseInt(m[3], 16)},${a})` : hex
}

// thin vertical lines where a new level of users starts, with "20 users" on top
const levelLines = {
  id: 'levelLines',
  afterDatasetsDraw(chart, _args, opts) {
    const { ctx, chartArea: a, scales } = chart
    if (!opts?.bands?.length) return
    ctx.save()
    ctx.font = `11px ${Chart.defaults.font.family}`
    ctx.fillStyle = Chart.defaults.color
    ctx.strokeStyle = Chart.defaults.borderColor
    ctx.setLineDash([3, 3])
    for (const b of opts.bands) {
      const x = scales.x.getPixelForValue(b.s)
      if (x < a.left - 1 || x > a.right) continue
      if (b.s > 0) {
        ctx.beginPath()
        ctx.moveTo(x, a.top)
        ctx.lineTo(x, a.bottom)
        ctx.stroke()
      }
      ctx.fillText(opts.label(b.a), x + 4, a.top + 11)
    }
    ctx.restore()
  },
}

const options = computed(
  () => (
    lang.value,
    {
      responsive: true,
      maintainAspectRatio: false,
      animation: false,
      interaction: { mode: 'nearest', intersect: true },
      scales: {
        x: {
          type: 'linear',
          min: 0,
          max: Math.ceil(xMax.value),
          title: { display: true, text: t('seconds since the start') },
          ticks: { maxTicksLimit: 12, callback: (v) => num(v) + ' s' },
          grid: { display: false },
        },
        y: {
          beginAtZero: true,
          title: { display: true, text: inS.value ? t('answer time (s)') : t('answer time (ms)') },
          ticks: { callback: (v) => num(v, inS.value ? 1 : 0) },
        },
      },
      plugins: {
        legend: { position: 'bottom', align: 'start', labels: { usePointStyle: true, boxWidth: 8, boxHeight: 8 } },
        levelLines: { bands: props.bands, label: (a) => (props.rate ? `${a} req/s` : t('{a} users', { a })) },
        tooltip: {
          callbacks: {
            title: () => '',
            label: (c) => {
              const r = c.raw?.raw
              const ms = inS.value ? c.parsed.y * 1000 : c.parsed.y
              if (r) return `${r.sc} · ${fmt(ms)} · ${r.status || r.err} · ${t('at {s} s', { s: num(r.x, 1) })}`
              return `${c.dataset.label}: ${fmt(ms)} · ${t('at {s} s', { s: num(c.parsed.x, 0) })}`
            },
          },
        },
      },
    }
  ),
)
</script>

<template>
  <div>
    <p class="mb-2 text-[12px] text-fg-muted">
      <template v-if="fromSamples">{{
        t('Each dot is one request. The dark line is the typical answer time; the shaded band shows where 95% of the answers stay.')
      }}</template>
      <template v-else>{{
        t(
          'The dark line is the typical answer time each second; the shaded band shows where 95% of the answers stay. The single requests appear when the test ends.',
        )
      }}</template>
      <template v-if="sloMs">{{ ' ' + t('Above the dashed line the test does not pass.') }}</template>
    </p>
    <div class="h-72"><Scatter :data="data" :options="options" :plugins="[levelLines]" /></div>
  </div>
</template>
