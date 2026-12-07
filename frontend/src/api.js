// API client: JSON in and out, RFC 9457 problems turned into ApiError with field errors.
import { reactive } from 'vue'

export class ApiError extends Error {
  constructor(status, title, detail, errors) {
    super(detail || title)
    this.status = status
    this.title = title
    this.fields = Object.fromEntries((errors || []).map((e) => [e.field, e.message]))
  }
}

// session.user is the signed-in user (null: show the login)
export const session = reactive({ user: null, ready: false, health: null })

async function call(method, path, body, raw = false) {
  const opts = { method, headers: { Accept: 'application/json', 'X-Requested-With': 'XMLHttpRequest' }, credentials: 'same-origin' }
  if (body instanceof Blob || body instanceof ArrayBuffer) {
    opts.body = body
  } else if (body !== undefined) {
    opts.headers['Content-Type'] = 'application/json'
    opts.body = JSON.stringify(body)
  }
  const res = await fetch('/api' + path, opts)
  if (res.status === 401 && path !== '/auth/login') session.user = null
  if (!res.ok) {
    let p = {}
    try {
      p = await res.json()
    } catch {
      /* not a problem body */
    }
    throw new ApiError(res.status, p.title || res.statusText, p.detail, p.errors)
  }
  if (raw) return res
  if (res.status === 204) return null
  return res.json()
}

export const api = {
  get: (p) => call('GET', p),
  post: (p, b) => call('POST', p, b ?? {}),
  put: (p, b) => call('PUT', p, b ?? {}),
  del: (p) => call('DELETE', p),
  raw: (m, p, b) => call(m, p, b, true),
}

// stream POSTs and reads an NDJSON answer, calling onEvent with each line as it arrives. Aborting signal stops it
// (the server sees the request closed); the AbortError is thrown to the caller.
export async function stream(path, body, onEvent, signal) {
  const res = await fetch('/api' + path, {
    method: 'POST',
    headers: { Accept: 'application/x-ndjson', 'Content-Type': 'application/json', 'X-Requested-With': 'XMLHttpRequest' },
    credentials: 'same-origin',
    body: JSON.stringify(body ?? {}),
    signal,
  })
  if (res.status === 401) session.user = null
  if (!res.ok) {
    let p = {}
    try {
      p = await res.json()
    } catch {
      /* not a problem body */
    }
    throw new ApiError(res.status, p.title || res.statusText, p.detail, p.errors)
  }
  const reader = res.body.getReader()
  const dec = new TextDecoder()
  let buf = ''
  for (;;) {
    const { value, done } = await reader.read()
    if (done) break
    buf += dec.decode(value, { stream: true })
    let nl
    while ((nl = buf.indexOf('\n')) >= 0) {
      const line = buf.slice(0, nl).trim()
      buf = buf.slice(nl + 1)
      if (line) onEvent(JSON.parse(line))
    }
  }
  if (buf.trim()) onEvent(JSON.parse(buf))
}

// download fetches a file from the API and saves it with its server-given name
export async function download(path, fallback) {
  const res = await api.raw('GET', path)
  const cd = res.headers.get('Content-Disposition') || ''
  const name = /filename="([^"]+)"/.exec(cd)?.[1] || fallback
  const url = URL.createObjectURL(await res.blob())
  const a = Object.assign(document.createElement('a'), { href: url, download: name })
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 2000)
}

export const can = (perm) => !!session.user?.perms?.includes(perm)
