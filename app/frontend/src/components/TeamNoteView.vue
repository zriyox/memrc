<script setup lang="ts">
import { ref } from 'vue'
import { api } from '../api'
import type { TeamNote } from '../api/types'
import { t } from '../composables/useText'
import { when } from '../composables/useTeam'
import { attempt, say } from '../composables/useUi'
import EditMemoryDialog from './EditMemoryDialog.vue'
import FaceName from './FaceName.vue'
import MarkdownText from './MarkdownText.vue'
import StaleNote from './StaleNote.vue'

const props = defineProps<{ note: TeamNote }>()
const emit = defineEmits<{ changed: []; gone: [] }>()
const editing = ref(false)

async function act(fn: () => Promise<void>, done: string, gone = false): Promise<void> {
  const ok = await attempt(async () => {
    await fn()
    return true
  })
  if (!ok) return
  say(done)
  if (gone) emit('gone')
  else emit('changed')
}

function saved(): void {
  editing.value = false
  say(t('saved'))
  emit('changed')
}
const id = () => props.note.id
</script>

<template>
  <h2>{{ note.title }}</h2>
  <div class="by">
    <FaceName :name="note.who" /><span>{{ note.mine ? t('you') : note.who }} · {{ when(note.at) }}</span><span class="sp" />
    <button class="btn" type="button" @click="editing = true">{{ t('edit') }}</button>
    <button v-if="note.mine" class="btn" type="button" @click="act(() => api.shareMemory(id(), false), t('unshared'), true)">{{ t('unshare') }}</button>
    <button class="btn" type="button" @click="act(() => api.archiveMemory(id()), t('archived'), true)">{{ t('archive') }}</button>
  </div>
  <StaleNote :stale="note.stale" :commit="note.commit" :branch="note.branch" />
  <div v-if="note.wrote" class="clash" role="note">
    <p>{{ t('clash') }}</p>
    <blockquote>{{ note.wrote }}</blockquote>
    <div class="acts">
      <button class="btn" type="button" @click="act(() => api.settle(id(), true), t('saved'))">{{ t('useMine') }}</button>
      <button class="btn" type="button" @click="act(() => api.settle(id(), false), t('kept'))">{{ t('useTheirs') }}</button>
    </div>
  </div>
  <article class="sheet">
    <p v-if="note.summary && note.summary !== note.title" class="dim">{{ note.summary }}</p>
    <MarkdownText v-if="note.body && note.body !== note.summary" :text="note.body" />
    <template v-if="note.quote">
      <h3>{{ t('quoteField') }}</h3>
      <blockquote>{{ note.quote }}</blockquote>
    </template>
  </article>
  <EditMemoryDialog v-if="editing" :m="note" @close="editing = false" @saved="saved" />
</template>
