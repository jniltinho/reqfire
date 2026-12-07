<script setup>
// Standard tabs: underlined, one line (scrolls sideways when narrow), arrow keys move between them.
// tabs: [{ id, label, count?, icon?, done? }] (done: a small dot telling the tab holds settings); v-model is the active id; slot "extra" sits at the right end of the strip.
import { t } from '../i18n'

const props = defineProps({ tabs: { type: Array, required: true }, modelValue: { type: String, default: '' } })
const emit = defineEmits(['update:modelValue'])

function key(e, i) {
  const n = props.tabs.length
  const j =
    e.key === 'ArrowRight' ? (i + 1) % n : e.key === 'ArrowLeft' ? (i - 1 + n) % n : e.key === 'Home' ? 0 : e.key === 'End' ? n - 1 : -1
  if (j < 0) return
  e.preventDefault()
  emit('update:modelValue', props.tabs[j].id)
  e.currentTarget.parentElement.children[j]?.focus()
}
</script>

<template>
  <div class="tabs-u" role="tablist">
    <button
      v-for="(x, i) in tabs"
      :key="x.id"
      type="button"
      role="tab"
      :aria-selected="modelValue === x.id"
      :tabindex="modelValue === x.id ? 0 : -1"
      @click="emit('update:modelValue', x.id)"
      @keydown="key($event, i)"
    >
      <component :is="x.icon" v-if="x.icon" :size="14" aria-hidden="true" />{{ t(x.label)
      }}<span v-if="x.count != null" class="tabs-count">{{ x.count }}</span
      ><span v-else-if="x.done" class="tabs-dot" aria-hidden="true" />
    </button>
    <div v-if="$slots.extra" class="tabs-extra"><slot name="extra" /></div>
  </div>
</template>
