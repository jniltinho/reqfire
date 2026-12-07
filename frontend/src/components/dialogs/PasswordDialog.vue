<script setup>
import { ref } from 'vue'
import Modal from '../Modal.vue'
import { api } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'
import { fieldErr } from '../../format'

const emit = defineEmits(['close'])
const m = ref(null)
const f = ref({ current: '', password: '', confirm: '' })
const busy = ref(false)
const err = ref(null)

async function save() {
  if (f.value.password !== f.value.confirm) {
    err.value = { fields: { confirm: t('The passwords differ') } }
    return
  }
  busy.value = true
  try {
    await api.post('/auth/password', { current: f.value.current, password: f.value.password })
    toast.success(t('Password changed'))
    busy.value = false
    m.value.close()
  } catch (e) {
    err.value = e
    toast.error(e)
    busy.value = false
  }
}
</script>

<template>
  <Modal ref="m" :title="t('Change password')" size="sm" :busy="busy" @close="emit('close')" @submit="save">
    <div class="space-y-3">
      <div>
        <label class="lbl">{{ t('Current password') }}</label>
        <input v-model="f.current" class="inp" type="password" autocomplete="current-password" />
      </div>
      <div>
        <label class="lbl">{{ t('New password') }}</label>
        <input v-model="f.password" class="inp" type="password" autocomplete="new-password" />
        <p class="hint">{{ t('At least 8 characters') }}</p>
        <p v-if="fieldErr(err, 'password')" class="err-text">{{ fieldErr(err, 'password') }}</p>
      </div>
      <div>
        <label class="lbl">{{ t('Repeat the new password') }}</label>
        <input v-model="f.confirm" class="inp" type="password" autocomplete="new-password" />
        <p v-if="fieldErr(err, 'confirm')" class="err-text">{{ fieldErr(err, 'confirm') }}</p>
      </div>
    </div>
  </Modal>
</template>
