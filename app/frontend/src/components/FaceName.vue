<script setup lang="ts">
import { face } from '../composables/useTeam'

defineProps<{ name: string }>()
</script>

<template><i class="who-face" aria-hidden="true">{{ face(name) }}</i></template>
