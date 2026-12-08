<script setup lang="ts">
import { t } from '../composables/useText'

defineProps<{ stale: '' | 'stale' | 'absent'; commit: string; branch?: string }>()
</script>

<template>
  <p v-if="stale" class="alert" role="note">{{ stale === 'stale' ? t('codeChanged') : branch ? t('codeMissingOn', { branch }) : t('codeMissing') }}<template v-if="commit"> · commit {{ commit }}</template></p>
</template>
