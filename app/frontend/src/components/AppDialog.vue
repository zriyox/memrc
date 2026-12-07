<script setup lang="ts">
import { onMounted, useTemplateRef } from 'vue'

defineProps<{ title: string; wide?: boolean }>()
const emit = defineEmits<{ close: [] }>()
const dialog = useTemplateRef('dialog')

onMounted(() => {
  dialog.value?.showModal()
  dialog.value?.querySelector<HTMLElement>('[autofocus]')?.focus()
})

// Only a press that starts on the backdrop closes it, not one that ends there
// after selecting text.
function press(e: MouseEvent): void {
  const r = dialog.value!.getBoundingClientRect() // its edges count as the dialog, too
  const outside = e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom
  if (e.target === dialog.value && outside) emit('close')
}
</script>

<template>
  <dialog ref="dialog" :class="{ wide }" :aria-label="title" @cancel.prevent="emit('close')" @mousedown="press">
    <h3>{{ title }}</h3>
    <slot />
  </dialog>
</template>
