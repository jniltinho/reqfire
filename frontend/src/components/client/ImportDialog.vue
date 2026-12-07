<script setup>
// Import cURL or HTTPie commands, a Postman collection or environment, an OpenAPI document or a Hoppscotch export.
// Scripts are never run (they are reported), remote references are not fetched, and the file is capped at 10 MiB.
import { onMounted, ref } from 'vue'
import { Upload } from 'lucide-vue-next'
import { api } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'
import Modal from '../Modal.vue'

const props = defineProps({ environments: Boolean })
const emit = defineEmits(['close', 'imported'])
const MAX = 10 << 20
const f = ref({ format: '', text: '', collection_id: 0 })
const colls = ref([])
const busy = ref(false)
const result = ref(null)
const fileName = ref('')
onMounted(async () => {
  if (!props.environments) colls.value = await api.get('/client/collections').catch(() => [])
})
const formats = [
  ['', 'Detect'],
  ['curl', 'cURL commands'],
  ['httpie', 'HTTPie commands'],
  ['postman', 'Postman v2.1 (collection or environment)'],
  ['openapi', 'OpenAPI 3 (JSON or YAML)'],
  ['hoppscotch', 'Hoppscotch (collection or environment)'],
]
function pick(e) {
  const file = e.target.files?.[0]
  if (!file) return
  if (file.size > MAX) {
    toast.error(t('The file is larger than 10 MiB.'))
    e.target.value = ''
    return
  }
  fileName.value = file.name
  const r = new FileReader()
  r.onload = () => (f.value.text = String(r.result))
  r.readAsText(file)
}
async function run() {
  if (!f.value.text.trim()) return toast.warn(t('Paste the commands or choose a file.'))
  busy.value = true
  try {
    result.value = await api.post('/client/import', f.value)
    toast.success(t('Imported'))
    emit('imported', result.value.collection_id)
  } catch (e) {
    toast.error(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Modal :title="t('Import')" size="lg" :busy="busy" :ok="result ? null : t('Import')" @close="emit('close')" @submit="run">
    <template v-if="!result">
      <div class="grid gap-3">
        <div class="flex flex-wrap gap-3">
          <div>
            <label class="lbl">{{ t('Format') }}</label>
            <select v-model="f.format" class="inp w-72!">
              <option v-for="[v, l] in formats" :key="v" :value="v">{{ t(l) }}</option>
            </select>
          </div>
          <div v-if="!environments">
            <label class="lbl">{{ t('Into') }}</label>
            <select v-model.number="f.collection_id" class="inp w-64!">
              <option :value="0">{{ t('A new collection') }}</option>
              <option v-for="c in colls" :key="c.id" :value="c.id">{{ c.name }}</option>
            </select>
          </div>
        </div>
        <label class="btn-ghost w-fit cursor-pointer"
          ><Upload :size="14" />{{ fileName || t('Choose a file…')
          }}<input type="file" class="sr-only" accept=".json,.yaml,.yml,.txt,.sh" @change="pick"
        /></label>
        <textarea
          v-model="f.text"
          class="inp code h-56!"
          spellcheck="false"
          :aria-label="t('Commands or file content')"
          placeholder="curl -X POST https://api.example.org/a -H 'Content-Type: application/json' -d '{&quot;x&quot;:1}'
http PUT api.example.org/items/7 X-Trace:1 name=box qty:=3"
        />
        <p class="hint">
          {{
            t(
              'Scripts are never run (they are listed below after the import), remote $ref are not fetched, files of upload fields must be attached again.',
            )
          }}
        </p>
      </div>
    </template>
    <template v-else>
      <p>
        <b>{{ t('{n} requests imported', { n: result.requests }) }}</b>
        <span v-if="result.environments.length"> · {{ t('environments: {list}', { list: result.environments.join(', ') }) }}</span>
      </p>
      <template v-if="result.report.length">
        <h4 class="sec-t mt-3">{{ t('Import report') }}</h4>
        <ul class="list-disc pl-5 text-[12px]">
          <li v-for="(r, i) in result.report" :key="i">{{ r }}</li>
        </ul>
      </template>
      <p v-else class="hint mt-2">{{ t('Everything was imported.') }}</p>
    </template>
  </Modal>
</template>
