<script setup>
// The request body: none, JSON (checked while typing, never blocking the send), text, XML, form or multipart.
import { computed } from 'vue'
import { t } from '../../i18n'
import KeyValueTable from './KeyValueTable.vue'

const props = defineProps({
  body: { type: Object, required: true },
  known: { type: Object, default: () => new Set() },
  maxFile: { type: Number, default: 10 << 20 },
  disabled: Boolean,
})
const types = [
  ['none', 'None'],
  ['json', 'JSON'],
  ['text', 'Text'],
  ['xml', 'XML'],
  ['form', 'Form (URL-encoded)'],
  ['multipart', 'Multipart (files)'],
]
// where the JSON stops parsing: line and column of the offset JSON.parse reports
const jsonError = computed(() => {
  if (props.body.type !== 'json' || !props.body.raw?.trim()) return ''
  // placeholders become a value JSON accepts, so {{x}} as a value does not count as an error
  const raw = props.body.raw.replace(/"?\{\{[^}]*\}\}"?/g, (m) => (m.startsWith('"') ? m : '0'))
  try {
    JSON.parse(raw)
    return ''
  } catch (e) {
    const m = /position (\d+)/.exec(e.message)
    const lm = /line (\d+) column (\d+)/.exec(e.message)
    if (lm) return t('Line {line}, column {col}: {msg}', { line: lm[1], col: lm[2], msg: e.message })
    if (!m) return e.message
    const before = raw.slice(0, Number(m[1]))
    const line = before.split('\n').length
    const col = before.length - before.lastIndexOf('\n')
    return t('Line {line}, column {col}: {msg}', { line, col, msg: e.message })
  }
})
function format() {
  try {
    props.body.raw = JSON.stringify(JSON.parse(props.body.raw), null, 2)
  } catch {
    /* not JSON yet */
  }
}
function setType(v) {
  props.body.type = v
  if ((v === 'form' || v === 'multipart') && !props.body.fields) props.body.fields = []
}
</script>

<template>
  <div class="grid gap-2">
    <div class="flex flex-wrap gap-1" role="radiogroup" :aria-label="t('Body type')">
      <button
        v-for="[v, l] in types"
        :key="v"
        type="button"
        role="radio"
        class="preset"
        :class="{ on: body.type === v }"
        :aria-checked="body.type === v"
        :disabled="disabled"
        @click="setType(v)"
      >
        {{ t(l) }}
      </button>
      <button v-if="body.type === 'json'" type="button" class="btn-ghost ml-auto" :disabled="disabled || !!jsonError" @click="format">
        {{ t('Format') }}
      </button>
    </div>
    <template v-if="['json', 'text', 'xml'].includes(body.type)">
      <textarea v-model="body.raw" class="inp code h-56!" spellcheck="false" :disabled="disabled" :aria-label="t('Request body')" />
      <p v-if="jsonError" class="err-text">{{ jsonError }} · {{ t('the request can still be sent') }}</p>
    </template>
    <KeyValueTable
      v-else-if="body.type === 'form' || body.type === 'multipart'"
      :rows="body.fields"
      :known="known"
      :files="body.type === 'multipart'"
      :max-file="maxFile"
      :disabled="disabled"
    />
    <p v-else class="hint">{{ t('This request has no body.') }}</p>
  </div>
</template>
