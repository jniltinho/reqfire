<script setup>
// A one-line input that marks its {{variables}}: known ones softly, unknown ones in red (sent as typed).
import { computed } from 'vue'

const props = defineProps({
  modelValue: { type: String, default: '' },
  known: { type: Object, default: () => new Set() },
  placeholder: { type: String, default: '' },
  disabled: Boolean,
  id: { type: String, default: undefined },
  type: { type: String, default: 'text' },
  label: { type: String, default: undefined },
})
const emit = defineEmits(['update:modelValue', 'enter'])
const builtins = new Set(['uuid', 'seq', 'agent', 'now', 'randInt'])
const esc = (s) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
const marked = computed(() =>
  esc(props.modelValue || '').replace(/\{\{([^}]*)\}\}/g, (m, name) => {
    const n = name.trim().split(/\s+/)[0]
    const cls = builtins.has(n) ? 'vi-b' : props.known.has(name.trim()) ? 'vi-k' : 'vi-u'
    return `<mark class="${cls}">${m}</mark>`
  }),
)
</script>

<template>
  <div class="vi">
    <!-- eslint-disable-next-line vue/no-v-html -->
    <div class="vi-back inp" aria-hidden="true" v-html="marked + '&#8203;'" />
    <input
      :id="id"
      class="inp vi-in"
      :type="type"
      :value="modelValue"
      :placeholder="placeholder"
      :disabled="disabled"
      :aria-label="label"
      spellcheck="false"
      autocomplete="off"
      @input="emit('update:modelValue', $event.target.value)"
      @keydown.enter="emit('enter')"
    />
  </div>
</template>

<style scoped>
.vi {
  position: relative;
  min-width: 0;
}
.vi-back {
  position: absolute;
  inset: 0;
  overflow: hidden;
  white-space: pre;
  color: transparent;
  pointer-events: none;
  border-color: transparent !important;
  background: transparent !important;
  box-shadow: none !important;
}
.vi-in {
  position: relative;
  background: transparent !important;
  width: 100%;
}
.vi :deep(mark) {
  color: transparent;
  border-radius: 3px;
}
.vi :deep(.vi-k) {
  background: color-mix(in srgb, var(--color-accent) 22%, transparent);
}
.vi :deep(.vi-b) {
  background: color-mix(in srgb, var(--color-ok-fill) 60%, transparent);
}
.vi :deep(.vi-u) {
  background: color-mix(in srgb, var(--color-err-fill) 75%, transparent);
  outline: 1px solid var(--color-err);
}
.vi:has(.vi-in:focus) .vi-back {
  outline: none;
}
</style>
