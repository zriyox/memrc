<script setup lang="ts">
import { nextTick, onMounted, onUnmounted, reactive, ref, useTemplateRef } from 'vue'

// Shows what's in data-tip when the pointer rests on something, or the keyboard
// gets to it. One of these serves the whole window.
const text = ref('')
const place = reactive({ left: '0', top: '0' })
const bubble = useTemplateRef('bubble')
let timer = 0

function over(e: Event): void {
  hide()
  const el = (e.target as Element | null)?.closest?.<HTMLElement>('[data-tip]')
  if (!el?.dataset.tip || (e.type === 'focusin' && !el.matches(':focus-visible'))) return
  // Nothing to add if it's all there to read already.
  const full = el.querySelector<HTMLElement>('.t') ?? el
  if (el.textContent?.includes(el.dataset.tip) && full.scrollWidth <= full.clientWidth) return
  timer = window.setTimeout(() => show(el), 450)
}

async function show(el: HTMLElement): Promise<void> {
  if (!el.isConnected || !el.dataset.tip) return
  text.value = el.dataset.tip
  await nextTick()
  const r = el.getBoundingClientRect()
  const b = bubble.value!.getBoundingClientRect()
  const right = el.closest('.rail') !== null
  const x = right ? r.right + 10 : r.left
  const y = right ? r.top + (r.height - b.height) / 2 : r.bottom + 6
  place.left = `${Math.max(8, Math.min(x, innerWidth - b.width - 8))}px`
  place.top = `${y + b.height > innerHeight - 8 ? r.top - b.height - 6 : y}px`
}

function hide(): void {
  clearTimeout(timer)
  text.value = ''
}

const events = [['pointerover', over], ['focusin', over], ['pointerdown', hide], ['keydown', hide], ['wheel', hide]] as const
onMounted(() => events.forEach(([name, fn]) => document.addEventListener(name, fn, { passive: true })))
onUnmounted(() => events.forEach(([name, fn]) => document.removeEventListener(name, fn)))
</script>

<template>
  <div v-if="text" ref="bubble" class="tip" role="tooltip" :style="place">{{ text }}</div>
</template>
