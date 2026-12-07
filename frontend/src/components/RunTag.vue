<script setup>
// Status of a run (solid while queued/running, outlined afterwards) and, apart, its verdict (solid).
// A finished run is neutral (grey): green and red belong to the verdict only, so "done" never reads as "passed".
// compact: one tag only — the verdict once there is one, the status otherwise (narrow lists).
import { t } from '../i18n'
import { statusClass } from '../format'
const p = defineProps({ status: String, verdict: String, compact: Boolean })
const judged = () => p.verdict && p.verdict !== 'not evaluated'
</script>
<template>
  <span class="inline-flex items-center gap-1">
    <span
      v-if="!compact || !judged()"
      class="tag"
      :class="[status === 'done' ? '' : statusClass(status), { outline: status !== 'running' && status !== 'queued', fixed: compact }]"
      :title="t('Status')"
      >{{ t(status) }}</span
    >
    <span v-if="judged()" class="verdict" :class="[verdict, { fixed: compact }]" :title="t('Result')">{{ t(verdict) }}</span>
  </span>
</template>

<style scoped>
/* compact (lists): every badge is the same box, whatever its word (APROVADO, REPROVADO, CANCELADO…) */
.fixed {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 6rem;
  padding: 2px 8px;
  font-size: 11px;
  line-height: 16px;
  text-align: center;
  white-space: nowrap;
}
.tag.outline {
  background: transparent !important;
  color: var(--color-fg-muted) !important;
  box-shadow: inset 0 0 0 1px currentColor;
}
.tag.outline.ok {
  color: var(--color-ok) !important;
}
.tag.outline.err {
  color: var(--color-err) !important;
}
.tag.outline.warn {
  color: var(--color-warn) !important;
}
</style>
