<script setup>
// Language and theme as icon buttons (go-cmdb header pattern): each opens a menu with the current choice checked.
// Emits 'lang' with the picked language (the caller decides whether to save it on the account); themes apply here
// and, when somebody is signed in, are saved on the account.
import { onMounted, onUnmounted, ref } from 'vue'
import { Check, Languages, Moon, Palette } from 'lucide-vue-next'
import { t, lang, languages } from '../i18n'
import { themes, theme, setTheme, flat, setFlat, themeChoice } from '../themes'
import { api, session } from '../api'

const emit = defineEmits(['lang'])
const open = ref('') // '', 'lang' or 'theme'
const box = ref(null)

function toggle(m) {
  open.value = open.value === m ? '' : m
}
function pickLang(id) {
  open.value = ''
  if (id !== lang.value) emit('lang', id)
}
// the account keeps the choice too: the desktop window has no storage that outlives it
const saveTheme = () => session.user && api.put('/auth/theme', { theme: themeChoice() }).catch(() => {})
function pickTheme(id) {
  open.value = ''
  setTheme(id)
  saveTheme()
}
function pickFlat(on) {
  open.value = ''
  setFlat(on)
  saveTheme()
}
function outside(e) {
  if (open.value && box.value && !box.value.contains(e.target)) open.value = ''
}
function esc(e) {
  if (e.key === 'Escape') open.value = ''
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
  <div ref="box" class="flex items-center gap-1">
    <div class="relative">
      <button
        type="button"
        class="hdr-icon"
        :title="t('Language')"
        :aria-label="t('Language')"
        aria-haspopup="menu"
        :aria-expanded="open === 'lang'"
        @click="toggle('lang')"
      >
        <Languages :size="18" aria-hidden="true" />
      </button>
      <div v-if="open === 'lang'" role="menu" class="pref-menu w-44">
        <div class="pref-head">{{ t('Language') }}</div>
        <button
          v-for="[id, label] in languages"
          :key="id"
          type="button"
          role="menuitemradio"
          :aria-checked="lang === id"
          class="pref-item"
          @click="pickLang(id)"
        >
          <Check :size="14" :class="lang === id ? 'text-accent-strong' : 'invisible'" aria-hidden="true" />
          <span :class="lang === id ? 'font-semibold' : ''">{{ label }}</span>
        </button>
      </div>
    </div>
    <div class="relative">
      <button
        type="button"
        class="hdr-icon"
        :title="t('Theme')"
        :aria-label="t('Theme')"
        aria-haspopup="menu"
        :aria-expanded="open === 'theme'"
        @click="toggle('theme')"
      >
        <Palette :size="18" aria-hidden="true" />
      </button>
      <div v-if="open === 'theme'" role="menu" class="pref-menu w-52">
        <div class="pref-head">{{ t('Theme') }}</div>
        <div role="group" :aria-label="t('Theme')">
          <button
            v-for="x in themes"
            :key="x.id"
            type="button"
            role="menuitemradio"
            :aria-checked="theme === x.id"
            class="pref-item"
            @click="pickTheme(x.id)"
          >
            <Check :size="14" :class="theme === x.id ? 'text-accent-strong' : 'invisible'" aria-hidden="true" />
            <span class="flex-1" :class="theme === x.id ? 'font-semibold' : ''">{{ t(x.name) }}</span>
            <Moon v-if="x.scheme === 'dark'" :size="13" class="text-fg-muted" aria-hidden="true" />
          </button>
        </div>
        <div class="pref-head border-t border-line">{{ t('Look') }}</div>
        <div role="group" :aria-label="t('Look')">
          <button
            v-for="[on, label] in [
              [false, 'With volume'],
              [true, 'Flat'],
            ]"
            :key="label"
            type="button"
            role="menuitemradio"
            :aria-checked="flat === on"
            class="pref-item"
            @click="pickFlat(on)"
          >
            <Check :size="14" :class="flat === on ? 'text-accent-strong' : 'invisible'" aria-hidden="true" />
            <span :class="flat === on ? 'font-semibold' : ''">{{ t(label) }}</span>
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.pref-menu {
  position: absolute;
  right: 0;
  z-index: 50;
  margin-top: 4px;
  border: 1px solid var(--color-pop-line, var(--color-line));
  background: var(--color-surface);
  color: var(--color-fg);
  box-shadow: var(--shadow-pop);
  border-radius: var(--r-card, 5px);
  max-height: calc(100vh - 64px); /* the list of themes is long: it scrolls inside the window */
  overflow-y: auto;
  font-size: 13px;
}
.pref-head {
  padding: 6px 12px;
  border-bottom: 1px solid var(--color-line);
  font-size: 11px;
  font-weight: 600;
  text-transform: uppercase;
  color: var(--color-fg-muted);
}
.pref-item {
  display: flex;
  width: 100%;
  align-items: center;
  gap: 8px;
  padding: 5px 12px;
  text-align: left;
  cursor: pointer;
}
.pref-item:hover {
  background: var(--color-row-hover);
}
</style>
