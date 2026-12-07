<script setup>
// Sign-in: a card 10% of the window height below the top, over the navy band of the brand. In the desktop window
// the same card asks for the administrator password to be chosen, while it is still the generated one (setup).
import { computed, ref } from 'vue'
import { Activity, Eye, EyeOff, Gauge, KeyRound, LogIn, Save, Timer, User, Waves } from 'lucide-vue-next'
import { api, session } from '../api'
import { t, setLang } from '../i18n'
import { fieldErr } from '../format'
import PrefMenus from '../components/PrefMenus.vue'

const props = defineProps({ appName: String, setup: Boolean })
const emit = defineEmits(['done'])
const username = ref('')
const password = ref('')
const confirm = ref('')
const show = ref(false)
const busy = ref(false)
const error = ref('')
const fields = ref(null)
// only the desktop window offers to stay signed in: a browser never sees the option
const desktop = computed(() => !!session.health?.desktop)
const remember = ref(true)

async function submit() {
  error.value = ''
  fields.value = null
  if (props.setup && password.value !== confirm.value) {
    fields.value = { fields: { confirm: t('The passwords differ') } }
    return
  }
  busy.value = true
  try {
    const keep = desktop.value && remember.value
    if (props.setup) await api.post('/auth/setup', { password: password.value, remember: keep })
    else session.user = await api.post('/auth/login', { username: username.value, password: password.value, remember: keep })
    emit('done')
  } catch (e) {
    fields.value = e
    if (fieldErr(e, 'password')) return
    error.value = e.status === 401 && !props.setup ? t('Invalid username or password') : e.message
    // the password was chosen somewhere else meanwhile: this session is over, the sign-in page takes its place
    if (props.setup && (e.status === 409 || e.status === 403)) emit('done')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="login-page">
    <div class="login-band" aria-hidden="true">
      <svg class="login-wave" viewBox="0 0 1200 120" preserveAspectRatio="none">
        <path d="M0 80 L180 80 L230 30 L290 105 L340 55 L420 80 L640 80 L690 20 L760 110 L810 60 L880 80 L1200 80" />
      </svg>
    </div>
    <PrefMenus class="login-lang" @lang="setLang" />

    <div class="login-wrap">
      <div class="login-brand">
        <span class="login-mark"><Activity :size="26" /></span>
        <div>
          <div class="text-[22px] leading-tight font-semibold">{{ appName }}</div>
          <div class="text-[12px] text-on-header-muted">{{ t('Load, latency and jitter tests of APIs') }}</div>
        </div>
      </div>

      <form class="login-card" @submit.prevent="submit">
        <h1 class="text-[15px] font-semibold text-fg-strong">
          {{ setup ? t('Choose the administrator password') : t('Sign in to the console') }}
        </h1>
        <p v-if="setup" class="hint">
          {{ t('Choose the password of the administrator account. You sign in with it from now on.') }}
        </p>
        <div>
          <label class="lbl" for="u">{{ t('Username') }}</label>
          <div class="login-field">
            <User :size="15" />
            <input v-if="setup" id="u" :value="session.user?.username" class="inp" autocomplete="username" readonly />
            <input v-else id="u" v-model="username" class="inp" autocomplete="username" autofocus required />
          </div>
        </div>
        <div>
          <label class="lbl" for="p">{{ setup ? t('New password') : t('Password') }}</label>
          <div class="login-field">
            <KeyRound :size="15" />
            <input
              id="p"
              v-model="password"
              class="inp"
              :type="show ? 'text' : 'password'"
              :autocomplete="setup ? 'new-password' : 'current-password'"
              :autofocus="setup"
              :aria-describedby="setup ? 'p-hint' : undefined"
              required
            />
            <button type="button" class="login-eye" :aria-label="show ? t('Hide password') : t('Show password')" @click="show = !show">
              <EyeOff v-if="show" :size="15" /><Eye v-else :size="15" />
            </button>
          </div>
          <p v-if="setup" id="p-hint" class="hint">{{ t('At least 8 characters') }}</p>
          <p v-if="fieldErr(fields, 'password')" class="err-text" role="alert">{{ fieldErr(fields, 'password') }}</p>
        </div>
        <div v-if="setup">
          <label class="lbl" for="p2">{{ t('Repeat the new password') }}</label>
          <div class="login-field">
            <KeyRound :size="15" />
            <input id="p2" v-model="confirm" class="inp" :type="show ? 'text' : 'password'" autocomplete="new-password" required />
          </div>
          <p v-if="fieldErr(fields, 'confirm')" class="err-text" role="alert">{{ fieldErr(fields, 'confirm') }}</p>
        </div>
        <label v-if="desktop" class="flex items-center gap-2 text-[12px]">
          <input v-model="remember" type="checkbox" />{{ t('Keep me signed in on this computer') }}
        </label>
        <p v-if="error" class="login-error" role="alert">{{ error }}</p>
        <button class="login-btn" :disabled="busy">
          <Save v-if="setup" :size="15" /><LogIn v-else :size="15" />
          {{ busy ? t('Please wait…') : setup ? t('Save and continue') : t('Sign in') }}
        </button>
        <ul class="login-feats">
          <li><Gauge :size="13" />{{ t('10 to 500 agents per level') }}</li>
          <li><Timer :size="13" />{{ t('p50, p95, p99 and jitter') }}</li>
          <li><Waves :size="13" />{{ t('Server logs side by side') }}</li>
        </ul>
      </form>
      <p class="login-foot">{{ session.health?.version ? 'v' + String(session.health.version).replace(/^v/, '') : '' }}</p>
    </div>
  </div>
</template>

<style scoped>
.login-page {
  position: relative;
  height: 100%;
  overflow: auto;
  background-color: var(--color-page);
  background-image: radial-gradient(var(--color-page-dots) 1px, transparent 1px);
  background-size: 22px 22px;
}
.login-band {
  position: absolute;
  inset: 0 0 auto 0;
  height: 42%;
  background: linear-gradient(160deg, var(--color-header) 0%, var(--color-header) 45%, var(--color-header-top) 100%);
  border-bottom: 4px solid var(--color-header-bar);
  overflow: hidden;
}
.login-wave {
  position: absolute;
  left: 0;
  right: 0;
  bottom: 18%;
  width: 100%;
  height: 120px;
  fill: none;
  stroke: color-mix(in srgb, var(--color-header-bar) 35%, transparent);
  stroke-width: 2.5;
  stroke-linejoin: round;
}
.login-lang {
  position: absolute;
  top: 8px;
  right: 12px;
  z-index: 2;
  color: var(--color-on-header);
}
/* 10% of the window height below the top */
.login-wrap {
  position: relative;
  width: min(400px, 92vw);
  margin: calc(var(--view-h) * 0.1) auto 2rem;
}
.login-brand {
  display: flex;
  align-items: center;
  gap: 12px;
  color: var(--color-on-header);
  margin-bottom: 18px;
}
.login-mark {
  display: grid;
  place-items: center;
  width: 46px;
  height: 46px;
  border-radius: 8px;
  background: color-mix(in srgb, var(--color-header-bar) 14%, transparent);
  border: 1px solid color-mix(in srgb, var(--color-header-bar) 55%, transparent);
  color: var(--color-header-bar);
}
.login-card {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 24px 26px 20px;
  background: var(--color-surface);
  border: 1px solid var(--color-line);
  border-top: 3px solid var(--color-login-box-bar, var(--color-accent));
  border-radius: 8px;
  box-shadow:
    0 18px 40px rgba(18, 40, 58, 0.22),
    0 2px 6px rgba(18, 40, 58, 0.12);
}
.login-field {
  position: relative;
  display: flex;
  align-items: center;
}
.login-field > svg {
  position: absolute;
  left: 10px;
  color: var(--color-fg-muted);
  pointer-events: none;
}
.login-field .inp {
  height: 38px;
  padding-left: 34px;
  font-size: 14px;
  border-radius: 6px;
}
.login-eye {
  position: absolute;
  right: 8px;
  color: var(--color-fg-muted);
  cursor: pointer;
}
.login-eye:hover {
  color: var(--color-fg);
}
.login-error {
  padding: 8px 10px;
  border-radius: 6px;
  background: var(--color-err-soft);
  color: var(--color-on-err-soft);
  font-size: 12px;
}
.login-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  height: 40px;
  border-radius: 6px;
  background: linear-gradient(to bottom, var(--color-action-top), var(--color-action));
  border: 1px solid var(--color-action-line);
  color: var(--color-on-action);
  font-weight: 600;
  font-size: 14px;
  cursor: pointer;
  box-shadow: 0 1px 2px rgba(18, 40, 58, 0.3);
  transition:
    filter 0.15s,
    transform 0.15s;
}
.login-btn:hover {
  filter: brightness(1.12);
}
.login-btn:active {
  transform: translateY(1px);
}
.login-btn:disabled {
  opacity: 0.6;
  cursor: wait;
}
.login-feats {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 6px 14px;
  margin-top: 4px;
  padding-top: 12px;
  border-top: 1px solid var(--color-line-soft);
  color: var(--color-fg-muted);
  font-size: 11px;
}
.login-feats li {
  display: flex;
  align-items: center;
  gap: 4px;
}
.login-feats svg {
  color: var(--color-accent-strong);
}
.login-foot {
  margin-top: 14px;
  text-align: center;
  font-size: 11px;
  color: var(--color-fg-muted);
}
</style>
