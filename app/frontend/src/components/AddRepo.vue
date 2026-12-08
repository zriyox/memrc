<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { api } from '../api'
import type { Choice, Team } from '../api/types'
import { codeOf, explain, t } from '../composables/useText'
import { looksLikeAddress, repoName } from '../repo'
import AppDialog from './AppDialog.vue'
import RepoRow from './RepoRow.vue'

const props = defineProps<{ team: Team }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const all = ref<Choice[]>([])
const picked = ref<string[]>([])
const q = ref('')
const error = ref('')
const searching = ref(false)
const found = ref(-1) // how many turned up, or -1 if nobody looked

void api.teamChoices(props.team.id).then((c) => (all.value = c), (e) => (error.value = explain(codeOf(e))))

const address = computed(() => repoName(q.value))
const list = computed(() => {
  const words = address.value || q.value.trim().toLowerCase()
  return all.value.filter((c) => (address.value ? c.repo.toLowerCase() === words : `${c.repo} ${c.name}`.toLowerCase().includes(words)))
})
const nothing = computed(() => (list.value.length || !q.value.trim() ? '' : address.value ? t('repoNotHere') : looksLikeAddress(q.value) ? t('notARepo') : t('noMatch')))
const shared = (c: Choice) => (props.team.repos.some((r) => r.project === c.project) ? t('alreadyShared') : undefined)

onUnmounted(
  api.onRepos((f) => {
    const fresh = f.items.filter((c) => !all.value.some((x) => x.project === c.project))
    all.value = [...all.value, ...fresh]
    found.value = Math.max(found.value, 0) + fresh.length
    if (f.ended) searching.value = false
  }),
)
onUnmounted(() => searching.value && void api.stopFolder())

async function folder(): Promise<void> {
  if (searching.value) return void api.stopFolder()
  searching.value = await api.scanFolder(t('pickFolder')).catch(() => false)
  if (searching.value) found.value = 0
}

function flip(c: Choice): void {
  picked.value = picked.value.includes(c.project) ? picked.value.filter((p) => p !== c.project) : [...picked.value, c.project]
}

async function save(): Promise<void> {
  error.value = ''
  try {
    for (const p of picked.value) await api.bindProject(props.team.id, p, true)
    emit('saved')
  } catch (e) {
    error.value = explain(codeOf(e))
  }
}
</script>

<template>
  <AppDialog class="repos" :title="t('addRepo')" @close="emit('close')">
    <form class="fields" @submit.prevent="save">
      <input v-model="q" autofocus spellcheck="false" autocapitalize="off" :placeholder="t('addRepoHint')" :aria-label="t('addRepoHint')" />
      <div class="scroll">
        <p v-if="nothing" class="empty">{{ nothing }}</p>
        <RepoRow v-for="c in list" :key="c.project" :c="c" :on="picked.includes(c.project) || !!shared(c)" :fixed="shared(c)" @flip="flip(c)" />
      </div>
      <div class="acts">
        <button class="text" type="button" @click="folder">{{ searching ? t('stop') : t('findRepos') }}</button>
        <span v-if="found >= 0" class="dim small" role="status">{{ t('reposFound', { n: found }) }}</span>
      </div>
      <p v-if="error" class="bad" role="alert">{{ error }}</p>
      <div class="acts end">
        <button class="btn" type="button" @click="emit('close')">{{ t('cancel') }}</button>
        <button class="btn main" type="submit" :disabled="!picked.length">{{ t('addRepoN', { n: picked.length }) }}</button>
      </div>
    </form>
  </AppDialog>
</template>
