<script setup>
// Save a REST tab as a load-test scenario: the server resolves the environment, keeps {{uuid}}-like placeholders,
// moves the secrets into the scenario's sealed fields, and refuses parts scenarios do not support (one reason each).
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'
import { sendBody } from '../../clientStore'
import Modal from '../Modal.vue'

const props = defineProps({ tab: { type: Object, required: true } })
const emit = defineEmits(['close'])
const router = useRouter()
const f = ref({
  name: (props.tab.name || '')
    .replace(/[^A-Za-z0-9._-]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 64),
  type: '',
  description: '',
})
const busy = ref(false)
const fields = ref({})
async function save() {
  busy.value = true
  fields.value = {}
  try {
    const r = await api.post('/client/scenario', sendBody(props.tab, f.value))
    for (const w of r.warnings || []) toast.warn(w)
    toast.success(t('Scenario {name} created', { name: r.scenario.name }))
    emit('close')
    router.push('/scenarios')
  } catch (e) {
    fields.value = e.fields || {}
    if (!Object.keys(fields.value).length) toast.error(e)
  } finally {
    busy.value = false
  }
}
const label = (k) =>
  ({ name: t('Name'), method: t('Method'), body: t('Body'), auth: t('Authorization'), kind: t('Type') })[k] ||
  (k.startsWith('checks.') ? t('Check {n}', { n: Number(k.split('.')[1]) + 1 }) : k)
</script>

<template>
  <Modal :title="t('Save as scenario')" :busy="busy" @close="emit('close')" @submit="save">
    <p class="hint mb-3">
      {{
        t(
          'The scenario can then be used in load runs. Environment variables are resolved now; built-in placeholders such as {uuid} are kept.',
          { uuid: '{' + '{uuid}' + '}' },
        )
      }}
    </p>
    <div class="grid gap-3">
      <div>
        <label class="lbl">{{ t('Name') }}</label
        ><input v-model="f.name" class="inp" required pattern="[A-Za-z0-9][A-Za-z0-9._\-]{0,63}" />
      </div>
      <div>
        <label class="lbl">{{ t('Type (optional)') }}</label
        ><input v-model="f.type" class="inp" placeholder="checkout" />
      </div>
      <div>
        <label class="lbl">{{ t('Description') }}</label
        ><input v-model="f.description" class="inp" />
      </div>
      <div v-if="Object.keys(fields).length" class="warn-note">
        <b>{{ t('This request cannot be a scenario yet:') }}</b>
        <ul class="mt-1 list-disc pl-5">
          <li v-for="(m, k) in fields" :key="k">
            <b>{{ label(k) }}</b
            >: {{ m }}
          </li>
        </ul>
      </div>
    </div>
  </Modal>
</template>
