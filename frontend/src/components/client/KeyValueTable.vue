<script setup>
// Rows of name/value pairs (params, headers, form fields): each can be turned off without being deleted, marked
// secret (sealed once saved), or hold a file (multipart). A stored secret shows "stored" until it is retyped.
import { Plus, Trash2, Lock, Paperclip } from 'lucide-vue-next'
import { t } from '../../i18n'
import { toast } from '../../toasts'
import VarInput from './VarInput.vue'

const props = defineProps({
  rows: { type: Array, required: true },
  known: { type: Object, default: () => new Set() },
  secrets: Boolean,
  files: Boolean,
  maxFile: { type: Number, default: 10 << 20 },
  disabled: Boolean,
  namePlaceholder: { type: String, default: 'Name' },
})

function add() {
  props.rows.push({ name: '', value: '' })
}
function pickFile(row, e) {
  const f = e.target.files?.[0]
  if (!f) return
  if (f.size > props.maxFile) {
    toast.error(t('The file is larger than the upload limit ({n} MiB).', { n: Math.round(props.maxFile / 1048576) }))
    e.target.value = ''
    return
  }
  const r = new FileReader()
  r.onload = () => {
    row.file = f.name
    row.content_type = f.type || 'application/octet-stream'
    row.data = String(r.result).split(',')[1] || ''
    row.size = f.size
    row.value = ''
  }
  r.readAsDataURL(f)
}
function retype(row) {
  row.stored = false
  row.value = ''
}
</script>

<template>
  <div class="kv">
    <div v-for="(r, i) in rows" :key="i" class="kv-row" :class="{ 'kv-off': r.disabled }">
      <input
        type="checkbox"
        :checked="!r.disabled"
        :disabled="disabled"
        :aria-label="t('Send this row')"
        @change="r.disabled = !$event.target.checked"
      />
      <input
        v-model="r.name"
        class="inp"
        :placeholder="t(namePlaceholder)"
        :aria-label="t(namePlaceholder)"
        :disabled="disabled"
        spellcheck="false"
      />
      <div v-if="r.file" class="kv-file">
        <Paperclip :size="13" />{{ r.file }}
        <span v-if="!r.data" class="text-fg-muted">({{ t('choose it again to send') }})</span>
        <button type="button" class="btn-ghost" :disabled="disabled" @click="((r.file = ''), (r.data = ''))">{{ t('Remove') }}</button>
      </div>
      <button
        v-else-if="r.stored"
        type="button"
        class="inp kv-stored"
        :disabled="disabled"
        :title="t('Type a new value')"
        @click="retype(r)"
      >
        <Lock :size="12" /> {{ t('stored') }}
      </button>
      <VarInput
        v-else
        v-model="r.value"
        :known="known"
        :type="r.secret ? 'password' : 'text'"
        :placeholder="t('Value')"
        :label="r.name ? t('Value of {name}', { name: r.name }) : t('Value')"
        :disabled="disabled"
      />
      <label v-if="files && !r.stored" class="btn-ghost kv-icon" :title="t('Attach a file')"
        ><Paperclip :size="13" /><input type="file" class="sr-only" :disabled="disabled" @change="pickFile(r, $event)"
      /></label>
      <button
        v-if="secrets"
        type="button"
        class="btn-ghost kv-icon"
        :class="{ 'kv-on': r.secret || r.stored }"
        :aria-pressed="!!(r.secret || r.stored)"
        :title="t('Secret: stored encrypted and masked everywhere')"
        :disabled="disabled"
        @click="r.secret = !r.secret"
      >
        <Lock :size="13" />
      </button>
      <button type="button" class="btn-ghost kv-icon" :title="t('Delete')" :disabled="disabled" @click="rows.splice(i, 1)">
        <Trash2 :size="13" />
      </button>
    </div>
    <button type="button" class="btn-ghost mt-1" :disabled="disabled" @click="add"><Plus :size="13" />{{ t('Add') }}</button>
  </div>
</template>

<style scoped>
.kv-row {
  display: grid;
  grid-template-columns: auto minmax(120px, 1fr) minmax(160px, 2fr) auto auto auto;
  gap: 6px;
  align-items: center;
  margin-bottom: 4px;
}
.kv-off > :not(input[type='checkbox']) {
  opacity: 0.55;
}
.kv-icon {
  padding-left: 6px !important;
  padding-right: 6px !important;
}
.kv-on {
  color: var(--color-accent);
}
.kv-stored {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--color-fg-muted);
  cursor: pointer;
  text-align: left;
}
.kv-file {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  min-width: 0;
  overflow: hidden;
}
</style>
