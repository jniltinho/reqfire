<script setup>
// Runs a collection or folder once: one request after another, each result as it arrives, Stop at any time.
import { computed, onUnmounted, ref } from 'vue'
import { Play, Square, X } from 'lucide-vue-next'
import { api, stream } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'
import { num } from '../../format'
import { rid, store, loadEnvs } from '../../clientStore'

const props = defineProps({ item: { type: Object, required: true } })
const emit = defineEmits(['close'])
const envId = ref(0)
const stopOnFailure = ref(false)
const keepCookies = ref(true)
const run = ref(null)
const steps = ref([])
const busy = ref(false)
let ctrl = null
loadEnvs().catch(() => {})

async function start() {
  steps.value = []
  busy.value = true
  try {
    const v = await api.post('/client/runs', {
      item_id: props.item.id,
      environment_id: envId.value,
      stop_on_failure: stopOnFailure.value,
      session_id: keepCookies.value ? 'run-' + rid() : '',
    })
    run.value = v
    ctrl = new AbortController()
    await stream(
      '/client/runs/' + v.id + '/stream',
      {},
      (e) => {
        if (e.type === 'result') steps.value.push(e.step)
        else if (e.type === 'done' || e.type === 'start') run.value = e.run
        else if (e.type === 'error') toast.error(e.detail)
      },
      ctrl.signal,
    )
  } catch (e) {
    if (e?.name !== 'AbortError') toast.error(e)
  } finally {
    busy.value = false
    ctrl = null
    if (run.value?.id)
      api
        .get('/client/runs/' + run.value.id)
        .then((v) => (run.value = v))
        .catch(() => {})
    loadEnvs().catch(() => {})
  }
}
async function stop() {
  if (!run.value) return
  try {
    run.value = await api.post('/client/runs/' + run.value.id + '/stop')
  } catch (e) {
    toast.error(e)
  }
}
onUnmounted(() => ctrl?.abort())
const passed = computed(() => steps.value.filter((s) => s.passed).length)

// the server's note on how a run ended, in the console's language
function note(n) {
  let m = /^stopped after (\d+) of (\d+)$/.exec(n)
  if (m) return t('stopped after {n} of {total}', { n: m[1], total: m[2] })
  m = /^stopped on the first failure: (.*)$/s.exec(n)
  if (m) return t('stopped on the first failure: {what}', { what: m[1] })
  return t(n)
}
</script>

<template>
  <div class="flex h-full flex-col">
    <div class="flex items-center gap-2 p-3">
      <h3 class="font-semibold">{{ t('Run {name}', { name: item.name }) }}</h3>
      <button type="button" class="btn-ghost ml-auto" :aria-label="t('Close')" :disabled="busy" @click="emit('close')">
        <X :size="14" />
      </button>
    </div>
    <div class="flex flex-wrap items-end gap-3 px-3">
      <div>
        <label class="lbl">{{ t('Environment') }}</label>
        <select v-model.number="envId" class="inp w-52!" :disabled="busy">
          <option :value="0">{{ t('No environment') }}</option>
          <option v-for="e in store.envs.filter((x) => !x.global)" :key="e.id" :value="e.id">{{ e.name }}</option>
        </select>
      </div>
      <label class="flex items-center gap-1 text-[12px]"
        ><input v-model="stopOnFailure" type="checkbox" :disabled="busy" />{{ t('Stop on the first failure') }}</label
      >
      <label class="flex items-center gap-1 text-[12px]"
        ><input v-model="keepCookies" type="checkbox" :disabled="busy" />{{ t('Keep cookies between requests') }}</label
      >
      <button v-if="!busy" type="button" class="btn" @click="start"><Play :size="14" />{{ t('Run once') }}</button>
      <button v-else type="button" class="btn-danger" @click="stop"><Square :size="12" />{{ t('Stop') }}</button>
    </div>
    <p class="hint px-3 pt-2">{{ t('Each request is sent once, in order, never two at the same time. This is not a load test.') }}</p>
    <div v-if="run" class="flex flex-wrap items-center gap-3 px-3 py-2 text-[12px]" role="status" aria-live="polite">
      <b>{{ t('{done} of {total}', { done: steps.length, total: run.total }) }}</b>
      <span class="tag ok">{{ t('{n} passed', { n: passed }) }}</span>
      <span v-if="steps.length - passed" class="tag err">{{ t('{n} failed', { n: steps.length - passed }) }}</span>
      <span class="tag soft">{{ t(run.status) }}</span>
      <span v-if="run.note" class="text-fg-muted">{{ note(run.note) }}</span>
    </div>
    <div class="min-h-0 flex-1 overflow-auto px-3 pb-3">
      <table v-if="steps.length" class="grid-t w-full">
        <thead>
          <tr>
            <th>#</th>
            <th>{{ t('Request') }}</th>
            <th>{{ t('Status') }}</th>
            <th class="num">ms</th>
            <th>{{ t('Result') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="s in steps" :key="s.index">
            <td>{{ s.index + 1 }}</td>
            <td>
              <b>{{ s.name }}</b>
              <div class="code text-[11px] text-fg-muted">{{ s.method }} {{ s.url }}</div>
            </td>
            <td>
              <span class="tag" :class="s.status && s.status < 400 ? 'ok' : 'err'">{{ s.status || s.error_class || '—' }}</span>
            </td>
            <td class="num">{{ num(s.duration_ms, 1) }}</td>
            <td>
              <span class="tag" :class="s.passed ? 'ok' : 'err'">{{ s.passed ? t('passed') : t('failed') }}</span>
              <span v-if="s.reason" class="ml-1 text-[12px] text-err">{{ s.reason }}</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
