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
}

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
