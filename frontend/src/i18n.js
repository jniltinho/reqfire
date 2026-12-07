// Interface language: source strings are English, locales/pt-BR.js translates them. t() is reactive.
import { ref } from 'vue'
import ptBase from './locales/pt-BR.js'
import ptRuns from './locales/pt-BR.runs.js'
import ptConfig from './locales/pt-BR.config.js'
import ptAdmin from './locales/pt-BR.admin.js'
import ptClient from './locales/pt-BR.client.js'

const dict = { 'pt-BR': { ...ptBase, ...ptRuns, ...ptConfig, ...ptAdmin, ...ptClient } }
const KEY = 'reqfire.lang'
const stored = () => {
  try {
    const v = localStorage.getItem(KEY)
    return v === 'en' || v === 'pt-BR' ? v : null
  } catch {
    return null
  }
}
export const languages = [
  ['pt-BR', 'Português'],
  ['en', 'English'],
]
export const lang = ref(stored() || ((navigator.language || '').toLowerCase().startsWith('pt') ? 'pt-BR' : 'en'))
document.documentElement.lang = lang.value

export function setLang(l) {
  lang.value = l
  try {
    localStorage.setItem(KEY, l)
  } catch {
    /* private window */
  }
  document.documentElement.lang = l
}

// useDefaultLang applies the user's (or the console's) language unless this browser chose one
export function useDefaultLang(l) {
  if (!stored() && (l === 'en' || l === 'pt-BR')) {
    lang.value = l
    document.documentElement.lang = l
  }
}

export function t(text, vars) {
  const s = dict[lang.value]?.[text] ?? text
  return vars ? s.replace(/\{(\w+)\}/g, (m, k) => (k in vars ? String(vars[k]) : m)) : s
}

export const locale = () => (lang.value === 'en' ? 'en-US' : 'pt-BR')
