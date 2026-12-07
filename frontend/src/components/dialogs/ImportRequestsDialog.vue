<script setup>
// Import a request file: a URL line followed by its JSON body, repeated (the base/ format).
import { ref } from 'vue'
import Modal from '../Modal.vue'
import { api } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'

defineProps({ conns: Array })
const emit = defineEmits(['close', 'saved'])
const m = ref(null)
const text = ref('')
const conn = ref('')
const busy = ref(false)
const res = ref(null)

async function readFile(e) {
  const file = e.target.files[0]
  if (file) text.value = await file.text()
}
async function save() {
  if (res.value) return m.value.close()
  busy.value = true
  try {
    res.value = await api.post('/scenarios/import', { text: text.value, log_connection: conn.value })
    toast.success(t('{n} scenarios created', { n: res.value.created?.length || 0 }))
    emit('saved')
  } catch (e) {
    toast.error(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Modal
    ref="m"
    :title="t('Import requests')"
    size="lg"
    :busy="busy"
    :ok="res ? t('Close') : t('Import')"
    @close="emit('close')"
    @submit="save"
  >
    <div v-if="!res" class="space-y-3">
      <p class="text-[12px] text-fg-muted">
        {{
          t(
            'One block per request: the URL on a line, its JSON body below. The scenario is named after the URL path. A known URL with a new body gets a new body variant.',
          )
        }}
      </p>
      <input type="file" accept=".txt,.json,text/plain" class="text-[12px]" :aria-label="t('Request file')" @change="readFile" />
      <textarea
        v-model="text"
        class="inp code h-72!"
        spellcheck="false"
        :aria-label="t('Requests')"
        placeholder="https://host/auth/v1&#10;{ … }"
      />
      <div class="w-72">
        <label class="lbl">{{ t('Log connection of the new scenarios') }}</label>
        <select v-model="conn" class="inp">
          <option value="">{{ t('None') }}</option>
          <option v-for="c in conns" :key="c.id" :value="c.name">{{ c.name }}</option>
        </select>
      </div>
    </div>
    <div v-else class="space-y-2 text-[13px]">
      <p>
        <b>{{ t('Created') }}:</b> {{ res.created?.join(', ') || '—' }}
      </p>
      <p>
        <b>{{ t('Bodies added to') }}:</b> {{ res.variants_added?.join(', ') || '—' }}
      </p>
      <p>
        <b>{{ t('Unchanged') }}:</b> {{ res.skipped?.join(', ') || '—' }}
      </p>
      <div v-if="res.errors?.length">
        <b class="text-err">{{ t('Errors') }}:</b>
        <p v-for="e in res.errors" :key="e.line" class="code text-err">{{ t('line') }} {{ e.line }}: {{ e.error }}</p>
      </div>
    </div>
  </Modal>
</template>
