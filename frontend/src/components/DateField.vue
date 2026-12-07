<script setup>
// A date typed as the console's language writes it (dd/mm/aaaa in pt-BR, mm/dd/yyyy in English), held as ISO
// yyyy-mm-dd in v-model ('' when empty or incomplete). Replaces <input type="date">, whose format follows the browser.
import { ref, watch } from 'vue'
import { CalendarDays } from 'lucide-vue-next'
import { lang } from '../i18n'

const props = defineProps({ modelValue: { type: String, default: '' }, label: { type: String, default: '' } })
const emit = defineEmits(['update:modelValue'])
const en = () => lang.value === 'en'
const show = (iso) => {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(iso || '')
  if (!m) return ''
  return en() ? `${m[2]}/${m[3]}/${m[1]}` : `${m[3]}/${m[2]}/${m[1]}`
}
const text = ref(show(props.modelValue))
watch(
  () => [props.modelValue, lang.value],
  () => {
    if (show(props.modelValue) !== text.value) text.value = show(props.modelValue)
  },
)

function input(e) {
  const d = e.target.value.replace(/\D/g, '').slice(0, 8)
  text.value = [d.slice(0, 2), d.slice(2, 4), d.slice(4)].filter(Boolean).join('/')
  e.target.value = text.value
  if (d.length < 8) return emit('update:modelValue', '')
  const [a, b, y] = [d.slice(0, 2), d.slice(2, 4), d.slice(4)]
  const [dd, mm] = en() ? [b, a] : [a, b]
  const iso = `${y}-${mm}-${dd}`
  emit('update:modelValue', isNaN(new Date(iso + 'T00:00:00').getTime()) ? '' : iso)
}
</script>

<template>
  <label class="relative inline-flex items-center">
    <CalendarDays :size="14" class="pointer-events-none absolute left-2 text-fg-muted" aria-hidden="true" />
    <input
      class="inp w-[8.5rem] pl-7 tabular-nums"
      inputmode="numeric"
      :value="text"
      :placeholder="en() ? 'mm/dd/yyyy' : 'dd/mm/aaaa'"
      :aria-label="label"
      @input="input"
    />
  </label>
</template>
