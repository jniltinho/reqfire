<script setup>
// "Check filter" under a log filter field: opens the log search dialog with the filters as typed (even unsaved) and
// searches right away.
import { ref } from 'vue'
import { SearchCheck } from 'lucide-vue-next'
import LogSearchModal from './LogSearchModal.vue'
import { t } from '../i18n'

defineProps({
  connectionId: { type: Number, default: 0 },
  connection: { type: String, default: '' },
  // the base filter being edited; null keeps the connection's saved one
  baseQuery: { type: String, default: null },
  query: { type: String, default: '' },
  disabled: Boolean,
})
const open = ref(false)
</script>

<template>
  <button type="button" class="btn-ghost" :disabled="disabled" @click="open = true">
    <SearchCheck :size="14" />{{ t('Check filter') }}
  </button>
  <LogSearchModal
    v-if="open"
    :connection-id="connectionId"
    :connection="connection"
    :base-query="baseQuery"
    :query="query"
    autorun
    @close="open = false"
  />
</template>
