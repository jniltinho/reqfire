import { createApp } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import '@fontsource-variable/inter/wght.css'
import '@fontsource-variable/jetbrains-mono/wght.css'
import './style.css'
import './charts.js'
import './themes.js'
import App from './App.vue'
import { clientRoutes } from './clientPages'
import { t } from './i18n'
import { toast } from './toasts'

// the desktop window saves a download without showing it (no download bar): say where it went
window.addEventListener('reqfire:saved', (e) => toast.success(t('Saved in your downloads folder: {name}', { name: e.detail })))

const pages = [
  ['/', 'Dashboard', () => import('./pages/Dashboard.vue')],
  ['/run', 'New run', () => import('./pages/NewRun.vue')],
  ['/runs', 'Runs', () => import('./pages/Runs.vue')],
  ['/runs/:id(\\d+)', 'Run', () => import('./pages/RunDetail.vue')],
  ['/compare', 'Compare', () => import('./pages/Compare.vue')],
  ['/scenarios', 'Scenarios', () => import('./pages/Scenarios.vue')],
  ['/plans', 'Plans', () => import('./pages/Plans.vue')],
  ['/probe', 'Probe', () => import('./pages/Probe.vue')],
  ['/settings', 'Settings', () => import('./pages/Settings.vue')],
  ['/users', 'Users', () => import('./pages/Users.vue')],
  ['/tokens', 'API tokens', () => import('./pages/Tokens.vue')],
  ['/audit', 'Audit', () => import('./pages/Audit.vue')],
]
const clientPage = {
  rest: () => import('./pages/client/Rest.vue'),
  graphql: () => import('./pages/client/Rest.vue'),
  realtime: () => import('./pages/client/Realtime.vue'),
  collections: () => import('./pages/client/Collections.vue'),
  environments: () => import('./pages/client/Environments.vue'),
  history: () => import('./pages/client/History.vue'),
}

const router = createRouter({
  history: createWebHistory(),
  routes: [
    ...pages.map(([path, title, component]) => ({ path, component, meta: { title } })),
    // the API client: each page names the permission it needs (App.vue sends other roles to the Dashboard)
    ...clientRoutes.map((r) => ({ path: r.to, component: clientPage[r.key], meta: { title: r.label, perm: r.perm, kind: r.key } })),
    { path: '/client', redirect: '/client/rest' },
    { path: '/:p(.*)*', redirect: '/' },
  ],
})

// --view-h: the usable window height in CSS px
const viewport = document.createElement('div')
viewport.style.cssText = 'position:fixed;inset:0;visibility:hidden;pointer-events:none'
document.body.append(viewport)
new ResizeObserver(() => document.documentElement.style.setProperty('--view-h', `${viewport.offsetHeight}px`)).observe(viewport)

createApp(App).use(router).mount('#app')
