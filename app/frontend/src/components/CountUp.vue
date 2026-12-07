<script setup lang="ts">
import { useCount } from '../composables/useMotion'

const props = defineProps<{ n: number }>()
const shown = useCount(() => props.n)
</script>

<template>
  <b>{{ shown }}</b>
</template>
