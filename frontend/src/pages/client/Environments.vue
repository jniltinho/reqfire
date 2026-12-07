<script setup>
// Environments: the global one (always active) and named ones a tab picks. A secret variable is stored encrypted,
// shown as "stored", never sent back to the browser, and only sent to the hosts it is bound to.
import { computed, onMounted, ref } from 'vue'
import { Plus, Copy, Trash2, Save, Lock, Globe2 } from 'lucide-vue-next'
import { api, can, download } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'
import { askConfirm } from '../../dialogs'
import { loadEnvs, store } from '../../clientStore'
import ImportDialog from '../../components/client/ImportDialog.vue'

const sel = ref(0)
const env = ref(null)
const busy = ref(false)
const fields = ref({})
const showImport = ref(false)
const manage = computed(() => can('manage'))

onMounted(async () => {
  await loadEnvs()
  await pick(store.envs.find((e) => e.global)?.id || store.envs[0]?.id)
})
async function pick(id) {
  if (!id) return
  sel.value = id
  const v = await api.get('/client/environments/' + id)
  env.value = { ...v, variables: v.variables.map((x) => ({ ...x, hostsText: (x.hosts || []).join(', ') })) }
  fields.value = {}
}
async function create() {
  try {
    let name = t('New environment')
    for (let i = 2; store.envs.some((e) => e.name === name); i++) name = t('New environment') + ' ' + i
    const v = await api.post('/client/environments', { name, variables: [{ name: 'base_url', value: 'https://' }] })
    await loadEnvs()
    await pick(v.id)
  } catch (e) {
    toast.error(e)
  }
}
async function save() {
  busy.value = true
  fields.value = {}
  try {
    const body = {
      name: env.value.name,
      variables: env.value.variables
        .filter((x) => x.name.trim())
        .map((x) => ({
          name: x.name.trim(),
          value: x.stored && x.secret ? '' : x.value,
          secret: !!x.secret,
          stored: !!x.stored,
          hosts: x.hostsText
            .split(/[\s,]+/)
            .map((h) => h.trim())
            .filter(Boolean),
          description: x.description || '',
        })),
    }
    await api.put('/client/environments/' + env.value.id, body)
    toast.success(t('Saved'))
    await loadEnvs()
    await pick(env.value.id)
  } catch (e) {
    fields.value = e.fields || {}
    toast.error(e)
  } finally {
    busy.value = false
  }
}
async function remove() {
  if (!(await askConfirm(t('Delete the environment {name}?', { name: env.value.name }), { danger: true, ok: t('Delete') }))) return
  try {
    await api.del('/client/environments/' + env.value.id)
    await loadEnvs()
    await pick(store.envs[0]?.id)
  } catch (e) {
    toast.error(e)
  }
}
async function duplicate() {
  try {
    const v = await api.post('/client/environments/' + env.value.id + '/duplicate')
    await loadEnvs()
    await pick(v.id)
  } catch (e) {
    toast.error(e)
  }
}
function exportEnv(fmt) {
  download('/client/environments/' + env.value.id + '/export?format=' + fmt, 'environment.json').catch(toast.error)
}
const add = () => env.value.variables.push({ name: '', value: '', secret: false, stored: false, hostsText: '', description: '' })
function retype(x) {
  x.stored = false
  x.value = ''
}
</script>

<template>
  <div class="page">
    <div class="page-head">
      <h1>{{ t('Environments') }}</h1>
      <span class="sub">{{
        t('Variables used as {name} in requests; the global environment always applies, a named one when a tab picks it.', {
          name: '{' + '{name}' + '}',
        })
      }}</span>
      <div class="acts">
        <button v-if="manage" type="button" class="btn-ghost" @click="showImport = true">{{ t('Import') }}</button>
        <button v-if="manage" type="button" class="btn" @click="create"><Plus :size="14" />{{ t('New environment') }}</button>
      </div>
    </div>
    <div class="ev-split">
      <div class="card ev-list" role="listbox" :aria-label="t('Environments')">
        <button
          v-for="e in store.envs"
          :key="e.id"
          type="button"
          role="option"
          :aria-selected="sel === e.id"
          class="ev-item"
          :class="{ on: sel === e.id }"
          @click="pick(e.id)"
        >
          <Globe2 v-if="e.global" :size="14" />{{ e.global ? t('Global') : e.name }}
          <small class="ml-auto text-fg-muted">{{ e.variables.length }}</small>
        </button>
      </div>
      <form v-if="env" class="card ev-edit" @submit.prevent="save">
        <div class="flex flex-wrap items-center gap-2 p-3">
          <input v-model="env.name" class="inp w-72! font-semibold" :disabled="!manage || env.global" :aria-label="t('Name')" />
          <span v-if="env.global" class="tag soft">{{ t('always active') }}</span>
          <span class="ml-auto" />
          <button v-if="manage" class="btn" :disabled="busy"><Save :size="14" />{{ t('Save') }}</button>
          <button type="button" class="btn-ghost" :title="t('Export')" @click="exportEnv('postman')">{{ t('Export') }}</button>
          <button v-if="manage" type="button" class="btn-ghost" :title="t('Duplicate')" @click="duplicate"><Copy :size="14" /></button>
          <button v-if="manage && !env.global" type="button" class="btn-ghost" :title="t('Delete')" @click="remove">
            <Trash2 :size="14" />
          </button>
        </div>
        <p v-if="fields.name" class="err-text px-3">{{ fields.name }}</p>
        <div class="flex-1 overflow-auto px-3 pb-3">
          <table class="grid-t w-full">
            <thead>
              <tr>
                <th>{{ t('Variable') }}</th>
                <th>{{ t('Value') }}</th>
                <th>{{ t('Secret') }}</th>
                <th>{{ t('Hosts (secrets)') }}</th>
                <th>{{ t('Description') }}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              <tr v-for="(x, i) in env.variables" :key="i">
                <td>
                  <input v-model="x.name" class="inp code" :disabled="!manage" spellcheck="false" :aria-label="t('Variable')" />
                  <p v-if="fields['variables.' + i]" class="err-text">{{ fields['variables.' + i] }}</p>
                </td>
                <td>
                  <button
                    v-if="x.secret && x.stored"
                    type="button"
                    class="inp flex items-center gap-2 text-fg-muted"
                    :disabled="!manage"
                    @click="retype(x)"
                  >
                    <Lock :size="12" />{{ t('stored') }}
                  </button>
                  <input
                    v-else
                    v-model="x.value"
                    class="inp code"
                    :type="x.secret ? 'password' : 'text'"
                    :disabled="!manage"
                    spellcheck="false"
                    :aria-label="t('Value')"
                  />
                </td>
                <td class="text-center"><input v-model="x.secret" type="checkbox" :disabled="!manage" :aria-label="t('Secret')" /></td>
                <td>
                  <input
                    v-model="x.hostsText"
                    class="inp"
                    :disabled="!manage || !x.secret"
                    :aria-label="t('Hosts (secrets)')"
                    :placeholder="x.secret ? 'api.example.org' : ''"
                  />
                </td>
                <td><input v-model="x.description" class="inp" :disabled="!manage" :aria-label="t('Description')" /></td>
                <td>
                  <button v-if="manage" type="button" class="btn-ghost" :title="t('Delete')" @click="env.variables.splice(i, 1)">
                    <Trash2 :size="13" />
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
          <button v-if="manage" type="button" class="btn-ghost mt-2" @click="add"><Plus :size="13" />{{ t('Add variable') }}</button>
          <p class="hint mt-3">
            {{ t('A secret with no host is bound to the host of base_url. Captures write here when this environment is active.') }}
          </p>
          <p v-for="(m, k) in fields" v-show="k !== 'name' && !k.startsWith('variables.')" :key="k" class="err-text">{{ k }}: {{ m }}</p>
        </div>
      </form>
    </div>
    <ImportDialog v-if="showImport" environments @close="showImport = false" @imported="loadEnvs" />
  </div>
</template>

<style scoped>
.ev-split {
  flex: 1 1 auto;
  min-height: 0;
  display: grid;
  grid-template-columns: 240px minmax(0, 1fr);
  gap: 12px;
}
.ev-list {
  display: flex;
  flex-direction: column;
  padding: 6px;
  gap: 2px;
  overflow: auto;
}
.ev-item {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 6px 8px;
  border-radius: var(--r);
  text-align: left;
  cursor: pointer;
  font-size: 13px;
}
.ev-item:hover {
  background: var(--color-row-hover);
}
.ev-item.on {
  background: var(--color-selection);
}
.ev-edit {
  display: flex;
  flex-direction: column;
  min-height: 0;
}
</style>
