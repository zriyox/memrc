<script setup lang="ts">
import { ref } from 'vue'
import { api } from '../api'
import type { KeyFull, Shelf } from '../api/types'
import { envName, envs } from '../composables/useTeam'
import { codeOf, explain, t } from '../composables/useText'
import AppDialog from './AppDialog.vue'
import PickOne from './PickOne.vue'

const props = defineProps<{ k: KeyFull; projects: Shelf[] }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const name = ref(props.k.name)
const project = ref(props.projects[0]!.project)
const env = ref<string>('dev')
const error = ref('')

async function save(): Promise<void> {
  error.value = name.value.trim() ? '' : t('needName')
  if (error.value) return
  try {
    await api.giveKey(props.k.id, project.value, name.value.trim(), env.value)
    emit('saved')
  } catch (e) {
    error.value = explain(codeOf(e))
  }
}
</script>

<template>
  <AppDialog :title="t('shareOwnTitle', { name: k.name })" @close="emit('close')">
    <form class="fields" @submit.prevent="save">
      <p class="dim small">{{ t('shareOwnText') }}</p>
      <label>{{ t('name') }}<input v-model="name" autofocus /></label>
      <label>{{ t('project') }}<PickOne v-model="project" :label="t('project')" :options="projects.map((p) => ({ value: p.project, text: p.name }))" /></label>
      <div class="tabs"><button v-for="e in envs" :key="e" class="chip" type="button" :aria-pressed="e === env" @click="env = e">{{ envName(e) }}</button></div>
      <p v-if="error" class="bad" role="alert">{{ error }}</p>
      <div class="acts end">
        <button class="btn" type="button" @click="emit('close')">{{ t('cancel') }}</button>
        <button class="btn main" type="submit">{{ t('shareKey') }}</button>
      </div>
    </form>
  </AppDialog>
</template>
