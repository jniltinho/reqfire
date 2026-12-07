<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  Activity,
  BarChart3,
  FileJson,
  FlaskConical,
  Gauge,
  History,
  KeyRound,
  Play,
  ScrollText,
  Settings,
  Users,
  Layers,
  Send,
  Braces,
  Radio,
  FolderTree,
  Variable,
  Clock,
  Waypoints,
  ChevronRight,
} from 'lucide-vue-next'
import { api, session, can } from './api'
import { clientRoutes } from './clientPages'
import { t, lang, setLang, useDefaultLang } from './i18n'
import { cancelDialogs } from './dialogs'
import { toast } from './toasts'
import { forgetClientTabs } from './clientStore'
import { theme, useDefaultTheme } from './themes'
import { networkReason } from './network'
import PrefMenus from './components/PrefMenus.vue'
import UserMenu from './components/UserMenu.vue'
import { setChartLocale } from './charts'
import Login from './pages/Login.vue'
import Toasts from './components/Toasts.vue'
import PanelDialogs from './components/PanelDialogs.vue'
import PasswordDialog from './components/dialogs/PasswordDialog.vue'

const route = useRoute()
const router = useRouter()
const appName = computed(() => session.health?.name || 'Reqfire')
const showPw = ref(false)

// the API client's submenus (the routes and their permissions live in clientPages.js)
const clientPages = clientRoutes.map((r) => ({
  ...r,
  icon: { rest: Send, graphql: Braces, realtime: Radio, collections: FolderTree, environments: Variable, history: Clock }[r.key],
}))

const nav = computed(() =>
  [
    { sep: 'Tests' },
    { to: '/', label: 'Dashboard', icon: Gauge, perm: 'read' },
    { to: '/run', label: 'New run', icon: Play, perm: 'operate' },
    { to: '/runs', label: 'Runs', icon: History, perm: 'read' },
    { to: '/compare', label: 'Compare', icon: BarChart3, perm: 'read' },
    { sep: 'Configuration' },
    { to: '/scenarios', label: 'Scenarios', icon: Layers, perm: 'read' },
    { to: '/plans', label: 'Plans', icon: FileJson, perm: 'read' },
    { to: '/probe', label: 'Probe', icon: FlaskConical, perm: 'operate' },
    {
      id: 'client',
      label: 'API Client',
      icon: Waypoints,
      children: clientPages.filter((c) => can(c.perm)),
    },
    { sep: 'Administration' },
    { to: '/settings', label: 'Settings', icon: Settings, perm: 'read' },
    { to: '/users', label: 'Users', icon: Users, perm: 'admin' },
    { to: '/tokens', label: 'API tokens', icon: KeyRound, perm: 'self' },
    { to: '/audit', label: 'Audit', icon: ScrollText, perm: 'audit' },
  ].filter((n) => n.sep || (n.children ? n.children.length : can(n.perm))),
)

// the navigation in groups (side-* hooks: a theme such as Windows XP draws them as task panes); an empty group is hidden
const groups = computed(() => {
  const out = []
  for (const n of nav.value) {
    if (n.sep) out.push({ title: n.sep, items: [] })
    else out[out.length - 1].items.push(n)
  }
  return out.filter((g) => g.items.length)
})
// a menu with submenus: open by click or keyboard, remembered in this browser, forced open on one of its pages
const MENU_KEY = 'reqfire.menus'
const openMenus = ref(readMenus())
function readMenus() {
  try {
    return JSON.parse(localStorage.getItem(MENU_KEY) || '{}') || {}
  } catch {
    return {}
  }
}
const childOn = (n) => n.children?.some((c) => route.path.startsWith(c.to))
const menuOpen = (n) => childOn(n) || !!openMenus.value[n.id]
function toggleMenu(n) {
  openMenus.value = { ...openMenus.value, [n.id]: !menuOpen(n) }
  try {
    localStorage.setItem(MENU_KEY, JSON.stringify(openMenus.value))
  } catch {
    /* private window */
  }
}
const isOn = (to) => (to === '/' ? route.path === '/' : route.path.startsWith(to) && !(to === '/run' && route.path !== '/run'))

async function boot() {
  try {
    session.health = await fetch('/api/health').then((r) => r.json())
  } catch {
    session.health = null
  }
  try {
    session.user = await api.get('/auth/me')
    useDefaultLang(session.user.lang)
    useDefaultTheme(session.user.theme)
  } catch {
    session.user = null
    useDefaultLang(session.health?.lang)
  }
  session.ready = true
  tellNetwork()
}
onMounted(boot)
// the desktop window, once per start, to the first administrator seen: whether the console is on the network
let toldNetwork = false
async function tellNetwork() {
  if (toldNetwork || !session.health?.desktop || !can('admin') || session.user.setup) return
  toldNetwork = true
  try {
    const n = await api.get('/desktop/network')
    if (!n.enabled) return
    if (n.serving) toast.info(t('The console is being served on the network at {urls}, without encryption.', { urls: n.urls.join(', ') }))
    else toast.error(t('The console is not being served on the network: {why}', { why: networkReason(n) }))
  } catch {
    /* Settings shows it */
  }
}
// the browser tab: the page (or "Sign in") in the console's language
watch(
  () => [route.meta.title, appName.value, lang.value, !!session.user, !!session.user?.setup, session.ready],
  () => {
    const page = !session.user || session.user.setup ? t('Sign in') : route.meta.title ? t(route.meta.title) : ''
    document.title = page ? `${page} · ${appName.value}` : appName.value
    setChartLocale(lang.value)
  },
  { immediate: true },
)

// a page opened by its address that the role may not use: back to the Dashboard, saying why
watch(
  () => [route.path, session.user],
  () => {
    const perm = route.meta.perm
    if (perm && session.user && !can(perm)) {
      toast.warn(t('This page is not available for your role.'))
      router.replace('/')
    }
  },
  { immediate: true },
)

async function logout() {
  try {
    await api.post('/auth/logout')
  } catch (e) {
    // already out (401) is fine; anything else is worth reading: the window may still open signed in
    if (e.status !== 401) toast.error(e)
  }
  cancelDialogs()
  forgetClientTabs()
  session.user = null
  router.push('/')
}
async function changeLang(l) {
  setLang(l)
  if (session.user) api.put('/auth/lang', { lang: l }).catch(() => {})
}
</script>

<template>
  <div v-if="!session.ready" class="grid h-full place-items-center text-fg-muted">…</div>
  <Login v-else-if="!session.user || session.user.setup" :app-name="appName" :setup="!!session.user?.setup" @done="boot" />
  <div v-else class="flex h-full flex-col">
    <header class="app-header flex h-12 shrink-0 items-center gap-3 border-b-[3px] border-header-bar bg-header px-4 text-on-header">
      <Activity :size="20" class="text-accent" />
      <span class="text-[15px] font-semibold tracking-wide">{{ appName }}</span>
      <span
        class="rounded-full border border-[color-mix(in_srgb,var(--color-on-header)_25%,transparent)] px-2 text-[10px] text-on-header-muted"
        >v{{ String(session.health?.version || '').replace(/^v/, '') }}</span
      >
      <div class="ml-auto flex items-center gap-2 text-[12px]">
        <PrefMenus @lang="changeLang" />
        <span class="mx-1 h-6 w-px bg-[color-mix(in_srgb,var(--color-on-header)_25%,transparent)]" aria-hidden="true" />
        <UserMenu @password="showPw = true" @logout="logout" />
      </div>
    </header>
    <div class="flex min-h-0 flex-1">
      <nav class="side side-nav w-52 shrink-0 overflow-y-auto border-r border-line bg-surface p-2">
        <div v-for="g in groups" :key="g.title" class="side-group">
          <div class="side-title mt-2 mb-1 px-3 text-[10px] font-semibold tracking-wider text-fg-muted uppercase">{{ t(g.title) }}</div>
          <template v-for="n in g.items" :key="n.to || n.id">
            <template v-if="n.children">
              <button
                type="button"
                class="nav-a side-link side-menu w-full cursor-pointer text-left"
                :class="{ 'has-on': childOn(n) }"
                :aria-expanded="menuOpen(n)"
                :aria-controls="'menu-' + n.id"
                @click="toggleMenu(n)"
              >
                <component :is="n.icon" :size="15" class="side-icon" />{{ t(n.label) }}
                <ChevronRight :size="13" class="side-caret ml-auto" :class="{ 'rotate-90': menuOpen(n) }" aria-hidden="true" />
              </button>
              <div v-show="menuOpen(n)" :id="'menu-' + n.id" class="side-sub">
                <RouterLink
                  v-for="c in n.children"
                  :key="c.to"
                  :to="c.to"
                  class="nav-a side-link side-sublink"
                  :class="{ active: isOn(c.to), 'is-on': isOn(c.to) }"
                >
                  <component :is="c.icon" :size="14" class="side-icon" />{{ t(c.label) }}
                </RouterLink>
              </div>
            </template>
            <RouterLink v-else :to="n.to" class="nav-a side-link" :class="{ active: isOn(n.to), 'is-on': isOn(n.to) }">
              <component :is="n.icon" :size="15" class="side-icon" />{{ t(n.label) }}
            </RouterLink>
          </template>
        </div>
      </nav>
      <main class="app-main min-w-0 flex-1 overflow-hidden p-4">
        <RouterView v-slot="{ Component }">
          <Transition name="page" mode="out-in"><component :is="Component" :key="route.fullPath + theme" /></Transition>
        </RouterView>
      </main>
    </div>
  </div>
  <PasswordDialog v-if="showPw" @close="showPw = false" />
  <Toasts />
  <PanelDialogs />
</template>
