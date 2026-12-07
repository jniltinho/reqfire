<script setup>
import { ref } from 'vue'
import Modal from '../Modal.vue'
import { api } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'

const emit = defineEmits(['close', 'created'])
const m = ref(null)
const f = ref({ name: '', days: 90 })
const busy = ref(false)
async function save() {
  busy.value = true
  try {
    const r = await api.post('/tokens', f.value)
    emit('created', r.token)
    busy.value = false
    m.value.close()
  } catch (e) {
    toast.error(e)
    busy.value = false
  }
}
</script>

<template>
  <Modal ref="m" :title="t('New API token')" size="sm" :busy="busy" :ok="t('Create')" @close="emit('close')" @submit="save">
    <div class="space-y-3">
      <div>
        <label class="lbl">{{ t('Name') }}</label
        ><input v-model="f.name" class="inp" placeholder="ci-pipeline" />
      </div>
      <div>
        <label class="lbl">{{ t('Valid for (days, 0 = no expiry)') }}</label
        ><input v-model.number="f.days" type="number" min="0" class="inp" />
      </div>
      <p class="hint">{{ t('The token acts with your role. Use it in the command line: --server URL --token TOKEN.') }}</p>
    </div>
  </Modal>
</template>
