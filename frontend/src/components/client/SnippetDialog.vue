<script setup>
// The tab as code (cURL, HTTPie, Go, fetch, Python): stored secrets are always placeholders; secrets typed in the
// tab and not saved are included only when asked.
import { ref, watch } from 'vue'
import { Copy } from 'lucide-vue-next'
import { api } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'
import { sendBody } from '../../clientStore'
import Modal from '../Modal.vue'

const props = defineProps({ tab: { type: Object, required: true } })
const emit = defineEmits(['close'])
const langs = [
  ['curl', 'cURL'],
  ['httpie', 'HTTPie'],
  ['go', 'Go'],
  ['fetch', 'JavaScript fetch'],
  ['python', 'Python requests'],
]
const ph = '\u003ctoken\u003e'
const lang = ref(localStorage.getItem('reqfire.client.snippet') || 'curl')
const typed = ref(false)
const code = ref('')
const err = ref('')
async function load() {
  err.value = ''
  try {
    code.value = (await api.post('/client/snippet', sendBody(props.tab, { lang: lang.value, include_typed: typed.value }))).code
  } catch (e) {
    code.value = ''
    err.value = e.message
  }
}
watch(
  [lang, typed],
  () => {
    localStorage.setItem('reqfire.client.snippet', lang.value)
    load()
  },
  { immediate: true },
)
async function copy() {
  try {
    await navigator.clipboard.writeText(code.value)
    toast.success(t('Copied'))
  } catch {
    toast.error(t('The browser did not allow copying'))
  }
}
</script>

<template>
  <Modal :title="t('Copy as code')" size="lg" :ok="null" @close="emit('close')">
    <div class="mb-2 flex flex-wrap items-center gap-1">
      <button v-for="[v, l] in langs" :key="v" type="button" class="preset" :class="{ on: lang === v }" @click="lang = v">{{ l }}</button>
      <label class="ml-auto flex items-center gap-1 text-[12px]"
        ><input v-model="typed" type="checkbox" />{{ t('Include the secrets typed in this tab') }}</label
      >
    </div>
    <p v-if="err" class="err-text">{{ err }}</p>
    <pre v-else class="code bg-surface-2 p-3 whitespace-pre-wrap break-all">{{ code }}</pre>
    <p class="hint mt-2">{{ t('Stored secrets always appear as placeholders such as {ph}.', { ph }) }}</p>
    <template #foot>
      <button type="button" class="btn" :disabled="!code" @click="copy"><Copy :size="14" />{{ t('Copy') }}</button>
    </template>
  </Modal>
</template>
