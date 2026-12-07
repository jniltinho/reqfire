<script setup>
// The toast stack is a manual popover in the top layer, so toasts show above an open modal and its backdrop.
import { onMounted, ref, watch } from 'vue'
import { toastState, closeToast } from '../toasts'

const stack = ref(null)
const raise = () => {
  const el = stack.value
  if (!el?.showPopover) return
  if (el.matches(':popover-open')) el.hidePopover()
  el.showPopover()
}
onMounted(raise)
watch(
  () => toastState.items.length,
  (n, old) => n > old && raise(),
)
</script>

<template>
  <div id="toasts" ref="stack" popover="manual" aria-live="polite">
    <div v-for="it in toastState.items" :key="it.id" class="toast" :class="[it.kind, { show: it.show }]" @click="closeToast(it.id)">
      <div class="toastHead">{{ it.head }}</div>
      <div class="toastBody whitespace-pre-line">{{ it.msg }}</div>
    </div>
  </div>
</template>
