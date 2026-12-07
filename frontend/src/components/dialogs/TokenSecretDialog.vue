<script setup>
import { ref } from 'vue'
import { Copy } from 'lucide-vue-next'
import Modal from '../Modal.vue'
import { t } from '../../i18n'
import { toast } from '../../toasts'

const props = defineProps({ token: String })
const emit = defineEmits(['close'])
const m = ref(null)
async function copy() {
  await navigator.clipboard.writeText(props.token)
  toast.success(t('Copied'))
}
</script>

<template>
  <Modal ref="m" :title="t('Your new API token')" :ok="null" @close="emit('close')">
    <p class="mb-2 text-[13px] font-semibold text-warn">{{ t('Copy it now: it is not shown again.') }}</p>
    <div class="flex gap-2">
      <input :value="token" readonly class="inp code" @focus="$event.target.select()" />
      <button type="button" class="btn" :title="t('Copy')" :aria-label="t('Copy')" @click="copy"><Copy :size="14" />{{ t('Copy') }}</button>
    </div>
    <pre class="code mt-3 bg-surface-2 p-2 whitespace-pre-wrap">
reqfire run --server {{ location.origin }} --token {{ token }} --scenario search --agents 10</pre>
  </Modal>
</template>
<script>
export default { computed: { location: () => window.location } }
</script>
