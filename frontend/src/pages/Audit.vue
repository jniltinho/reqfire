<script setup>
// Audit: who did what. Action codes ("run.start") and server details are shown as sentences in the console's language.
import { onMounted, ref, watch } from 'vue'
import { ChevronLeft, ChevronRight, ScrollText, Search } from 'lucide-vue-next'
import { api } from '../api'
import { t } from '../i18n'
import { dt, ago, num } from '../format'
import DateField from '../components/DateField.vue'
import EmptyState from '../components/EmptyState.vue'

const items = ref([])
const total = ref(0)
const f = ref({ kind: 'audit', q: '', result: '', from: '', to: '' })
const offset = ref(0)
async function load() {
  const q = new URLSearchParams({ limit: 100, offset: offset.value })
  for (const [k, v] of Object.entries(f.value)) if (v) q.set(k, v)
  const r = await api.get('/events?' + q)
  items.value = r.items
  total.value = r.total
}
onMounted(load)
watch(f, () => ((offset.value = 0), load()), { deep: true })

const actions = {
  'auth.login': 'Signed in',
  'auth.logout': 'Signed out',
  'auth.password': 'Changed own password',
  'auth.lang': 'Changed own language',
  'auth.me': 'Read own account',
  'connection.create': 'Created log connection',
  'connection.update': 'Changed log connection',
  'connection.delete': 'Deleted log connection',
  'connection.test': 'Tested log connection',
  'connection.list': 'Listed log connections',
  'plan.create': 'Created plan',
  'plan.update': 'Changed plan',
  'plan.delete': 'Deleted plan',
  'plan.run': 'Started plan',
  'plan.validate': 'Validated plan',
  'plan.read': 'Opened plan',
  'plan.list': 'Listed plans',
  'plan.schema': 'Read plan format',
  'run.start': 'Started run',
  'run.cancel': 'Stopped run',
  'run.delete': 'Deleted run',
  'run.logs': 'Fetched server logs',
  'run.report': 'Downloaded report',
  'run.samples': 'Downloaded requests',
  'run.compare': 'Compared runs',
  'run.read': 'Opened run',
  'run.live': 'Followed run',
  'run.list': 'Listed runs',
  'scenario.create': 'Created scenario',
  'scenario.update': 'Changed scenario',
  'scenario.delete': 'Deleted scenario',
  'scenario.duplicate': 'Duplicated scenario',
  'scenario.bodies': 'Changed scenario bodies',
  'scenario.cookies': 'Changed scenario cookies',
  'scenario.import': 'Imported requests',
  'scenario.export': 'Exported scenario',
  'scenario.read': 'Opened scenario',
  'scenario.list': 'Listed scenarios',
  'scenario.types': 'Read scenario types',
  'settings.update': 'Changed settings',
  'settings.logo': 'Changed report logo',
  'settings.export': 'Exported configuration',
  'settings.import': 'Imported configuration',
  'settings.read': 'Opened settings',
  'target.create': 'Authorized host',
  'target.delete': 'Removed host authorization',
  'target.list': 'Listed authorized hosts',
  'token.create': 'Created API token',
  'token.revoke': 'Revoked API token',
  'token.list': 'Listed API tokens',
  'user.create': 'Created user',
  'user.update': 'Changed user',
  'user.delete': 'Deleted user',
  'user.list': 'Listed users',
  'user.password-reset': 'Reset user password',
  'dashboard.read': 'Opened dashboard',
  probe: 'Sent probe',
  seed: 'Loaded base data',
}
const action = (a) => (actions[a] ? t(actions[a]) : a)
const results = { ok: ['Success', 'ok'], error: ['Error', 'err'], denied: ['Denied', 'warn'] }

// server details in English → the console's language; a trailing ";" is dropped
const detailRules = [
  [/^wrong username or password$/, () => t('Invalid username or password')],
  [/^the role (\w+) does not allow this$/, (m) => t('the role {r} does not allow this', { r: t(m[1]) })],
  [/^your role does not allow this$/, () => t('your role does not allow this')],
]
function detail(d) {
  let s = (d || '').trim().replace(/;+\s*$/, '')
  for (const [re, fn] of detailRules) {
    const m = re.exec(s)
    if (m) return fn(m)
  }
  return s
}
// targets name runs as "run #3 pdf": the word follows the language
const target = (x) =>
  (x || '').replace(/^run #(\d+)/, (_, id) => t('run #{id}', { id })).replace(/ (pdf|csv)\b/, (_, k) => ' · ' + k.toUpperCase())
// a CLI user is written "cli:<os user>"
const who = (e) => (e.username?.startsWith('cli:') ? { name: e.username.slice(4), cli: true } : { name: e.username, cli: false })
</script>

<template>
  <div class="page">
    <div class="page-head">
      <h1>{{ t('Audit') }}</h1>
      <span class="sub">{{ t('{n} events', { n: num(total) }) }}</span>
    </div>
    <div class="filters">
      <select v-model="f.kind" class="inp w-44!" :aria-label="t('Kind of event')">
        <option value="audit">{{ t('User actions') }}</option>
        <option value="system">{{ t('System log') }}</option>
      </select>
      <select v-model="f.result" class="inp w-36!" :aria-label="t('Result')">
        <option value="">{{ t('All results') }}</option>
        <option value="ok">{{ t('Success') }}</option>
        <option value="error">{{ t('Error') }}</option>
        <option value="denied">{{ t('Denied') }}</option>
      </select>
      <label class="relative inline-flex items-center">
        <Search :size="14" class="pointer-events-none absolute left-2 text-fg-muted" aria-hidden="true" />
        <input v-model.lazy="f.q" class="inp w-64! pl-7" :placeholder="t('Search user, action or target')" :aria-label="t('Search')" />
      </label>
      <span class="text-[12px] text-fg-muted">{{ t('From') }}</span>
      <DateField v-model="f.from" :label="t('From')" />
      <span class="text-[12px] text-fg-muted">{{ t('To') }}</span>
      <DateField v-model="f.to" :label="t('To')" />
    </div>
    <div class="table-box page-fill fit-content">
      <table v-if="items.length" class="grid-t w-full">
        <thead>
          <tr>
            <th>{{ t('When') }}</th>
            <th>{{ t('User') }}</th>
            <th>{{ t('Action') }}</th>
            <th>{{ t('Target') }}</th>
            <th>{{ t('Result') }}</th>
            <th>{{ t('Detail') }}</th>
            <th class="col-2xl">IP</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="e in items" :key="e.id">
            <td class="col-date" :title="dt(e.at)">{{ ago(e.at) }}</td>
            <td class="whitespace-nowrap">
              <span class="font-medium">{{ who(e).name || '—' }}</span>
              <span v-if="who(e).cli" class="role-chip viewer ml-1.5">{{ t('command line') }}</span>
              <span v-if="e.role" class="role-chip ml-1.5" :class="e.role">{{ t(e.role) }}</span>
            </td>
            <td :title="e.action">{{ action(e.action) }}</td>
            <td class="col-trunc code max-w-64" :title="e.target">{{ target(e.target) || '—' }}</td>
            <td>
              <span class="tag" :class="(results[e.result] || [, 'soft'])[1]">{{
                results[e.result] ? t(results[e.result][0]) : e.result
              }}</span>
            </td>
            <td class="wrap text-[12px]">{{ detail(e.detail) || '—' }}</td>
            <td class="col-2xl muted">{{ e.ip || '—' }}</td>
          </tr>
        </tbody>
      </table>
      <EmptyState v-else :icon="ScrollText" :text="t('No event matches these filters.')" />
    </div>
    <div v-if="total > 100" class="flex items-center justify-end gap-2 text-[12px]">
      <button
        class="btn-ghost"
        :disabled="!offset"
        :aria-label="t('Previous page')"
        :title="t('Previous page')"
        @click="((offset -= 100), load())"
      >
        <ChevronLeft :size="14" />
      </button>
      {{ offset + 1 }}–{{ Math.min(offset + 100, total) }} / {{ num(total) }}
      <button
        class="btn-ghost"
        :disabled="offset + 100 >= total"
        :aria-label="t('Next page')"
        :title="t('Next page')"
        @click="((offset += 100), load())"
      >
        <ChevronRight :size="14" />
      </button>
    </div>
  </div>
</template>
