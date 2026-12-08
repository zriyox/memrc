<script setup lang="ts">
import { api } from '../api'
import type { TeamDoc } from '../api/types'
import { t } from '../composables/useText'
import { when } from '../composables/useTeam'
import { ask, attempt, say } from '../composables/useUi'
import FaceName from './FaceName.vue'
import MarkdownText from './MarkdownText.vue'
import StaleNote from './StaleNote.vue'

const props = defineProps<{ doc: TeamDoc }>()
const emit = defineEmits<{ edit: [doc: TeamDoc]; gone: [] }>()

async function remove(): Promise<void> {
  if (!(await ask({ title: t('removeDocTitle', { name: props.doc.title }), text: t('removeDocText'), lines: [], yes: t('putAway') }))) return
  const ok = await attempt(async () => {
    await api.removeDoc(props.doc.id)
    return true
  })
  if (!ok) return
  say(t('archived'))
  emit('gone')
}

</script>

<template>
  <h2>{{ doc.title }}</h2>
  <div class="by">
    <FaceName :name="doc.who" /><span>{{ doc.who }} · {{ when(doc.at) }}</span><span class="sp" />
    <button class="btn" type="button" @click="emit('edit', doc)">{{ t('edit') }}</button>
    <button class="btn" type="button" @click="remove">{{ t('archive') }}</button>
  </div>
  <StaleNote :stale="doc.stale" :commit="doc.commit" :branch="doc.branch" />
  <article class="sheet"><MarkdownText :text="doc.body" /></article>
</template>
