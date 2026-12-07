<script setup>
// JSON plan editor with validation against the schema and the stored scenarios (as you type, debounced).
import { ref, watch } from 'vue'
import Modal from '../Modal.vue'
import { api } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'

const props = defineProps({ plan: Object })
const emit = defineEmits(['close', 'saved'])
const m = ref(null)
const busy = ref(false)
const example = {
  name: 'my-plan',
  description: 'Search at 10, 20 and 50 agents, then a mixed load',
  version: 1,
  defaults: { levels: [10, 20, 50], duration: '60s', rampUp: '10s', timeout: '60s', slo: { p95: '5s', errorRate: 0.02 } },
  entries: [
    { name: 'search', scenario: 'search' },
    {
      name: 'mix',
      scenarios: [
        { scenario: 'auth', weight: 3 },
        { scenario: 'search', weight: 7 },
      ],
      levels: [20],
    },
    { name: 'health', request: { name: 'health', url: 'https://api.example.org/health', expect: '200' }, levels: [5], duration: '30s' },
  ],
}
const doc = ref(props.plan?.document || JSON.stringify(example, null, 2))
const errors = ref([])
const syntax = ref('')
let tm
watch(
  doc,
  () => {
    clearTimeout(tm)
    tm = setTimeout(check, 400)
  },
  { immediate: true },
)
async function check() {
  try {
    JSON.parse(doc.value)
    syntax.value = ''
  } catch (e) {
    syntax.value = e.message
    errors.value = []
    return
  }
  try {
    const r = await api.post('/plans/validate', { document: doc.value })
    errors.value = r.errors
  } catch {
    /* ignore */
  }
}
async function save() {
  busy.value = true
  try {
    const p = props.plan
      ? await api.put('/plans/' + props.plan.id, { document: doc.value })
      : await api.post('/plans', { document: doc.value })
    toast.success(t('Plan {name} saved (version {v})', { name: p.name, v: p.version }))
    emit('saved')
    busy.value = false
    m.value.close()
  } catch (e) {
    toast.error(e)
    busy.value = false
  }
}
// the plan keys explained in plain words (keys stay as they are written in the JSON)
const opts = [
  ['scenario', 'one registered API'],
  ['scenarios', 'a mix of APIs, each with a weight (its share of the requests)'],
  ['request', 'a URL written in the plan (method, URL, body)'],
  ['levels', 'simultaneous users of each step, e.g. [10, 20, 50]'],
  ['duration', 'how long each step lasts'],
  ['requests', 'or: how many requests each step sends'],
  ['rampUp', 'time to bring the users of a step in, gradually'],
  ['mode', '"load" (users back to back) or "latency" (one request per interval)'],
  ['slo', 'pass criteria: p50, p95, p99, jitter, errorRate (0.02 = 2%), minRps'],
  ['abortErrorRate', 'stop the step when the errors pass this share (0.5 = 50%)'],
  ['label', 'name shown in the list of runs'],
]
function format() {
  try {
    doc.value = JSON.stringify(JSON.parse(doc.value), null, 2)
  } catch {
    /* keep */
  }
}
</script>

<template>
  <Modal
    ref="m"
    :title="plan ? t('Edit plan {name}', { name: plan.name }) : t('New plan')"
    size="xl"
    :busy="busy"
    @close="emit('close')"
    @submit="save"
  >
    <div class="grid grid-cols-3 gap-3">
      <textarea v-model="doc" class="inp code col-span-2 h-[60vh]!" spellcheck="false" :aria-label="t('Plan (JSON)')" />
      <div class="space-y-2 overflow-y-auto text-[12px]" style="max-height: 60vh">
        <button type="button" class="btn-ghost" @click="format">{{ t('Format JSON') }}</button>
        <p v-if="syntax" class="text-err">JSON: {{ syntax }}</p>
        <p v-else-if="!errors.length" class="font-semibold text-ok">✓ {{ t('Valid plan') }}</p>
        <div v-for="(e, i) in errors" :key="i" class="text-err">
          <span class="code">{{ e.path }}</span
          >: {{ e.message }}
        </div>
        <div class="mt-3 space-y-2 border-t border-line pt-3 text-fg-muted">
          <p class="font-semibold text-fg-strong">{{ t('How it works') }}</p>
          <p>
            {{
              t(
                'A plan is a list of tests ("entries") that run one after the other. Each entry tests one API, a mix of APIs or a URL written in the plan itself.',
              )
            }}
          </p>
          <p>{{ t('"defaults" holds the options shared by every entry; an entry can change any of them for itself.') }}</p>
          <p class="font-semibold text-fg-strong">{{ t('Main options') }}</p>
          <ul class="space-y-0.5">
            <li v-for="[k, d] in opts" :key="k"><code class="code" v-text="k" /> — {{ t(d) }}</li>
          </ul>
          <p>{{ t('Durations are written like 30s, 2m or 1m30s.') }}</p>
          <p>
            {{ t('Passwords and tokens never go in the plan: an inline URL reads them with ${env:NAME} when run from the command line.') }}
          </p>
          <button type="button" class="btn-ghost" @click="doc = JSON.stringify(example, null, 2)">{{ t('Load the example') }}</button>
          <a href="/api/plans/schema" target="_blank" class="block text-link underline">{{ t('Full reference (JSON Schema)') }} ↗</a>
        </div>
      </div>
    </div>
  </Modal>
</template>
