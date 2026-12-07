<script setup>
// Under a log filter field: how the filter will be searched in Kibana, when the plain form was converted
// (field = value, "," for several values, ";" for several filters). The server does the conversion.
import { ref, watch } from 'vue'
import { api } from '../api'
import { t } from '../i18n'

const props = defineProps({ query: { type: String, default: '' } })
const shown = ref('')
let timer = null
let seq = 0
watch(
  () => props.query,
  (q) => {
    clearTimeout(timer)
    const n = ++seq
    if (!q?.trim()) {
      shown.value = ''
      return
    }
    timer = setTimeout(async () => {
      try {
        const r = await api.get('/log-filter?q=' + encodeURIComponent(q))
        if (n === seq) shown.value = r.query !== q.trim() ? r.query : ''
      } catch {
        shown.value = ''
      }
    }, 300)
  },
  { immediate: true },
)
</script>

<template>
  <p v-if="shown" class="hint">
    {{ t('Searched as:') }} <code class="code text-fg">{{ shown }}</code>
  </p>
</template>
