<script setup lang="ts">
import { computed, onUnmounted, reactive, ref, watch } from 'vue'
import { api } from '../api'
import type { TeamKey, TeamUse } from '../api/types'
import { t, who } from '../composables/useText'
import { envName, paramName, when } from '../composables/useTeam'
import { ask, attempt, say } from '../composables/useUi'
import AppDialog from './AppDialog.vue'
import FaceName from './FaceName.vue'
import PeekButton from './PeekButton.vue'
import SecretInput from './SecretInput.vue'
import SshLine from './SshLine.vue'

const props = defineProps<{ k: TeamKey; project: string }>()
const emit = defineEmits<{ changed: []; gone: [] }>()
const env = ref('')
const now = computed(() => props.k.envs.find((e) => e.name === env.value) ?? props.k.envs[0])

// Values someone asked to see. They don't stay for long.
const seen = reactive<Record<string, string>>({})
let timer = 0
function hide(): void {
  clearTimeout(timer)
  for (const name of Object.keys(seen)) delete seen[name]
}
onUnmounted(hide)
watch([() => props.k.id, env], hide)

async function peek(param: string): Promise<void> {
  if (param in seen) return void delete seen[param]
  const where = now.value!.name
  const id = props.k.id
  const value = await attempt(() => api.peekTeamKey(props.project, id, where, param))
  if (value === undefined || now.value?.name !== where || props.k.id !== id) return
  seen[param] = value
  clearTimeout(timer)
  timer = window.setTimeout(hide, 15_000)
  emit('changed')
}

const replacing = ref('')
const value = ref('')
async function replace(): Promise<void> {
  if (!value.value) return
  const ok = await attempt(async () => {
    await api.replaceTeamKey(props.project, props.k.id, now.value!.name, replacing.value, value.value)
    return true
  })
  value.value = ''
  replacing.value = ''
  hide()
  if (!ok) return
  say(t('replacedForAll'))
  emit('changed')
}

async function remove(): Promise<void> {
  if (!(await ask({ title: t('removeTeamKey', { name: props.k.name }), text: t('removeTeamKeyText'), lines: [], yes: t('remove'), danger: true }))) return
  const ok = await attempt(async () => {
    await api.removeTeamKey(props.project, props.k.id)
    return true
  })
  if (ok) emit('gone')
}

const did = (u: TeamUse) => [{ used: t('didUse'), seen: t('didSee'), replaced: t('didReplace'), shared: t('didShare') }[u.what], u.env && envName(u.env), u.note].filter(Boolean).join(' · ')
</script>

<template>
  <h2>{{ k.name }}</h2>
  <div class="by">
    <FaceName :name="k.who" /><span>{{ k.who }} · {{ when(k.at) }}</span><span class="sp" />
    <button v-if="!k.locked" class="btn" type="button" @click="remove">{{ t('remove') }}</button>
  </div>
  <p v-if="k.locked" class="alert" role="note">{{ t('lockedKey') }}<template v-if="k.print"> {{ t('yourPrint', { print: k.print }) }}</template></p>
  <div class="sheet plain">
    <div v-if="k.envs.length" class="tabs" role="tablist">
      <button v-for="e in k.envs" :key="e.name" class="chip" type="button" role="tab" :aria-selected="e.name === now?.name" @click="env = e.name">{{ envName(e.name) }}</button>
    </div>
    <div v-if="now && !k.locked" class="params">
      <div v-for="p in now.params" :key="p.name">
        <span :data-tip="p.name">{{ paramName(p.name) }}</span><span class="v">{{ p.secret ? (seen[p.name] ?? '••••••••') : p.plain }}</span>
        <span class="tiny">
          <PeekButton v-if="p.secret" :model-value="p.name in seen" @update:model-value="peek(p.name)" />
          <button class="text" type="button" @click="replacing = p.name">{{ t('replace') }}</button>
        </span>
      </div>
    </div>
    <SshLine v-if="now" :params="now.params" :id="k.id" :project="project" :env="now.name" />
    <h3>{{ t('whoUsed') }}</h3>
    <p v-if="!k.uses.length" class="empty">{{ t('noTrace') }}</p>
    <div v-for="(u, i) in k.uses.slice(0, 50)" :key="i" class="sent">
      <span class="mono">{{ when(u.at) }}</span><span>{{ u.who }}<small v-if="u.agent && u.agent !== 'you'"> {{ who(u.agent) }}</small></span><span>{{ did(u) }}</span>
    </div>
  </div>
  <AppDialog v-if="replacing" :title="t('replaceTeamKey', { name: paramName(replacing) })" @close="((replacing = ''), (value = ''))">
    <form class="fields" autocomplete="off" @submit.prevent="replace">
      <p class="dim small">{{ t('replaceTeamText', { env: envName(now?.name ?? '') }) }}</p>
      <label>{{ t('value') }}<SecretInput v-model="value" first /></label>
      <div class="acts end">
        <button class="btn" type="button" @click="((replacing = ''), (value = ''))">{{ t('cancel') }}</button>
        <button class="btn main" type="submit" :disabled="!value">{{ t('replace') }}</button>
      </div>
    </form>
  </AppDialog>
</template>
