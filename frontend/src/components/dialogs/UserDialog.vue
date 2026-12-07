<script setup>
import { ref } from 'vue'
import Modal from '../Modal.vue'
import { api } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'
import { fieldErr } from '../../format'

const props = defineProps({ user: Object })
const emit = defineEmits(['close', 'saved'])
const m = ref(null)
const u = props.user
const roleText = {
  admin: 'Everything: tests, configuration, users and audit.',
  operator: 'Runs tests and probes; edits scenarios, plans and log connections.',
  viewer: 'Reads the runs and downloads the reports.',
}
const f = ref({
  username: u?.username || '',
  full_name: u?.full_name || '',
  role: u?.role || 'operator',
  enabled: u ? u.enabled : true,
  password: '',
  lang: u?.lang || '',
})
const busy = ref(false)
const err = ref(null)
async function save() {
  busy.value = true
  try {
    u ? await api.put('/users/' + u.id, f.value) : await api.post('/users', f.value)
    toast.success(t('User {name} saved', { name: f.value.username }))
    emit('saved')
    busy.value = false
    m.value.close()
  } catch (e) {
    err.value = e
    toast.error(e)
    busy.value = false
  }
}
const E = (k) => fieldErr(err.value, k)
</script>

<template>
  <Modal
    ref="m"
    :title="u ? t('Edit user {name}', { name: u.username }) : t('New user')"
    :busy="busy"
    @close="emit('close')"
    @submit="save"
  >
    <div class="grid grid-cols-2 gap-3">
      <div>
        <label class="lbl">{{ t('Username') }}</label
        ><input v-model="f.username" class="inp" :disabled="!!u" />
        <p v-if="E('username')" class="err-text">{{ E('username') }}</p>
      </div>
      <div>
        <label class="lbl">{{ t('Full name') }}</label
        ><input v-model="f.full_name" class="inp" />
      </div>
      <div>
        <label class="lbl">{{ t('Role') }}</label>
        <select v-model="f.role" class="inp">
          <option value="admin">{{ t('admin') }}</option>
          <option value="operator">{{ t('operator') }}</option>
          <option value="viewer">{{ t('viewer') }}</option>
        </select>
      </div>
      <div>
        <label class="lbl">{{ t('Language') }}</label>
        <select v-model="f.lang" class="inp">
          <option value="">{{ t('console default') }}</option>
          <option value="pt-BR">Português</option>
          <option value="en">English</option>
        </select>
      </div>
      <div class="col-span-2">
        <label class="lbl">{{ u ? t('New password (empty keeps it)') : t('Password') }}</label>
        <input v-model="f.password" type="password" class="inp" autocomplete="new-password" />
        <p v-if="E('password')" class="err-text">{{ E('password') }}</p>
      </div>
      <label class="col-span-2 flex items-center gap-2 text-[13px]"><input v-model="f.enabled" type="checkbox" />{{ t('Enabled') }}</label>
      <p class="hint col-span-2">
        <span class="role-chip mr-1" :class="f.role">{{ t(f.role) }}</span
        >{{ t(roleText[f.role]) }}
      </p>
    </div>
  </Modal>
</template>
