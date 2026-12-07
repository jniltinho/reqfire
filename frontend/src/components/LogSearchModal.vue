<script setup>
// Search and check log filters on a connection, in one dialog: pick the connection and the period, edit the base
// filter and the API filter (or copy one from a scenario), see the search exactly as it will be sent, then the
// matching documents: count, errors, server time, documents over time, levels, top messages and a sample.
// Opened from a connection's row (Settings) and from the filter fields of the connection and scenario forms.
import { computed, onMounted, ref, watch } from 'vue'
import { ExternalLink, SearchCheck } from 'lucide-vue-next'
import Modal from './Modal.vue'
import { api } from '../api'
import { t } from '../i18n'
import { dt, num } from '../format'

const props = defineProps({
  connectionId: { type: Number, default: 0 },
  connection: { type: String, default: '' },
  // the base filter to start from; null starts from the connection's saved one
  baseQuery: { type: String, default: null },
  query: { type: String, default: '' },
  // search as soon as it opens
  autorun: Boolean,
})
defineEmits(['close'])

const conns = ref([])
const scenarios = ref([])
const f = ref({ conn: '', base: '', query: props.query || '', hours: 24 })
const combined = ref('')
const res = ref(null)
const err = ref('')
const busy = ref(false)
const searchedHours = ref(24)
const periods = [
  { h: 1, l: 'Last hour' },
  { h: 6, l: 'Last 6 hours' },
  { h: 24, l: 'Last 24 hours' },
  { h: 168, l: 'Last 7 days' },
  { h: 720, l: 'Last 30 days' },
]

onMounted(async () => {
  const [cs, ss] = await Promise.all([api.get('/connections'), api.get('/scenarios').catch(() => [])])
  conns.value = cs
  scenarios.value = ss.filter((s) => s.log_query)
  const c = cs.find((x) => (props.connectionId ? x.id === props.connectionId : x.name === props.connection)) || cs[0]
  f.value.conn = c?.name || ''
  f.value.base = props.baseQuery ?? c?.base_query ?? ''
  if (props.autorun && f.value.conn) search()
})
// another connection: start from its saved base filter
function pickConn() {
  f.value.base = conns.value.find((x) => x.name === f.value.conn)?.base_query || ''
}
// copy an API's filter (and its connection) from a scenario
const copyFrom = ref('')
function copyScenario() {
  const s = scenarios.value.find((x) => x.name === copyFrom.value)
  copyFrom.value = ''
  if (!s) return
  f.value.query = s.log_query
  if (s.log_connection && conns.value.some((x) => x.name === s.log_connection) && s.log_connection !== f.value.conn) {
    f.value.conn = s.log_connection
    pickConn()
  }
}

// the search as it will be sent, while typing
let timer = null
watch(
  () => [f.value.base, f.value.query],
  ([base, q]) => {
    clearTimeout(timer)
    timer = setTimeout(async () => {
      try {
        combined.value = (await api.get('/log-filter?base=' + encodeURIComponent(base) + '&q=' + encodeURIComponent(q))).combined
      } catch {
        combined.value = ''
      }
    }, 250)
  },
  { immediate: true },
)

async function search() {
  if (!f.value.conn || busy.value) return
  busy.value = true
  err.value = ''
  try {
    res.value = await api.post('/log-filter/check', {
      connection: f.value.conn,
      base_query: f.value.base,
      query: f.value.query,
      hours: f.value.hours,
    })
    searchedHours.value = f.value.hours
  } catch (e) {
    res.value = null
    err.value = e?.message || String(e)
  } finally {
    busy.value = false
  }
}

const isErr = (lvl) => /^(error|err|fatal|critical|crit)$/i.test(lvl)
const levels = computed(() => Object.entries(res.value?.levels || {}).sort((a, b) => b[1] - a[1]))
const errors = computed(() => levels.value.filter(([k]) => isErr(k)).reduce((a, [, v]) => a + v, 0))
const errPct = computed(() => (res.value?.total ? (errors.value / res.value.total) * 100 : 0))
// documents over time, the error part in red: the server's intervals (1 min over 24 h is 1440 of them) are merged into
// at most 120 bars, so the chart always fits the dialog's width
const MAX_BARS = 120
const bars = computed(() => {
  const src = res.value?.buckets || []
  const per = Math.max(1, Math.ceil(src.length / MAX_BARS))
  const merged = []
  for (let i = 0; i < src.length; i += per) {
    const grp = src.slice(i, i + per)
    const n = grp.reduce((a, x) => a + x.n, 0)
    const e = grp.reduce(
      (a, x) =>
        a +
        Object.entries(x.levels || {})
          .filter(([k]) => isErr(k))
          .reduce((b, [, v]) => b + v, 0),
      0,
    )
    merged.push({ t: grp[0].t, n, e })
  }
  const max = Math.max(1, ...merged.map((x) => x.n))
  return merged.map((x) => ({
    h: (x.n / max) * 100,
    e: x.n ? (x.e / x.n) * 100 : 0,
    title: dt(x.t) + ' · ' + num(x.n) + (x.e ? ' · ' + num(x.e) + ' ' + t('errors') : ''),
  }))
})
const dur = (v) => (v == null ? '—' : v >= 1000 ? num(v / 1000, 1) + ' s' : num(v, 0) + ' ms')
const periodLabel = computed(() => t(periods.find((p) => p.h === searchedHours.value)?.l || ''))
const changed = computed(() => !!res.value && combined.value && combined.value !== res.value.query)
</script>

<template>
  <Teleport to="body">
    <Modal :title="t('Search and check log filters')" size="xl" :ok="null" @close="$emit('close')" @submit="search">
      <div class="lsm space-y-3 pb-1 text-[13px]">
        <!-- the search -->
        <div class="lsm-form">
          <div class="grid grid-cols-1 gap-3 md:grid-cols-[1fr_12rem_auto]">
            <div>
              <label class="lbl" for="lsm-c">{{ t('Log connection') }}</label>
              <select id="lsm-c" v-model="f.conn" class="inp" :disabled="busy" @change="pickConn">
                <option v-if="!conns.length" value="" disabled>{{ t('No log connection') }}</option>
                <option v-for="c in conns" :key="c.id" :value="c.name">{{ c.name }} · {{ c.index }}</option>
              </select>
            </div>
            <div>
              <label class="lbl" for="lsm-h">{{ t('Period') }}</label>
              <select id="lsm-h" v-model.number="f.hours" class="inp" :disabled="busy">
                <option v-for="p in periods" :key="p.h" :value="p.h">{{ t(p.l) }}</option>
              </select>
            </div>
            <div class="flex items-end">
              <button class="btn w-full" :disabled="busy || !f.conn">
                <SearchCheck :size="14" />{{ busy ? t('Searching…') : t('Search') }}
              </button>
            </div>
          </div>
          <div class="mt-3 grid grid-cols-1 gap-3 md:grid-cols-2">
            <div>
              <label class="lbl" for="lsm-b">{{ t('Base filter') }}</label>
              <input id="lsm-b" v-model="f.base" class="inp code" placeholder="partner = ACME" :disabled="busy" />
              <p class="hint">{{ t('Of the connection: applies to every API.') }}</p>
            </div>
            <div>
              <div class="flex items-end justify-between gap-2">
                <label class="lbl" for="lsm-q">{{ t('API filter') }}</label>
                <select v-if="scenarios.length" v-model="copyFrom" class="lsm-copy" :disabled="busy" @change="copyScenario">
                  <option value="">{{ t('Copy from a scenario…') }}</option>
                  <option v-for="s in scenarios" :key="s.id" :value="s.name">{{ s.name }} · {{ s.log_query }}</option>
                </select>
              </div>
              <input id="lsm-q" v-model="f.query" class="inp code" placeholder="operation = CHECKOUT" :disabled="busy" />
              <p class="hint">{{ t('field = value · "," several values · ";" several filters') }}</p>
            </div>
          </div>
          <div class="lsm-sent">
            <span class="lbl mb-0!">{{ t('Searched as:') }}</span>
            <code class="code">{{ combined || '*' }}</code>
          </div>
        </div>

        <!-- the answer -->
        <div v-if="busy && !res" class="lsm-empty">{{ t('Searching the logs…') }}</div>
        <div v-else-if="err" class="lsm-box lsm-err">
          <b>{{ t('The search failed') }}</b>
          <p class="code mt-1 whitespace-pre-wrap">{{ err }}</p>
          <p class="hint mt-1">
            {{ t('Check the connection with Test on the Log connections list; an expired session needs a new login or cookie.') }}
          </p>
        </div>
        <div v-else-if="!res" class="lsm-empty">{{ t('Choose the connection and the filters, then Search.') }}</div>

        <template v-else>
          <div :class="{ 'opacity-60': busy }" class="space-y-3">
            <p v-if="changed" class="hint">{{ t('The filters changed: search again to update the results.') }}</p>
            <div class="lsm-box" :class="res.total > 0 ? 'lsm-ok' : 'lsm-warn'">
              <div class="flex flex-wrap items-baseline gap-x-3 gap-y-1">
                <span class="text-[22px] font-semibold">{{
                  res.total > 0 ? t('{n} log documents', { n: num(res.total) }) : t('No log document')
                }}</span>
                <span class="text-fg-muted">{{ periodLabel }} · {{ dt(res.from) }} – {{ dt(res.to) }}</span>
                <a
                  v-if="res.discover_url"
                  :href="res.discover_url"
                  target="_blank"
                  rel="noopener"
                  class="ml-auto flex items-center gap-1 text-[12px] text-link"
                  ><ExternalLink :size="12" />{{ t('open in the console') }}</a
                >
              </div>
              <ul v-if="!res.total" class="hint mt-2 list-disc pl-5">
                <li>{{ t('Try a longer period: maybe nothing was called in this window.') }}</li>
                <li>{{ t('Field names are case sensitive: compare with a document in Kibana.') }}</li>
                <li>{{ t('Clear one of the filters and search again to find which one removes everything.') }}</li>
              </ul>
            </div>

            <template v-if="res.total">
              <div class="grid grid-cols-2 gap-3 md:grid-cols-4">
                <div class="kpi">
                  <div class="k">{{ t('Documents') }}</div>
                  <div class="v">{{ num(res.total) }}</div>
                </div>
                <div class="kpi">
                  <div class="k">{{ t('Errors') }}</div>
                  <div class="v" :class="{ 'text-err': errors }">
                    {{ num(errors) }} <small class="text-xs">{{ num(errPct, errPct < 10 ? 1 : 0) }}%</small>
                  </div>
                </div>
                <div class="kpi">
                  <div class="k">{{ t('Server time') }} p50</div>
                  <div class="v">{{ dur(res.server?.p50) }}</div>
                </div>
                <div class="kpi">
                  <div class="k">{{ t('Server time') }} p95</div>
                  <div class="v">{{ dur(res.server?.p95) }}</div>
                </div>
              </div>

              <div v-if="bars.length > 1">
                <div class="lbl">{{ t('Documents over time') }}</div>
                <div class="lsm-hist">
                  <span v-for="(b, i) in bars" :key="i" :title="b.title" :style="{ height: Math.max(b.h, 2) + '%' }"
                    ><i :style="{ height: b.e + '%' }"
                  /></span>
                </div>
                <div class="flex justify-between text-[11px] text-fg-muted">
                  <span>{{ dt(res.from) }}</span
                  ><span>{{ dt(res.to) }}</span>
                </div>
              </div>

              <div class="grid gap-3 md:grid-cols-2">
                <div>
                  <div class="lbl">{{ t('Levels') }}</div>
                  <div class="flex flex-wrap gap-1.5">
                    <span v-for="[k, v] in levels" :key="k" class="lsm-chip" :class="{ 'lsm-chip-err': isErr(k) }"
                      >{{ k }} · {{ num(v) }}</span
                    >
                    <span v-if="!levels.length" class="hint">—</span>
                  </div>
                  <template v-if="res.top_errors?.length">
                    <div class="lbl mt-3">{{ t('Most frequent errors') }}</div>
                    <ol class="space-y-0.5">
                      <li v-for="m in res.top_errors.slice(0, 5)" :key="m.message" class="flex gap-2">
                        <b class="w-14 shrink-0 text-right text-err">{{ num(m.count) }}</b
                        ><span class="code truncate" :title="m.message">{{ m.message }}</span>
                      </li>
                    </ol>
                  </template>
                </div>
                <div v-if="res.top_messages?.length">
                  <div class="lbl">{{ t('Most frequent messages') }}</div>
                  <ol class="space-y-0.5">
                    <li v-for="m in res.top_messages.slice(0, 8)" :key="m.message" class="flex gap-2">
                      <b class="w-14 shrink-0 text-right">{{ num(m.count) }}</b
                      ><span class="code truncate" :title="m.message">{{ m.message }}</span>
                    </li>
                  </ol>
                </div>
              </div>

              <div v-if="res.entries?.length">
                <div class="flex items-baseline justify-between gap-2">
                  <div class="lbl">{{ t('Sample documents') }}</div>
                  <span class="hint">{{
                    t('{shown} of {total}', { shown: num(Math.min(20, res.entries.length)), total: num(res.total) })
                  }}</span>
                </div>
                <div class="lsm-table">
                  <table class="grid-t w-full">
                    <thead>
                      <tr>
                        <th>{{ t('Time') }}</th>
                        <th>{{ t('Level') }}</th>
                        <th>{{ t('Message') }}</th>
                        <th class="text-right">{{ t('Duration') }}</th>
                      </tr>
                    </thead>
                    <tbody>
                      <tr v-for="(e, i) in res.entries.slice(0, 20)" :key="i">
                        <td class="whitespace-nowrap">{{ dt(e.time) }}</td>
                        <td :class="{ 'text-err font-semibold': isErr(e.level) }">{{ e.level || '—' }}</td>
                        <td class="code max-w-[36rem] truncate" :title="e.message">{{ e.message || '—' }}</td>
                        <td class="text-right whitespace-nowrap">{{ dur(e.duration_ms) }}</td>
                      </tr>
                    </tbody>
                  </table>
                </div>
              </div>
              <p v-if="res.note" class="hint">{{ res.note }}</p>
            </template>
          </div>
        </template>
      </div>
    </Modal>
  </Teleport>
</template>

<style scoped>
.lsm-form {
  padding: 12px;
  border: 1px solid var(--color-line);
  border-radius: 4px;
  background: var(--color-surface-2);
}
.lsm-sent {
  display: flex;
  align-items: baseline;
  gap: 8px;
  margin-top: 10px;
  padding-top: 8px;
  border-top: 1px dashed var(--color-line);
}
.lsm-sent code {
  overflow-wrap: anywhere;
}
.lsm-copy {
  max-width: 16rem;
  height: 22px;
  margin-bottom: 4px;
  padding: 0 6px;
  font-size: 11px;
}
.lsm-table {
  overflow-x: auto;
  border: 1px solid var(--color-line);
  border-radius: 4px;
}
.lsm-table .grid-t {
  border: 0;
}
.lsm-empty {
  padding: 28px 0;
  text-align: center;
  font-size: 12px;
  color: var(--color-fg-muted);
}
.lsm-box {
  padding: 10px 12px;
  border-left: 3px solid var(--color-line);
  border-radius: 4px;
  background: var(--color-surface-2);
}
.lsm-ok {
  border-left-color: var(--color-ok);
}
.lsm-warn {
  border-left-color: var(--color-warn);
}
.lsm-err {
  border-left-color: var(--color-err);
}
.lsm-chip {
  padding: 1px 8px;
  border: 1px solid var(--color-line);
  border-radius: 999px;
  font-size: 12px;
}
.lsm-chip-err {
  border-color: var(--color-err);
  color: var(--color-err);
}
.lsm-hist {
  display: flex;
  overflow: hidden;
  height: 64px;
  align-items: flex-end;
  gap: 1px;
  padding: 2px 0;
  border-bottom: 1px solid var(--color-line);
}
.lsm-hist span {
  position: relative;
  display: flex;
  flex: 1 1 0;
  min-width: 0;
  flex-direction: column;
  justify-content: flex-end;
  overflow: hidden;
  border-radius: 1px 1px 0 0;
  background: var(--color-accent);
  opacity: 0.85;
}
.lsm-hist span:hover {
  opacity: 1;
}
.lsm-hist i {
  display: block;
  width: 100%;
  background: var(--color-err);
}
</style>
