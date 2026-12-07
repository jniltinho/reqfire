<script setup>
// GraphQL: the query document, its variables (JSON), the operation to run when the document has several, and the
// schema explorer (introspection on request) that inserts a field at the cursor.
import { computed, ref } from 'vue'
import { RefreshCw, ChevronRight } from 'lucide-vue-next'
import { api } from '../../api'
import { t } from '../../i18n'
import { sendBody } from '../../clientStore'

const props = defineProps({ tab: { type: Object, required: true }, known: { type: Object, default: () => new Set() } })
const g = computed(() => {
  if (!props.tab.request.graphql) props.tab.request.graphql = { query: '', variables: '', operation: '' }
  return props.tab.request.graphql
})
const qEl = ref(null)
const schema = ref(null)
const schemaErr = ref('')
const loading = ref(false)
const path = ref([]) // the types opened in the explorer
const filter = ref('')

const operations = computed(() =>
  [...(g.value.query || '').matchAll(/\b(query|mutation|subscription)\s+([A-Za-z_][A-Za-z0-9_]*)/g)].map((m) => m[2]),
)
const varsError = computed(() => {
  const v = (g.value.variables || '').trim()
  if (!v) return ''
  try {
    JSON.parse(v.replace(/"?\{\{[^}]*\}\}"?/g, (m) => (m.startsWith('"') ? m : '0')))
    return ''
  } catch (e) {
    return e.message
  }
})

async function loadSchema() {
  loading.value = true
  schemaErr.value = ''
  try {
    schema.value = await api.post('/client/graphql/schema', sendBody(props.tab))
    path.value = []
  } catch (e) {
    schema.value = null
    schemaErr.value = e.message
  } finally {
    loading.value = false
  }
}
const byName = computed(() => Object.fromEntries((schema.value?.types || []).map((x) => [x.name, x])))
const roots = computed(() =>
  schema.value
    ? [
        ['Queries', schema.value.query],
        ['Mutations', schema.value.mutation],
        ['Subscriptions', schema.value.subscription],
      ].filter((r) => r[1] && byName.value[r[1]])
    : [],
)
const current = computed(() => byName.value[path.value[path.value.length - 1]])
const otherTypes = computed(() => {
  const rootNames = new Set(roots.value.map((r) => r[1]))
  const q = filter.value.toLowerCase()
  return (schema.value?.types || []).filter((x) => !rootNames.has(x.name) && (!q || x.name.toLowerCase().includes(q)))
})

// insert writes a field (with its arguments as variables-free placeholders, and { } when it returns an object)
function insert(f) {
  const ty = byName.value[f.named]
  const args = f.args?.length ? '(' + f.args.map((a) => a.name + ': ').join(', ') + ')' : ''
  const sub = ty && (ty.kind === 'OBJECT' || ty.kind === 'INTERFACE') ? ' {\n  \n}' : ''
  const text = f.name + args + sub
  const el = qEl.value
  const q = g.value.query || ''
  if (!el) {
    g.value.query = q + text
    return
  }
  const at = el.selectionStart ?? q.length
  g.value.query = q.slice(0, at) + text + q.slice(el.selectionEnd ?? at)
  requestAnimationFrame(() => {
    el.focus()
    el.selectionStart = el.selectionEnd = at + text.length
  })
}
</script>

<template>
  <div class="gq">
    <div class="gq-edit">
      <label class="lbl">{{ t('Query') }}</label>
      <textarea ref="qEl" v-model="g.query" class="inp code h-64!" spellcheck="false" placeholder="query { … }" :aria-label="t('Query')" />
      <div v-if="operations.length > 1" class="mt-2">
        <label class="lbl">{{ t('Operation to run') }}</label>
        <select v-model="g.operation" class="inp w-64!">
          <option value="">{{ t('(choose)') }}</option>
          <option v-for="o in operations" :key="o" :value="o">{{ o }}</option>
        </select>
      </div>
      <label class="lbl mt-2">{{ t('Variables (JSON)') }}</label>
      <textarea v-model="g.variables" class="inp code h-28!" spellcheck="false" placeholder='{ "id": "7" }' />
      <p v-if="varsError" class="err-text">{{ varsError }}</p>
    </div>
    <aside class="gq-schema">
      <div class="flex items-center gap-2">
        <h4 class="sec-t mb-0!">{{ t('Schema') }}</h4>
        <button type="button" class="btn-ghost ml-auto" :disabled="loading || !tab.request.url" @click="loadSchema">
          <RefreshCw :size="13" />{{ schema ? t('Reload') : t('Fetch schema') }}
        </button>
      </div>
      <p v-if="schemaErr" class="warn-note mt-2">{{ t('The schema is unavailable: {e}. Queries can still be sent.', { e: schemaErr }) }}</p>
      <p v-else-if="!schema" class="hint mt-2">{{ t('Fetch the schema to browse the types and insert fields.') }}</p>
      <template v-else>
        <div v-if="path.length" class="gq-crumbs">
          <button type="button" @click="path = []">{{ t('Schema') }}</button>
          <template v-for="(p, i) in path" :key="i"
            ><ChevronRight :size="12" /><button type="button" @click="path = path.slice(0, i + 1)">{{ p }}</button></template
          >
        </div>
        <div v-if="current" class="gq-list">
          <p v-if="current.description" class="hint">{{ current.description }}</p>
          <p v-if="current.enum?.length" class="code text-[12px]">{{ current.enum.join(' | ') }}</p>
          <div v-for="f in current.fields || []" :key="f.name" class="gq-f">
            <button type="button" class="gq-ins" :title="t('Insert into the query')" @click="insert(f)">{{ f.name }}</button>
            <span v-if="f.args?.length" class="text-fg-muted">({{ f.args.map((a) => a.name + ': ' + a.type).join(', ') }})</span>
            <span>:</span>
            <button v-if="byName[f.named]?.fields || byName[f.named]?.enum" type="button" class="gq-ty" @click="path.push(f.named)">
              {{ f.type }}
            </button>
            <span v-else class="gq-ty">{{ f.type }}</span>
            <s v-if="f.deprecated" class="text-fg-muted">{{ t('deprecated') }}</s>
            <p v-if="f.description" class="hint">{{ f.description }}</p>
          </div>
        </div>
        <div v-else class="gq-list">
          <button v-for="[l, n] in roots" :key="n" type="button" class="gq-root" @click="path = [n]">{{ t(l) }} · {{ n }}</button>
          <input v-model="filter" class="inp my-2" :placeholder="t('Filter types')" />
          <button v-for="x in otherTypes" :key="x.name" type="button" class="gq-root" @click="path = [x.name]">
            {{ x.name }} <small class="text-fg-muted">{{ x.kind.toLowerCase() }}</small>
          </button>
        </div>
      </template>
    </aside>
  </div>
</template>

<style scoped>
.gq {
  display: grid;
  grid-template-columns: minmax(0, 1.4fr) minmax(220px, 1fr);
  gap: 12px;
}
.gq-edit {
  display: flex;
  flex-direction: column;
}
.gq-schema {
  border-left: 1px solid var(--color-line);
  padding-left: 12px;
  min-height: 0;
  overflow: auto;
  max-height: 28rem;
}
.gq-crumbs {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px;
  font-size: 12px;
  margin: 8px 0;
}
.gq-crumbs button,
.gq-ty {
  color: var(--color-accent);
  cursor: pointer;
}
.gq-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 12px;
}
.gq-f {
  font-family: var(--font-mono, monospace);
}
.gq-ins {
  font-weight: 600;
  cursor: pointer;
}
.gq-ins:hover {
  text-decoration: underline;
}
.gq-root {
  text-align: left;
  padding: 4px 6px;
  border-radius: var(--r);
  cursor: pointer;
}
.gq-root:hover {
  background: var(--color-row-hover);
}
</style>
