<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, useTemplateRef, watch, watchEffect } from 'vue'
import { api, inApp } from './api'
import AskDialog from './components/AskDialog.vue'
import DotArt from './components/DotArt.vue'
import FindDialog from './components/FindDialog.vue'
import HoverTip from './components/HoverTip.vue'
import PixelArt from './components/PixelArt.vue'
import UpdateDialog from './components/UpdateDialog.vue'
import { books } from './composables/useBook'
import { watchVersion } from './composables/useLoad'
import { still } from './composables/useMotion'
import { lang, t, type Key } from './composables/useText'
import { chooseTheme, theme } from './composables/useTheme'
import { look, showUpdate, update } from './composables/useUpdate'
import { attempt, finding, go, nav, pages, question, toast, type PageName } from './composables/useUi'
import ActivityPage from './pages/ActivityPage.vue'
import ConnectionsPage from './pages/ConnectionsPage.vue'
import HomePage from './pages/HomePage.vue'
import KeysPage from './pages/KeysPage.vue'
import MemoriesPage from './pages/MemoriesPage.vue'
import TeamPage from './pages/TeamPage.vue'
import WelcomePage from './pages/WelcomePage.vue'

const icons: Record<PageName, string> = {
  home: 'M4 11l8-7 8 7v9h-5v-6H9v6H4z',
  memories: 'M5 8h14v12H5zM7 5h10M9 2.5h6M9 13h6',
  team: 'M8.5 11a3.5 3.5 0 100-7 3.5 3.5 0 000 7zM2.5 20a6 6 0 0112 0M16 4.3a3.5 3.5 0 010 6.4M18 14.6a6 6 0 013.5 5.4',
  keys: 'M12 15.5a4 4 0 11-8 0 4 4 0 018 0zM11 12.5L19.5 4M16 7.5l3 3M13.5 10l2 2',
  activity: 'M20 12a8 8 0 11-16 0 8 8 0 0116 0zM12 7.5V12l3 2',
  connections: 'M9 3v5M15 3v5M6 8h12v3a6 6 0 01-12 0zM12 17v4',
}
const views = { home: HomePage, memories: MemoriesPage, team: TeamPage, keys: KeysPage, activity: ActivityPage, connections: ConnectionsPage }
const main = useTemplateRef('main')
const said = ref('') // what the toast says, also while it fades away
watch(toast, (words) => words && (said.value = words))
const ready = ref(false) // settings are in, so nothing has to flash past
const welcome = ref(-1) // the step a new user is at, or -1

watchEffect(() => (document.documentElement.lang = lang.value === 'zh' ? 'zh-CN' : 'en'))
watch(
  () => nav.page,
  () => main.value?.scrollTo(0, 0),
  { flush: 'post' },
)

function switchLang(): void {
  lang.value = lang.value === 'zh' ? 'en' : 'zh'
  void api.saveSetting('lang', lang.value).catch(() => {})
}

// The new colors spread out from the button.
function switchTheme(e: MouseEvent): void {
  const next = theme.value === 'dark' ? 'light' : 'dark'
  const flip = () => chooseTheme(next)
  if (!document.startViewTransition || still()) flip()
  else {
    const r = (e.currentTarget as Element).getBoundingClientRect()
    const x = r.left + r.width / 2
    const y = r.top + r.height / 2
    const far = Math.hypot(Math.max(x, innerWidth - x), Math.max(y, innerHeight - y))
    const change = document.startViewTransition(flip)
    change.ready
      .then(() => {
        const clipPath = [`circle(0 at ${x}px ${y}px)`, `circle(${far}px at ${x}px ${y}px)`]
        document.documentElement.animate({ clipPath }, { duration: 520, easing: 'ease-out', pseudoElement: '::view-transition-new(root)' })
      })
      .catch(() => {})
  }
  void api.saveSetting('theme', next).catch(() => {})
}

function press(e: KeyboardEvent): void {
  if (!(e.metaKey || e.ctrlKey) || e.isComposing || question.value || !ready.value || welcome.value >= 0) return
  const page = pages[Number(e.key) - 1]
  if (document.querySelector('dialog[open]')) return
  if (e.key.toLowerCase() === 'k') finding.value = true
  else if (page) void go(page)
  else return
  e.preventDefault()
}

// The browser's own menu has things like Reload in it.
const noMenu = (e: Event) => e.preventDefault()

onMounted(async () => {
  addEventListener('keydown', press)
  addEventListener('contextmenu', noMenu)
  watchVersion()
  try {
    const s = await api.settings()
    if (s.lang === 'zh' || s.lang === 'en') lang.value = s.lang
    if (s.theme === 'light' || s.theme === 'dark') chooseTheme(s.theme)
    if (s.welcome !== 'done') welcome.value = Number(s.welcome) || 0
  } catch {
    // the page itself will say what's wrong
  }
  ready.value = true
  void look(false)
  setInterval(() => void look(false), 3_600_000) // it only really looks once a day
})
onUnmounted(() => {
  removeEventListener('keydown', press)
  removeEventListener('contextmenu', noMenu)
})

// In a window nobody can see, WebKit never runs animations and never lets go of
// them either. Pages opened there do without.
const quiet = computed(() => (nav.page && document.hidden ? 'quiet' : ''))
</script>

<template>
  <div class="win" :class="{ framed: !inApp }">
    <DotArt :at="welcome >= 0 ? welcome : pages.indexOf(nav.page)" :class="{ faint: welcome < 0 && nav.page !== 'home' }" />
    <div v-if="!inApp" class="lights" aria-hidden="true"><i style="background: #ff5f57" /><i style="background: #febc2e" /><i style="background: #28c840" /></div>
    <Transition name="fade" :css="!still()"><WelcomePage v-if="ready && welcome >= 0" :start="welcome" @step="welcome = $event" @done="welcome = -1" /></Transition>
    <nav v-if="welcome < 0" class="rail" :aria-label="t('nav')">
      <div class="logo"><PixelArt /></div>
      <i class="pill" :style="{ transform: `translateY(${pages.indexOf(nav.page) * 44}px)` }" aria-hidden="true" />
      <button v-for="p in pages" :key="p" type="button" :data-tip="t(p as Key)" :aria-label="t(p as Key)" :aria-current="nav.page === p ? 'page' : undefined" @click="go(p)">
        <svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path :d="icons[p]" /></svg>
      </button>
      <span class="sp" />
      <button v-if="update?.latest" class="fresh" type="button" :data-tip="t('updateTip', { v: update.latest })" :aria-label="t('updateTip', { v: update.latest })" @click="showUpdate = true">
        <svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 4v11M7 11l5 5 5-5M5 20h14" /></svg>
      </button>
      <button class="mono" type="button" :data-tip="t('switchLang')" :aria-label="t('switchLang')" @click="switchLang">{{ lang === 'zh' ? 'EN' : '中' }}</button>
      <button type="button" :data-tip="t('theme')" :aria-label="t('theme')" @click="switchTheme">
        <svg class="i" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="8" /><path d="M12 4a8 8 0 010 16z" fill="currentColor" /></svg>
      </button>
      <button type="button" :data-tip="t('github')" :aria-label="t('github')" @click="attempt(api.openGitHub)">
        <svg class="i solid" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 .5a11.5 11.5 0 00-3.64 22.41c.58.1.79-.25.79-.56v-2.17c-3.2.7-3.88-1.37-3.88-1.37-.52-1.33-1.28-1.69-1.28-1.69-1.05-.71.08-.7.08-.7 1.16.08 1.77 1.19 1.77 1.19 1.03 1.77 2.7 1.26 3.36.96.1-.75.4-1.26.73-1.55-2.55-.29-5.24-1.28-5.24-5.68 0-1.26.45-2.28 1.19-3.09-.12-.29-.52-1.46.11-3.04 0 0 .97-.31 3.17 1.18a11 11 0 015.77 0c2.2-1.49 3.16-1.18 3.16-1.18.63 1.58.23 2.75.12 3.04.74.81 1.18 1.83 1.18 3.09 0 4.41-2.69 5.38-5.25 5.67.41.36.78 1.06.78 2.14v3.17c0 .31.21.67.8.56A11.5 11.5 0 0012 .5z" /></svg>
      </button>
    </nav>
    <main v-if="ready && welcome < 0" :key="nav.page" ref="main" class="page" :class="[nav.page, quiet, { book: nav.page in books }]">
      <component :is="views[nav.page]" />
    </main>
    <div class="toast" :class="{ on: toast }" role="status">{{ said }}</div>
  </div>
  <FindDialog v-if="finding" />
  <UpdateDialog v-if="showUpdate" />
  <AskDialog />
  <HoverTip />
</template>
