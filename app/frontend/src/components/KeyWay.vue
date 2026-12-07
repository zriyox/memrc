<script setup lang="ts">
import { computed } from 'vue'
import type { KeyFull } from '../api/types'
import { day, t, who } from '../composables/useText'

// A key's way from you to whoever used it last.
const props = defineProps<{ k: KeyFull }>()
const stops = computed(() =>
  props.k.uses
    .filter((u) => u.replaced || u.agent !== 'you')
    .toSorted((a, b) => b.at - a.at)
    .slice(0, 2)
    .reverse(),
)
</script>

<template>
  <div class="way" :class="{ idle: !stops.length }">
    <span>{{ t('you') }}</span>
    <span v-for="(u, i) in stops" :key="i" :class="{ rep: u.replaced }">{{ day(u.at) }} {{ u.replaced ? t('replacedShort') : who(u.agent) }}</span>
    <span v-if="!stops.length">{{ t('notUsed') }}</span>
  </div>
</template>
