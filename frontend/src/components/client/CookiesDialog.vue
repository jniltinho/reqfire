<script setup>
// The tab's cookie session: the cookies the answers set, sent back to their hosts; edit, delete, clear or turn off.
import { onMounted, ref } from 'vue'
import { Trash2, Plus } from 'lucide-vue-next'
import { api } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'
import Modal from '../Modal.vue'

const props = defineProps({ tab: { type: Object, required: true } })
const emit = defineEmits(['close'])
const rows = ref([])
const busy = ref(false)
onMounted(async () => {
  try {
    rows.value = await api.get('/client/cookies/' + props.tab.sessionId)
  } catch (e) {
    toast.error(e)
  }
})
async function save(list) {
  busy.value = true
  try {
    rows.value = await api.put('/client/cookies/' + props.tab.sessionId, list)
    toast.success(t('Saved'))
  } catch (e) {
    toast.error(e)
  } finally {
    busy.value = false
  }
}
const add = () => rows.value.push({ name: '', value: '', domain: '', path: '/', secure: false })
</script>

<template>
  <Modal :title="t('Cookies of this tab')" size="lg" :busy="busy" @close="emit('close')" @submit="save(rows)">
    <label class="mb-3 flex items-center gap-2"
      ><input v-model="tab.cookiesOn" type="checkbox" />{{ t('Keep the cookies the answers set (cookie session)') }}</label
    >
    <p class="hint mb-2">{{ t('Kept encrypted on the server for 24 hours after the last use, only for you.') }}</p>
    <p v-if="!rows.length" class="empty">{{ t('No cookie yet.') }}</p>
    <table v-else class="grid-t w-full">
      <thead>
        <tr>
          <th>{{ t('Name') }}</th>
          <th>{{ t('Value') }}</th>
          <th>{{ t('Domain') }}</th>
          <th>{{ t('Path') }}</th>
          <th>Secure</th>
          <th />
        </tr>
      </thead>
      <tbody>
        <tr v-for="(c, i) in rows" :key="i">
          <td><input v-model="c.name" class="inp" /></td>
          <td><input v-model="c.value" class="inp code" /></td>
          <td><input v-model="c.domain" class="inp" /></td>
          <td><input v-model="c.path" class="inp w-20!" /></td>
          <td><input v-model="c.secure" type="checkbox" /></td>
          <td class="acts">
            <button type="button" class="btn-ghost" :title="t('Delete')" @click="rows.splice(i, 1)"><Trash2 :size="13" /></button>
          </td>
        </tr>
      </tbody>
    </table>
    <template #foot>
      <button type="button" class="btn-ghost" @click="add"><Plus :size="13" />{{ t('Add') }}</button>
      <button type="button" class="btn-danger" :disabled="busy || !rows.length" @click="save([])">{{ t('Clear all') }}</button>
    </template>
  </Modal>
</template>
