<script setup lang="ts">
import { ref } from 'vue'
import { api } from '../api'
import type { MemoryFull } from '../api/types'
import { codeOf, explain, t } from '../composables/useText'
import { ask } from '../composables/useUi'
import AppDialog from './AppDialog.vue'

const props = defineProps<{ m: MemoryFull }>()
const emit = defineEmits<{ close: []; saved: [m: MemoryFull] }>()

const start = props.m // the one being shown may change underneath
const title = ref(start.title)
const body = ref(start.body)
const error = ref('')
let rev = start.rev

async function save(): Promise<void> {
  error.value = ''
  try {
    emit('saved', await api.saveMemory(start.id, rev, title.value, body.value))
  } catch (e) {
    error.value = explain(codeOf(e))
    // Someone else changed it. What was typed stays; saving again is a choice.
    if (codeOf(e) === 'changed') rev = (await api.memory(start.id).catch(() => null))?.rev ?? rev
  }
}

async function close(): Promise<void> {
  const changed = title.value !== start.title || body.value !== start.body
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
  <AppDialog class="edit" :title="t('editTitle')" @close="close">
    <form class="fields" @submit.prevent="save" @keydown="press">
      <label>{{ t('titleField') }}<input v-model="title" autofocus maxlength="80" /></label>
      <label>{{ t('bodyField') }}<textarea v-model="body" rows="14" /></label>
      <p v-if="error" class="bad" role="alert">{{ error }}</p>
      <div class="acts end">
        <button class="btn" type="button" @click="close">{{ t('cancel') }}</button>
        <button class="btn main" type="submit">{{ t('save') }}</button>
      </div>
    </form>
  </AppDialog>
</template>
