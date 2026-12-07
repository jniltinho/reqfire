<script setup>
// The request as it will be sent (first hop), prepared by the server with secrets masked: nothing is sent until
// "Send this request", which sends exactly what is shown (within 60 seconds).
import { onMounted, ref } from 'vue'
import { Send } from 'lucide-vue-next'
import { api } from '../../api'
import { t } from '../../i18n'
import { sendBody } from '../../clientStore'
import Modal from '../Modal.vue'

const props = defineProps({ tab: { type: Object, required: true } })
const emit = defineEmits(['close', 'send'])
const p = ref(null)
const err = ref('')
onMounted(async () => {
  try {
    p.value = await api.post('/client/prepare', sendBody(props.tab))
  } catch (e) {
    err.value = e.message
  }
})
</script>

<template>
  <Modal :title="t('Request preview')" size="lg" :ok="null" @close="emit('close')">
    <p v-if="err" class="err-text">{{ err }}</p>
    <p v-else-if="!p" class="hint">{{ t('Preparing…') }}</p>
    <template v-else>
      <p class="hint mb-2">{{ t('This is what will be sent. Secret values are masked; nothing was sent yet.') }}</p>
      <pre class="code bg-surface-2 p-3 whitespace-pre-wrap break-all">{{
        [p.view.method + ' ' + p.view.url, ...p.view.headers.map((h) => h.name + ': ' + h.value)].join('\n') +
        (p.view.body || p.view.body_note ? '\n\n' + (p.view.body || p.view.body_note) : '')
      }}</pre>
      <p v-if="p.unresolved.length" class="warn-note mt-2">
        {{ t('Not defined: {v}', { v: p.unresolved.join(', ') }) }} · {{ t('sent as typed') }}
      </p>
      <ul v-if="p.warnings.length" class="hint mt-2">
        <li v-for="w in p.warnings" :key="w">{{ w }}</li>
      </ul>
    </template>
    <template #foot>
      <button type="button" class="btn" :disabled="!p" @click="emit('send', p.id)"><Send :size="14" />{{ t('Send this request') }}</button>
    </template>
  </Modal>
</template>
