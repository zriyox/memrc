<script setup lang="ts">
import { computed, onUnmounted, reactive, ref, watch } from 'vue'
import { api } from '../api'
import type { KeyFull, KeyUse } from '../api/types'
import { paramName } from '../composables/useTeam'
import { day, t, who } from '../composables/useText'
import { ask, attempt, say } from '../composables/useUi'
import PeekButton from './PeekButton.vue'
import SshLine from './SshLine.vue'

// One of the user's own keys.
const props = defineProps<{ k: KeyFull; canShare: boolean }>()
const emit = defineEmits<{ replace: []; params: []; rename: []; share: []; remove: []; revert: [param: string] }>()
const few = 8
const shown = ref(few)
const secret = computed(() => props.k.params.some((p) => p.secret))

// Values someone asked to see. They don't stay for long.
const seen = reactive<Record<string, string>>({})
let timer = 0
function hide(): void {
  clearTimeout(timer)
  for (const name of Object.keys(seen)) delete seen[name]
}
onUnmounted(hide)
watch(
  () => props.k.id,
  () => {
    hide()
    shown.value = few
  },
)

async function peek(param: string): Promise<void> {
  if (param in seen) return void delete seen[param]
  const id = props.k.id
  const value = await attempt(() => api.revealKey(id, param))
  if (value === undefined || props.k.id !== id) return
  seen[param] = value
  clearTimeout(timer)
  timer = window.setTimeout(hide, 15_000)
}

async function copy(param: string): Promise<void> {
  if (!(await ask({ title: t('copyTitle', { name: param }), text: t('copyText'), lines: [], yes: t('copy') }))) return
  await attempt(async () => {
    await api.copyKey(props.k.id, param)
    say(t('copied'))
  })
}

const line = computed(() => (props.k.agents.length ? t('usedBy', { who: props.k.agents.map(who).join(t('and')), day: day(props.k.lastAt) }) : t('notUsed')))
const where = (u: KeyUse) => [u.project, u.params.join(', ')].filter(Boolean).join(' · ')
const did = (u: KeyUse) => (u.replaced ? (u.note === '0' ? t('wasReplaced') : t('wasReplacedFiles', { n: u.note })) : u.note + (u.times > 1 ? t('times', { n: u.times }) : ''))
</script>

<template>
  <h2>{{ k.name }}</h2>
  <div class="by">
    <span>{{ line }}</span><span class="sp" />
    <button v-if="secret" class="btn" type="button" @click="emit('replace')">{{ t('replace') }}</button>
    <button v-if="canShare" class="btn" type="button" @click="emit('share')">{{ t('shareOwn') }}</button>
    <button class="btn" type="button" @click="emit('params')">{{ t('addParams') }}</button>
    <button class="btn" type="button" @click="emit('rename')">{{ t('rename') }}</button>
    <button class="btn" type="button" @click="emit('remove')">{{ t('remove') }}</button>
  </div>
  <div class="sheet plain">
    <div class="params">
      <div v-for="p in k.params" :key="p.name">
        <span :data-tip="p.name">{{ paramName(p.name) }}</span><span class="v">{{ p.secret ? (seen[p.name] ?? '••••••••') : p.plain }}<small v-if="p.shared.length"> {{ t('sameAs', { who: p.shared.join(t('and')) }) }}</small></span>
        <span class="tiny">
          <PeekButton v-if="p.secret" :model-value="p.name in seen" @update:model-value="peek(p.name)" />
          <button v-if="p.canRevert" class="text" type="button" @click="emit('revert', p.name)">{{ t('revert') }}</button>
          <button class="text" type="button" @click="copy(p.name)">{{ t('copy') }}</button>
        </span>
      </div>
    </div>
    <SshLine :params="k.params" :id="k.id" />
    <h3>{{ t('trace') }}</h3>
    <p v-if="!k.uses.length" class="empty">{{ t('noTrace') }}</p>
    <div v-for="(u, i) in k.uses.slice(0, shown)" :key="i" class="sent" :class="{ gone: u.old }">
      <span class="mono">{{ day(u.at) }}</span><span>{{ u.replaced ? '' : who(u.agent) }}</span><span>{{ did(u) }}<small v-if="where(u)" class="mono">{{ where(u) }}</small></span>
    </div>
    <button v-if="k.uses.length > shown" class="text" type="button" @click="shown += 20">{{ t('moreUses', { n: Math.min(20, k.uses.length - shown) }) }}</button>
  </div>
</template>
