<script setup>
// A Kibana / OpenSearch Dashboards connection. With "Username and password" the console signs in by itself and
// renews the session; a cookie export works until it expires (SSO consoles).
import { ref } from 'vue'
import LogFilterPreview from '../LogFilterPreview.vue'
import LogFilterCheck from '../LogFilterCheck.vue'
import Modal from '../Modal.vue'
import { api } from '../../api'
import { t } from '../../i18n'
import { toast } from '../../toasts'
import { fieldErr } from '../../format'

const props = defineProps({ conn: Object })
const emit = defineEmits(['close', 'saved'])
const m = ref(null)
const busy = ref(false)
const err = ref(null)
const c = props.conn
const f = ref({
  name: c?.name || '',
  kind: c?.kind || 'opensearch',
  base_url: c?.base_url || 'https://logs.example.com/_dashboards',
  auth_type: c?.auth_type || 'login',
  username: c?.username || '',
  secret: '',
  index: c?.index || 'logs-*',
  time_field: c?.time_field || '@timestamp',
  level_field: c?.level_field ?? 'level',
  message_field: c?.message_field ?? 'message',
  service_field: c?.service_field ?? '',
  duration_field: c?.duration_field ?? '',
  duration_unit: c?.duration_unit || 's',
  id_field: c?.id_field ?? '',
  base_query: c?.base_query || '',
  margin_sec: c?.margin_sec ?? 30,
  enabled: c ? c.enabled : true,
})
const secretLabel = {
  login: 'Password',
  basic: 'Password',
  bearer: 'Token',
  apikey: 'API key (id:key base64)',
  cookie: 'Cookies (browser export or header)',
}
async function save() {
  busy.value = true
  err.value = null
  try {
    const r = c ? await api.put('/connections/' + c.id, f.value) : await api.post('/connections', f.value)
    toast.success(t('Connection {name} saved', { name: r.name }))
    emit('saved', r)
    busy.value = false
    m.value.close()
  } catch (e) {
    err.value = e
    toast.error(e)
    busy.value = false
  }
}
const E = (k) => fieldErr(err.value, k)
</script>

<template>
  <Modal
    ref="m"
    :title="c ? t('Edit log connection {name}', { name: c.name }) : t('New log connection')"
    size="lg"
    :busy="busy"
    @close="emit('close')"
    @submit="save"
  >
    <div class="grid grid-cols-6 items-start gap-3">
      <div class="col-span-2">
        <label class="lbl">{{ t('Name') }}</label>
        <input v-model="f.name" class="inp" />
        <p v-if="E('name')" class="err-text">{{ E('name') }}</p>
      </div>
      <div class="col-span-2">
        <label class="lbl">{{ t('Console') }}</label>
        <select v-model="f.kind" class="inp">
          <option value="opensearch">OpenSearch Dashboards</option>
          <option value="kibana">Kibana</option>
        </select>
      </div>
      <label class="col-span-2 mt-5 flex items-center gap-2 text-[13px]"
        ><input v-model="f.enabled" type="checkbox" />{{ t('Enabled') }}</label
      >
      <div class="col-span-6">
        <label class="lbl">{{ t('Console URL') }}</label>
        <input v-model="f.base_url" class="inp code" />
        <p v-if="E('base_url')" class="err-text">{{ E('base_url') }}</p>
      </div>
      <div class="col-span-6">
        <label class="lbl">{{ t('Authentication') }}</label>
        <div class="flex flex-wrap gap-2">
          <button
            v-for="a in ['login', 'cookie', 'basic', 'bearer', 'apikey', 'none']"
            :key="a"
            type="button"
            class="preset"
            :class="{ on: f.auth_type === a }"
            @click="f.auth_type = a"
          >
            {{
              t(
                {
                  login: 'Username and password (session)',
                  cookie: 'Cookies',
                  basic: 'Basic',
                  bearer: 'Bearer token',
                  apikey: 'API key',
                  none: 'None',
                }[a],
              )
            }}
          </button>
        </div>
        <p class="hint">
          {{
            f.auth_type === 'login'
              ? t('The console signs in with the username and password, keeps the session and signs in again when it expires.')
              : f.auth_type === 'cookie'
                ? t('A cookie export stops working when the session expires (SSO consoles: about 1 hour).')
                : ''
          }}
        </p>
      </div>
      <div v-if="f.auth_type === 'login' || f.auth_type === 'basic'" class="col-span-3">
        <label class="lbl">{{ t('Username') }}</label>
        <input v-model="f.username" class="inp" autocomplete="off" />
        <p v-if="E('username')" class="err-text">{{ E('username') }}</p>
      </div>
      <div v-if="f.auth_type !== 'none'" :class="f.auth_type === 'cookie' ? 'col-span-6' : 'col-span-3'">
        <label class="lbl">{{ t(secretLabel[f.auth_type]) }}</label>
        <textarea
          v-if="f.auth_type === 'cookie'"
          v-model="f.secret"
          class="inp code h-28!"
          :placeholder="c?.secret_info ? t('stored') + ': ' + c.secret_info + ' — ' + t('empty keeps it') : ''"
        />
        <input
          v-else
          v-model="f.secret"
          type="password"
          class="inp"
          autocomplete="new-password"
          :placeholder="c ? t('stored — empty keeps it') : ''"
        />
        <p v-if="E('secret')" class="err-text">{{ E('secret') }}</p>
      </div>
      <div class="col-span-3">
        <label class="lbl">{{ t('Index pattern') }}</label>
        <input v-model="f.index" class="inp code" />
        <p class="hint">{{ t('Where the logs are, e.g. logs-*') }}</p>
      </div>
      <div class="col-span-3">
        <label class="lbl">{{ t('Base filter') }}</label>
        <input v-model="f.base_query" class="inp code" placeholder="partner:ACME" />
        <p class="hint">
          {{ t('Optional. Only log documents that match are read, in the search syntax of Kibana (Lucene), e.g. partner:ACME.') }}
          {{ t('Also: field = value with spaces, "," for several values, ";" for several filters.') }}
        </p>
        <LogFilterPreview :query="f.base_query" />
        <div class="mt-2 flex items-center gap-2">
          <LogFilterCheck :connection-id="c?.id || 0" :base-query="f.base_query" :disabled="!c?.id" />
          <span v-if="!c?.id" class="hint">{{ t('Save the connection to check the filter.') }}</span>
        </div>
      </div>
      <div class="col-span-2">
        <label class="lbl">{{ t('Time field') }}</label
        ><input v-model="f.time_field" class="inp code" />
      </div>
      <div class="col-span-2">
        <label class="lbl">{{ t('Level field') }}</label
        ><input v-model="f.level_field" class="inp code" />
      </div>
      <div class="col-span-2">
        <label class="lbl">{{ t('Message field') }}</label
        ><input v-model="f.message_field" class="inp code" />
      </div>
      <div class="col-span-2">
        <label class="lbl">{{ t('Service field') }}</label
        ><input v-model="f.service_field" class="inp code" />
      </div>
      <div class="col-span-2">
        <label class="lbl">{{ t('Server time field') }}</label>
        <div class="flex gap-1">
          <input v-model="f.duration_field" class="inp code" />
          <select v-model="f.duration_unit" class="inp w-20!">
            <option value="s">s</option>
            <option value="ms">ms</option>
          </select>
        </div>
      </div>
      <div class="col-span-2">
        <label class="lbl">{{ t('Correlation id field') }}</label
        ><input v-model="f.id_field" class="inp code" />
        <p class="hint">{{ t('Joins a request to its log document') }}</p>
      </div>
      <div class="col-span-2">
        <label class="lbl">{{ t('Margin around the run (s)') }}</label>
        <input v-model.number="f.margin_sec" type="number" min="0" max="3600" class="inp" />
        <p class="hint">{{ t('Logs this long before and after the run are read too') }}</p>
      </div>
    </div>
  </Modal>
</template>
