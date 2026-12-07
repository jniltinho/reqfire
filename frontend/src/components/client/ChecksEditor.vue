<script setup>
// Declarative tests of the response and captures into the active environment (no script is ever run).
import { Plus, Trash2 } from 'lucide-vue-next'
import { t } from '../../i18n'

const props = defineProps({ checks: { type: Array, required: true }, captures: { type: Array, required: true }, disabled: Boolean })
const ops = {
  status: [
    ['equals', 'equals (200 or 200,201 or 2xx)'],
    ['range', 'in the range (200-299)'],
  ],
  header: [
    ['exists', 'exists'],
    ['equals', 'equals'],
  ],
  json: [
    ['equals', 'equals'],
    ['not_equals', 'does not equal'],
    ['exists', 'exists'],
    ['contains', 'contains'],
  ],
  time: [['below', 'below (ms)']],
}
const addCheck = () => props.checks.push({ kind: 'status', path: '', op: 'equals', value: '2xx' })
const addCapture = () => props.captures.push({ var: '', from: 'json', path: '', not_secret: false })
function setKind(c, k) {
  c.kind = k
  c.op = ops[k][0][0]
}
</script>

<template>
  <div class="grid gap-4">
    <section>
      <h4 class="sec-t">{{ t('Checks') }}</h4>
      <div v-for="(c, i) in checks" :key="'c' + i" class="ck-row">
        <select :value="c.kind" class="inp" :disabled="disabled" @change="setKind(c, $event.target.value)">
          <option value="status">{{ t('Status') }}</option>
          <option value="header">{{ t('Header') }}</option>
          <option value="json">{{ t('JSON path') }}</option>
          <option value="time">{{ t('Time') }}</option>
        </select>
        <input
          v-if="c.kind === 'header' || c.kind === 'json'"
          v-model="c.path"
          class="inp code"
          :placeholder="c.kind === 'json' ? 'data.items.0.id' : 'Content-Type'"
          :disabled="disabled"
        />
        <span v-else />
        <select v-model="c.op" class="inp" :disabled="disabled">
          <option v-for="[v, l] in ops[c.kind]" :key="v" :value="v">{{ t(l) }}</option>
        </select>
        <input v-if="c.op !== 'exists'" v-model="c.value" class="inp code" :placeholder="t('Expected')" :disabled="disabled" />
        <span v-else />
        <button type="button" class="btn-ghost" :title="t('Delete')" :disabled="disabled" @click="checks.splice(i, 1)">
          <Trash2 :size="13" />
        </button>
      </div>
      <button type="button" class="btn-ghost" :disabled="disabled" @click="addCheck"><Plus :size="13" />{{ t('Add check') }}</button>
    </section>
    <section>
      <h4 class="sec-t">{{ t('Captures') }}</h4>
      <p class="hint mb-2">{{ t('After the answer, copy a value into a variable of the active environment, for the next requests.') }}</p>
      <div v-for="(c, i) in captures" :key="'k' + i" class="ck-row">
        <select v-model="c.from" class="inp" :disabled="disabled">
          <option value="json">{{ t('JSON path') }}</option>
          <option value="header">{{ t('Header') }}</option>
        </select>
        <input v-model="c.path" class="inp code" :placeholder="c.from === 'json' ? 'access_token' : 'X-Request-Id'" :disabled="disabled" />
        <input v-model="c.var" class="inp code" :placeholder="t('Variable')" :disabled="disabled" />
        <label class="flex items-center gap-1 text-[12px]"
          ><input v-model="c.not_secret" type="checkbox" :disabled="disabled" />{{ t('not secret') }}</label
        >
        <button type="button" class="btn-ghost" :title="t('Delete')" :disabled="disabled" @click="captures.splice(i, 1)">
          <Trash2 :size="13" />
        </button>
      </div>
      <button type="button" class="btn-ghost" :disabled="disabled" @click="addCapture"><Plus :size="13" />{{ t('Add capture') }}</button>
    </section>
  </div>
</template>

<style scoped>
.ck-row {
  display: grid;
  grid-template-columns: 140px minmax(140px, 1.4fr) 180px minmax(100px, 1fr) auto;
  gap: 6px;
  align-items: center;
  margin-bottom: 4px;
}
</style>
