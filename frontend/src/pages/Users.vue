<script setup>
import { onMounted, ref } from 'vue'
import { Pencil, Plus, Trash2, Users } from 'lucide-vue-next'
import { api, session } from '../api'
import { t } from '../i18n'
import { ago } from '../format'
import { toast } from '../toasts'
import { confirmTyped } from '../dialogs'
import EmptyState from '../components/EmptyState.vue'
import UserDialog from '../components/dialogs/UserDialog.vue'

const list = ref([])
const edit = ref(undefined)
const load = async () => (list.value = await api.get('/users'))
onMounted(load)
async function remove(u) {
  if (!(await confirmTyped(t('The user {name} will no longer sign in.', { name: u.username }), u.username))) return
  try {
    await api.del('/users/' + u.id)
    toast.success(t('User deleted'))
    load()
  } catch (e) {
    toast.error(e)
  }
}
</script>

<template>
  <div class="page">
    <div class="page-head">
      <h1>{{ t('Users') }}</h1>
      <span class="sub">{{ t('Who signs in to the console and what each one may do') }}</span>
      <div class="acts">
        <button class="btn" @click="edit = null"><Plus :size="14" />{{ t('New user') }}</button>
      </div>
    </div>
    <div class="table-box page-fill fit-content">
      <table v-if="list.length" class="grid-t w-full">
        <thead>
          <tr>
            <th>{{ t('Username') }}</th>
            <th>{{ t('Full name') }}</th>
            <th>{{ t('Role') }}</th>
            <th>{{ t('Status') }}</th>
            <th>{{ t('Last sign-in') }}</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="u in list" :key="u.id">
            <td class="col-name">
              {{ u.username
              }}<span v-if="u.id === session.user.id" class="ml-1.5 text-[11px] font-normal text-fg-muted">({{ t('you') }})</span>
            </td>
            <td>{{ u.full_name || '—' }}</td>
            <td>
              <span class="role-chip" :class="u.role">{{ t(u.role) }}</span>
            </td>
            <td>
              <span class="tag" :class="u.enabled ? 'ok' : 'soft'">{{ u.enabled ? t('enabled') : t('disabled') }}</span>
            </td>
            <td :title="u.last_login_at">{{ u.last_login_at ? ago(u.last_login_at) : t('never') }}</td>
            <td class="acts">
              <button class="btn-ghost" :title="t('Edit')" :aria-label="t('Edit') + ' ' + u.username" @click="edit = u">
                <Pencil :size="13" />
              </button>
              <button
                class="btn-ghost text-err"
                :disabled="u.id === session.user.id"
                :title="u.id === session.user.id ? t('You cannot delete your own account') : t('Delete')"
                :aria-label="t('Delete') + ' ' + u.username"
                @click="remove(u)"
              >
                <Trash2 :size="13" />
              </button>
            </td>
          </tr>
        </tbody>
      </table>
      <EmptyState v-else :icon="Users" :text="t('No user yet')" />
    </div>
    <UserDialog v-if="edit !== undefined" :user="edit" @close="edit = undefined" @saved="load" />
  </div>
</template>
