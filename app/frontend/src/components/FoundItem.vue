<script setup lang="ts">
import type { Why } from '../api/types'
import { t, type Key } from '../composables/useText'
import PieceText from './PieceText.vue'

// A line in the contents that was found, and why.
defineProps<{ why: Why; icon?: string; now?: boolean }>()
const parts: Record<string, Key> = { body: 'bodyField', summary: 'inSummary', quote: 'quoteField' }

function step(e: KeyboardEvent, by: number): void {
  const all = [...(e.currentTarget as HTMLElement).closest('.items')!.querySelectorAll<HTMLElement>('.it')]
  all[all.indexOf(e.currentTarget as HTMLElement) + by]?.focus()
}
</script>

<template>
  <button class="it hit" type="button" :aria-current="now ? 'page' : undefined" @keydown.down.prevent="step($event, 1)" @keydown.up.prevent="step($event, -1)">
    <svg v-if="icon" viewBox="0 0 24 24" aria-hidden="true"><path :d="icon" /></svg>
    <span class="why">
      <span><PieceText :of="why.name" /></span>
      <small v-if="why.snippet.length"><i>{{ t(parts[why.in] ?? 'bodyField') }}</i><PieceText :of="why.snippet" /></small>
    </span>
  </button>
</template>
