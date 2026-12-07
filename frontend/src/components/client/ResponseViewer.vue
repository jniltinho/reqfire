<script setup>
// What came back: status, time, size; then the body (pretty, raw, searchable, downloadable), headers, cookies,
// where the time went (with the TLS connection) and the checks and captures.
import { computed, ref } from 'vue'
import { Download, Copy, Search } from 'lucide-vue-next'
import { t } from '../../i18n'
import { num } from '../../format'
import { toast } from '../../toasts'
import { colors } from '../../charts'
import Tabs from '../Tabs.vue'
import JsonTree from './JsonTree.vue'

const props = defineProps({ res: { type: Object, required: true } })
const tab = ref('body')
const mode = ref('pretty')
const find = ref('')

const ctype = computed(() => (props.res.content_type || '').toLowerCase())
const isJSON = computed(() => ctype.value.includes('json') || /^\s*[[{]/.test(props.res.body || ''))
const parsed = computed(() => {
  if (!isJSON.value || !props.res.body || props.res.body.length > 2_000_000) return undefined
  try {
    return JSON.parse(props.res.body)
  } catch {
    return undefined
  }
})
// a GraphQL answer's errors, shown above the body
const gqlErrors = computed(() =>
  Array.isArray(parsed.value?.errors) ? parsed.value.errors.map((e) => e?.message || JSON.stringify(e)) : [],
)
const isXML = computed(() => ctype.value.includes('xml'))
function prettyXML(x) {
  let out = ''
  let pad = 0
  for (const part of x.replace(/>\s*</g, '><').split(/(?=<)|(?<=>)/)) {
    if (!part.trim()) continue
    if (part.startsWith('</')) pad = Math.max(0, pad - 1)
    out += '  '.repeat(pad) + part + '\n'
    if (/^<[^!?/][^>]*[^/]>$/.test(part) && !/^<[^>]+>.*<\//.test(part)) pad++
  }
  return out
}
const text = computed(() => {
  const b = props.res.body || ''
  if (mode.value === 'raw') return b
  if (isXML.value) return prettyXML(b)
  return b
})
const hits = computed(() => {
  if (!find.value) return 0
  return text.value.toLowerCase().split(find.value.toLowerCase()).length - 1
})
const esc = (s) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
const marked = computed(() => {
  if (!find.value) return esc(text.value)
  const q = find.value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  return esc(text.value).replace(new RegExp(esc(q), 'gi'), (m) => `<mark>${m}</mark>`)
})
const sizeText = computed(() => {
  const s = props.res.size || 0
  const v = s >= 1048576 ? num(s / 1048576, 1) + ' MiB' : s >= 1024 ? num(s / 1024, 1) + ' KiB' : num(s) + ' B'
  return props.res.size_known === false ? t('more than {v}', { v }) : v
})
const statusClass = computed(() => (!props.res.status ? 'err' : props.res.status < 400 ? 'ok' : props.res.status < 500 ? 'warn' : 'err'))
const failed = computed(() => (props.res.checks || []).filter((c) => !c.passed).length)
const tabs = computed(() => [
  { id: 'body', label: 'Body' },
  { id: 'headers', label: 'Headers', count: props.res.headers?.length || 0 },
  { id: 'cookies', label: 'Cookies', count: props.res.cookies?.length || 0 },
  { id: 'timing', label: 'Timing' },
  {
    id: 'tests',
    label: 'Tests',
    count: props.res.checks?.length ? `${props.res.checks.length - failed.value}/${props.res.checks.length}` : null,
  },
])
function bytes() {
  if (props.res.body_base64) {
    const bin = atob(props.res.body_base64)
    const out = new Uint8Array(bin.length)
    for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
    return out
  }
  return props.res.body || ''
}
function download() {
  const ext = isJSON.value
    ? 'json'
    : isXML.value
      ? 'xml'
      : ctype.value.includes('pdf')
        ? 'pdf'
        : ctype.value.includes('html')
          ? 'html'
          : 'bin'
  const url = URL.createObjectURL(new Blob([bytes()], { type: props.res.content_type || 'application/octet-stream' }))
  const a = Object.assign(document.createElement('a'), { href: url, download: 'response.' + ext })
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 2000)
}
async function copy() {
  try {
    await navigator.clipboard.writeText(props.res.body || '')
    toast.success(t('Copied'))
  } catch {
    toast.error(t('The browser did not allow copying'))
  }
}
const phases = [
  ['dns_ms', 'DNS', colors.gray],
  ['connect_ms', 'Connection (TCP)', colors.amber],
  ['tls_ms', 'TLS (HTTPS)', colors.violet],
  ['ttfb_ms', 'Server (TTFB)', colors.teal],
  ['transfer_ms', 'Download', colors.navy],
]
const timing = computed(() => props.res.timing || {})
const sum = computed(() => phases.reduce((a, [k]) => a + (timing.value[k] || 0), 0))
const tlsRows = computed(() => {
  const x = props.res.tls
  if (!x) return []
  return [
    [t('Version'), x.version],
    [t('Cipher suite'), x.cipher],
    [t('Key exchange'), x.key_exchange],
    ['ALPN', x.alpn],
    [t('Server name'), x.server_name],
    [t('Subject'), x.subject],
    [t('Issuer'), x.issuer],
    [t('Valid until'), x.not_after ? new Date(x.not_after).toLocaleDateString() : ''],
    [t('Public key'), x.public_key],
  ].filter((r) => r[1])
})
</script>

<template>
  <div class="rv">
    <div class="rv-head">
      <span class="tag" :class="statusClass">{{
        res.status ? res.status + ' ' + (res.status_text || '') : res.error_class || t('No response')
      }}</span>
      <span>{{ num(timing.total_ms || 0, 1) }} ms</span>
      <span>{{ sizeText }}</span>
      <span v-if="res.proto" class="text-fg-muted">{{ res.proto }}</span>
      <span v-if="res.truncated" class="tag warn">{{ t('truncated') }}</span>
      <span v-if="res.checks?.length" class="tag" :class="failed ? 'err' : 'ok'">{{
        failed ? t('{n} checks failed', { n: failed }) : t('checks passed')
      }}</span>
    </div>
    <p v-if="res.error" class="err-text px-1">{{ res.error }}</p>
    <div v-if="gqlErrors.length" class="warn-note mx-1 mb-1">
      <b>{{ t('GraphQL errors') }}</b>
      <ul class="list-disc pl-5">
        <li v-for="(m, i) in gqlErrors" :key="i">{{ m }}</li>
      </ul>
    </div>
    <ul v-if="res.warnings?.length" class="hint px-1">
      <li v-for="w in res.warnings" :key="w">{{ w }}</li>
    </ul>
    <Tabs v-model="tab" :tabs="tabs" />
    <div class="rv-body">
      <template v-if="tab === 'body'">
        <div class="mb-2 flex flex-wrap items-center gap-2">
          <template v-if="res.body">
            <button type="button" class="preset" :class="{ on: mode === 'pretty' }" @click="mode = 'pretty'">{{ t('Pretty') }}</button>
            <button type="button" class="preset" :class="{ on: mode === 'raw' }" @click="mode = 'raw'">{{ t('Raw') }}</button>
            <label class="rv-find"><Search :size="13" /><input v-model="find" class="inp h-7!" :placeholder="t('Search')" /></label>
            <span v-if="find" class="text-[11px] text-fg-muted">{{ t('{n} found', { n: hits }) }}</span>
          </template>
          <span class="ml-auto" />
          <button v-if="res.body" type="button" class="btn-ghost" @click="copy"><Copy :size="13" />{{ t('Copy') }}</button>
          <button v-if="res.body || res.body_base64" type="button" class="btn-ghost" @click="download">
            <Download :size="13" />{{ t('Download') }}
          </button>
        </div>
        <p v-if="res.truncated" class="warn-note mb-2">
          {{ t('The answer is larger than the limit: only its start is shown and checked.') }}
        </p>
        <div v-if="res.body_base64" class="empty">{{ res.content_type || t('Binary content') }} · {{ sizeText }}</div>
        <JsonTree v-else-if="mode === 'pretty' && parsed !== undefined && !find" :value="parsed" last />
        <!-- eslint-disable-next-line vue/no-v-html -->
        <pre v-else-if="res.body" class="code rv-pre" v-html="marked" />
        <p v-else class="hint">{{ t('Empty body') }}</p>
      </template>
      <table v-else-if="tab === 'headers'" class="grid-t w-full">
        <tbody>
          <tr v-for="(h, i) in res.headers" :key="i">
            <td class="font-semibold whitespace-nowrap">{{ h.name }}</td>
            <td class="code break-all">{{ h.value }}</td>
          </tr>
        </tbody>
      </table>
      <template v-else-if="tab === 'cookies'">
        <p v-if="!res.cookies?.length" class="hint">{{ t('The answer set no cookie.') }}</p>
        <table v-else class="grid-t w-full">
          <thead>
            <tr>
              <th>{{ t('Name') }}</th>
              <th>{{ t('Value') }}</th>
              <th>{{ t('Domain') }}</th>
              <th>{{ t('Path') }}</th>
              <th>{{ t('Expires') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="c in res.cookies" :key="c.name + c.path">
              <td>{{ c.name }}</td>
              <td class="code break-all">{{ c.value }}</td>
              <td>{{ c.domain }}</td>
              <td>{{ c.path }}</td>
              <td>{{ c.expires || t('session') }}</td>
            </tr>
          </tbody>
        </table>
      </template>
      <template v-else-if="tab === 'timing'">
        <div class="rv-bar">
          <span
            v-for="[k, l, c] in phases.filter((p) => timing[p[0]] > 0)"
            :key="k"
            :style="{ width: (timing[k] / (sum || 1)) * 100 + '%', background: c }"
            :title="t(l) + ': ' + num(timing[k], 1) + ' ms'"
          />
        </div>
        <dl class="rv-dl">
          <template v-for="[k, l, c] in phases" :key="k">
            <dt><i :style="{ background: c }" />{{ t(l) }}</dt>
            <dd>{{ num(timing[k] || 0, 1) }} ms</dd>
          </template>
          <dt>{{ t('Total') }}</dt>
          <dd>
            <b>{{ num(timing.total_ms || 0, 1) }} ms</b>
          </dd>
          <dt v-if="res.remote_addr">{{ t('Remote address') }}</dt>
          <dd v-if="res.remote_addr">{{ res.remote_addr }}</dd>
        </dl>
        <template v-if="tlsRows.length">
          <h4 class="sec-t mt-3">{{ t('TLS connection') }}</h4>
          <dl class="rv-dl">
            <template v-for="r in tlsRows" :key="r[0]">
              <dt>{{ r[0] }}</dt>
              <dd>{{ r[1] }}</dd>
            </template>
          </dl>
          <p class="hint">{{ t('The session keys are never shown: they are secret and discarded with the connection.') }}</p>
        </template>
      </template>
      <template v-else-if="tab === 'tests'">
        <p v-if="!res.checks?.length && !res.captures?.length" class="hint">{{ t('This request has no checks or captures.') }}</p>
        <ul class="grid gap-1">
          <li v-for="(c, i) in res.checks" :key="'c' + i" class="flex items-start gap-2">
            <span class="tag" :class="c.passed ? 'ok' : 'err'">{{ c.passed ? t('passed') : t('failed') }}</span>
            <span class="code">{{ c.check.kind }} {{ c.check.path }} {{ c.check.op }} {{ c.check.value }}</span>
            <span v-if="c.reason" class="text-err">— {{ c.reason }}</span>
          </li>
        </ul>
        <h4 v-if="res.captures?.length" class="sec-t mt-3">{{ t('Captures') }}</h4>
        <ul class="grid gap-1">
          <li v-for="(c, i) in res.captures" :key="'k' + i" class="flex items-start gap-2">
            <span class="tag" :class="c.saved ? 'ok' : 'warn'">{{ c.saved ? t('saved') : t('not saved') }}</span>
            <span class="code">{{ c.capture.var }} ← {{ c.capture.path }}</span>
            <span v-if="c.value" class="code">= {{ c.value }}</span>
            <span v-if="c.note" class="text-fg-muted">— {{ c.note }}</span>
          </li>
        </ul>
      </template>
    </div>
  </div>
</template>

<style scoped>
.rv {
  display: flex;
  flex-direction: column;
  min-height: 0;
  height: 100%;
}
.rv-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  padding: 6px 4px;
  font-size: 12px;
}
.rv-body {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 8px 4px;
}
.rv-pre {
  white-space: pre-wrap;
  word-break: break-word;
}
.rv-pre :deep(mark) {
  background: var(--color-warn-fill);
}
.rv-find {
  display: flex;
  align-items: center;
  gap: 4px;
}
.rv-bar {
  display: flex;
  height: 14px;
  border-radius: 3px;
  overflow: hidden;
  background: var(--color-surface-3);
  margin-bottom: 10px;
}
.rv-dl {
  display: grid;
  grid-template-columns: max-content 1fr;
  gap: 4px 16px;
  font-size: 12px;
}
.rv-dl dt {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--color-fg-muted);
}
.rv-dl dt i {
  width: 10px;
  height: 10px;
  border-radius: 2px;
  display: inline-block;
}
</style>
