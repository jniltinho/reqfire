<script setup>
// Dashboard: the state in one line of tiles, the quick-start wizard on the left and the latest runs on the right.
// Nothing scrolls but the wizard body and the runs table.
import { onMounted, onUnmounted, ref } from 'vue'
import { History, Play, Plug } from 'lucide-vue-next'
import { api, can } from '../api'
import { t } from '../i18n'
import { pct, ago, dt, secs } from '../format'
import RunTag from '../components/RunTag.vue'
import QuickStart from '../components/QuickStart.vue'
import EmptyState from '../components/EmptyState.vue'

const d = ref(null)
let timer
async function load() {
  try {
    d.value = await api.get('/dashboard')
  } catch {
    /* shown on the next tick */
  }
}
onMounted(() => {
  load()
  timer = setInterval(load, 3000)
})
onUnmounted(() => clearInterval(timer))
const live = (r) => r.status === 'queued' || r.status === 'running'
</script>

<template>
  <div v-if="d" class="page">
    <div class="page-head">
      <h1>{{ t('Dashboard') }}</h1>
      <div class="acts">
        <RouterLink v-if="can('operate')" to="/run" class="btn-ghost"><Play :size="14" />{{ t('Advanced form') }}</RouterLink>
      </div>
    </div>

    <div class="dash-tiles">
      <div class="kpi">
        <div class="k">{{ t('Running') }}</div>
        <div class="v">{{ d.running.length }}</div>
      </div>
      <div class="kpi">
        <div class="k">{{ t('Queued') }}</div>
        <div class="v">{{ d.queued }}</div>
      </div>
      <div class="kpi">
        <div class="k">{{ t('Scenarios') }}</div>
        <div class="v">{{ d.counts.scenarios }}</div>
      </div>
      <div class="kpi">
        <div class="k">{{ t('Test engine') }}</div>
        <div class="v text-base!" :class="d.worker ? 'text-ok' : 'text-err'">{{ d.worker ? t('active') : t('stopped') }}</div>
      </div>
      <div v-if="d.connections?.length" class="kpi conns" :title="t('Consoles where the server logs of each run are read')">
        <div class="k flex items-center gap-1"><Plug :size="12" />{{ t('Log connections') }}</div>
        <div class="flex flex-wrap gap-1.5 pt-1">
          <span
            v-for="c in d.connections"
            :key="c.name"
            class="tag"
            :class="{
              ok: c.state === 'ok',
              err: c.state === 'error' || c.state === 'auth-expired',
              soft: !c.state || c.state === 'untested',
            }"
            :title="c.checked_at ? t('Checked {when}', { when: ago(c.checked_at) }) : t('untested')"
            >{{ c.name }} · {{ t(c.state || 'untested') }}</span
          >
        </div>
      </div>
    </div>

    <div class="page-fill dash-main" :class="{ solo: !can('operate') }">
      <QuickStart v-if="can('operate')" class="min-h-0" />
      <section class="card scroll-body min-h-0">
        <div class="card-h flex items-center gap-2">
          <History :size="14" />{{ t('Latest runs')
          }}<RouterLink to="/runs" class="ml-auto text-[12px] font-normal text-link hover:underline">{{ t('See all') }}</RouterLink>
        </div>
        <div class="card-b">
          <table v-if="d.recent.length" class="grid-t w-full">
            <thead>
              <tr>
                <th>#</th>
                <th>{{ t('Test') }}</th>
                <th>{{ t('Status') }}</th>
                <th class="num" :title="t('95% of the requests answered within this time')">p95</th>
                <th class="num col-2xl">{{ t('Errors') }}</th>
                <th class="col-2xl">{{ t('When') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="r in d.recent" :key="r.id" class="row-link" :title="dt(r.created_at)" @click="$router.push('/runs/' + r.id)">
                <td class="muted">{{ r.id }}</td>
                <!-- the name takes what the other columns leave and is cut with "…" (a cell ignores max-width) -->
                <td class="name-cell">
                  <RouterLink :to="'/runs/' + r.id" class="cell-link block truncate" :title="r.label || r.entry_name" @click.stop>{{
                    r.label || r.entry_name
                  }}</RouterLink>
                </td>
                <td class="status-cell"><RunTag :status="r.status" :verdict="r.verdict" compact /></td>
                <td class="num whitespace-nowrap">{{ live(r) || !r.requests ? '—' : secs(r.p95_us / 1e6) }}</td>
                <td class="num col-2xl">{{ r.requests ? pct(r.errors / r.requests) : '—' }}</td>
                <td class="col-2xl whitespace-nowrap" :title="dt(r.created_at)">{{ ago(r.created_at) }}</td>
              </tr>
            </tbody>
          </table>
          <EmptyState v-else :icon="History" :text="t('No test yet. Use the steps on the left to start the first one.')" />
        </div>
      </section>
    </div>
  </div>
</template>

<style scoped>
/* the run name takes what the other columns leave and ends in "…" (beats the 32rem cap of .grid-t td) */
.grid-t td.name-cell {
  width: 100%;
  max-width: 0;
}
/* room for the badge (6rem, the same box for every word) and the cell padding */
.grid-t td.status-cell {
  min-width: calc(6rem + 2 * var(--td-px, 8px));
}
.dash-tiles {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr)) minmax(0, 2fr);
  gap: 12px;
}
.dash-tiles .kpi {
  padding-top: 8px;
  padding-bottom: 8px;
}
.dash-main {
  display: grid;
  grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
  gap: 12px;
  align-items: start;
  overflow: hidden;
}
.dash-main > .card {
  max-height: 100%;
}
.dash-main.solo {
  grid-template-columns: minmax(0, 1fr);
}
@media (max-width: 1100px) {
  .dash-tiles {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .dash-main {
    grid-template-columns: minmax(0, 1fr);
    overflow: auto;
  }
}
</style>
