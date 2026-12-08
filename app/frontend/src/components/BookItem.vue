<script setup lang="ts">
// A line in the contents: something to open, or a folder if open is given.
// note is what else there is to say about it, on a line of its own.
// tag is a word that sets it apart, like whose it is.
withDefaults(defineProps<{ title: string; note?: string; tag?: string; icon?: string; now?: boolean; open?: boolean; count?: number; tip?: string }>(), { open: undefined })

function step(e: KeyboardEvent, by: number): void {
  const all = [...((e.currentTarget as HTMLElement).closest('.items, .ends')?.querySelectorAll<HTMLElement>('.it') ?? [])]
  all[all.indexOf(e.currentTarget as HTMLElement) + by]?.focus()
}
</script>

<template>
  <button
    class="it" :class="{ sub: !icon }" type="button" :aria-current="now ? 'page' : undefined" :aria-expanded="open" :data-tip="tip"
    @keydown.down.prevent="step($event, 1)" @keydown.up.prevent="step($event, -1)"
  >
    <svg v-if="icon" viewBox="0 0 24 24" aria-hidden="true"><path :d="icon" /></svg>
    <span>{{ title }}<em v-if="note">{{ note }}</em></span>
    <i v-if="tag" class="tm">{{ tag }}</i>
    <small v-if="count !== undefined">{{ count }}</small>
    <svg v-if="open !== undefined" class="turn" viewBox="0 0 10 10" aria-hidden="true"><path d="M3 1l4 4-4 4" /></svg>
  </button>
</template>
