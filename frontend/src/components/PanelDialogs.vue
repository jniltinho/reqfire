<script setup>
// Global confirm, typed confirm and alert (dialogs.js), as modal <dialog>s 5% below the top.
import { computed, nextTick, ref, watch } from 'vue'
import { dialogState } from '../dialogs'
import { t } from '../i18n'

const typedInput = ref(null)
const dlgConfirm = ref(null)
const dlgTyped = ref(null)
const dlgAlert = ref(null)
const open = async (el, after) => {
  await nextTick()
  el()?.showModal()
  after?.()
}
watch(
  () => dialogState.confirm,
  (v) => v && open(() => dlgConfirm.value),
)
watch(
  () => dialogState.alert,
  (v) => v && open(() => dlgAlert.value),
)
watch(
  () => dialogState.typed,
  (v) =>
    v &&
    open(
      () => dlgTyped.value,
      () => typedInput.value?.focus(),
    ),
)

const typedOk = computed(() => {
  const d = dialogState.typed
  return !!d && d.value.trim().toLowerCase() === d.expected.trim().toLowerCase()
})
function closeConfirm(ok) {
  const d = dialogState.confirm
  dialogState.confirm = null
  d?.resolve(ok)
}
function closeTyped(ok) {
  const d = dialogState.typed
  const res = ok && typedOk.value
  dialogState.typed = null
  d?.resolve(res)
}
function closeAlert() {
  const d = dialogState.alert
  dialogState.alert = null
  d?.resolve()
}
</script>

<template>
  <dialog
    v-if="dialogState.confirm"
    ref="dlgConfirm"
    class="pnl w-fit min-w-[340px] max-w-[min(640px,92vw)]"
    @cancel.prevent="closeConfirm(false)"
  >
    <div class="pnl-head">{{ dialogState.confirm.title }}</div>
    <div class="pnl-body whitespace-pre-line">{{ dialogState.confirm.msg }}</div>
    <div class="pnl-foot">
      <button type="button" :class="dialogState.confirm.danger ? 'btn-danger' : 'btn'" @click="closeConfirm(true)">
        {{ dialogState.confirm.ok }}
      </button>
      <button type="button" class="btn-ghost" @click="closeConfirm(false)">{{ dialogState.confirm.cancel }}</button>
    </div>
  </dialog>

  <dialog v-if="dialogState.typed" ref="dlgTyped" class="pnl w-[440px] max-w-[92vw]" @cancel.prevent="closeTyped(false)">
    <form @submit.prevent="closeTyped(true)">
      <div class="pnl-head">{{ dialogState.typed.title }}</div>
      <div class="pnl-body">
        <p class="mb-2 font-semibold text-err">{{ dialogState.typed.msg }}</p>
        <p class="mb-1">
          {{ t('Type') }} <strong>{{ dialogState.typed.expected }}</strong> {{ t('to confirm:') }}
        </p>
        <input ref="typedInput" v-model="dialogState.typed.value" class="inp" autocomplete="off" />
      </div>
      <div class="pnl-foot">
        <button type="submit" class="btn-danger" :disabled="!typedOk">{{ dialogState.typed.ok }}</button>
        <button type="button" class="btn-ghost" @click="closeTyped(false)">{{ t('Cancel') }}</button>
      </div>
    </form>
  </dialog>

  <dialog v-if="dialogState.alert" ref="dlgAlert" class="pnl w-fit min-w-[340px] max-w-[min(640px,92vw)]" @cancel.prevent="closeAlert">
    <form @submit.prevent="closeAlert">
      <div class="pnl-head">{{ dialogState.alert.title }}</div>
      <div class="pnl-body whitespace-pre-line">{{ dialogState.alert.msg }}</div>
      <div class="pnl-foot">
        <button type="submit" class="btn">{{ dialogState.alert.ok }}</button>
      </div>
    </form>
  </dialog>
</template>
