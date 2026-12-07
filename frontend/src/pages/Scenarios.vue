<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Copy, Download, FileUp, FlaskConical, Layers, MoreHorizontal, Pencil, Play, Plus, Trash2 } from 'lucide-vue-next'
import { api, can } from '../api'
import { t } from '../i18n'
import { toast } from '../toasts'
import { askConfirm } from '../dialogs'
import EmptyState from '../components/EmptyState.vue'
import ScenarioDialog from '../components/dialogs/ScenarioDialog.vue'
import ImportRequestsDialog from '../components/dialogs/ImportRequestsDialog.vue'

const router = useRouter()
const list = ref([])
const types = ref([])
const conns = ref([])
const edit = ref(undefined) // undefined: closed, null: new, object: edit
const importing = ref(false)
const typeFilter = ref('')
const loaded = ref(false)

async function load() {
  list.value = await api.get('/scenarios' + (typeFilter.value ? '?type=' + typeFilter.value : ''))
  loaded.value = true
}
onMounted(async () => {
  types.value = await api.get('/scenario-types')
  conns.value = await api.get('/connections').catch(() => [])
  load()
})
async function remove(s) {
  if (!(await askConfirm(t('Delete the scenario {name}?', { name: s.name }), { ok: t('Delete'), danger: true }))) return
  try {
    await api.del('/scenarios/' + s.id)
    toast.success(t('Scenario deleted'))
    load()
  } catch (e) {
    toast.error(e)
  }
}
async function dup(s) {
  try {
    const c = await api.post(`/scenarios/${s.id}/duplicate`)
    toast.success(t('Copy {name} created', { name: c.name }))
    load()
  } catch (e) {
    toast.error(e)
  }
}
async function exp(s) {
  try {
    const doc = await api.get(`/scenarios/${s.id}/export`)
    const url = URL.createObjectURL(new Blob([JSON.stringify(doc, null, 2)], { type: 'application/json' }))
    Object.assign(document.createElement('a'), { href: url, download: s.name + '.json' }).click()
  } catch (e) {
    toast.error(e)
  }
}
const typeLabel = (id) => {
  const ty = types.value.find((x) => x.id === id)
  return ty ? ty.label : id
}
const authLabel = computed(() => ({ none: '—', bearer: t('Bearer token'), basic: t('Username and password'), cookie: t('Cookies') }))

// the "⋯" menu of a row: fixed to the window so the scrolling table never clips it
const menu = ref(null) // { s, top, right }
function openMenu(s, e) {
  if (menu.value?.s === s) return (menu.value = null)
  const r = e.currentTarget.getBoundingClientRect()
  const z = parseFloat(getComputedStyle(document.documentElement).zoom) || 1
  const below = window.innerHeight / z - r.bottom > 190
  menu.value = {
    s,
    right: window.innerWidth / z - r.right,
    top: below ? r.bottom + 4 : null,
    bottom: below ? null : window.innerHeight / z - r.top + 4,
  }
}
function act(fn) {
  const s = menu.value.s
  menu.value = null
  fn(s)
}
function outside(e) {
  if (menu.value && !e.target.closest('.sc-menu, .sc-more')) menu.value = null
}
function esc(e) {
  if (e.key === 'Escape') menu.value = null
}
onMounted(() => {
  document.addEventListener('pointerdown', outside)
  document.addEventListener('keydown', esc)
  window.addEventListener('resize', esc)
})
onUnmounted(() => {
  document.removeEventListener('pointerdown', outside)
  document.removeEventListener('keydown', esc)
  window.removeEventListener('resize', esc)
})
</script>

<template>
  <div class="page">
    <div class="page-head">
      <h1>{{ t('Scenarios') }}</h1>
      <span class="sub">{{ t('The APIs that can be tested: URL, body, authentication and checks.') }}</span>
      <div v-if="can('manage')" class="acts">
        <button class="btn-ghost" @click="importing = true"><FileUp :size="14" />{{ t('Import requests') }}</button>
        <button class="btn" @click="edit = null"><Plus :size="14" />{{ t('New scenario') }}</button>
      </div>
    </div>
    <div class="filters">
      <select v-model="typeFilter" class="inp w-52!" :aria-label="t('Type')" @change="load">
        <option value="">{{ t('All types') }}</option>
        <option v-for="ty in types" :key="ty.id" :value="ty.id">{{ ty.label }}</option>
      </select>
      <span class="text-[12px] text-fg-muted">{{ t('{n} scenarios', { n: list.length }) }}</span>
    </div>
    <div class="table-box page-fill">
      <table class="grid-t w-full">
        <thead>
          <tr>
            <th>{{ t('Name') }}</th>
            <th>{{ t('Type') }}</th>
            <th>{{ t('Request') }}</th>
            <th class="col-2xl">{{ t('Authentication') }}</th>
            <th class="num col-2xl">{{ t('Bodies') }}</th>
            <th class="col-2xl">{{ t('Checks') }}</th>
            <th>{{ t('Logs') }}</th>
            <th class="acts">
              <span class="sr-only">{{ t('Actions') }}</span>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="s in list" :key="s.id">
            <td class="col-name">
              {{ s.name }}
              <div class="text-[11px] font-normal text-fg-muted">{{ s.description }}</div>
            </td>
            <td>
              <span v-if="s.type" class="tag soft">{{ typeLabel(s.type) }}</span
              ><span v-else class="muted">—</span>
            </td>
            <td class="code col-trunc max-w-[28rem]" :title="s.method + ' ' + s.url">{{ s.method }} {{ s.url }}</td>
            <td class="col-2xl">
              {{ authLabel[s.auth_type] || s.auth_type }}<span v-if="s.cookies?.length" class="muted"> ({{ s.cookies.length }})</span>
            </td>
            <td class="num col-2xl">{{ s.variants.length }}</td>
            <td class="col-2xl text-[11px]">
              {{ s.expect || '2xx' }}<span v-if="s.assertions.length"> + {{ s.assertions.length }} {{ t('assertions') }}</span>
            </td>
            <td class="text-[11px]">
              <span v-if="s.log_connection">{{ s.log_connection }}</span
              ><span v-else class="muted">—</span>
            </td>
            <td class="acts">
              <button
                v-if="can('operate')"
                class="btn-ghost"
                :title="t('Run a test with this scenario')"
                @click="router.push('/run?scenario=' + s.name)"
              >
                <Play :size="13" />{{ t('Execute') }}
              </button>
              <button v-if="can('manage')" class="btn-ghost" :title="t('Edit')" @click="edit = s">
                <Pencil :size="13" />{{ t('Edit') }}
              </button>
              <button
                class="btn-ghost sc-more"
                :title="t('More actions')"
                :aria-label="t('More actions')"
                aria-haspopup="menu"
                :aria-expanded="menu?.s === s"
                @click="openMenu(s, $event)"
              >
                <MoreHorizontal :size="14" />
              </button>
            </td>
          </tr>
          <tr v-if="loaded && !list.length">
            <td colspan="8" class="p-0!">
              <EmptyState :icon="Layers" :text="t('No scenario yet: import a request file or create one.')">
                <button v-if="can('manage')" class="btn" @click="importing = true"><FileUp :size="14" />{{ t('Import requests') }}</button>
              </EmptyState>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <Teleport to="body">
      <div
        v-if="menu"
        class="sc-menu"
        role="menu"
        :style="{
          right: menu.right + 'px',
          top: menu.top != null ? menu.top + 'px' : 'auto',
          bottom: menu.bottom != null ? menu.bottom + 'px' : 'auto',
        }"
      >
        <button v-if="can('operate')" type="button" role="menuitem" @click="act((s) => router.push('/probe?scenario=' + s.name))">
          <FlaskConical :size="14" />{{ t('Send one request (probe)') }}
        </button>
        <button v-if="can('manage')" type="button" role="menuitem" @click="act(dup)"><Copy :size="14" />{{ t('Duplicate') }}</button>
        <button type="button" role="menuitem" @click="act(exp)"><Download :size="14" />{{ t('Export (JSON)') }}</button>
        <template v-if="can('manage')">
          <div class="sep" />
          <button type="button" role="menuitem" class="danger" @click="act(remove)"><Trash2 :size="14" />{{ t('Delete') }}</button>
        </template>
      </div>
    </Teleport>

    <ScenarioDialog v-if="edit !== undefined" :scenario="edit" :types="types" :conns="conns" @close="edit = undefined" @saved="load" />
    <ImportRequestsDialog v-if="importing" :conns="conns" @close="importing = false" @saved="load" />
  </div>
</template>

<style scoped>
.sc-menu {
  position: fixed;
  z-index: 70;
  min-width: 210px;
  padding: 4px 0;
  background: var(--color-surface);
  color: var(--color-fg);
  border: 1px solid var(--color-pop-line, var(--color-line));
  border-radius: var(--r-card, 5px);
  box-shadow: var(--shadow-pop);
  font-size: 13px;
}
.sc-menu button {
  display: flex;
  width: 100%;
  align-items: center;
  gap: 10px;
  padding: 7px 14px;
  text-align: left;
  cursor: pointer;
}
.sc-menu button:hover {
  background: var(--color-row-hover);
}
.sc-menu button svg {
  color: var(--color-fg-muted);
}
.sc-menu .danger,
.sc-menu .danger svg {
  color: var(--color-err);
}
.sc-menu .sep {
  height: 1px;
  margin: 4px 0;
  background: var(--color-line);
}
</style>
