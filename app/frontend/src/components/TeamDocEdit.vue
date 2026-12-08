<script setup lang="ts">
import { ref } from 'vue'
import { api } from '../api'
import type { Shelf, TeamDoc } from '../api/types'
import { codeOf, explain, t } from '../composables/useText'
import { ask } from '../composables/useUi'
import AppDialog from './AppDialog.vue'
import PickOne from './PickOne.vue'

// Changes a document, or writes a new one.
const props = defineProps<{ doc?: TeamDoc; projects?: Shelf[] }>()
const emit = defineEmits<{ close: []; saved: [doc: TeamDoc] }>()
const start = props.doc // the one being shown may change underneath
const project = ref(start?.project ?? props.projects?.[0]?.project ?? '')
const title = ref(start?.title ?? '')
const body = ref(start?.body ?? '')
const error = ref('')
let rev = start?.rev ?? 0

async function save(): Promise<void> {
  error.value = title.value.trim() ? '' : t('needTitle')
  if (error.value) return
  try {
    emit('saved', await api.saveDoc(start?.id ?? '', project.value, rev, title.value, body.value))
  } catch (e) {
    error.value = explain(codeOf(e))
    // Someone else changed it. What was typed stays; saving again is a choice.
    if (codeOf(e) === 'changed' && start) rev = (await api.teamDoc(start.id).catch(() => null))?.rev ?? rev
  }
}

async function close(): Promise<void> {
  const changed = title.value !== (start?.title ?? '') || body.value !== (start?.body ?? '')
  if (changed && !(await ask({ title: t('unsaved'), text: t('unsavedText'), lines: [], yes: t('discard') }))) return
  emit('close')
}

function press(e: KeyboardEvent): void {
  if (!(e.metaKey || e.ctrlKey) || e.key.toLowerCase() !== 's') return
  e.preventDefault()
  void save()
}
</script>

<template>
  <AppDialog class="edit" :title="start ? t('editTitle') : t('addDoc')" @close="close">
    <form class="fields" @submit.prevent="save" @keydown="press">
      <label v-if="!start && projects && projects.length > 1">{{ t('project') }}<PickOne v-model="project" :label="t('project')" :options="projects.map((p) => ({ value: p.project, text: p.name }))" /></label>
      <label>{{ t('titleField') }}<input v-model="title" autofocus maxlength="80" /></label>
      <label>{{ t('bodyField') }}<textarea v-model="body" rows="13" :placeholder="t('markdownHint')" /></label>
      <p v-if="error" class="bad" role="alert">{{ error }}</p>
      <div class="acts end">
        <button class="btn" type="button" @click="close">{{ t('cancel') }}</button>
        <button class="btn main" type="submit">{{ t('save') }}</button>
      </div>
    </form>
  </AppDialog>
</template>
