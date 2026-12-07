// Visual themes. Each one is a file in themes/ that gives a value to every role of the contract in style.css;
// adding a theme is its file, its @import in style.css and its line here (the go-webbackup registry pattern).
// Every theme has two looks, flat and with volume: `flat: true` marks the ones drawn flat (the other look adds the
// shared relief of style.css, data-volume); the rest are drawn with volume (the other look removes it, data-flat).
// The choices are remembered in this browser and applied when this module is imported, before the first paint;
// they are also saved on the account (PrefMenus), which is what a browser that chose nothing starts from.
import { ref } from 'vue'
import { setChartTheme } from './charts'

export const themes = [
  { id: 'navy', name: 'Navy', scheme: 'light' },
  { id: 'windows-xp', name: 'Windows XP', scheme: 'light' },
  { id: 'matrix', name: 'Matrix', scheme: 'dark' },
  { id: 'graphite', name: 'Graphite', scheme: 'dark', flat: true },
  { id: 'macos-dark', name: 'macOS Dark', scheme: 'dark' },
  { id: 'orange-light', name: 'Orange Light', scheme: 'light', flat: true },
  { id: 'orange-dark', name: 'Orange Dark', scheme: 'dark', flat: true },
  { id: 'purple-light', name: 'Purple Light', scheme: 'light', flat: true },
  { id: 'purple-dark', name: 'Purple Dark', scheme: 'dark', flat: true },
  { id: 'windows-98', name: 'Windows 98', scheme: 'light' },
  { id: 'windows-vista', name: 'Windows Vista', scheme: 'light' },
  { id: 'windows-10', name: 'Windows 10', scheme: 'light', flat: true },
  { id: 'windows-10-dark', name: 'Windows 10 Dark', scheme: 'dark', flat: true },
  { id: 'windows-11', name: 'Windows 11', scheme: 'light' },
  { id: 'windows-11-dark', name: 'Windows 11 Dark', scheme: 'dark' },
  { id: 'ubuntu', name: 'Ubuntu', scheme: 'light' },
  { id: 'high-contrast', name: 'High Contrast', scheme: 'dark', flat: true },
]

const KEY = 'reqfire.theme'
const find = (id) => themes.find((x) => x.id === id)

function stored(key) {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}
function store(key, v) {
  try {
    localStorage.setItem(key, v)
  } catch {
    // private window: the choice lasts until reload
  }
}

export const theme = ref(find(stored(KEY)) ? stored(KEY) : themes[0].id)
// the look of a theme: the one picked for it (kept here too, for a private window), else the one it is drawn in
const picked = {}
const look = (id) => picked[id] ?? stored(KEY + '.flat.' + id) ?? (find(id).flat ? '1' : '0')
export const flat = ref(look(theme.value) === '1')

function apply() {
  const el = globalThis.document?.documentElement
  if (!el) return
  const x = find(theme.value)
  el.dataset.theme = x.id
  el.style.colorScheme = x.scheme
  el.dataset.flat = flat.value && !x.flat
  el.dataset.volume = !flat.value && !!x.flat
  setChartTheme(x.id)
}
apply()

// a theme or look was picked in this page: with the storage unavailable (a private window) it is the only trace
let chosen = false
// the theme whose look the signed-in account brought, to take it back when another account signs in
let lent = null

export function setTheme(id) {
  if (!find(id)) return
  chosen = true
  theme.value = id
  flat.value = look(id) === '1'
  apply()
  store(KEY, id)
}

export function setFlat(on) {
  chosen = true
  flat.value = on
  apply()
  picked[theme.value] = on ? '1' : '0'
  store(KEY + '.flat.' + theme.value, picked[theme.value])
  store(KEY, theme.value) // a look picked here is a choice of this browser too
}

// themeChoice is what the account keeps: the theme and the look it is shown in.
export const themeChoice = () => theme.value + (flat.value ? ':flat' : ':volume')

// useDefaultTheme applies the account's theme and look unless this browser chose one. The desktop window starts
// each time with an empty storage (its address changes), so there the account's choice is the one that lasts.
// An account with no theme, or with one this page does not know, gets the default one: what the account signed in
// before left here is not this one's.
export function useDefaultTheme(v) {
  if (stored(KEY) || chosen) return
  const [id, how] = String(v || '').split(':')
  if (lent) delete picked[lent]
  lent = null
  theme.value = find(id) ? id : themes[0].id
  if (find(id) && (how === 'flat' || how === 'volume')) {
    picked[id] = how === 'flat' ? '1' : '0'
    lent = id
  }
  flat.value = look(theme.value) === '1'
  apply()
}
