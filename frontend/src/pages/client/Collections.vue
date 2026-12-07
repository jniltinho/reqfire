<script setup>
// Shared collections: a tree of folders and saved requests. A collection or a folder holds an authorization and
// headers its requests inherit; their secrets are stored encrypted and bound to hosts. Drag an item to move it.
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import {
  Plus,
  FolderPlus,
  FilePlus,
  Folder,
  FolderOpen,
  FolderTree,
  Copy,
  Trash2,
  Save,
  ExternalLink,
  Play,
  Upload,
  Download,
  ChevronRight,
} from 'lucide-vue-next'
import { api, can, download } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'
import { askConfirm } from '../../dialogs'
import { loadTabs, openItem } from '../../clientStore'
import AuthEditor from '../../components/client/AuthEditor.vue'
import KeyValueTable from '../../components/client/KeyValueTable.vue'
import Tabs from '../../components/Tabs.vue'
import ImportDialog from '../../components/client/ImportDialog.vue'
import RunPanel from '../../components/client/RunPanel.vue'

const router = useRouter()
const colls = ref([])
const coll = ref(0)
const tree = ref([])
const sel = ref(null) // the item being edited (a copy)
const section = ref('auth')
const hosts = ref('')
const busy = ref(false)
const fields = ref({})
const closed = ref(new Set())
const drag = ref(null)
const dropOn = ref(null)
const showImport = ref(false)
const running = ref(null)
const manage = computed(() => can('manage'))

onMounted(async () => {
  loadTabs()
  await loadColls()
})
async function loadColls(keep) {
  colls.value = await api.get('/client/collections')
  if (keep) coll.value = keep
  else if (!colls.value.find((c) => c.id === coll.value)) coll.value = colls.value[0]?.id || 0
  await loadTree()
}
async function loadTree() {
  tree.value = coll.value ? await api.get('/client/collections/' + coll.value + '/tree') : []
}
watch(coll, async () => {
  sel.value = null
  await loadTree()
})

// the tree as indented rows, folders first then requests, in their order
const rows = computed(() => {
  const by = {}
  for (const x of tree.value.slice(1)) (by[x.parent_id] ||= []).push(x)
  for (const k in by) by[k].sort((a, b) => a.position - b.position)
  const out = []
  const walk = (id, depth) => {
    for (const x of by[id] || []) {
      out.push({ ...x, depth })
      if (x.kind === 'folder' && !closed.value.has(x.id)) walk(x.id, depth + 1)
    }
  }
  walk(coll.value, 0)
  return out
})
const root = computed(() => tree.value[0])

async function pick(x) {
  if (x.kind === 'rest' || x.kind === 'graphql') {
    sel.value = null
    return open(x)
  }
  const v = await api.get('/client/items/' + x.id)
  sel.value = {
    ...v,
    auth: v.auth || { type: x.kind === 'collection' ? 'none' : 'inherit' },
    headers: (v.headers || []).map((h) => ({ ...h })),
  }
  hosts.value = [...new Set(Object.values(v.secrets || {}).flat())].join(', ')
  fields.value = {}
}
function open(x) {
  api
    .get('/client/items/' + x.id)
    .then((v) => {
      openItem(v)
      router.push('/client/' + (v.kind === 'graphql' ? 'graphql' : 'rest'))
    })
    .catch(toast.error)
}
function toggle(x) {
  const s = new Set(closed.value)
  if (s.has(x.id)) s.delete(x.id)
  else s.add(x.id)
  closed.value = s
}

async function create(kind, parent) {
  const name = kind === 'collection' ? t('New collection') : kind === 'folder' ? t('New folder') : t('New request')
  try {
    const body = { kind, name, parent_id: kind === 'collection' ? null : parent || coll.value }
    if (kind === 'rest') body.request = { method: 'GET', url: '', auth: { type: 'inherit' } }
    const v = await api.post('/client/items', body)
    if (kind === 'collection') {
      await loadColls(v.id)
      await pick(v)
    } else {
      await loadTree()
      if (kind === 'folder') await pick(v)
      else open(v)
    }
  } catch (e) {
    toast.error(e)
  }
}
async function save() {
  const x = sel.value
  busy.value = true
  fields.value = {}
  const hostList = hosts.value
    .split(/[\s,]+/)
    .map((h) => h.trim())
    .filter(Boolean)
  const hs = {}
  if (hostList.length) {
    for (const s of ['auth.token', 'auth.password', 'auth.value']) hs[s] = hostList
    for (const h of x.headers) if (h.secret || h.stored) hs['header.' + h.name.toLowerCase()] = hostList
  }
  try {
    const v = await api.put('/client/items/' + x.id, {
      kind: x.kind,
      name: x.name,
      description: x.description,
      auth: x.auth,
      headers: x.headers,
      hosts: hs,
      updated_at: x.updated_at,
    })
    toast.success(t('Saved'))
    await loadColls(x.kind === 'collection' ? x.id : coll.value)
    await pick(v)
  } catch (e) {
    fields.value = e.fields || {}
    toast.error(e)
  } finally {
    busy.value = false
  }
}
// requestsUnder counts the requests anywhere below an item, from the loaded tree (an item read alone has no count)
function requestsUnder(id) {
  const by = {}
  for (const x of tree.value) if (x.parent_id) (by[x.parent_id] ||= []).push(x)
  let n = 0
  const walk = (p) => {
    for (const x of by[p] || []) {
      if (x.kind === 'folder') walk(x.id)
      else n++
    }
  }
  walk(id)
  return n
}
async function remove(x) {
  const n = requestsUnder(x.id)
  const msg =
    x.kind === 'rest' || x.kind === 'graphql'
      ? t('Delete the request {name}?', { name: x.name })
      : t('Delete {name} and the {n} requests inside it?', { name: x.name, n })
  if (!(await askConfirm(msg, { danger: true, ok: t('Delete') }))) return
  try {
    await api.del('/client/items/' + x.id)
    if (sel.value?.id === x.id) sel.value = null
    toast.success(t('Deleted'))
    if (x.kind === 'collection') await loadColls()
    else await loadTree()
  } catch (e) {
    toast.error(e)
  }
}
async function duplicate(x) {
  try {
    const v = await api.post('/client/items/' + x.id + '/duplicate')
    if (x.kind === 'collection') await loadColls(v.id)
    else await loadTree()
  } catch (e) {
    toast.error(e)
  }
}

// drag and drop: onto a folder (or the collection) moves inside it at the end; onto a request moves before it
function dragStart(e, x) {
  if (!manage.value) return
  drag.value = x
  e.dataTransfer.effectAllowed = 'move'
  e.dataTransfer.setData('text/plain', String(x.id))
}
function isInside(target, item) {
  let p = target
  const byId = Object.fromEntries(tree.value.map((x) => [x.id, x]))
  while (p) {
    if (p.id === item.id) return true
    p = byId[p.parent_id]
  }
  return false
}
function dragOver(e, x) {
  if (!drag.value || isInside(x, drag.value)) return
  e.preventDefault()
  dropOn.value = x.id
}
async function drop(e, x) {
  const it = drag.value
  drag.value = dropOn.value = null
  if (!it || isInside(x, it)) return
  const into = x.kind === 'folder' || x.kind === 'collection'
  const parent = into ? x.id : x.parent_id
  const siblings = tree.value.filter((y) => y.parent_id === parent && y.id !== it.id)
  const position = into
    ? siblings.length
    : Math.max(
        0,
        siblings.findIndex((y) => y.id === x.id),
      )
  try {
    await api.post('/client/items/' + it.id + '/move', { parent_id: parent, position })
    await loadTree()
  } catch (err) {
    toast.error(err)
  }
}
function keyMove(e, x) {
  // keyboard alternative to dragging: Alt+↑/↓ moves among the siblings
  if (!manage.value || !e.altKey || !['ArrowUp', 'ArrowDown'].includes(e.key)) return
  e.preventDefault()
  const sib = tree.value.filter((y) => y.parent_id === x.parent_id).sort((a, b) => a.position - b.position)
  const i = sib.findIndex((y) => y.id === x.id)
  const j = e.key === 'ArrowUp' ? i - 1 : i + 1
  if (j < 0 || j >= sib.length) return
  api
    .post('/client/items/' + x.id + '/move', { parent_id: x.parent_id, position: j })
    .then(loadTree)
    .catch(toast.error)
}
function exportColl(fmt) {
  download('/client/collections/' + coll.value + '/export?format=' + fmt, 'collection.json').catch(toast.error)
}
const sections = [
  { id: 'auth', label: 'Authorization' },
  { id: 'headers', label: 'Headers' },
  { id: 'about', label: 'Description' },
]
</script>

<template>
  <div class="page">
    <div class="page-head">
      <h1>{{ t('Collections') }}</h1>
      <span class="sub">{{ t('Saved requests shared by the team, in folders; folders pass their authorization and headers on.') }}</span>
      <div class="acts">
        <button v-if="manage" type="button" class="btn-ghost" @click="showImport = true"><Upload :size="14" />{{ t('Import') }}</button>
        <button v-if="manage" type="button" class="btn" @click="create('collection')"><Plus :size="14" />{{ t('New collection') }}</button>
      </div>
    </div>
    <div v-if="!colls.length" class="card empty">
      <FolderTree :size="28" />
      <p>{{ t('No collection yet.') }}</p>
      <p v-if="manage" class="hint">
        {{ t('Create one, import a Postman, OpenAPI, Hoppscotch, cURL or HTTPie file, or save a request from the REST page.') }}
      </p>
    </div>
    <div v-else class="cc-split">
      <div class="card cc-tree">
        <div class="flex items-center gap-2 p-2">
          <select v-model.number="coll" class="inp" :aria-label="t('Collection')">
            <option v-for="c in colls" :key="c.id" :value="c.id">{{ c.name }} ({{ c.requests }})</option>
          </select>
        </div>
        <div v-if="root" class="flex flex-wrap gap-1 px-2 pb-2">
          <button v-if="manage" type="button" class="btn-ghost" :title="t('New folder')" @click="create('folder')">
            <FolderPlus :size="14" />
          </button>
          <button v-if="manage" type="button" class="btn-ghost" :title="t('New request')" @click="create('rest')">
            <FilePlus :size="14" />
          </button>
          <button v-if="can('operate')" type="button" class="btn-ghost" :title="t('Run the collection')" @click="running = root">
            <Play :size="14" />
          </button>
          <button type="button" class="btn-ghost" :title="t('Export (Postman)')" @click="exportColl('postman')">
            <Download :size="14" />
          </button>
          <button
            type="button"
            class="btn-ghost text-[11px]!"
            :title="t('Export (Hoppscotch)')"
            :aria-label="t('Export (Hoppscotch)')"
            @click="exportColl('hoppscotch')"
          >
            <Download :size="14" />H
          </button>
          <button type="button" class="btn-ghost" :title="t('Collection settings')" @click="pick(root)">{{ t('Settings') }}</button>
        </div>
        <ul
          class="cc-list"
          role="tree"
          :aria-label="t('Collection')"
          @dragover="root && dragOver($event, root)"
          @drop="root && drop($event, root)"
        >
          <li
            v-for="x in rows"
            :key="x.id"
            role="treeitem"
            :aria-level="x.depth + 1"
            :aria-selected="sel?.id === x.id"
            :aria-expanded="x.kind === 'folder' ? !closed.has(x.id) : undefined"
            class="cc-row"
            :class="{ on: sel?.id === x.id, drop: dropOn === x.id }"
            :style="{ paddingLeft: 8 + x.depth * 16 + 'px' }"
            :draggable="manage"
            tabindex="0"
            @dragstart="dragStart($event, x)"
            @dragover.stop="dragOver($event, x)"
            @dragleave="dropOn = null"
            @drop.stop="drop($event, x)"
            @keydown.enter="pick(x)"
            @keydown="keyMove($event, x)"
          >
            <button v-if="x.kind === 'folder'" type="button" class="cc-caret" :aria-label="t('Open or close')" @click="toggle(x)">
              <ChevronRight :size="12" :class="{ 'rotate-90': !closed.has(x.id) }" />
            </button>
            <span v-else class="cc-caret" />
            <button type="button" class="cc-name" @click="pick(x)">
              <component :is="closed.has(x.id) ? Folder : FolderOpen" v-if="x.kind === 'folder'" :size="14" />
              <span v-else class="cc-m" :data-m="x.request?.method || (x.kind === 'graphql' ? 'GQL' : 'GET')">{{
                x.kind === 'graphql' ? 'GQL' : x.request?.method || 'GET'
              }}</span>
              <span class="truncate">{{ x.name }}</span>
              <small v-if="x.kind === 'folder'" class="text-fg-muted">{{ x.requests }}</small>
            </button>
            <span class="cc-acts">
              <button v-if="x.kind === 'folder' && can('operate')" type="button" :title="t('Run the folder')" @click="running = x">
                <Play :size="12" />
              </button>
              <button v-if="x.kind === 'folder' && manage" type="button" :title="t('New request')" @click="create('rest', x.id)">
                <FilePlus :size="12" />
              </button>
              <button v-if="manage" type="button" :title="t('Duplicate')" @click="duplicate(x)"><Copy :size="12" /></button>
              <button v-if="manage" type="button" :title="t('Delete')" @click="remove(x)"><Trash2 :size="12" /></button>
            </span>
          </li>
        </ul>
        <p v-if="root && !rows.length" class="hint p-3">{{ t('This collection is empty.') }}</p>
        <p v-if="manage" class="hint px-3 pb-2">{{ t('Drag to move; Alt+↑/↓ also moves the focused item.') }}</p>
      </div>
      <div class="card cc-edit">
        <RunPanel v-if="running" :item="running" @close="running = null" />
        <template v-else-if="sel">
          <form class="flex h-full flex-col" @submit.prevent="save">
            <div class="flex items-center gap-2 p-3">
              <input v-model="sel.name" class="inp text-[15px]! font-semibold" :disabled="!manage" :aria-label="t('Name')" />
              <button v-if="manage" class="btn" :disabled="busy"><Save :size="14" />{{ t('Save') }}</button>
              <button
                v-if="manage && sel.kind !== 'collection'"
                type="button"
                class="btn-ghost"
                :title="t('Delete')"
                :aria-label="t('Delete')"
                @click="remove(sel)"
              >
                <Trash2 :size="14" />
              </button>
              <button
                v-if="manage && sel.kind === 'collection'"
                type="button"
                class="btn-ghost"
                :title="t('Delete')"
                :aria-label="t('Delete')"
                @click="remove(sel)"
              >
                <Trash2 :size="14" />
              </button>
            </div>
            <p v-if="fields.name" class="err-text px-3">{{ fields.name }}</p>
            <div class="px-3"><Tabs v-model="section" :tabs="sections" /></div>
            <div class="flex-1 overflow-auto p-3">
              <template v-if="section === 'auth'">
                <AuthEditor :auth="sel.auth" :inherit="sel.kind !== 'collection'" :disabled="!manage" />
              </template>
              <KeyValueTable v-else-if="section === 'headers'" :rows="sel.headers" secrets name-placeholder="Header" :disabled="!manage" />
              <textarea v-else v-model="sel.description" class="inp h-40!" :disabled="!manage" />
              <div v-if="section !== 'about'" class="mt-4 max-w-[720px]">
                <label class="lbl">{{ t('Hosts the secrets may be sent to') }}</label>
                <input
                  v-model="hosts"
                  class="inp"
                  :aria-label="t('Hosts the secrets may be sent to')"
                  placeholder="api.example.org, *.example.org"
                  :disabled="!manage"
                />
                <p class="hint">
                  {{ t('Secrets of this level are stored encrypted, shown as "stored", and refused for any other host.') }}
                </p>
                <p v-for="(m, k) in fields" v-show="k !== 'name'" :key="k" class="err-text">{{ k }}: {{ m }}</p>
              </div>
            </div>
          </form>
        </template>
        <div v-else class="empty">
          <p>{{ t('Pick a folder to edit what its requests inherit, or a request to open it.') }}</p>
        </div>
      </div>
    </div>
    <ImportDialog v-if="showImport" @close="showImport = false" @imported="(id) => loadColls(id)" />
  </div>
</template>

<style scoped>
.cc-split {
  flex: 1 1 auto;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(280px, 380px) minmax(0, 1fr);
  gap: 12px;
}
.cc-tree,
.cc-edit {
  display: flex;
  flex-direction: column;
  min-height: 0;
  overflow: hidden;
}
.cc-list {
  flex: 1;
  overflow: auto;
  padding: 2px 4px 8px;
}
.cc-row {
  display: flex;
  align-items: center;
  gap: 2px;
  border-radius: var(--r);
  font-size: 13px;
}
.cc-row:hover,
.cc-row:focus-visible {
  background: var(--color-row-hover);
}
.cc-row.on {
  background: var(--color-selection);
}
.cc-row.drop {
  outline: 2px dashed var(--color-accent);
}
.cc-caret {
  width: 16px;
  display: inline-flex;
  justify-content: center;
  cursor: pointer;
}
.cc-name {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: 1;
  min-width: 0;
  padding: 4px 2px;
  text-align: left;
  cursor: pointer;
}
.cc-m {
  font-size: 9px;
  font-weight: 700;
  width: 34px;
  flex: none;
}
.cc-m[data-m='GET'] {
  color: #1a8a4a;
}
.cc-m[data-m='POST'] {
  color: #b7791f;
}
.cc-m[data-m='PUT'],
.cc-m[data-m='PATCH'] {
  color: #2b6cb0;
}
.cc-m[data-m='DELETE'] {
  color: #c53030;
}
.cc-m[data-m='GQL'] {
  color: #d53f8c;
}
.cc-acts {
  display: none;
  gap: 4px;
  padding-right: 4px;
}
.cc-acts button {
  padding: 2px;
  cursor: pointer;
  opacity: 0.7;
}
.cc-acts button:hover {
  opacity: 1;
}
.cc-row:hover .cc-acts,
.cc-row:focus-within .cc-acts {
  display: flex;
}
@media (max-width: 900px) {
  .cc-split {
    grid-template-columns: 1fr;
  }
}
</style>
