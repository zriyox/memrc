<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { api } from '../api'
import type { NewParam, Shelf, Team } from '../api/types'
import { envName, envs, paramName } from '../composables/useTeam'
import { codeOf, explain, t } from '../composables/useText'
import AppDialog from './AppDialog.vue'
import PickOne from './PickOne.vue'
import SecretInput from './SecretInput.vue'

// One box to paste into. What it is gets worked out, and what was pasted goes.
const props = defineProps<{ projects?: Shelf[]; team?: Team }>()
const emit = defineEmits<{ close: []; saved: [id: string] }>()
const forms: Record<string, string[]> = { api: ['API_URL', 'API_KEY'], ssh: ['SSH_HOST', 'SSH_PORT', 'SSH_USER', 'SSH_PASSWORD'], db: ['DB_HOST', 'DB_NAME', 'DB_USER', 'DB_PASSWORD'] }
const hidden = /PASSWORD|KEY$|SECRET|TOKEN/
const kinds = ['api', 'ssh', 'db'] as const
const kindName = (k: string) => t(({ api: 'kindApi', ssh: 'kindSsh', db: 'kindDb' } as const)[k as 'api'])

const pasted = ref('')
const kind = ref('')
const name = ref('')
const project = ref(props.projects?.[0]?.project ?? '')
const env = ref<string>('dev')
const params = reactive<NewParam[]>([])
const error = ref('')
const mine = computed(() => !props.projects)

function form(k: string): void {
  kind.value = k
  params.splice(0, params.length, ...forms[k]!.map((n) => ({ name: n, secret: hidden.test(n) && n !== 'API_URL', value: n === 'SSH_PORT' ? '22' : '' })))
}

async function read(): Promise<void> {
  const words = pasted.value
  if (!words.trim()) return
  const got = await api.readPaste(words).catch(() => null)
  if (!got?.ok || words !== pasted.value) return
  pasted.value = ''
  kind.value = got.kind
  name.value ||= got.name
  const blank = (forms[got.kind] ?? []).filter((n) => hidden.test(n) && !got.params.some((p) => p.secret))
  params.splice(0, params.length, ...got.params, ...blank.map((n) => ({ name: n, secret: true, value: '' })))
}

async function save(): Promise<void> {
  const full = params.filter((p) => p.value)
  error.value = !name.value.trim() ? t('needName') : full.length ? '' : t('needValue')
  if (error.value) return
  try {
    const id = mine.value ? await api.addKey(name.value.trim(), full, t('addedByHand')) : await api.saveTeamKey(project.value, name.value.trim(), kind.value, env.value, full)
    params.forEach((p) => (p.value = '')) // it's Go's now
    emit('saved', id ?? '')
  } catch (e) {
    error.value = explain(codeOf(e))
  }
}
</script>

<template>
  <AppDialog class="keyadd" :title="mine ? t('newKey') : t('addTeamKey')" @close="emit('close')">
    <form class="fields" autocomplete="off" @submit.prevent="save">
      <template v-if="!kind">
        <textarea v-model="pasted" autofocus rows="5" spellcheck="false" :placeholder="t('pasteAnything')" :aria-label="t('pasteAnything')" @input="read" />
        <p class="dim small">{{ t('orPick') }}</p>
        <div class="tabs"><button v-for="k in kinds" :key="k" class="chip" type="button" @click="form(k)">{{ kindName(k) }}</button></div>
      </template>
      <template v-else>
        <label>{{ t('name') }}<input v-model="name" :placeholder="t('namePh')" :autofocus="!name" /></label>
        <template v-if="!mine">
          <label v-if="projects!.length > 1">{{ t('project') }}<PickOne v-model="project" :label="t('project')" :options="projects!.map((p) => ({ value: p.project, text: p.name }))" /></label>
          <div class="tabs"><button v-for="e in envs" :key="e" class="chip" type="button" :aria-pressed="e === env" @click="env = e">{{ envName(e) }}</button></div>
        </template>
        <label v-for="p in params" :key="p.name" :data-param="p.name">{{ paramName(p.name) }}<SecretInput v-model="p.value" :secret="p.secret" /></label>
      </template>
      <p v-if="error" class="bad" role="alert">{{ error }}</p>
      <div class="acts end">
        <button v-if="kind" class="text" type="button" @click="((kind = ''), params.splice(0))">{{ t('startOver') }}</button>
        <span class="sp" />
        <button class="btn" type="button" @click="emit('close')">{{ t('cancel') }}</button>
        <button v-if="kind" class="btn main" type="submit">{{ mine ? t('saveKey') : t('shareKey') }}</button>
      </div>
    </form>
  </AppDialog>
</template>
