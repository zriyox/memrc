<script setup lang="ts">
import { reactive, ref } from 'vue'
import { api } from '../api'
import type { AgentRow, AgentState, CheckResult, PlanChange } from '../api/types'
import AgentIcon from './AgentIcon.vue'
import StateNote from './StateNote.vue'
import ToggleSwitch from './ToggleSwitch.vue'
import { useLoad } from '../composables/useLoad'
import { t, type Key } from '../composables/useText'
import { ask, attempt, say } from '../composables/useUi'

const { data, error, slow, reload } = useLoad(() => api.agents())
const checks = reactive<Record<string, CheckResult[]>>({})
const busy = ref('')

const sentence: Record<AgentState, Key> = { missing: 'stateMissing', off: 'stateOff', waiting: 'stateWaiting', on: 'stateOn', error: 'stateError' }
const word: Record<AgentState, Key> = { missing: 'off', off: 'off', waiting: 'waiting', on: 'on', error: 'error' }
const isOn = (a: AgentRow) => a.state !== 'off' && a.state !== 'missing'

// One line per file, with everything that happens to it.
function steps(items: PlanChange[], on: boolean): { what: string; where: string }[] {
  const files = [...new Set(items.map((c) => c.file))]
  return files.map((file) => {
    const here = items.filter((c) => c.file === file)
    const has = (kind: string) => here.some((c) => c.kind === kind)
    const hooks = here.filter((c) => c.kind === 'hook').length + (has('hooks') ? 2 : 0)
    const what = [
      (has('json') || has('toml')) && t(on ? 'planMemoryOff' : 'planMemoryBack'),
      hooks > 0 && t(on ? 'planHookOn' : 'planHookOff', { n: hooks }),
      has('file') && t(on ? 'planFileOn' : 'planFileOff'),
      has('note') && t(on ? 'planNoteOn' : 'planNoteOff'),
      has('memories') && t('planWriteBack', { n: here[0]!.after }),
    ]
    return { what: what.filter(Boolean).join(t('comma')), where: file }
  })
}

async function flip(a: AgentRow): Promise<void> {
  const on = !isOn(a)
  const plan = await attempt(() => api.planAgent(a.id, on))
  if (!plan) return
  const lines = plan.items.length ? [] : [t('planNothing')]
  if (on) lines.push(t('planBackup'))
  lines.push(t('planReopen'))
  if (!(await ask({ title: t(on ? 'takeTitle' : 'giveTitle', { name: a.name }), steps: steps(plan.items, on), lines, yes: t(on ? 'take' : 'give') }))) return
  busy.value = a.id
  const n = await attempt(() => api.applyAgent(plan.token, a.id, on))
  busy.value = ''
  delete checks[a.id]
  if (n !== undefined) say(!on ? t('gave') : n ? t('tookImported', { n }) : t('took'))
  await reload()
}

async function test(a: AgentRow): Promise<void> {
  busy.value = a.id
  const results = await attempt(() => api.checkAgent(a.id))
  busy.value = ''
  if (results) checks[a.id] = results
  await reload()
}

async function findClaude(): Promise<void> {
  if (!(await attempt(() => api.addClaudeFolder(t('claudeFolderTitle'))))) return
  say(t('claudeFolderFound'))
  await reload()
}

const results: Record<CheckResult['what'], Record<CheckResult['outcome'], Key>> = {
  config: { ok: 'checkConfig', bad: 'checkConfigBad', skip: 'checkConfigOff' },
  trust: { ok: 'checkTrust', bad: 'checkTrustBad', skip: 'checkTrustSkip' },
  hook: { ok: 'checkHook', bad: 'checkHookBad', skip: 'checkHookBad' },
  store: { ok: 'checkStore', bad: 'checkStoreBad', skip: 'checkStoreBad' },
}
</script>

<template>
  <StateNote v-if="error || !data" :error="error" :slow="slow" @retry="reload" />
  <section v-for="a in data ?? []" :key="a.id" class="card" :class="a.state" :aria-label="a.name">
    <div class="m"><AgentIcon :id="a.id" /></div>
    <div class="grow"><b>{{ a.name }}</b><p>{{ t(sentence[a.state]) }}<button v-if="a.id === 'claude' && a.state === 'missing'" class="text find-dir" type="button" @click="findClaude">{{ t('claudeFolder') }}</button></p></div>
    <div class="right">
      <button v-if="a.state !== 'missing'" class="btn" type="button" :disabled="busy === a.id" @click="test(a)">{{ a.state === 'waiting' ? t('approved') : t('test') }}</button>
      <ToggleSwitch :on="isOn(a)" :label="a.name" :text="t(word[a.state])" :disabled="a.state === 'missing' || busy === a.id" @flip="flip(a)" />
    </div>
    <ul v-if="checks[a.id]" class="inside checks">
      <li v-for="r in checks[a.id]" :key="r.what" :class="r.outcome">{{ t(results[r.what][r.outcome], { n: r.n ?? 0 }) }}</li>
    </ul>
  </section>
</template>
