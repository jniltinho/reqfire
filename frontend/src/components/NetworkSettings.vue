<script setup>
// Settings > Network, in the desktop window: serve this console to the browsers of the local network.
import { computed, onMounted, ref } from 'vue'
import { Copy, RefreshCw, Save, TriangleAlert } from 'lucide-vue-next'
import { api } from '../api'
import { t } from '../i18n'
import { fieldErr } from '../format'
import { toast } from '../toasts'
import { networkReason } from '../network'

const ALL = '0.0.0.0'
const st = ref(null) // what the server answered: the stored choice and what is being served
const f = ref({ enabled: false, host: '', port: 8080 })
const busy = ref(false)
const err = ref(null)

const isPrivate = (ip) => /^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)/.test(ip)
// the stored address stays listed after it left this computer, so that the form shows what is stored
const hosts = computed(() => [
  ...new Set([...(st.value?.addresses || []), ...(f.value.host && f.value.host !== ALL ? [f.value.host] : [])]),
])

function show(v) {
  st.value = v
  // one address rather than all of them, until asked otherwise: the first of a private network
  f.value = { enabled: v.enabled, host: v.host || v.addresses.find(isPrivate) || v.addresses[0] || ALL, port: v.port }
}
onMounted(async () => {
  try {
    show(await api.get('/desktop/network'))
  } catch (e) {
    toast.error(e)
  }
})

async function save() {
  busy.value = true
  err.value = null
  try {
    show(await api.put('/desktop/network', f.value))
    const v = st.value
    if (!v.enabled) toast.success(t('The console is no longer served on the network'))
    else if (v.serving)
      toast.success(t('The console is being served on the network at {urls}, without encryption.', { urls: v.urls.join(', ') }))
    else toast.error(t('The console is not being served on the network: {why}', { why: networkReason(v) }))
  } catch (e) {
    err.value = e
    toast.error(e)
  } finally {
    busy.value = false
  }
}
async function copy(url) {
  await navigator.clipboard.writeText(url)
  toast.success(t('Copied'))
}
</script>

<template>
  <form v-if="st" class="card scroll-body page-fill fit-content" @submit.prevent="save">
    <div class="card-b space-y-4 p-4 text-[13px]">
      <p v-if="st.password_pending" class="err-text" role="alert">
        {{ t('Choose the administrator password before serving on the network: close and open this window again.') }}
      </p>
      <label class="flex items-start gap-2">
        <input v-model="f.enabled" type="checkbox" class="mt-1" :disabled="st.password_pending" />
        <span>
          <span class="font-medium">{{ t('Serve this console on the local network') }}</span>
          <span class="hint block">{{
            t(
              'Other people on the same network open the address below in a browser and sign in with their own accounts (Users). It is served while this window is open.',
            )
          }}</span>
        </span>
      </label>

      <div class="grid grid-cols-1 items-start gap-3 md:grid-cols-3">
        <div class="md:col-span-2">
          <label class="lbl" for="net-host">{{ t('Address of this computer') }}</label>
          <select id="net-host" v-model="f.host" class="inp">
            <option v-for="h in hosts" :key="h" :value="h">{{ h }}</option>
            <option :value="ALL">{{ t('All addresses of this computer') }}</option>
          </select>
          <p v-if="f.host === ALL" class="hint">
            {{ t('With all addresses the console goes with this computer to every network it joins: a café or a hotel included.') }}
          </p>
          <p v-if="fieldErr(err, 'host')" class="err-text" role="alert">{{ fieldErr(err, 'host') }}</p>
        </div>
        <div>
          <label class="lbl" for="net-port">{{ t('Port') }}</label>
          <input id="net-port" v-model.number="f.port" type="number" min="1024" max="65535" class="inp" />
          <p v-if="fieldErr(err, 'port')" class="err-text" role="alert">{{ fieldErr(err, 'port') }}</p>
        </div>
      </div>

      <p class="flex items-start gap-2 text-warn">
        <TriangleAlert :size="15" class="mt-0.5 shrink-0" aria-hidden="true" />
        <span>{{
          t(
            'The traffic is not encrypted, passwords included: use it on a network you trust. Whoever reaches this port can try to sign in. To serve the console encrypted, use reqfire serve behind HTTPS.',
          )
        }}</span>
      </p>

      <section>
        <h2 class="sec-t">{{ t('State') }}</h2>
        <template v-if="st.serving">
          <p class="mb-2">{{ t('Being served. Give people this address:') }}</p>
          <div v-for="u in st.urls" :key="u" class="mb-1 flex max-w-md gap-2">
            <input :value="u" readonly class="inp code" :aria-label="t('Address to open in a browser')" @focus="$event.target.select()" />
            <button type="button" class="btn-ghost" :title="t('Copy')" :aria-label="t('Copy') + ' ' + u" @click="copy(u)">
              <Copy :size="14" />{{ t('Copy') }}
            </button>
          </div>
          <p class="hint">
            {{ t('If another computer cannot open it, allow port {port} in the firewall of this computer.', { port: st.port }) }}
          </p>
        </template>
        <template v-else-if="st.enabled">
          <p class="err-text" role="alert">{{ t('Not being served: {why}', { why: networkReason(st) }) }}</p>
          <button type="button" class="btn-ghost mt-2" :disabled="busy" @click="save"><RefreshCw :size="14" />{{ t('Try again') }}</button>
        </template>
        <p v-else class="hint">{{ t('Off: only this window reaches the console.') }}</p>
      </section>
    </div>
    <div class="form-foot">
      <button class="btn" :disabled="busy"><Save :size="14" />{{ busy ? t('Please wait…') : t('Save') }}</button>
    </div>
  </form>
</template>
