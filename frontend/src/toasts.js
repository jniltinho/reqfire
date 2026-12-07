// Toasts: top right, slide in, hide after 4 s (errors after 7 s), click to close.
import { reactive } from 'vue'
import { t } from './i18n'

export const toastState = reactive({ items: [] })
let seq = 0

function push(kind, head, msg) {
  const id = ++seq
  const ttl = kind === 'err' ? 7000 : 4000
  toastState.items.push({ id, kind, head, msg, show: false })
  setTimeout(() => {
    const it = toastState.items.find((x) => x.id === id)
    if (it) it.show = true
  }, 30)
  setTimeout(() => {
    const it = toastState.items.find((x) => x.id === id)
    if (it) it.show = false
  }, ttl)
  setTimeout(() => closeToast(id), ttl + 400)
}

export function closeToast(id) {
  const i = toastState.items.findIndex((x) => x.id === id)
  if (i >= 0) toastState.items.splice(i, 1)
}

export const toast = {
  success: (msg) => push('', t('Success'), msg),
  error: (msg) => push('err', t('Error'), msg?.message || String(msg)),
  warn: (msg) => push('warn', t('Attention'), msg),
  info: (msg) => push('', t('Notice'), msg),
}
