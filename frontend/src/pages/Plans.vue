<script setup>
import { onMounted, ref } from 'vue'
import { Download, FileJson, Pencil, Play, Plus, Trash2, Upload } from 'lucide-vue-next'
import { useRouter } from 'vue-router'
import { api, can } from '../api'
import { t } from '../i18n'
import { dt } from '../format'
import { toast } from '../toasts'
import { askConfirm } from '../dialogs'
import PlanDialog from '../components/dialogs/PlanDialog.vue'
import EmptyState from '../components/EmptyState.vue'

const router = useRouter()
const list = ref([])
const edit = ref(undefined)
const loaded = ref(false)
const load = async () => {
  list.value = await api.get('/plans')
  loaded.value = true
}
onMounted(load)

const entries = (p) => {
  try {
    return JSON.parse(p.document).entries?.length || 0
  } catch {
    return 0
  }
}
async function run(p) {
  if (!(await askConfirm(t('Queue the {n} runs of the plan {name}?', { n: entries(p), name: p.name }), { ok: t('Run') }))) return
  try {
    const r = await api.post(`/plans/${p.id}/run`, {})
    toast.success(t('{n} runs queued', { n: r.runs.length }))
    router.push('/runs?group=' + r.group)
  } catch (e) {
    toast.error(e)
  }
}
async function remove(p) {
  if (!(await askConfirm(t('Delete the plan {name}?', { name: p.name }), { ok: t('Delete'), danger: true }))) return
  try {
    await api.del('/plans/' + p.id)
    toast.success(t('Plan deleted'))
    load()
  } catch (e) {
    toast.error(e)
  }
}
function exp(p) {
  const url = URL.createObjectURL(new Blob([p.document], { type: 'application/json' }))
  Object.assign(document.createElement('a'), { href: url, download: p.name + '.json' }).click()
}
async function imp(e) {
  const file = e.target.files[0]
  if (!file) return
  const text = await file.text()
  try {
    const head = JSON.parse(text)
    const ex = list.value.find((p) => p.name === head.name)
    if (ex) await api.put('/plans/' + ex.id, { document: text })
    else await api.post('/plans', { document: text })
    toast.success(t('Plan {name} imported', { name: head.name }))
    load()
  } catch (err) {
    toast.error(err)
  }
  e.target.value = ''
}
</script>

<template>
  <div class="page">
    <div class="page-head">
      <h1>{{ t('Plans') }}</h1>
      <span class="sub">{{ t('A plan is a list of tests run one after the other (APIs, users, durations and pass criteria).') }}</span>
      <div v-if="can('manage')" class="acts">
        <label class="btn-ghost cursor-pointer"
          ><Upload :size="14" />{{ t('Import JSON') }}<input type="file" accept=".json" class="hidden" @change="imp"
        /></label>
        <button class="btn" @click="edit = null"><Plus :size="14" />{{ t('New plan') }}</button>
      </div>
    </div>
    <div class="table-box page-fill">
      <table class="grid-t w-full">
        <thead>
          <tr>
            <th>{{ t('Name') }}</th>
            <th>{{ t('Description') }}</th>
            <th class="num">{{ t('Tests') }}</th>
            <th class="num col-2xl">{{ t('Version') }}</th>
            <th>{{ t('Changed') }}</th>
            <th class="acts">
              <span class="sr-only">{{ t('Actions') }}</span>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="p in list" :key="p.id">
            <td class="col-name">{{ p.name }}</td>
            <td>
              <span v-if="p.description">{{ p.description }}</span
              ><span v-else class="muted">—</span>
            </td>
            <td class="num">{{ entries(p) }}</td>
            <td class="num col-2xl">{{ p.version }}</td>
            <td>{{ dt(p.updated_at) }}</td>
            <td class="acts">
              <button v-if="can('operate')" class="btn-ghost" :title="t('Run every test of the plan')" @click="run(p)">
                <Play :size="13" />{{ t('Execute') }}
              </button>
              <button v-if="can('manage')" class="btn-ghost" :title="t('Edit')" @click="edit = p">
                <Pencil :size="13" />{{ t('Edit') }}
              </button>
              <button class="btn-ghost" :title="t('Export (JSON)')" :aria-label="t('Export (JSON)')" @click="exp(p)">
                <Download :size="13" />
              </button>
              <button v-if="can('manage')" class="btn-ghost text-err" :title="t('Delete')" :aria-label="t('Delete')" @click="remove(p)">
                <Trash2 :size="13" />
              </button>
            </td>
          </tr>
          <tr v-if="loaded && !list.length">
            <td colspan="6" class="p-0!">
              <EmptyState :icon="FileJson" :text="t('No plan yet')">
                <button v-if="can('manage')" class="btn" @click="edit = null"><Plus :size="14" />{{ t('New plan') }}</button>
              </EmptyState>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <PlanDialog v-if="edit !== undefined" :plan="edit" @close="edit = undefined" @saved="load" />
  </div>
</template>
