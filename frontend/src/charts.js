// Chart.js setup. The series colours follow the theme (setChartTheme, called by themes.js): the pages read
// colors.* inside computed data, so a theme change redraws the charts in the new palette.
import { reactive } from 'vue'
import {
  Chart,
  LineController,
  BarController,
  LineElement,
  BarElement,
  PointElement,
  CategoryScale,
  LinearScale,
  Tooltip,
  Legend,
  Filler,
} from 'chart.js'

Chart.register(LineController, BarController, LineElement, BarElement, PointElement, CategoryScale, LinearScale, Tooltip, Legend, Filler)
Chart.defaults.font.family = "'Inter Variable', system-ui, sans-serif"
Chart.defaults.font.size = 11
Chart.defaults.color = '#34516a'
Chart.defaults.borderColor = '#dde8ee'
Chart.defaults.animation = false
// numbers on axes and tooltips in the language of the console
export const setChartLocale = (l) => (Chart.defaults.locale = l === 'en' ? 'en-US' : 'pt-BR')
try {
  setChartLocale(localStorage.getItem('reqfire.lang') || 'en')
} catch {
  setChartLocale('en')
}
Chart.defaults.plugins.legend.labels.boxWidth = 12
Chart.defaults.plugins.legend.labels.boxHeight = 3

const palettes = {
  navy: {
    text: '#34516a',
    grid: '#dde8ee',
    font: "'Inter Variable', system-ui, sans-serif",
    c: {
      teal: '#2cb7c0',
      navy: '#1d3c55',
      blue: '#285783',
      amber: '#e69138',
      red: '#c0392b',
      violet: '#8e44ad',
      gray: '#7f8c8d',
      green: '#1e9e52',
    },
  },
  'windows-xp': {
    text: '#2b2b2b',
    grid: '#d6d2bd',
    font: "Tahoma, Verdana, 'DejaVu Sans', sans-serif",
    c: {
      teal: '#2e8fd8',
      navy: '#0a246a',
      blue: '#0831d9',
      amber: '#e68b2c',
      red: '#c0392b',
      violet: '#7b3fa0',
      gray: '#6d6d6d',
      green: '#3c8d2f',
    },
  },
  matrix: {
    text: '#5fc777',
    grid: '#14361d',
    font: "ui-monospace, 'Cascadia Mono', Menlo, monospace",
    c: {
      teal: '#00ff41',
      navy: '#d6ffe0',
      blue: '#5ff0d0',
      amber: '#ffd23f',
      red: '#ff6b6b',
      violet: '#c58cff',
      gray: '#5fc777',
      green: '#6dff8f',
    },
  },
  'macos-dark': {
    text: '#bcbcbc',
    grid: '#3a3a3c',
    font: "-apple-system, BlinkMacSystemFont, 'SF Pro Text', 'Helvetica Neue', sans-serif",
    c: {
      teal: '#80beff',
      navy: '#d0a8ff',
      blue: '#8ab4f8',
      amber: '#ffd9a0',
      red: '#ffa19d',
      violet: '#c58cff',
      gray: '#a8a8ad',
      green: '#93cd74',
    },
  },
  graphite: {
    text: '#9a9a9a',
    grid: '#2e2e2e',
    font: "'Inter Variable', 'Inter', system-ui, sans-serif",
    c: {
      teal: '#73dc8c',
      navy: '#b39bff',
      blue: '#6cb6ff',
      amber: '#ffc66d',
      red: '#ff6b6b',
      violet: '#e08cff',
      gray: '#8a8a8a',
      green: '#73dc8c',
    },
  },
  'orange-light': {
    text: '#505050',
    grid: '#e6e6e6',
    font: "'Inter Variable', 'Inter', system-ui, sans-serif",
    c: {
      teal: '#ff6c37',
      navy: '#212121',
      blue: '#0265d2',
      amber: '#d98e00',
      red: '#d23f31',
      violet: '#7b4fb5',
      gray: '#8f8f8f',
      green: '#1a9e4b',
    },
  },
  'orange-dark': {
    text: '#b3b3b3',
    grid: '#333333',
    font: "'Inter Variable', 'Inter', system-ui, sans-serif",
    c: {
      teal: '#ff6c37',
      navy: '#c0a8e1',
      blue: '#74aef6',
      amber: '#ffe47e',
      red: '#f79a8e',
      violet: '#e59ad9',
      gray: '#a6a6a6',
      green: '#6bdd9a',
    },
  },
  'purple-light': {
    text: '#505050',
    grid: '#e4e1f0',
    font: "-apple-system, BlinkMacSystemFont, 'Segoe UI', Ubuntu, 'Helvetica Neue', system-ui, sans-serif",
    c: {
      teal: '#695eb8',
      navy: '#2d2466',
      blue: '#1b8fb3',
      amber: '#ec8702',
      red: '#e15251',
      violet: '#b05cc9',
      gray: '#8a86a3',
      green: '#5e9a17',
    },
  },
  'purple-dark': {
    text: '#b5b5b5',
    grid: '#3a3a3a',
    font: "-apple-system, BlinkMacSystemFont, 'Segoe UI', Ubuntu, 'Helvetica Neue', system-ui, sans-serif",
    c: {
      teal: '#a896ff',
      navy: '#46c1e6',
      blue: '#6aa9ff',
      amber: '#ff9a1f',
      red: '#ff5631',
      violet: '#e58cff',
      gray: '#999999',
      green: '#7ecf2b',
    },
  },
}

// the themes below take the series of a light or dark set, with their own accent first, text, grid and font; `more`
// replaces the series that would be under 3:1 on that theme's surface
const set = (base, text, grid, font, teal, navy, more) => ({ text, grid, font, c: { ...palettes[base].c, teal, navy, ...more } })
const segoe = "'Segoe UI', 'Inter Variable', system-ui, sans-serif"
const amber = { amber: '#cc8500' }
Object.assign(palettes, {
  'windows-98': set('windows-xp', '#000000', '#a0a0a0', 'Tahoma, Verdana, sans-serif', '#007474', '#000080', {
    amber: '#965a1d',
    red: '#be382b',
    gray: '#696969',
    green: '#327627',
  }),
  'windows-vista': set('orange-light', '#454545', '#c3d6e7', segoe, '#3c7fb1', '#16436e', amber),
  'windows-10': set('orange-light', '#4c4c4c', '#e5e5e5', segoe, '#0078d7', '#00538f', amber),
  'windows-10-dark': set('orange-dark', '#bababa', '#333333', segoe, '#3a96dd', '#a6d2ff'),
  'windows-11': set('orange-light', '#505050', '#e4ecf5', segoe, '#0067c0', '#09468f', amber),
  'windows-11-dark': set('orange-dark', '#c2c2c2', '#434343', segoe, '#4bc8ff', '#c2e0ff'),
  ubuntu: set('orange-light', '#4f4e52', '#e3dfdb', "'Ubuntu', 'Inter Variable', system-ui, sans-serif", '#e95420', '#5e2750', amber),
  'high-contrast': set('orange-dark', '#ffffff', '#8c8c8c', "'Inter Variable', system-ui, sans-serif", '#ffff00', '#ffffff'),
})

export const colors = reactive({ ...palettes.navy.c })
export const palette = reactive([])

export function setChartTheme(id) {
  const p = palettes[id] || palettes.navy
  Object.assign(colors, p.c)
  palette.splice(0, palette.length, p.c.teal, p.c.navy, p.c.amber, p.c.red, p.c.violet, p.c.gray)
  Chart.defaults.color = p.text
  Chart.defaults.borderColor = p.grid
  Chart.defaults.font.family = p.font
}
setChartTheme('navy')

export const baseOptions = (yTitle, xTitle) => ({
  responsive: true,
  maintainAspectRatio: false,
  interaction: { mode: 'index', intersect: false },
  plugins: { legend: { position: 'bottom', align: 'end' } },
  scales: {
    x: { title: { display: !!xTitle, text: xTitle }, ticks: { maxTicksLimit: 12 }, grid: { display: false } },
    y: { beginAtZero: true, title: { display: !!yTitle, text: yTitle } },
  },
})
