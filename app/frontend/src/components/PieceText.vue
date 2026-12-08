<script setup lang="ts">
import type { Piece } from '../api/types'

defineProps<{ of: Piece[] }>()
</script>

<template><template v-for="(p, i) in of" :key="i"><mark v-if="p.hit">{{ p.text }}</mark><template v-else>{{ p.text }}</template></template></template>
