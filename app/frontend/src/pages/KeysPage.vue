<script setup lang="ts">
import { computed, onUnmounted, reactive, ref, shallowRef, watch } from 'vue'
import { api } from '../api'
import type { KeyFull, KeyRow, KeyUse, Report } from '../api/types'
import AddKeyDialog from '../components/AddKeyDialog.vue'
import PeekButton from '../components/PeekButton.vue'
import RenameDialog from '../components/RenameDialog.vue'
import ReplaceKeyDialog from '../components/ReplaceKeyDialog.vue'
import StateNote from '../components/StateNote.vue'
import TickBox from '../components/TickBox.vue'
import { useLoad, version } from '../composables/useLoad'
import { useScan } from '../composables/useScan'
import { day, t, who } from '../composables/useText'
import { ask, attempt, nav, say } from '../composables/useUi'

const dialog = ref<'' | 'add' | 'replace' | 'rename' | 'params'>('')
const open = shallowRef<KeyFull | null>(null)
const target = shallowRef<KeyFull | null>(null)

const { data, error, slow, reload } = useLoad(() => api.keys())

// There can be a lot of them.
const page = 20
const q = ref('')
const limit = ref(page)
const matches = computed(() => {
  const words = q.value.toLowerCase().split(/\s+/).filter(Boolean)
  return (data.value ?? []).filter((k) => words.every((w) => `${k.name} ${k.note} ${k.words} ${k.agents.map(who).join(' ')}`.toLowerCase().includes(w)))
})
watch(q, () => (limit.value = page))

// Tidying up: pick several and delete them together.
const picked = ref<string[] | null>(null)
const pickedAll = computed(() => matches.value.length > 0 && matches.value.every((k) => picked.value?.includes(k.id)))

function pick(ids: string[], on: boolean): void {
  const rest = (picked.value ?? []).filter((id) => !ids.includes(id))
  picked.value = on ? [...rest, ...ids] : rest
}

function tidy(): void {
  open.value = null
  hideAll()
  picked.value = picked.value ? null : []
}

async function removePicked(): Promise<void> {
  const ids = picked.value ?? []
  const names = (data.value ?? []).filter((k) => ids.includes(k.id)).map((k) => k.name)
  if (!(await ask({ title: t('removeMany', { n: ids.length }), text: t('removeText'), lines: names.length > 8 ? [...names.slice(0, 7), '…'] : names, yes: t('remove'), danger: true }))) return
  await attempt(async () => {
    for (const id of ids) await api.deleteKey(id)
    say(t('removed'))
  })
  picked.value = null
  await reload()
}

async function show(id: string): Promise<void> {
  open.value = (await api.key(id).catch(() => null)) ?? null
}
const few = 5
const shown = ref(few) // how much of its history

function toggle(k: KeyRow): void {
  hideAll()
  shown.value = few
  if (open.value?.id === k.id) open.value = null
  else void show(k.id)
}

// Values someone asked to see. They don't stay for long.
const seen = reactive<Record<string, string>>({})
let timer = 0

function hideAll(): void {
  clearTimeout(timer)
  for (const name of Object.keys(seen)) delete seen[name]
}
onUnmounted(hideAll)

async function peek(k: KeyFull, param: string): Promise<void> {
  if (param in seen) {
    delete seen[param]
    return
  }
  const value = await attempt(() => api.revealKey(k.id, param))
  if (value === undefined || open.value?.id !== k.id) return
  seen[param] = value
  clearTimeout(timer)
  timer = window.setTimeout(hideAll, 15_000)
}

if (nav.key) {
  void show(nav.key)
  nav.key = ''
}
watch(version, () => {
  if (open.value) void show(open.value.id)
})

async function refresh(id?: string): Promise<void> {
  await reload()
  if (id ?? open.value?.id) await show(id ?? open.value!.id)
}

async function start(kind: 'replace' | 'rename' | 'params', k: KeyRow): Promise<void> {
  const full = await attempt(() => api.key(k.id))
  if (!full) return
  target.value = full
  dialog.value = kind
}

async function added(id: string): Promise<void> {
  dialog.value = ''
  say(t('keySaved'))
  await refresh(id)
  const s = await api.settings().catch(() => null)
  if (!s || s.recovery) return
  if (await ask({ title: t('recoveryTitle'), text: t('recoveryText'), lines: [], yes: t('recoverySave') })) {
    const saved = await attempt(() => api.exportRecovery(t('recoveryTitle'), t('recoveryFile')))
    if (saved) say(t('recoverySaved'))
  }
}

async function finished(report: Report, id: string): Promise<void> {
  hideAll()
  dialog.value = ''
  say(t('replaced', { n: report.changed }))
  await refresh(id)
  if (report.skipped.length) await ask({ title: t('someSkipped', { n: report.skipped.length }), lines: report.skipped, yes: t('ok') })
}

async function copy(k: KeyFull, param: string): Promise<void> {
  if (!(await ask({ title: t('copyTitle', { name: param }), text: t('copyText'), lines: [], yes: t('copy') }))) return
  await attempt(async () => {
    await api.copyKey(k.id, param)
    say(t('copied'))
  })
}

async function revert(k: KeyFull, param: string): Promise<void> {
  if (!(await ask({ title: t('revertTitle', { name: param }), text: t('revertText'), lines: [], yes: t('revert') }))) return
  const report = await attempt(() => api.revertKey(k.id, param))
  if (report) await finished(report, k.id)
}

async function remove(k: KeyRow): Promise<void> {
  if (!(await ask({ title: t('removeTitle', { name: k.name }), text: t('removeText'), lines: [], yes: t('remove'), danger: true }))) return
  await attempt(async () => {
    await api.deleteKey(k.id)
    open.value = null
    say(t('removed'))
    await reload()
  })
}

const { scan, start: scanNow, stop: stopScan } = useScan((outcome) => {
  say(outcome)
  void refresh()
})

async function startScan(): Promise<void> {
  if (!(await ask({ title: t('scanTitle'), lines: [t('scanText1'), t('scanText2'), t('scanText3')], yes: t('startScan') }))) return
  await scanNow()
}

const where = (u: KeyUse) => [u.project, u.params.join(', ')].filter(Boolean).join(' · ')
const line = (k: KeyRow) => (k.agents.length ? t('usedBy', { who: k.agents.map(who).join(t('and')), day: day(k.lastAt) }) : t('notUsed'))
const did = (u: KeyUse) => (u.replaced ? (u.note === '0' ? t('wasReplaced') : t('wasReplacedFiles', { n: u.note })) : u.note + (u.times > 1 ? t('times', { n: u.times }) : ''))
</script>

<template>
  <h1>{{ t('keys') }}</h1>
  <p class="sub">{{ t('keysText') }}</p>
  <StateNote v-if="error || !data" :error="error" :slow="slow" @retry="reload" />
  <template v-else>
    <div class="acts top">
      <div v-if="data.length > 5" class="searchbox">
        <input v-model="q" role="searchbox" spellcheck="false" :placeholder="t('searchKeys')" :aria-label="t('searchKeys')" />
        <button v-if="q" class="x" type="button" :aria-label="t('clear')" @click="q = ''">×</button>
      </div>
      <button class="btn" type="button" @click="dialog = 'add'">{{ t('addKey') }}</button>
      <button v-if="!scan" class="btn" type="button" @click="startScan">{{ t('scanChats') }}</button>
      <template v-else>
        <span role="status">{{ t('scanning', { done: scan.done, all: scan.all }) }}</span>
        <button class="btn" type="button" @click="stopScan">{{ t('stop') }}</button>
      </template>
      <button v-if="data.length > 5" class="btn" type="button" :aria-pressed="!!picked" @click="tidy">{{ picked ? t('tidyDone') : t('tidy') }}</button>
    </div>
    <div v-if="picked" class="tidy">
      <TickBox :model-value="pickedAll" @update:model-value="pick(matches.map((k) => k.id), $event)">{{ t('pickAll', { n: matches.length }) }}</TickBox>
      <button class="btn" type="button" :disabled="!picked.length" @click="removePicked">{{ t('removeN', { n: picked.length }) }}</button>
    </div>
    <StateNote v-if="!data.length" :empty="t('noKeys')" />
    <StateNote v-else-if="!matches.length" :empty="t('noMatch')" />
    <section v-for="k in matches.slice(0, limit)" :key="k.id" class="card" :aria-label="k.name">
      <TickBox v-if="picked" class="m" :aria-label="k.name" :model-value="picked.includes(k.id)" @update:model-value="pick([k.id], $event)" />
      <div v-else class="m" aria-hidden="true">••</div>
      <div class="grow"><b>{{ k.name }}</b><p>{{ line(k) }}</p><p v-if="k.note" class="clip">{{ k.note }}</p></div>
      <div v-if="!picked" class="right">
        <button class="btn" type="button" @click="start('replace', k)">{{ t('replace') }}</button>
        <button class="btn" type="button" :aria-expanded="open?.id === k.id" @click="toggle(k)">{{ open?.id === k.id ? t('fold') : t('trace') }}</button>
      </div>
      <div v-if="open?.id === k.id" class="inside">
        <div class="params">
          <div v-for="p in open.params" :key="p.name">
            <span>{{ p.name }}</span><span class="v">{{ p.secret ? (seen[p.name] ?? '••••••••') : p.plain }}<small v-if="p.shared.length"> {{ t('sameAs', { who: p.shared.join(t('and')) }) }}</small></span>
            <span class="tiny">
              <PeekButton v-if="p.secret" :model-value="p.name in seen" @update:model-value="peek(open!, p.name)" />
              <button v-if="p.canRevert" class="text" type="button" @click="revert(open!, p.name)">{{ t('revert') }}</button>
              <button class="text" type="button" @click="copy(open!, p.name)">{{ t('copy') }}</button>
            </span>
          </div>
        </div>
        <p v-if="!open.uses.length" class="empty">{{ t('noTrace') }}</p>
        <div v-for="(u, i) in open.uses.slice(0, shown)" :key="i" class="sent" :class="{ gone: u.old }">
          <span class="mono">{{ day(u.at) }}</span><span>{{ u.replaced ? '' : who(u.agent) }}</span><span>{{ did(u) }}<small v-if="where(u)" class="mono">{{ where(u) }}</small></span>
        </div>
        <button v-if="open.uses.length > shown" class="text" type="button" @click="shown += 20">{{ t('moreUses', { n: Math.min(20, open.uses.length - shown) }) }}</button>
        <div class="acts">
          <button class="btn" type="button" @click="start('params', k)">{{ t('addParams') }}</button>
          <button class="btn" type="button" @click="start('rename', k)">{{ t('rename') }}</button>
          <button class="btn" type="button" @click="remove(k)">{{ t('remove') }}</button>
        </div>
      </div>
    </section>
    <button v-if="matches.length > limit" class="btn more-keys" type="button" @click="limit += page">{{ t('moreKeys', { n: matches.length - limit }) }}</button>
  </template>
  <AddKeyDialog v-if="dialog === 'add'" @close="dialog = ''" @saved="added" />
  <AddKeyDialog v-if="dialog === 'params' && target" :to="target" @close="dialog = ''" @saved="((dialog = ''), say(t('keySaved')), refresh($event))" />
  <ReplaceKeyDialog v-if="dialog === 'replace' && target" :k="target" @close="dialog = ''" @done="finished($event, target.id)" />
  <RenameDialog v-if="dialog === 'rename' && target" :k="target" @close="dialog = ''" @done="((dialog = ''), refresh(target.id))" />
</template>
