<script setup lang="ts">
import { t } from '../composables/useText'

const open = defineModel<boolean>({ required: true })
</script>

<template>
  <button class="peek" type="button" :aria-label="open ? t('hide') : t('reveal')" :data-tip="open ? t('hide') : t('reveal')" :aria-pressed="open" @click="open = !open">
    <svg viewBox="0 0 24 24" aria-hidden="true">
      <path d="M2 12s3.6-6.5 10-6.5S22 12 22 12s-3.6 6.5-10 6.5S2 12 2 12z" /><circle cx="12" cy="12" r="3" /><path v-if="!open" class="slash" d="M4 20L20 4" />
    </svg>
  </button>
</template>
