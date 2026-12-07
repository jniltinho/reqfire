<script setup>
// Compare runs: the finished runs on the left (pick 2 to 5, the first is the reference), on the right one summary
// card per run, a line chart of the chosen metric by number of users and the table level by level.
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Line } from 'vue-chartjs'
import { BarChart3, Check, FileDown, FileText, Info, Search, Star } from 'lucide-vue-next'
import { api, download } from '../api'
import { t, lang } from '../i18n'
import { num, pct, dt, ago, secs } from '../format'
import { baseOptions, palette } from '../charts'
import { toast } from '../toasts'
import EmptyState from '../components/EmptyState.vue'
import RunTag from '../components/RunTag.vue'

const route = useRoute()
const router = useRouter()
const ids = ref(String(route.query.ids || ''))
const c = ref(null)
const recent = ref([])
const q = ref('')
const loading = ref(false)
const picked = computed(() => ids.value.split(',').filter(Boolean))
const color = (i) => palette[i % palette.length] || '#1d3a5c'

async function load() {
  router.replace({ query: picked.value.length ? { ids: ids.value } : {} })
  if (picked.value.length < 2) {
    c.value = null
    return
  }
  loading.value = true
  try {
    c.value = await api.get('/compare?ids=' + ids.value)
  } catch (e) {
    toast.error(e)
  } finally {
    loading.value = false
  }
}
onMounted(async () => {
  recent.value = (await api.get('/runs?status=done&limit=50')).items
  load()
})
watch(ids, load)

const shown = computed(() => {
  const s = q.value.trim().toLowerCase()
  return s ? recent.value.filter((r) => `#${r.id} ${r.label} ${r.entry_name}`.toLowerCase().includes(s)) : recent.value
})
function toggle(id) {
  const s = picked.value.filter((x) => x !== String(id))
  if (s.length === picked.value.length) {
    if (s.length >= 5) return toast.warn(t('Compare at most 5 runs'))
    s.push(String(id))
  }
  ids.value = s.join(',')
}
function makeRef(id) {
  ids.value = [String(id), ...picked.value.filter((x) => x !== String(id))].join(',')
}
const slot = (id) => picked.value.indexOf(String(id))

// ---- summary cards ----
// a rate comparison has levels in requests per second; a repeated level (spike 20 → 100 → 20) shows its occurrence
const isRate = computed(() => !!c.value?.rate)
const rowLabel = (r) => (r.occurrence ? `${r.agents} (${r.occurrence + 1})` : String(r.agents))
const levelsOf = (i) => (c.value?.rows || []).filter((r) => r.stats[i]).map((r) => r.agents)
const cards = computed(() =>
  (c.value?.runs || []).map((r, i) => {
    const lv = levelsOf(i)
    const ref0 = c.value.runs[0]
    const delta = i && ref0.p95_us ? ((r.p95_us - ref0.p95_us) / ref0.p95_us) * 100 : null
    return { r, i, lv, delta, errRate: r.requests ? r.errors / r.requests : null }
  }),
)

// ---- chart ----
const metrics = [
  { id: 'p50', label: 'Typical (p50)' },
  { id: 'p95', label: 'p95' },
  { id: 'p99', label: 'p99' },
  { id: 'jitter', label: 'Jitter' },
  { id: 'rps', label: 'req/s' },
  { id: 'error_rate', label: 'Errors' },
]
const metric = ref('p95')
const isTime = computed(() => !['rps', 'error_rate'].includes(metric.value))
const val = (s) => (!s ? null : metric.value === 'rps' ? s.rps : metric.value === 'error_rate' ? s.error_rate * 100 : s[metric.value] / 1e6)
const fmtVal = (v) => (v == null ? '—' : isTime.value ? secs(v) : metric.value === 'rps' ? num(v, 2) + ' req/s' : num(v, 2) + '%')
const chartOpts = computed(() => {
  lang.value
  const o = baseOptions(
    isTime.value ? t('seconds') : metric.value === 'rps' ? 'req/s' : '%',
    isRate.value ? t('requests per second (target)') : t('simultaneous users'),
  )
  o.scales.y.ticks = { callback: (v) => (isTime.value ? num(v, 1) : num(v, 1)) }
  o.plugins.legend = { display: false }
  o.plugins.tooltip = { callbacks: { label: (x) => ` ${x.dataset.label}: ${fmtVal(x.parsed.y)}` } }
  return o
})
const chart = computed(() => ({
  labels: (c.value?.rows || []).map(rowLabel),
  datasets: (c.value?.runs || []).map((r, i) => ({
    label: `#${r.id}`,
    data: c.value.rows.map((row) => val(row.stats[i])),
    borderColor: color(i),
    backgroundColor: color(i),
    borderWidth: i ? 2 : 3,
    borderDash: i ? [] : [],
    pointRadius: 4,
    pointHoverRadius: 6,
    spanGaps: true,
    tension: 0.25,
  })),
}))
// levels of users present in every compared run
const common = computed(() => (c.value?.rows || []).filter((r) => r.stats.every(Boolean)).length)

const deltaTxt = (d) => (d == null ? '—' : (d > 0 ? '+' : '') + num(d, 1) + '%')
const deltaCls = (d) => (d == null ? '' : d > 10 ? 'up' : d < -10 ? 'down' : 'same')
const sv = (us) => (us == null ? '—' : secs(us / 1e6))
</script>

<template>
  <div class="page">
    <div class="page-head">
      <h1>{{ t('Compare runs') }}</h1>
      <span class="sub">{{ t('Same levels of agents side by side: did it get faster or slower?') }}</span>
      <div v-if="c" class="acts">
        <button class="btn" @click="download(`/compare?ids=${ids}&format=pdf&lang=${lang}`, 'compare.pdf').catch(toast.error)">
          <FileDown :size="14" />PDF
        </button>
        <button class="btn-ghost" @click="download(`/compare?ids=${ids}&format=csv`, 'compare.csv').catch(toast.error)">
          <FileText :size="14" />CSV
        </button>
      </div>
    </div>

    <div class="page-fill cmp">
      <!-- picker -->
      <section class="card scroll-body min-h-0">
        <div class="card-h flex items-center gap-2">
          {{ t('Finished runs') }}
          <span class="ml-auto text-[11px] font-normal text-fg-muted">{{ t('{n} of 5', { n: picked.length }) }}</span>
        </div>
        <div class="border-b border-line p-2">
          <label class="relative block">
            <Search :size="13" class="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2 text-fg-muted" aria-hidden="true" />
            <input v-model="q" class="inp pl-7!" :placeholder="t('Search label or #')" :aria-label="t('Search label or #')" />
          </label>
          <p class="mt-1.5 text-[11px] text-fg-muted">
            {{ t('Pick 2 to 5. The first one is the reference; click the star to change it.') }}
          </p>
        </div>
        <div class="card-b">
          <ul v-if="shown.length" class="pick">
            <li v-for="r in shown" :key="r.id" :class="{ on: slot(r.id) >= 0 }">
              <button type="button" class="pick-main" :aria-pressed="slot(r.id) >= 0" @click="toggle(r.id)">
                <span class="box" :style="slot(r.id) >= 0 ? { background: color(slot(r.id)), borderColor: color(slot(r.id)) } : {}">
                  <Check v-if="slot(r.id) >= 0" :size="11" aria-hidden="true" />
                </span>
                <span class="min-w-0 flex-1">
                  <span class="block truncate text-[12.5px] font-medium text-fg-strong">#{{ r.id }} · {{ r.label || r.entry_name }}</span>
                  <span class="mt-0.5 flex items-center gap-1.5 text-[11px] text-fg-muted">
                    <RunTag :status="r.status" :verdict="r.verdict" compact />
                    <span :title="dt(r.created_at)">{{ ago(r.created_at) }}</span>
                    <span>· p95 {{ sv(r.p95_us) }}</span>
                  </span>
                </span>
              </button>
              <button
                v-if="slot(r.id) >= 0"
                type="button"
                class="star"
                :class="{ ref: slot(r.id) === 0 }"
                :title="slot(r.id) === 0 ? t('reference') : t('Make it the reference')"
                :aria-label="t('Make it the reference')"
                @click="makeRef(r.id)"
              >
                <Star :size="14" />
              </button>
            </li>
          </ul>
          <EmptyState v-else :icon="BarChart3" :text="t('No finished run yet.')" />
        </div>
      </section>

      <!-- results -->
      <div class="min-h-0 overflow-auto pr-0.5">
        <div v-if="!c" class="card h-full">
          <EmptyState
            :icon="BarChart3"
            :text="picked.length === 1 ? t('Pick one more run to compare.') : t('Pick 2 to 5 runs on the left to compare them.')"
          />
        </div>
        <div v-else class="space-y-3" :class="{ 'opacity-60': loading }">
          <!-- one card per run -->
          <div class="cmp-cards">
            <div v-for="k in cards" :key="k.r.id" class="card cmp-card" :style="{ '--run': color(k.i) }">
              <div class="flex items-center gap-2">
                <RouterLink :to="'/runs/' + k.r.id" class="text-[15px] font-bold text-fg-strong hover:underline">#{{ k.r.id }}</RouterLink>
                <span v-if="!k.i" class="ref-badge"><Star :size="10" />{{ t('reference') }}</span>
                <span class="ml-auto"><RunTag :status="k.r.status" :verdict="k.r.verdict" compact /></span>
              </div>
              <div
                class="mt-1 line-clamp-2 min-h-[2.5em] text-[12.5px] leading-[1.25em] font-medium text-fg"
                :title="k.r.label || k.r.entry_name"
              >
                {{ k.r.label || k.r.entry_name }}
              </div>
              <div class="text-[11px] text-fg-muted">{{ dt(k.r.created_at) }}</div>
              <dl class="cmp-kv">
                <div>
                  <dt>{{ isRate ? t('Rate (req/s)') : t('Users') }}</dt>
                  <dd>{{ k.lv.length > 1 ? `${Math.min(...k.lv)} → ${Math.max(...k.lv)}` : (k.lv[0] ?? '—') }}</dd>
                </div>
                <div>
                  <dt>{{ t('Requests') }}</dt>
                  <dd>{{ num(k.r.requests) }}</dd>
                </div>
                <div>
                  <dt>{{ t('Errors') }}</dt>
                  <dd>{{ k.errRate == null ? '—' : pct(k.errRate) }}</dd>
                </div>
                <div class="col-span-2">
                  <dt>
                    p95 <span v-if="k.i" class="font-normal normal-case">· {{ t('vs reference') }}</span>
                  </dt>
                  <dd>
                    {{ sv(k.r.p95_us) }}<span v-if="k.i" class="delta" :class="deltaCls(k.delta)">{{ deltaTxt(k.delta) }}</span>
                  </dd>
                </div>
                <div>
                  <dt>{{ t('Peak throughput') }}</dt>
                  <dd>{{ num(k.r.rps, 1) }} <small>req/s</small></dd>
                </div>
              </dl>
            </div>
          </div>

          <!-- chart -->
          <section class="card">
            <div class="card-h flex flex-wrap items-center gap-2">
              {{ isRate ? t('By rate (req/s)') : t('By number of users') }}
              <div class="seg ml-auto" role="radiogroup" :aria-label="t('Metric')">
                <button
                  v-for="m in metrics"
                  :key="m.id"
                  type="button"
                  role="radio"
                  :aria-checked="metric === m.id"
                  :class="{ on: metric === m.id }"
                  @click="metric = m.id"
                >
                  {{ t(m.label) }}
                </button>
              </div>
            </div>
            <div class="p-3">
              <div class="mb-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-[12px]">
                <span v-for="(r, i) in c.runs" :key="r.id" class="inline-flex items-center gap-1.5">
                  <span class="h-2.5 w-2.5 rounded-full" :style="{ background: color(i) }" />#{{ r.id }} {{ r.label || r.entry_name
                  }}<b v-if="!i" class="text-[10px] text-fg-muted uppercase">({{ t('reference') }})</b>
                </span>
              </div>
              <div class="h-64"><Line :data="chart" :options="chartOpts" /></div>
              <p v-if="!common" class="mt-2 flex items-center gap-1.5 text-[12px] text-fg-muted">
                <Info :size="13" class="text-warn" aria-hidden="true" />{{
                  t('No level of users in common: the lines show each run alone and the change (Δ) per level cannot be computed.')
                }}
              </p>
            </div>
          </section>

          <!-- table -->
          <section class="card">
            <div class="card-h">{{ t('Level by level') }}</div>
            <div class="overflow-x-auto">
              <table class="grid-t cmp-t w-full">
                <thead>
                  <tr>
                    <th rowspan="2">{{ isRate ? t('Rate (req/s)') : t('Users') }}</th>
                    <th v-for="(r, i) in c.runs" :key="r.id" :colspan="i ? 4 : 3" class="grp" :style="{ '--run': color(i) }">
                      #{{ r.id }} <span v-if="!i" class="text-[10px] font-normal text-fg-muted uppercase">· {{ t('reference') }}</span>
                    </th>
                  </tr>
                  <tr>
                    <template v-for="(r, i) in c.runs" :key="'h' + r.id">
                      <th class="num" :class="{ first: true }">p50</th>
                      <th class="num">p95</th>
                      <th class="num">{{ t('Errors') }}</th>
                      <th v-if="i" class="num" :title="t('Change of p95 against the reference: negative is faster')">Δ p95</th>
                    </template>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="row in c.rows" :key="row.agents + '-' + (row.occurrence || 0)">
                    <td class="font-semibold">{{ rowLabel(row) }}</td>
                    <template v-for="(s, i) in row.stats" :key="i">
                      <td class="num first">{{ s ? sv(s.p50) : '—' }}</td>
                      <td class="num">{{ s ? sv(s.p95) : '—' }}</td>
                      <td class="num">{{ s ? pct(s.error_rate) : '—' }}</td>
                      <td v-if="i" class="num">
                        <span v-if="row.delta_p95[i] != null" class="delta" :class="deltaCls(row.delta_p95[i])">{{
                          deltaTxt(row.delta_p95[i])
                        }}</span
                        ><span v-else class="text-fg-muted">—</span>
                      </td>
                    </template>
                  </tr>
                </tbody>
              </table>
            </div>
            <p class="border-t border-line px-3 py-2 text-[11px] text-fg-muted">
              {{ t('Δ p95: how much the p95 changed against the reference. Red: more than 10% slower; green: more than 10% faster.') }}
            </p>
          </section>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.cmp {
  display: grid;
  grid-template-columns: 320px minmax(0, 1fr);
  gap: 12px;
}
.pick li {
  display: flex;
  align-items: center;
  border-bottom: 1px solid var(--color-line);
}
.pick li.on {
  background: color-mix(in srgb, var(--color-accent) 8%, var(--color-surface));
}
.pick-main {
  display: flex;
  flex: 1;
  min-width: 0;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  text-align: left;
  cursor: pointer;
}
.pick li:hover {
  background: var(--color-row-hover);
}
.pick .box {
  display: inline-flex;
  flex: none;
  width: 16px;
  height: 16px;
  align-items: center;
  justify-content: center;
  border: 1.5px solid var(--color-line-strong, var(--color-line));
  border-radius: 4px;
  color: #fff;
}
.star {
  padding: 6px 10px;
  color: var(--color-fg-muted);
  cursor: pointer;
  opacity: 0.55;
}
.star:hover {
  opacity: 1;
}
.star.ref {
  color: #d9a400;
  opacity: 1;
}
.star.ref svg {
  fill: currentColor;
}
.cmp-cards {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(215px, 1fr));
  gap: 12px;
}
.cmp-card {
  padding: 12px 14px;
  border-top: 3px solid var(--run);
}
.ref-badge {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 1px 6px;
  font-size: 10px;
  font-weight: 600;
  text-transform: uppercase;
  border-radius: 9px;
  color: #8a6a00;
  background: #fff4cc;
}
.cmp-kv {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px 10px;
  margin-top: 10px;
}
.cmp-kv dt {
  font-size: 10.5px;
  font-weight: 600;
  letter-spacing: 0.04em;
  text-transform: uppercase;
  color: var(--color-fg-muted);
}
.cmp-kv dd {
  font-size: 15px;
  font-weight: 600;
  color: var(--color-fg-strong);
  font-variant-numeric: tabular-nums;
}
.cmp-kv small {
  font-size: 11px;
  font-weight: 400;
  color: var(--color-fg-muted);
}
.delta {
  display: inline-block;
  margin-left: 6px;
  padding: 0 6px;
  font-size: 11px;
  font-weight: 600;
  border-radius: 9px;
  background: var(--color-surface-2);
  color: var(--color-fg-muted);
}
.delta.up {
  background: color-mix(in srgb, var(--color-err) 14%, transparent);
  color: var(--color-err);
}
.delta.down {
  background: color-mix(in srgb, var(--color-ok) 14%, transparent);
  color: var(--color-ok);
}
.seg {
  display: inline-flex;
  border: 1px solid var(--color-line);
  border-radius: 6px;
  overflow: hidden;
  font-weight: 500;
}
.seg button {
  padding: 3px 10px;
  font-size: 12px;
  color: var(--color-fg-muted);
  cursor: pointer;
  border-left: 1px solid var(--color-line);
}
.seg button:first-child {
  border-left: 0;
}
.seg button:hover {
  color: var(--color-fg);
  background: var(--color-row-hover);
}
.seg button.on {
  color: var(--color-on-action);
  background: var(--color-action);
}
.cmp-t th.grp {
  text-align: center;
  border-bottom: 2px solid var(--run);
}
.cmp-t .first {
  border-left: 1px solid var(--color-line);
}
@media (max-width: 1100px) {
  .cmp {
    grid-template-columns: minmax(0, 1fr);
    overflow: auto;
  }
}
</style>
