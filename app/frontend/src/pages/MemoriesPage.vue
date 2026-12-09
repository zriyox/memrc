<script setup lang="ts">
import { computed, reactive, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { api } from '../api'
import type { FoundRow, MemoryFull, MemoryRow, Page } from '../api/types'
import BookItem from '../components/BookItem.vue'
import BookLayout from '../components/BookLayout.vue'
import EditMemoryDialog from '../components/EditMemoryDialog.vue'
import FoundItem from '../components/FoundItem.vue'
import MarkdownText from '../components/MarkdownText.vue'
import StateNote from '../components/StateNote.vue'
import { back, books, fold, unfold, visit } from '../composables/useBook'
import { useLight } from '../composables/useLight'
import { useLoad, version } from '../composables/useLoad'
import { codeOf, day, explain, t, type Key } from '../composables/useText'
import { attempt, go, nav, say } from '../composables/useUi'

const book = books.memories
const picked = shallowRef<MemoryFull | null>(null)
const editing = ref(false)
const searchBox = useTemplateRef('searchBox')
const box = 'M4 7.5h6l1.5-2H20v13H4z'

// This page is the user's own memories. What a team shares is on the team's page.
const projects = useLoad(() => api.projects(true))
const folders = computed(() => [{ id: 'global', name: t('global'), count: globals.value }, ...(projects.data.value ?? []).filter((p) => p.count)].filter((f) => f.id !== 'global' || globals.value !== 0))

// What's in the unfolded folders, a hundred at a time.
const lists = reactive<Record<string, Page<MemoryRow>>>({})
const globals = computed(() => lists.global?.items.length)

async function fill(folder: string): Promise<void> {
  const had = lists[folder]?.items.length ?? 0
  const all = await attempt(() => api.memories('', folder, '', true))
  if (!all) return
  while (all.items.length < had && all.next) {
    const more = await attempt(() => api.memories('', folder, all.next, true))
    if (!more) break
    all.items.push(...more.items)
    all.next = more.next
  }
  lists[folder] = all
}

async function more(folder: string): Promise<void> {
  const list = lists[folder]!
  const page = await attempt(() => api.memories('', folder, list.next, true))
  if (page) lists[folder] = { items: [...list.items, ...page.items], next: page.next }
}

// What was found, and the words it was found by: those in the box may be newer.
const hits = useLoad(
  async () => {
    const q = book.q.trim()
    if (!q) return { q, items: (await api.memories('', '', '', true)).items as FoundRow[], total: 0 }
    const found = await api.find(q)
    return { q, items: found.items.filter((m) => !m.team), total: found.total }
  },
  () => editing.value,
)
let timer = 0
watch(
  () => book.q,
  () => {
    clearTimeout(timer)
    timer = window.setTimeout(hits.reload, 30)
  },
)

function clear(): void {
  book.q = ''
  searchBox.value?.focus()
}

watch(() => book.folders, (now, was) => now.filter((f) => !was?.includes(f)).forEach((f) => void fill(f)), { immediate: true })
void fill('global')

// Showing something takes a moment. If another was picked meanwhile, that wins.
async function show(id: string): Promise<void> {
  try {
    const m = await api.memory(id)
    if (book.open === id) picked.value = m
  } catch (e) {
    if (book.open !== id) return
    picked.value = null
    book.open = ''
    if (codeOf(e) !== 'gone') say(explain(codeOf(e)))
  }
}
watch(() => book.open, (id) => id && void show(id), { immediate: true })

// What was searched for lights up in the text, whether that was here or elsewhere.
const came = shallowRef<{ id: string; words: string[] }>({ id: '', words: [] })
const sought = computed(() => {
  const id = picked.value?.id ?? ''
  if (hits.data.value?.q) return hits.data.value.items.find((m) => m.id === id)?.words ?? []
  return came.value.id === id ? came.value.words : []
})
useLight(() => picked.value?.id ?? '', () => sought.value)

const partial = computed(() => hits.data.value?.items.findIndex((m) => !m.all) ?? -1)

// Coming from elsewhere, with one to show.
watch(
  () => nav.memory,
  async (id) => {
    if (!id) return
    nav.memory = ''
    book.q = ''
    came.value = { id, words: nav.words }
    const m = await attempt(() => api.memory(id))
    if (!m) return
    if (m.team) return onTeamPage(m)
    visit(book, id)
    unfold(book, m.projectId || 'global')
  },
  { immediate: true },
)

// The first time, the newest one.
watch(hits.data, (found) => {
  const first = found?.items[0]
  if (book.open || found?.q || !first) return
  visit(book, first.id)
  unfold(book, first.projectId || 'global')
})
watch(version, () => {
  if (editing.value) return
  void fill('global')
  for (const f of book.folders) if (f !== 'global') void fill(f)
  if (book.open) void show(book.open)
})

async function refresh(): Promise<void> {
  await Promise.all([hits.reload(), projects.reload(), ...book.folders.map(fill)])
}

function saved(m: MemoryFull): void {
  picked.value = m
  editing.value = false
  say(t('saved'))
  void refresh()
}

async function change(fn: () => Promise<void>, done: string): Promise<void> {
  const ok = await attempt(async () => {
    await fn()
    return true
  })
  if (!ok) return
  say(done)
  await refresh()
  if (book.open) await show(book.open)
}

const move = (m: MemoryFull) =>
  m.projectId
    ? change(() => api.setScope(m.id, 'global'), t('isGlobal'))
    : change(() => api.setScope(m.id, m.home), t('isLocal', { p: projects.data.value?.find((p) => p.id === m.home)?.name ?? m.home }))

// Put one away, and the one below it comes up.
async function putAway(m: MemoryFull): Promise<void> {
  const all = hits.data.value?.q ? (hits.data.value?.items ?? []) : (lists[m.projectId || 'global']?.items ?? [])
  const at = all.findIndex((x) => x.id === m.id)
  const next = all[at + 1] ?? all[at - 1]
  await change(() => api.archiveMemory(m.id), t('archived'))
  book.past = book.past.filter((id) => id !== m.id)
  book.open = next?.id ?? ''
  if (!book.open) picked.value = null
}

// A shared one is read where the team's things are.
function onTeamPage(m: MemoryFull): void {
  visit(books.team, `note/${m.projectId}/${m.id}`)
  void go('team')
}

async function share(m: MemoryFull): Promise<void> {
  const ok = await attempt(async () => {
    await api.shareMemory(m.id, true)
    return true
  })
  if (!ok) return
  say(t('sharedMoved'))
  await refresh()
  if (book.open === m.id) book.open = ''
  onTeamPage(m)
}

// What's in a project the team shares can be shared, once.
const shelves = useLoad(() => api.shelves())
const canShare = (m: MemoryFull) => m.kind !== 'user' && !!shelves.data.value?.some((s) => s.project && s.project === m.projectId && !s.memories.some((x) => x.id === m.id))

const kinds: Record<string, Key> = { feedback: 'kindFeedback', project: 'kindProject', reference: 'kindReference', user: 'kindUser' }
const about = (m: MemoryFull) => [kinds[m.kind] ? t(kinds[m.kind]!) : m.kind, day(m.at)].join(' · ')
</script>

<template>
  <BookLayout :book="book" :page="picked?.id ?? ''">
    <template #top>
      <h1>{{ t('memories') }}</h1>
      <div class="searchbox">
        <input ref="searchBox" v-model="book.q" role="searchbox" spellcheck="false" :placeholder="t('searchHint')" :aria-label="t('search')" />
        <button v-if="book.q" class="x" type="button" :aria-label="t('clear')" @click="clear">×</button>
      </div>
    </template>
    <template #side>
      <StateNote v-if="hits.error.value || !hits.data.value" :error="hits.error.value" :slow="hits.slow.value" @retry="refresh" />
      <template v-else-if="hits.data.value.q">
        <StateNote v-if="!hits.data.value.items.length" :empty="t('noMatch')" />
        <template v-for="(m, i) in hits.data.value.items" :key="m.id">
          <h2 v-if="i === partial">{{ t('foundPart') }}</h2>
          <FoundItem :why="m" :now="m.id === book.open" @click="visit(book, m.id)" />
        </template>
      </template>
      <template v-for="f in folders" v-else :key="f.id">
        <BookItem :title="f.name" :icon="box" :open="book.folders.includes(f.id)" :count="f.count" @click="fold(book, f.id)" />
        <template v-if="book.folders.includes(f.id)">
          <BookItem v-for="m in lists[f.id]?.items" :key="m.id" :title="m.title" :tip="m.title" :tag="m.team ? t('teamMark') : ''" :now="m.id === book.open" @click="visit(book, m.id)" />
          <button v-if="lists[f.id]?.next" class="text more" type="button" @click="more(f.id)">{{ t('more') }}</button>
        </template>
      </template>
    </template>
    <template v-if="picked">
      <div class="crumb">
        <button class="back" type="button" :disabled="!book.past.length" :aria-label="t('goBack')" :data-tip="t('goBack')" @click="back(book)"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M14 6l-6 6 6 6" /></svg></button>
        {{ picked.project || t('global') }}
      </div>
      <h2>{{ picked.title }}</h2>
      <div class="by">
        <span>{{ about(picked) }}</span><i v-if="picked.team" class="tm" :data-tip="t('teamMarkTip')">{{ t('teamMark') }}</i><span class="sp" />
        <button class="btn" type="button" :disabled="picked.readOnly" @click="editing = true">{{ t('edit') }}</button>
        <button v-if="picked.projectId || picked.home" class="btn" type="button" @click="move(picked)">{{ picked.projectId ? t('makeGlobal') : t('backToProject') }}</button>
        <button v-if="!picked.projectId" class="btn" type="button" @click="change(() => api.pin(picked!.id, !picked!.pinned), picked.pinned ? t('unpinned') : t('pinned'))">{{ picked.pinned ? t('unpin') : t('pin') }}</button>
        <button v-if="canShare(picked)" class="btn" type="button" @click="share(picked)">{{ t('shareNote') }}</button>
        <button class="btn" type="button" @click="putAway(picked)">{{ t('archive') }}</button>
      </div>
      <p v-if="picked.readOnly" class="dim small">{{ t('claudeOwns') }}</p>
      <article class="sheet">
        <p v-if="picked.summary && picked.summary !== picked.title" class="dim">{{ picked.summary }}</p>
        <MarkdownText v-if="picked.body && picked.body !== picked.summary" :text="picked.body" />
        <template v-if="picked.quote">
          <h3>{{ t('quoteField') }}</h3>
          <blockquote>{{ picked.quote }}</blockquote>
        </template>
      </article>
    </template>
  </BookLayout>
  <EditMemoryDialog v-if="editing && picked" :m="picked" @close="editing = false" @saved="saved" />
</template>
