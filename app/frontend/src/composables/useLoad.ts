import { onUnmounted, ref, shallowRef, watch, type ShallowRef, type Ref } from 'vue'
import { api } from '../api'
import { codeOf } from './useText'

// version goes up whenever something changed, here or in a terminal.
export const version = ref('')

let started = false
export function watchVersion(): void {
  if (started) return
  started = true
  const look = async () => {
    if (document.hidden) return
    try {
      version.value = await api.version()
    } catch (e) {
      version.value = codeOf(e) // pages will run into it too, and say so
    }
  }
  void look()
  setInterval(look, 1500)
  addEventListener('focus', look)
  api.onChanged(look) // a colleague did something
}

interface Load<T> {
  data: ShallowRef<T | null>
  error: Ref<string>
  slow: Ref<boolean>
  reload: () => Promise<void>
}

// useLoad fetches what a page shows, and again whenever it may have changed.
// hold says when not to, so nobody's typing gets wiped out.
export function useLoad<T>(fetch: () => Promise<T>, hold: () => boolean = () => false): Load<T> {
  const data = shallowRef<T | null>(null)
  const error = ref('')
  const slow = ref(false)
  let latest = 0

  async function reload(): Promise<void> {
    const mine = ++latest
    // A spinner that's gone before you can read it only flickers.
    const timer = window.setTimeout(() => (slow.value = data.value === null), 200)
    try {
      const got = await fetch()
      if (mine !== latest) return
      data.value = got
      error.value = ''
    } catch (e) {
      if (mine === latest) error.value = codeOf(e)
    } finally {
      clearTimeout(timer)
      if (mine === latest) slow.value = false
    }
  }

  const stop = watch(version, () => {
    if (!hold()) void reload()
  })
  onUnmounted(stop)
  void reload()
  return { data, error, slow, reload }
}
