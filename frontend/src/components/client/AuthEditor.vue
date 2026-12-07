<script setup>
// A request's (or a folder's, a collection's) authorization. A stored secret shows "stored" until retyped.
import { Lock } from 'lucide-vue-next'
import { t } from '../../i18n'
import VarInput from './VarInput.vue'

const props = defineProps({
  auth: { type: Object, required: true },
  known: { type: Object, default: () => new Set() },
  inherit: { type: Boolean, default: true },
  disabled: Boolean,
})
const varHint = '{' + '{variable}' + '}'
const types = [
  ['inherit', 'Inherit from the folder or collection'],
  ['none', 'No authorization'],
  ['bearer', 'Bearer token'],
  ['basic', 'Basic (user and password)'],
  ['apikey', 'API key'],
]
function retype() {
  props.auth.stored = false
}
</script>

<template>
  <div class="grid max-w-[720px] gap-3">
    <div>
      <label class="lbl">{{ t('Type') }}</label>
      <select v-model="auth.type" class="inp" :aria-label="t('Type')" :disabled="disabled">
        <option v-for="[v, l] in types.filter((x) => inherit || x[0] !== 'inherit')" :key="v" :value="v">{{ t(l) }}</option>
      </select>
    </div>
    <template v-if="auth.type === 'bearer'">
      <div>
        <label class="lbl">{{ t('Token') }}</label>
        <button v-if="auth.stored" type="button" class="inp flex items-center gap-2 text-fg-muted" :disabled="disabled" @click="retype">
          <Lock :size="12" />{{ t('stored') }}
        </button>
        <VarInput
          v-else
          v-model="auth.token"
          type="password"
          :known="known"
          :disabled="disabled"
          placeholder="{{token}}"
          :label="t('Token')"
        />
      </div>
    </template>
    <template v-else-if="auth.type === 'basic'">
      <div>
        <label class="lbl">{{ t('User') }}</label
        ><VarInput v-model="auth.user" :known="known" :disabled="disabled" :label="t('User')" />
      </div>
      <div>
        <label class="lbl">{{ t('Password') }}</label>
        <button v-if="auth.stored" type="button" class="inp flex items-center gap-2 text-fg-muted" :disabled="disabled" @click="retype">
          <Lock :size="12" />{{ t('stored') }}
        </button>
        <VarInput v-else v-model="auth.password" type="password" :known="known" :disabled="disabled" :label="t('Password')" />
      </div>
    </template>
    <template v-else-if="auth.type === 'apikey'">
      <div class="grid grid-cols-[1fr_1fr_auto] gap-2">
        <div>
          <label class="lbl">{{ t('Key name') }}</label
          ><VarInput v-model="auth.key" :known="known" :disabled="disabled" placeholder="X-API-Key" :label="t('Key name')" />
        </div>
        <div>
          <label class="lbl">{{ t('Value') }}</label>
          <button v-if="auth.stored" type="button" class="inp flex items-center gap-2 text-fg-muted" :disabled="disabled" @click="retype">
            <Lock :size="12" />{{ t('stored') }}
          </button>
          <VarInput v-else v-model="auth.value" type="password" :known="known" :disabled="disabled" :label="t('Value')" />
        </div>
        <div>
          <label class="lbl">{{ t('Send in') }}</label>
          <select v-model="auth.in" class="inp" :aria-label="t('Send in')" :disabled="disabled">
            <option value="header">{{ t('Header') }}</option>
            <option value="query">{{ t('Query parameter') }}</option>
          </select>
        </div>
      </div>
    </template>
    <p v-if="['bearer', 'basic', 'apikey'].includes(auth.type)" class="hint">
      {{
        t(
          'Typed secrets are stored encrypted when saved and only sent to the hosts they are bound to. Use {v} to take one from the environment.',
          { v: varHint },
        )
      }}
    </p>
  </div>
</template>
