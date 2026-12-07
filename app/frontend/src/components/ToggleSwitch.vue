<script setup lang="ts">
defineProps<{ on: boolean; label: string; text: string; disabled?: boolean }>()
defineEmits<{ flip: [] }>()
</script>

<template>
  <button class="sw" type="button" role="switch" :aria-checked="on" :aria-label="label" :disabled="disabled" @click="$emit('flip')">
    <i />{{ text }}
  </button>
</template>
