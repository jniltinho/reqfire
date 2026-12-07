<script setup>
import { computed, onMounted, ref } from 'vue'
import { KeyRound, Plus, Trash2 } from 'lucide-vue-next'
import { api } from '../api'
import { t } from '../i18n'
import { dt, ago } from '../format'
import { toast } from '../toasts'
import { askConfirm } from '../dialogs'
import EmptyState from '../components/EmptyState.vue'
import TokenDialog from '../components/dialogs/TokenDialog.vue'
import TokenSecretDialog from '../components/dialogs/TokenSecretDialog.vue'

const list = ref([])
const creating = ref(false)
const secret = ref('')
const tokenHelp = computed(() =>
  t(
    'A token acts with your role. Programs send it in the header Authorization: Bearer <token>; the command line uses --server URL --token TOKEN. Revoke a token when it is no longer used.',
  ),
)
const load = async () => (list.value = await api.get('/tokens'))
onMounted(load)
async function revoke(x) {
  if (
    !(await askConfirm(t('Revoke the token {name}? Programs using it stop working.', { name: x.name }), { ok: t('Revoke'), danger: true }))
  )
    return
  try {
    await api.del('/tokens/' + x.id)
    toast.success(t('Token revoked'))
    load()
  } catch (e) {
    toast.error(e)
  }
}
const created = (tok) => {
  secret.value = tok
  load()
}
</script>

<template>
  <div class="page">
    <div class="page-head">
      <h1>{{ t('API tokens') }}</h1>
      <span class="sub">{{ t('Keys for scripts and automations to use the console as you') }}</span>
      <div class="acts">
        <button class="btn" @click="creating = true"><Plus :size="14" />{{ t('New token') }}</button>
      </div>
    </div>
    <details class="card px-3 py-2 text-[12px]">
      <summary class="cursor-pointer font-semibold text-fg-strong">{{ t('Learn more') }}</summary>
      <p class="mt-2 text-fg-muted">{{ tokenHelp }}</p>
    </details>
    <div class="table-box page-fill fit-content">
      <table v-if="list.length" class="grid-t w-full">
        <thead>
          <tr>
            <th>{{ t('Name') }}</th>
            <th>{{ t('Prefix') }}</th>
            <th>{{ t('Created') }}</th>
            <th>{{ t('Expires') }}</th>
            <th>{{ t('Last used') }}</th>
            <th>{{ t('Status') }}</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="x in list" :key="x.id">
            <td class="col-name">{{ x.name }}</td>
            <td class="code">{{ x.prefix }}…</td>
            <td :title="dt(x.created_at)">{{ ago(x.created_at) }}</td>
            <td>{{ x.expires_at ? dt(x.expires_at) : t('never') }}</td>
            <td :title="x.last_used_at ? dt(x.last_used_at) : ''">{{ x.last_used_at ? ago(x.last_used_at) : t('never') }}</td>
            <td>
              <span class="tag" :class="x.revoked ? 'err' : 'ok'">{{ x.revoked ? t('revoked') : t('active') }}</span>
            </td>
            <td class="acts">
              <button
                v-if="!x.revoked"
                class="btn-ghost text-err"
                :title="t('Revoke')"
                :aria-label="t('Revoke') + ' ' + x.name"
                @click="revoke(x)"
              >
                <Trash2 :size="13" />
              </button>
            </td>
          </tr>
        </tbody>
      </table>
      <EmptyState v-else :icon="KeyRound" :text="t('No token yet. Create one to let a script or the command line use the console.')">
        <button class="btn" @click="creating = true"><Plus :size="14" />{{ t('Create token') }}</button>
      </EmptyState>
    </div>
    <TokenDialog v-if="creating" @close="creating = false" @created="created" />
    <TokenSecretDialog v-if="secret" :token="secret" @close="secret = ''" />
  </div>
</template>
