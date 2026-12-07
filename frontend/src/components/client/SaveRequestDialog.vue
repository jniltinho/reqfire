<script setup>
// Save a tab into a collection or folder, with the hosts its typed secrets may be sent to.
import { computed, onMounted, ref } from 'vue'
import { api } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'
import Modal from '../Modal.vue'

const props = defineProps({ tab: { type: Object, required: true } })
const emit = defineEmits(['close', 'saved'])
const colls = ref([])
const parents = ref([])
const f = ref({ name: props.tab.name || '', collection: 0, parent: 0, newColl: '', hosts: '' })
const busy = ref(false)
const fields = ref({})

onMounted(async () => {
  colls.value = await api.get('/client/collections')
  if (colls.value.length) {
    f.value.collection = colls.value[0].id
    await loadParents()
  }
  try {
    const u = props.tab.request.url
    f.value.hosts = /^\s*\{\{/.test(u) ? '' : new URL(/:\/\//.test(u) ? u : 'http://' + u).hostname
  } catch {
    /* not a URL yet */
  }
})
async function loadParents() {
  parents.value = []
  if (!f.value.collection) return
  const tree = await api.get('/client/collections/' + f.value.collection + '/tree')
  const byParent = {}
  for (const x of tree.slice(1)) (byParent[x.parent_id] ||= []).push(x)
  const out = []
  const walk = (id, depth) => {
    for (const x of byParent[id] || []) {
      if (x.kind !== 'folder') continue
      out.push({ id: x.id, label: '  '.repeat(depth) + '📁 ' + x.name })
      walk(x.id, depth + 1)
    }
  }
  walk(f.value.collection, 1)
  parents.value = out
  f.value.parent = 0
}
// a typed secret needs the hosts it may go to
const hasTypedSecret = computed(() => {
  const r = props.tab.request
  const typed = (v) => v && !String(v).includes('{{')
  const a = r.auth || {}
  return (
    (!a.stored &&
      ((a.type === 'bearer' && typed(a.token)) || (a.type === 'basic' && typed(a.password)) || (a.type === 'apikey' && typed(a.value)))) ||
    (r.headers || []).some((h) => h.secret && !h.stored && typed(h.value))
  )
})
async function save() {
  busy.value = true
  fields.value = {}
  try {
    let coll = f.value.collection
    if (!coll || f.value.newColl.trim()) {
      const c = await api.post('/client/items', { kind: 'collection', name: f.value.newColl.trim() || t('My requests') })
      coll = c.id
    }
    const hostList = f.value.hosts
      .split(/[\s,]+/)
      .map((x) => x.trim())
      .filter(Boolean)
    const hosts = {}
    if (hostList.length) {
      for (const s of ['auth.token', 'auth.password', 'auth.value']) hosts[s] = hostList
      for (const h of props.tab.request.headers || []) if (h.secret) hosts['header.' + h.name.toLowerCase()] = hostList
    }
    const item = await api.post('/client/items', {
      kind: props.tab.kind,
      name: f.value.name.trim(),
      parent_id: f.value.parent || coll,
      request: props.tab.request,
      hosts,
    })
    toast.success(t('Saved'))
    emit('saved', item)
  } catch (e) {
    fields.value = e.fields || {}
    toast.error(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Modal :title="t('Save request')" :busy="busy" @close="emit('close')" @submit="save">
    <div class="grid gap-3">
      <div>
        <label class="lbl">{{ t('Name') }}</label
        ><input v-model="f.name" class="inp" required />
        <p v-if="fields.name" class="err-text">{{ fields.name }}</p>
      </div>
      <div>
        <label class="lbl">{{ t('Collection') }}</label>
        <select v-model.number="f.collection" class="inp" @change="loadParents">
          <option v-for="c in colls" :key="c.id" :value="c.id">{{ c.name }}</option>
          <option :value="0">{{ t('New collection…') }}</option>
        </select>
      </div>
      <div v-if="!f.collection">
        <label class="lbl">{{ t('New collection name') }}</label
        ><input v-model="f.newColl" class="inp" />
      </div>
      <div v-if="parents.length">
        <label class="lbl">{{ t('Folder') }}</label>
        <select v-model.number="f.parent" class="inp">
          <option :value="0">{{ t('(the collection itself)') }}</option>
          <option v-for="p in parents" :key="p.id" :value="p.id">{{ p.label }}</option>
        </select>
      </div>
      <div v-if="hasTypedSecret">
        <label class="lbl">{{ t('Hosts the secrets may be sent to') }}</label>
        <input v-model="f.hosts" class="inp" placeholder="api.example.org, *.example.org" />
        <p class="hint">{{ t('The typed secrets are stored encrypted and refused for any other host.') }}</p>
        <p v-for="(m, k) in fields" :key="k" class="err-text">{{ k }}: {{ m }}</p>
      </div>
    </div>
  </Modal>
</template>
