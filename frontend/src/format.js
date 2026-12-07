import { locale, t } from './i18n'

export const ms = (us) => (us == null ? '—' : (us / 1000).toLocaleString(locale(), { maximumFractionDigits: us < 10000 ? 1 : 0 }))
export const num = (n, d = 0) => (n == null ? '—' : Number(n).toLocaleString(locale(), { maximumFractionDigits: d }))
export const pct = (f) => (f == null ? '—' : (f * 100).toLocaleString(locale(), { maximumFractionDigits: 2 }) + '%')
export const dt = (s) => (s ? new Date(s).toLocaleString(locale(), { dateStyle: 'short', timeStyle: 'medium' }) : '—')
export const ago = (s) => {
  if (!s) return '—'
  const d = (Date.now() - new Date(s).getTime()) / 1000
  if (d < 60) return t('{n}s ago', { n: Math.round(d) })
  if (d < 3600) return t('{n}min ago', { n: Math.round(d / 60) })
  if (d < 86400) return t('{n}h ago', { n: Math.round(d / 3600) })
  return dt(s)
}
// goDur parses a Go duration ("1m0s", "800ms", "1h2m", "30s") or a number of nanoseconds into seconds
export const goDur = (v) => {
  if (v == null || v === '') return null
  if (typeof v === 'number') return v / 1e9
  let sec = 0
  for (const [, n, u] of String(v).matchAll(/([\d.]+)(h|ms|us|µs|ns|m|s)/g))
    sec += Number(n) * { h: 3600, m: 60, s: 1, ms: 1e-3, us: 1e-6, µs: 1e-6, ns: 1e-9 }[u]
  return sec
}
// secs writes seconds the way people read them: "800 ms", "30 s", "1 min 30 s", "2 h 5 min"
export const secs = (s) => {
  if (s == null) return '—'
  if (s < 1) return num(s * 1000) + ' ms'
  if (s < 60) return num(s, 1) + ' s'
  const h = Math.floor(s / 3600),
    m = Math.floor((s % 3600) / 60),
    r = Math.round(s % 60)
  if (h) return `${h} h${m ? ' ' + m + ' min' : ''}`
  return `${m} min${r ? ' ' + r + ' s' : ''}`
}
// dur turns a Go duration string ("1m0s", "800ms") or nanoseconds into short text
export const dur = (v) => (v == null || v === '' ? '—' : secs(goDur(v)))
export const statusClass = (s) =>
  ({ done: 'ok', running: 'run', queued: 'run', failed: 'err', aborted: 'err', interrupted: 'warn', cancelled: 'warn' })[s] || ''
// fieldErr reads an ApiError's message for a field
export const fieldErr = (e, f) => e?.fields?.[f] || ''
