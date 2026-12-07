<script setup>
// The user's menu at the right of the header: initials, name and role; opens with the account, what the role
// allows, and the actions (password, API tokens, sign out).
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { ChevronDown, KeyRound, Lock, LogOut, ShieldCheck } from 'lucide-vue-next'
import { session } from '../api'
import { t } from '../i18n'

const emit = defineEmits(['password', 'logout'])
const open = ref(false)
const box = ref(null)

const u = computed(() => session.user || {})
const name = computed(() => u.value.full_name || u.value.username || '')
const initials = computed(() =>
  name.value
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => w[0].toUpperCase())
    .join(''),
)
const roleText = {
  admin: 'Everything: tests, configuration, users and audit.',
  operator: 'Runs tests and probes; edits scenarios, plans and log connections.',
  viewer: 'Reads the runs and downloads the reports.',
}

function go(ev) {
  open.value = false
  emit(ev)
}
function outside(e) {
  if (open.value && box.value && !box.value.contains(e.target)) open.value = false
}
function esc(e) {
  if (e.key === 'Escape') open.value = false
}
onMounted(() => {
  document.addEventListener('pointerdown', outside)
  document.addEventListener('keydown', esc)
})
onUnmounted(() => {
  document.removeEventListener('pointerdown', outside)
  document.removeEventListener('keydown', esc)
})
</script>

<template>
  <div ref="box" class="relative">
    <button type="button" class="user-btn" aria-haspopup="menu" :aria-expanded="open" :aria-label="t('Account')" @click="open = !open">
      <span class="user-av" aria-hidden="true">{{ initials }}</span>
      <span class="hidden min-w-0 flex-col items-start text-left md:flex">
        <span class="max-w-[12rem] truncate text-[13px] leading-4 font-semibold">{{ name }}</span>
        <span class="user-role">{{ t(u.role) }}</span>
      </span>
      <ChevronDown :size="14" class="opacity-70" aria-hidden="true" />
    </button>

    <div v-if="open" role="menu" class="um">
      <div class="um-head">
        <span class="user-av big" aria-hidden="true">{{ initials }}</span>
        <div class="min-w-0">
          <div class="truncate font-semibold text-fg-strong">{{ name }}</div>
          <div class="truncate text-[12px] text-fg-muted">@{{ u.username }}</div>
        </div>
      </div>
      <div class="um-role">
        <div class="flex items-center gap-2">
          <ShieldCheck :size="14" class="text-accent-strong" aria-hidden="true" />
          <span class="text-[12px] text-fg-muted">{{ t('Role') }}:</span>
          <span class="role-chip" :class="u.role">{{ t(u.role) }}</span>
        </div>
        <p class="mt-1 text-[12px] text-fg-muted">{{ t(roleText[u.role] || '') }}</p>
      </div>
      <button type="button" role="menuitem" class="um-item" @click="go('password')"><Lock :size="15" />{{ t('Change password') }}</button>
      <RouterLink to="/tokens" role="menuitem" class="um-item" @click="open = false"
        ><KeyRound :size="15" />{{ t('My API tokens') }}</RouterLink
      >
      <div class="um-sep" />
      <button type="button" role="menuitem" class="um-item danger" @click="go('logout')"><LogOut :size="15" />{{ t('Sign out') }}</button>
    </div>
  </div>
</template>

<style scoped>
.user-role {
  font-size: 10px;
  line-height: 14px;
  font-weight: 600;
  letter-spacing: 0.06em;
  text-transform: uppercase;
  color: var(--color-on-header-muted);
}
.um {
  position: absolute;
  right: 0;
  z-index: 60;
  margin-top: 6px;
  width: 280px;
  background: var(--color-surface);
  color: var(--color-fg);
  border: 1px solid var(--color-pop-line, var(--color-line));
  border-radius: var(--r-card, 5px);
  box-shadow: var(--shadow-pop);
  overflow: hidden;
  font-size: 13px;
}
.um-head {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 14px;
  background: var(--color-surface-2);
  border-bottom: 1px solid var(--color-line);
}
.user-av.big {
  width: 40px;
  height: 40px;
  font-size: 14px;
  background: var(--color-action);
  color: var(--color-on-action);
}
.um-role {
  padding: 10px 14px;
  border-bottom: 1px solid var(--color-line);
}
.um-item {
  display: flex;
  width: 100%;
  align-items: center;
  gap: 10px;
  padding: 9px 14px;
  cursor: pointer;
  text-align: left;
  color: var(--color-fg);
}
.um-item:hover {
  background: var(--color-row-hover);
}
.um-item svg {
  color: var(--color-fg-muted);
}
.um-item.danger,
.um-item.danger svg {
  color: var(--color-err);
}
.um-sep {
  height: 1px;
  background: var(--color-line);
}
</style>
