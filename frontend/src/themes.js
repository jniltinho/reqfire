// Visual themes. Each one is a file in themes/ that gives a value to every role of the contract in style.css;
// adding a theme is its file, its @import in style.css and its line here (the go-webbackup registry pattern).
// The choice is remembered in this browser and applied when this module is imported, before the first paint.
import { ref } from 'vue'
import { setChartTheme } from './charts'

export const themes = [
  { id: 'navy', name: 'Navy', scheme: 'light' },
  { id: 'windows-xp', name: 'Windows XP', scheme: 'light' },
  { id: 'matrix', name: 'Matrix', scheme: 'dark' },
  { id: 'graphite', name: 'Graphite', scheme: 'dark' },
  { id: 'macos-dark', name: 'macOS Dark', scheme: 'dark' },
]

const KEY = 'reqfire.theme'
const known = (id) => themes.some((x) => x.id === id)

function stored() {
  try {
    return localStorage.getItem(KEY)
  } catch {
    return null
  }
}

export const theme = ref(known(stored()) ? stored() : themes[0].id)

function apply() {
  const el = globalThis.document?.documentElement
  if (!el) return
  el.dataset.theme = theme.value
  el.style.colorScheme = themes.find((x) => x.id === theme.value).scheme
  setChartTheme(theme.value)
}
apply()

export function setTheme(id) {
  if (!known(id)) return
  theme.value = id
  apply()
  try {
    localStorage.setItem(KEY, id)
  } catch {
    // private window: the choice lasts until reload
  }
}
