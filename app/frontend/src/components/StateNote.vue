<script setup lang="ts">
import { explain, t } from '../composables/useText'

// Stands in for a page's content while there isn't any.
defineProps<{ error?: string; slow?: boolean; empty?: string }>()
defineEmits<{ retry: [] }>()
</script>

<template>
  <div v-if="error" class="note" role="alert">
    <p>{{ explain(error) }}</p>
    <button class="btn" type="button" @click="$emit('retry')">{{ t('retry') }}</button>
  </div>
  <p v-else-if="slow" class="empty" role="status">{{ t('loading') }}</p>
  <p v-else-if="empty" class="empty">{{ empty }}</p>
</template>
