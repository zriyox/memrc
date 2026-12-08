<script setup lang="ts">
import type { Choice } from '../api/types'
import { explain } from '../composables/useText'

defineProps<{ c: Choice; on: boolean; fixed?: string }>()
defineEmits<{ flip: [] }>()
</script>

<template>
  <button class="tick repo" type="button" role="checkbox" :aria-checked="on" :disabled="!!c.why || !!fixed" @click="$emit('flip')">
    <i aria-hidden="true" /><span>{{ c.repo || c.name }}<small>{{ c.why ? explain(c.why) : fixed || c.name }}</small></span>
  </button>
</template>
