import { ref, watchEffect } from 'vue'

export type Theme = 'light' | 'dark'

const system = matchMedia('(prefers-color-scheme: dark)')
export const theme = ref<Theme>(system.matches ? 'dark' : 'light')
let chosen = false

system.addEventListener('change', (e) => {
  if (!chosen) theme.value = e.matches ? 'dark' : 'light'
})

export function chooseTheme(t: Theme): void {
  chosen = true
  theme.value = t
}

watchEffect(() => (document.documentElement.dataset.theme = theme.value), { flush: 'sync' })
