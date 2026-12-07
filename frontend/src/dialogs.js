// Themed replacements for confirm()/alert(); PanelDialogs.vue renders them. Every helper returns a Promise.
import { reactive } from 'vue'
import { t } from './i18n'

export const dialogState = reactive({ confirm: null, typed: null, alert: null })

export function askConfirm(msg, opts = {}) {
  return new Promise((resolve) => {
    dialogState.confirm = {
      title: opts.title || t('Confirmation'),
      msg,
      ok: opts.ok || 'OK',
      cancel: opts.cancel || t('Cancel'),
      danger: !!opts.danger,
      resolve,
    }
  })
}

export function showAlert(msg, opts = {}) {
  return new Promise((resolve) => {
    dialogState.alert = { title: opts.title || t('Notice'), msg, ok: opts.ok || 'OK', resolve }
  })
}

// confirmTyped guards destructive actions: the button enables only when the typed text matches
export function confirmTyped(msg, expected, opts = {}) {
  return new Promise((resolve) => {
    dialogState.typed = { title: opts.title || t('Safety confirmation'), msg, expected, value: '', ok: opts.ok || t('Delete'), resolve }
  })
}

export function cancelDialogs() {
  const { confirm, typed, alert } = dialogState
  dialogState.confirm = dialogState.typed = dialogState.alert = null
  confirm?.resolve(false)
  typed?.resolve(false)
  alert?.resolve()
}
