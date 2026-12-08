<script setup lang="ts">
import { onBeforeUnmount, onMounted, onUnmounted, useTemplateRef, watch } from 'vue'
import { back, type Book } from '../composables/useBook'

// page is what's on show right now. It changes a moment after book.open, once
// there's something to show, so nothing goes blank in between.
const props = defineProps<{ book: Book; page: string }>()
const side = useTemplateRef('side')
const paper = useTemplateRef('paper')

const keep = (page: string) => {
  if (page && paper.value) props.book.down[page] = paper.value.scrollTop
}
const arrive = () => {
  if (paper.value) paper.value.scrollTop = props.book.down[props.page] ?? 0
}
watch(() => props.page, (_, was) => keep(was))
watch(() => props.page, arrive, { flush: 'post' })

// The contents come in later than the page itself. Until they're long enough,
// there's no going back to where they were.
let sought = props.book.side
function find(): void {
  if (!side.value || !sought) return
  side.value.scrollTop = sought
  if (side.value.scrollTop >= sought) sought = 0
}
const seek = new MutationObserver(find)

function press(e: KeyboardEvent): void {
  if (!(e.metaKey || e.ctrlKey) || e.key !== '[' || document.querySelector('dialog[open]')) return
  e.preventDefault()
  back(props.book)
}
onMounted(() => {
  arrive()
  find()
  seek.observe(side.value!, { childList: true, subtree: true })
  addEventListener('keydown', press)
})
onBeforeUnmount(() => {
  keep(props.page)
  props.book.side = side.value?.scrollTop ?? 0
})
onUnmounted(() => {
  seek.disconnect()
  removeEventListener('keydown', press)
})

// The wheel means the user decides where to be.
const free = () => (sought = 0)
</script>

<template>
  <aside class="tree">
    <slot name="top" />
    <div ref="side" class="items" @wheel.passive="free"><slot name="side" /></div>
    <div v-if="$slots.ends" class="ends"><slot name="ends" /></div>
  </aside>
  <section ref="paper" class="paper" tabindex="-1"><slot /></section>
</template>
