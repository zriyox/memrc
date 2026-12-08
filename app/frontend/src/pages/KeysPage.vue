<script setup lang="ts">
import { computed, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { api } from '../api'
import type { KeyFull, KeyRow, Report } from '../api/types'
import AddKeyDialog from '../components/AddKeyDialog.vue'
import BookItem from '../components/BookItem.vue'
import BookLayout from '../components/BookLayout.vue'
import KeyView from '../components/KeyView.vue'
import RenameDialog from '../components/RenameDialog.vue'
import ReplaceKeyDialog from '../components/ReplaceKeyDialog.vue'
import ShareKeyDialog from '../components/ShareKeyDialog.vue'
import StateNote from '../components/StateNote.vue'
import TeamKeyAdd from '../components/TeamKeyAdd.vue'
import TickBox from '../components/TickBox.vue'
import { back, books, visit } from '../composables/useBook'
import { useLoad, version } from '../composables/useLoad'
import { useScan } from '../composables/useScan'
import { t, who, type Key } from '../composables/useText'
import { ask, attempt, nav, say } from '../composables/useUi'

const book = books.keys
const dialog = ref<'' | 'add' | 'replace' | 'rename' | 'params' | 'share'>('')
const open = shallowRef<KeyFull | null>(null)
const searchBox = useTemplateRef('searchBox')
const groups: { kind: KeyRow['kind']; name: Key; icon: string }[] = [
  { kind: 'api', name: 'kindApi', icon: 'M12 15.5a4 4 0 11-8 0 4 4 0 018 0zM11 12.5L19.5 4M16 7.5l3 3' },
  { kind: 'ssh', name: 'kindSsh', icon: 'M4 5h16v14H4zM8 10l3 2.5L8 15M13 15h3' },
  { kind: 'db', name: 'kindDb', icon: 'M4 6c0-4 16-4 16 0v12c0 4-16 4-16 0zM4 6c0 4 16 4 16 0M4 12c0 4 16 4 16 0' },
]

const { data, error, slow, reload } = useLoad(() => api.keys())
const shelves = useLoad(() => api.shelves())
const projects = computed(() => (shelves.data.value ?? []).filter((s) => s.project))

const matches = computed(() => {
  const words = book.q.toLowerCase().split(/\s+/).filter(Boolean)
  return (data.value ?? []).filter((k) => words.every((w) => `${k.name} ${k.note} ${k.words} ${k.agents.map(who).join(' ')}`.toLowerCase().includes(w)))
})
const sorted = computed(() => groups.map((g) => ({ ...g, keys: matches.value.filter((k) => k.kind === g.kind) })).filter((g) => g.keys.length))

// Tidying up: pick several and delete them together.
const picked = ref<string[] | null>(null)
const pickedAll = computed(() => matches.value.length > 0 && matches.value.every((k) => picked.value?.includes(k.id)))

function pick(ids: string[], on: boolean): void {
  const rest = (picked.value ?? []).filter((id) => !ids.includes(id))
  picked.value = on ? [...rest, ...ids] : rest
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
  if (ids.includes(book.open)) Object.assign(book, { open: '' })
  await refresh()
}

// Showing one takes a moment. If another was picked meanwhile, that wins.
async function show(id: string): Promise<void> {
  const k = await api.key(id).catch(() => null)
  if (book.open !== id) return
  open.value = k
  if (!k) book.open = ''
}
watch(() => book.open, (id) => id && void show(id), { immediate: true })
watch(version, () => book.open && void show(book.open))
watch(
  () => nav.key,
  (id) => {
    if (!id) return
    nav.key = ''
    book.q = ''
    visit(book, id)
  },
  { immediate: true },
)
watch([data, () => book.open], ([all, now]) => {
  const first = groups.flatMap((g) => (all ?? []).filter((k) => k.kind === g.kind))[0]
  if (!now && first) book.open = first.id
  if (all && !all.length) open.value = null
})

async function refresh(id?: string): Promise<void> {
  await reload()
  if (id) visit(book, id)
  if (book.open) await show(book.open)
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

async function finished(report: Report): Promise<void> {
  dialog.value = ''
  say(t('replaced', { n: report.changed }))
  await refresh()
  if (report.skipped.length) await ask({ title: t('someSkipped', { n: report.skipped.length }), lines: report.skipped, yes: t('ok') })
}

async function revert(k: KeyFull, param: string): Promise<void> {
  if (!(await ask({ title: t('revertTitle', { name: param }), text: t('revertText'), lines: [], yes: t('revert') }))) return
  const report = await attempt(() => api.revertKey(k.id, param))
  if (report) await finished(report)
}

async function remove(k: KeyFull): Promise<void> {
  if (!(await ask({ title: t('removeTitle', { name: k.name }), text: t('removeText'), lines: [], yes: t('remove'), danger: true }))) return
  const i = matches.value.findIndex((x) => x.id === k.id)
  const next = matches.value[i + 1] ?? matches.value[i - 1]
  const ok = await attempt(async () => {
    await api.deleteKey(k.id)
    return true
  })
  if (!ok) return
  say(t('removed'))
  book.past = book.past.filter((x) => x !== k.id)
  book.open = next?.id ?? ''
  if (!next) open.value = null
  await refresh()
}

const { scan, start: scanNow, stop: stopScan } = useScan((outcome) => {
  say(outcome)
  void refresh()
})

async function startScan(): Promise<void> {
  if (!(await ask({ title: t('scanTitle'), lines: [t('scanText1'), t('scanText2'), t('scanText3')], yes: t('startScan') }))) return
  await scanNow()
}
const plus = 'M12 5v14M5 12h14'
const clock = 'M20 12a8 8 0 11-16 0 8 8 0 0116 0zM12 7.5V12l3 2'
const broom = 'M4 7h16M6 12h12M9 17h6'
</script>

<template>
  <StateNote v-if="error || !data" class="alone" :error="error" :slow="slow" @retry="reload" />
  <BookLayout v-else :book="book" :page="open?.id ?? ''">
    <template #top>
      <h1>{{ t('keys') }}</h1>
      <div class="searchbox">
        <input ref="searchBox" v-model="book.q" role="searchbox" spellcheck="false" :placeholder="t('searchKeys')" :aria-label="t('searchKeys')" />
        <button v-if="book.q" class="x" type="button" :aria-label="t('clear')" @click="((book.q = ''), searchBox?.focus())">×</button>
      </div>
      <div v-if="picked" class="tidy">
        <TickBox :model-value="pickedAll" @update:model-value="pick(matches.map((k) => k.id), $event)">{{ t('pickAll', { n: matches.length }) }}</TickBox>
        <button class="text" type="button" :disabled="!picked.length" @click="removePicked">{{ t('removeN', { n: picked.length }) }}</button>
      </div>
    </template>
    <template #side>
      <StateNote v-if="!data.length" :empty="t('noKeys')" />
      <StateNote v-else-if="!matches.length" :empty="t('noMatch')" />
      <template v-for="g in sorted" :key="g.kind">
        <h2>{{ t(g.name) }}</h2>
        <template v-for="k in g.keys" :key="k.id">
          <TickBox v-if="picked" class="it" :aria-label="k.name" :model-value="picked.includes(k.id)" @update:model-value="pick([k.id], $event)">{{ k.name }}</TickBox>
          <BookItem v-else :title="k.name" :tip="k.note" :icon="g.icon" :now="k.id === book.open" @click="visit(book, k.id)" />
        </template>
      </template>
    </template>
    <template #ends>
      <BookItem :title="t('addTeamKey')" :icon="plus" @click="dialog = 'add'" />
      <BookItem v-if="!scan" :title="t('scanChats')" :icon="clock" @click="startScan" />
      <BookItem v-else :title="`${t('scanning', { done: scan.done, all: scan.all })} · ${t('stop')}`" :icon="clock" @click="stopScan" />
      <BookItem v-if="data.length > 1" :title="picked ? t('tidyDone') : t('tidy')" :icon="broom" @click="picked = picked ? null : []" />
    </template>
    <div v-if="open" class="crumb">
      <button class="back" type="button" :disabled="!book.past.length" :aria-label="t('goBack')" :data-tip="t('goBack')" @click="back(book)"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M14 6l-6 6 6 6" /></svg></button>
      {{ t(groups.find((g) => g.kind === open!.kind)!.name) }}
    </div>
    <KeyView v-if="open" :k="open" :can-share="projects.length > 0" @replace="dialog = 'replace'" @params="dialog = 'params'" @rename="dialog = 'rename'" @share="dialog = 'share'" @remove="remove(open)" @revert="revert(open, $event)" />
    <p v-else-if="!data.length" class="empty">{{ t('keysText') }}</p>
  </BookLayout>
  <TeamKeyAdd v-if="dialog === 'add'" @close="dialog = ''" @saved="added" />
  <template v-if="open">
    <AddKeyDialog v-if="dialog === 'params'" :to="open" @close="dialog = ''" @saved="((dialog = ''), say(t('keySaved')), refresh($event))" />
    <ReplaceKeyDialog v-if="dialog === 'replace'" :k="open" @close="dialog = ''" @done="finished($event)" />
    <RenameDialog v-if="dialog === 'rename'" :k="open" @close="dialog = ''" @done="((dialog = ''), refresh())" />
    <ShareKeyDialog v-if="dialog === 'share'" :k="open" :projects="projects" @close="dialog = ''" @saved="((dialog = ''), say(t('sharedKey')))" />
  </template>
</template>
