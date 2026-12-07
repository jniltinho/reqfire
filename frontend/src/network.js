// Network serving of the desktop window: why the stored choice is not being served, in the console's language.
import { t } from './i18n'

export function networkReason(n) {
  return (
    {
      in_use: t('port {port} is in use by another program', { port: n.port }),
      no_address: t('the address {host} is not on this computer now', { host: n.host }),
      not_permitted: t('the system does not allow this program to use port {port}', { port: n.port }),
      password: t('the administrator password is not chosen yet'),
    }[n.error] ||
    n.detail ||
    n.error
  )
}
