<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { BarChart3, History, RefreshCw, Search } from 'lucide-vue-next'
import { api } from '../api'
import { t } from '../i18n'
import { ms, num, pct, dt, ago } from '../format'
import RunTag from '../components/RunTag.vue'
import DateField from '../components/DateField.vue'
import EmptyState from '../components/EmptyState.vue'

const route = useRoute()
const router = useRouter()
const items = ref([])
const total = ref(0)
const sel = ref([])
const loaded = ref(false)
const f = ref({ q: '', status: '', type: '', group: route.query.group || '', from: '', to: '' })
const verdict = ref('') // filtered on the loaded page: the list API has no verdict filter
const offset = ref(0)
const limit = 50
let timer

async function load() {
  const q = new URLSearchParams({ limit, offset: offset.value })
  for (const [k, v] of Object.entries(f.value)) if (v) q.set(k, v)
  const r = await api.get('/runs?' + q)
  items.value = r.items
  total.value = r.total
  loaded.value = true
}
const types = ref([])
onMounted(() => {
  load()
  api.get('/scenario-types').then((x) => (types.value = x))
  timer = setInterval(() => items.value.some((r) => r.status === 'running' || r.status === 'queued') && load(), 3000)
})
onUnmounted(() => clearInterval(timer))
watch(f, () => ((offset.value = 0), load()), { deep: true })

const shown = computed(() => (verdict.value ? items.value.filter((r) => r.verdict === verdict.value) : items.value))
const busy = (r) => r.status === 'running' || r.status === 'queued'
const comparable = (r) => r.status === 'done' || r.status === 'aborted'
const toggle = (id) => (sel.value.includes(id) ? sel.value.splice(sel.value.indexOf(id), 1) : sel.value.length < 5 && sel.value.push(id))
const open = (r) => router.push('/runs/' + r.id)
const cap = (x) => (x ? x[0].toUpperCase() + x.slice(1) : x)
const originName = (o) => ({ cli: t('command line'), api: 'API', web: 'web' })[o] || o
const filtered = computed(() => Object.entries(f.value).some(([k, v]) => v && k !== 'group') || !!verdict.value)
function clear() {
  Object.assign(f.value, { q: '', status: '', type: '', from: '', to: '' })
  verdict.value = ''
}
</script>

<template>
  <div class="page">
    <div class="page-head">
      <h1>{{ t('Runs') }}</h1>
      <span class="sub">{{ t('{n} in total', { n: num(total) }) }}</span>
      <div class="acts">
        <button class="btn-ghost" :title="t('Refresh the list')" :aria-label="t('Refresh the list')" @click="load">
          <RefreshCw :size="14" />
        </button>
        <button
          class="btn"
          :disabled="sel.length < 2"
          :title="sel.length < 2 ? t('Tick 2 to 5 finished runs to compare them') : ''"
          @click="router.push('/compare?ids=' + sel.join(','))"
        >
          <BarChart3 :size="14" />{{ t('Compare') }} ({{ sel.length }})
        </button>
      </div>
    </div>
    <div class="filters">
      <label class="relative inline-flex items-center">
        <Search :size="14" class="pointer-events-none absolute left-2 text-fg-muted" aria-hidden="true" />
        <input v-model.lazy="f.q" class="inp w-52! pl-7" :placeholder="t('Search label, scenario, user…')" :aria-label="t('Search')" />
      </label>
      <select v-model="f.status" class="inp w-36!" :aria-label="t('Status')">
        <option value="">{{ t('Status: all') }}</option>
        <option v-for="s in ['queued', 'running', 'done', 'aborted', 'cancelled', 'interrupted']" :key="s" :value="s">
          {{ cap(t(s)) }}
        </option>
      </select>
      <select v-model="verdict" class="inp w-36!" :aria-label="t('Result')">
        <option value="">{{ t('Result: all') }}</option>
        <option value="passed">{{ t('Passed') }}</option>
        <option value="failed">{{ t('Failed') }}</option>
        <option value="not evaluated">{{ t('Not evaluated') }}</option>
      </select>
      <select v-model="f.type" class="inp w-36!" :aria-label="t('Type')">
        <option value="">{{ t('All types') }}</option>
        <option v-for="ty in types" :key="ty.id" :value="ty.id">{{ ty.label }}</option>
      </select>
      <span class="inline-flex items-center gap-1" :title="t('Period')">
        <DateField v-model="f.from" :label="t('From')" /><span class="text-fg-muted" aria-hidden="true">–</span
        ><DateField v-model="f.to" :label="t('To')" />
      </span>
      <button v-if="f.group" class="tag soft cursor-pointer" :title="t('Show every run')" @click="f.group = ''">
        {{ t('plan execution') }} {{ f.group }} ✕
      </button>
      <button v-if="filtered" class="text-[12px] text-link hover:underline" @click="clear">{{ t('Clear filters') }}</button>
    </div>
    <div class="table-box page-fill">
      <table class="grid-t w-full">
        <thead>
          <tr>
            <th class="w-8">
              <span class="sr-only">{{ t('Compare') }}</span>
            </th>
            <th>#</th>
            <th>{{ t('Scenario') }}</th>
            <th>{{ t('Status') }}</th>
            <th class="col-2xl">{{ t('Mode') }}</th>
            <th class="num">{{ t('Requests') }}</th>
            <th class="num">{{ t('Errors') }}</th>
            <th class="num" :title="t('95% of the answers came within this time.')">p95 (ms)</th>
            <th class="num col-2xl">req/s</th>
            <th class="col-2xl">{{ t('Origin') }}</th>
            <th>{{ t('Started by') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in shown" :key="r.id" class="row-link" @click="open(r)">
            <td @click.stop>
              <input
                type="checkbox"
                :checked="sel.includes(r.id)"
                :disabled="!comparable(r)"
                :aria-label="t('Compare run #{id}', { id: r.id })"
                :title="comparable(r) ? t('Compare') : t('Only finished runs can be compared')"
                @change="toggle(r.id)"
              />
            </td>
            <td>
              <RouterLink :to="'/runs/' + r.id" class="cell-link" @click.stop>{{ r.id }}</RouterLink>
            </td>
            <td class="col-name">
              <RouterLink :to="'/runs/' + r.id" class="cell-link" @click.stop
                >{{ r.plan_name ? r.plan_name + ' / ' : '' }}{{ r.entry_name }}</RouterLink
              >
              <div v-if="r.label" class="truncate text-[11px] text-fg-muted">{{ r.label }}</div>
            </td>
            <td><RunTag :status="r.status" :verdict="r.verdict" /></td>
            <td class="col-2xl">{{ t(r.mode) }}</td>
            <td class="num">{{ r.requests ? num(r.requests) : '—' }}</td>
            <td class="num">{{ r.requests ? pct(r.errors / r.requests) : '—' }}</td>
            <td class="num">{{ busy(r) || !r.p95_us ? '—' : ms(r.p95_us) }}</td>
            <td class="num col-2xl">{{ busy(r) || !r.rps ? '—' : num(r.rps, 1) }}</td>
            <td class="col-2xl">{{ originName(r.origin) }}</td>
            <td class="whitespace-nowrap" :title="dt(r.created_at)">
              {{ r.started_by }} <span class="muted">· {{ ago(r.created_at) }}</span>
            </td>
          </tr>
          <tr v-if="loaded && !shown.length">
            <td colspan="11" class="p-0!">
              <EmptyState
                :icon="History"
                :text="filtered ? t('No run matches these filters.') : t('No run yet: start one from the Dashboard or New run.')"
              >
                <button v-if="filtered" class="btn-ghost" @click="clear">{{ t('Clear filters') }}</button>
                <RouterLink v-else to="/" class="btn">{{ t('Start a test') }}</RouterLink>
              </EmptyState>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="total > limit" class="flex items-center gap-2 text-[12px]">
      <button class="btn-ghost" :disabled="!offset" :aria-label="t('Previous page')" @click="((offset -= limit), load())">‹</button>
      {{ offset + 1 }}–{{ Math.min(offset + limit, total) }} / {{ total }}
      <button class="btn-ghost" :disabled="offset + limit >= total" :aria-label="t('Next page')" @click="((offset += limit), load())">
        ›
      </button>
    </div>
  </div>
</template>
