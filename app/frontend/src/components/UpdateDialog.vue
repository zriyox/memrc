<script setup lang="ts">
import { onUnmounted, ref } from 'vue'
import { api } from '../api'
import { codeOf, explain, lang, t } from '../composables/useText'
import { showUpdate, update } from '../composables/useUpdate'
import { notesIn } from '../notes'
import AppDialog from './AppDialog.vue'
import MarkdownText from './MarkdownText.vue'

const progress = ref(-1) // in percent, or -1 while nothing's happening
const error = ref('')
onUnmounted(api.onUpdate((p) => (progress.value = p.all ? Math.round((p.done / p.all) * 100) : 0)))

async function install(): Promise<void> {
  error.value = ''
  progress.value = 0
  try {
    await api.installUpdate() // the app is gone after this
    progress.value = 100
  } catch (e) {
    progress.value = -1
    error.value = explain(codeOf(e))
  }
}

function close(): void {
  if (progress.value < 0) showUpdate.value = false
}
</script>

<template>
  <AppDialog v-if="update" :title="t('updateTitle', { v: update.latest })" @close="close">
    <p class="dim">{{ t('updateNow', { v: update.current }) }}</p>
    <MarkdownText v-if="update.notes" class="notes" :text="notesIn(update.notes, lang)" />
    <p v-if="!update.can">{{ t('updateByHand') }}</p>
    <div v-if="progress >= 0" class="bar100" role="progressbar" :aria-valuenow="progress" aria-valuemin="0" aria-valuemax="100"><i :style="{ width: `${progress}%` }" /></div>
    <p v-if="progress >= 0" role="status">{{ progress < 100 ? t('updating', { n: progress }) : t('restarting') }}</p>
    <p v-if="error" class="bad" role="alert">{{ error }}</p>
    <div v-if="progress < 0" class="acts end">
      <button class="btn" type="button" @click="close">{{ t('later') }}</button>
      <button v-if="update.can" class="btn main" type="button" autofocus @click="install">{{ t('updateYes') }}</button>
      <button v-else class="btn main" type="button" autofocus @click="api.openReleases">{{ t('updateDownload') }}</button>
    </div>
  </AppDialog>
</template>
