<script setup>
// Form dialog (.pnl): opens with showModal() on mount 5% below the top of the window; Esc, ✕ and Cancel fade it
// out and then emit "close"; submitting the form emits "submit".
// size: sm | md | lg | xl. Slot "tabs": a strip of tabs fixed under the title. ok: '' shows "Save"; null hides the submit button. locked: a write in flight.
import { onMounted, ref } from 'vue'
import { Check, X } from 'lucide-vue-next'
import { t } from '../i18n'

const props = defineProps({
  title: { type: String, default: '' },
  size: { type: String, default: 'md' },
  busy: Boolean,
  locked: Boolean,
  ok: { type: String, default: '' },
  danger: Boolean,
  foot: { type: Boolean, default: true },
  // fixed: the dialog keeps one height (the largest that fits) so it does not jump between tabs
  fixed: Boolean,
})
const emit = defineEmits(['close', 'submit'])
const dlg = ref(null)
onMounted(() => dlg.value?.showModal())

const widths = { sm: 'w-[420px]', md: 'w-[560px]', lg: 'w-[820px]', xl: 'w-[1100px]' }

function close() {
  const el = dlg.value
  if (!el || props.locked || props.busy || el.classList.contains('closing')) return
  if (matchMedia('(prefers-reduced-motion: reduce)').matches) return emit('close')
  el.classList.add('closing')
  setTimeout(() => emit('close'), 150)
}
defineExpose({ close })
</script>

<template>
  <dialog ref="dlg" class="pnl max-w-[95vw]" :class="[widths[size] || widths.md, { 'pnl-fixed': fixed }]" @cancel.prevent="close">
    <form novalidate @submit.prevent="emit('submit')">
      <div class="pnl-head flex items-center justify-between">
        <span>{{ title }}</span>
        <button type="button" class="cursor-pointer px-1 opacity-75 hover:opacity-100" :aria-label="t('Close')" @click="close">
          <X :size="15" />
        </button>
      </div>
      <!-- tabs stay under the title; only the body scrolls -->
      <div v-if="$slots.tabs" class="pnl-tabs"><slot name="tabs" /></div>
      <div class="pnl-body max-h-[calc(var(--view-h)*0.78)] overflow-y-auto"><slot /></div>
      <div v-if="foot" class="pnl-foot">
        <slot name="foot" />
        <button v-if="ok !== null" type="submit" :class="danger ? 'btn-danger' : 'btn'" :disabled="busy">
          <Check :size="14" /> {{ busy ? t('Please wait…') : ok || t('Save') }}
        </button>
        <button type="button" class="btn-ghost" :disabled="busy" @click="close">{{ ok === null ? t('Close') : t('Cancel') }}</button>
      </div>
    </form>
  </dialog>
</template>
