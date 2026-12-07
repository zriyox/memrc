<script setup lang="ts">
const model = defineModel<boolean>({ required: true })
</script>

<template>
  <button class="tick" type="button" role="checkbox" :aria-checked="model" @click="model = !model">
    <i aria-hidden="true" /><span><slot /></span>
  </button>
</template>
