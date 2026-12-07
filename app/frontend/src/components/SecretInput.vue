<script setup lang="ts">
import { ref } from 'vue'
import PeekButton from './PeekButton.vue'

// A box to type a value into, with an eye to check what was typed.
withDefaults(defineProps<{ secret?: boolean; first?: boolean }>(), { secret: true })
const value = defineModel<string>({ required: true })
const open = ref(false)
</script>

<template>
  <span class="secret">
    <input v-model="value" :type="secret && !open ? 'password' : 'text'" :autofocus="first" autocomplete="off" spellcheck="false" />
    <PeekButton v-if="secret" v-model="open" />
  </span>
</template>
