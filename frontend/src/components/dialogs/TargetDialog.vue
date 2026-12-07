<script setup>
import { ref } from 'vue'
import Modal from '../Modal.vue'
import { api } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'

const emit = defineEmits(['close', 'saved'])
const m = ref(null)
const f = ref({ host: '', note: '', confirmed: false })
const busy = ref(false)
async function save() {
  if (!f.value.confirmed) return toast.warn(t('Confirm that you may send load to this host'))
  busy.value = true
  try {
    await api.post('/targets', f.value)
    toast.success(t('Host {host} authorized', { host: f.value.host }))
    emit('saved')
    busy.value = false
    m.value.close()
  } catch (e) {
    toast.error(e)
    busy.value = false
  }
}
</script>

<template>
  <Modal ref="m" :title="t('Authorize a target host')" :busy="busy" :ok="t('Authorize')" @close="emit('close')" @submit="save">
    <div class="space-y-3">
      <div>
        <label class="lbl">{{ t('Host') }}</label>
        <input v-model="f.host" class="inp code" placeholder="api.example.com, *.example.org, 127.0.0.1" />
      </div>
      <div>
        <label class="lbl">{{ t('Note') }}</label>
        <input v-model="f.note" class="inp" :placeholder="t('why this host may be loaded')" />
      </div>
      <label class="flex items-start gap-2 text-[13px]">
        <input v-model="f.confirmed" type="checkbox" class="mt-0.5" />
        <span>{{
          t('I am allowed to send load tests to this host. Load against systems you do not own or operate may harm them and be illegal.')
        }}</span>
      </label>
    </div>
  </Modal>
</template>
