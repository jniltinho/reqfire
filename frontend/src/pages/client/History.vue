<script setup>
// The user's own history of sent requests (as typed, secrets masked, no response body). Operators reopen an entry
// in a tab; viewers see the detail only.
import { onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { Trash2, RotateCcw, Search } from 'lucide-vue-next'
import { api, can } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'
import { askConfirm } from '../../dialogs'
import { dt, num } from '../../format'
import Modal from '../../components/Modal.vue'

const router = useRouter()
const rows = ref([])
const total = ref(0)
const q = ref('')
const kind = ref('')
const limit = 50
const offset = ref(0)
const detail = ref(null)
let timer = null

async function load() {
  try {
    const r = await api.get('/client/history?' + new URLSearchParams({ q: q.value, kind: kind.value, limit, offset: offset.value }))
    rows.value = r.items
    total.value = r.total
  } catch (e) {
    toast.error(e)
  }
}
onMounted(load)
watch([q, kind], () => {
  clearTimeout(timer)
  timer = setTimeout(() => {
    offset.value = 0
    load()
  }, 250)
})
watch(offset, load)

async function show(x) {
  try {
    detail.value = await api.get('/client/history/' + x.id)
  } catch (e) {
    toast.error(e)
  }
}
function reopen(x) {
  const page = x.kind === 'websocket' || x.kind === 'sse' ? 'realtime' : x.kind === 'graphql' ? 'graphql' : 'rest'
  router.push({ path: '/client/' + page, query: { history: x.id } })
}
async function remove(x) {
  await api.del('/client/history/' + x.id)
  load()
}
async function clear() {
  if (!(await askConfirm(t('Delete your whole history?'), { danger: true, ok: t('Delete') }))) return
  await api.del('/client/history')
  load()
}
const cls = (x) => (x.error ? 'err' : !x.status ? '' : x.status >= 400 ? (x.status >= 500 ? 'err' : 'warn') : 'ok')
// a realtime session's end, as the server records it: "1000 bye (target)" → "1000 bye · pelo destino"
const BY = { target: 'by the target', you: 'by you', limit: 'limit', server: 'by the server' }
function ended(s) {
  const m = /^(.*) \((target|you|limit|server)\)$/.exec(s || '')
  return m ? `${t(m[1])} · ${t(BY[m[2]])}` : s
}
const outcome = (x) => x.status || x.error || ended(x.ended) || '—'
</script>

<template>
  <div class="page">
    <div class="page-head">
      <h1>{{ t('History') }}</h1>
      <span class="sub">{{ t('Your own requests, as typed, secrets masked; kept for the days set in Settings.') }}</span>
      <div class="acts">
        <button type="button" class="btn-danger" :disabled="!rows.length" @click="clear">
          <Trash2 :size="14" />{{ t('Clear history') }}
        </button>
      </div>
    </div>
    <div class="filters">
      <label class="flex items-center gap-1"
        ><Search :size="14" /><input v-model="q" class="inp w-72!" :placeholder="t('Search URL or method')"
      /></label>
      <select v-model="kind" class="inp w-40!" :aria-label="t('Type')">
        <option value="">{{ t('All') }}</option>
        <option value="rest">REST</option>
        <option value="graphql">GraphQL</option>
        <option value="websocket">WebSocket</option>
        <option value="sse">SSE</option>
      </select>
      <span class="text-[12px] text-fg-muted">{{ t('{n} entries', { n: total }) }}</span>
    </div>
    <div class="table-box page-fill">
      <table class="grid-t w-full">
        <thead>
          <tr>
            <th>{{ t('When') }}</th>
            <th>{{ t('Type') }}</th>
            <th>{{ t('Request') }}</th>
            <th>{{ t('Status') }}</th>
            <th class="num">{{ t('Duration (ms)') }}</th>
            <th class="num">{{ t('Bytes') }}</th>
            <th />
          </tr>
        </thead>
        <tbody>
          <tr v-for="x in rows" :key="x.id" class="cursor-pointer" @click="show(x)">
            <td class="whitespace-nowrap">{{ dt(x.created_at) }}</td>
            <td>{{ x.kind }}</td>
            <td class="code break-all">
              <b>{{ x.method }}</b> {{ x.url }}
            </td>
            <td>
              <span class="tag" :class="cls(x)">{{ outcome(x) }}</span>
            </td>
            <td class="num">{{ num(x.duration_ms, 1) }}</td>
            <td class="num">{{ num(x.bytes) }}</td>
            <td class="acts whitespace-nowrap" @click.stop>
              <button v-if="can('operate')" type="button" class="btn-ghost" :title="t('Open in a tab')" @click="reopen(x)">
                <RotateCcw :size="13" />
              </button>
              <button type="button" class="btn-ghost" :title="t('Delete')" @click="remove(x)"><Trash2 :size="13" /></button>
            </td>
          </tr>
          <tr v-if="!rows.length">
            <td colspan="7" class="empty">{{ t('No request yet.') }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="total > limit" class="flex items-center gap-2">
      <button type="button" class="btn-ghost" :disabled="offset === 0" @click="offset = Math.max(0, offset - limit)">
        {{ t('Previous') }}
      </button>
      <span class="text-[12px]">{{ offset + 1 }}–{{ Math.min(offset + limit, total) }} / {{ total }}</span>
      <button type="button" class="btn-ghost" :disabled="offset + limit >= total" @click="offset += limit">{{ t('Next') }}</button>
    </div>
    <Modal v-if="detail" :title="detail.method + ' ' + detail.url" size="lg" :ok="null" @close="detail = null">
      <p class="mb-2 text-[12px] text-fg-muted">
        {{ dt(detail.created_at) }} · {{ outcome(detail) }} · {{ num(detail.duration_ms, 1) }} ms
      </p>
      <pre class="code bg-surface-2 p-3 whitespace-pre-wrap break-all">{{ JSON.stringify(detail.request, null, 2) }}</pre>
      <p class="hint mt-2">{{ t('Response bodies are never kept in the history.') }}</p>
      <template #foot>
        <button v-if="can('operate')" type="button" class="btn" @click="reopen(detail)">
          <RotateCcw :size="14" />{{ t('Open in a tab') }}
        </button>
      </template>
    </Modal>
  </div>
</template>
