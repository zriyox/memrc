<script setup lang="ts">
import { computed, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { api } from '../api'
import type { Leaf, Shelf, Team, TeamDoc, TeamKey, TeamNote } from '../api/types'
import BookItem from '../components/BookItem.vue'
import BookLayout from '../components/BookLayout.vue'
import FoundItem from '../components/FoundItem.vue'
import JoinTeam from '../components/JoinTeam.vue'
import PickOne from '../components/PickOne.vue'
import StateNote from '../components/StateNote.vue'
import TeamBind from '../components/TeamBind.vue'
import TeamDocEdit from '../components/TeamDocEdit.vue'
import TeamDocView from '../components/TeamDocView.vue'
import TeamKeyAdd from '../components/TeamKeyAdd.vue'
import TeamKeyView from '../components/TeamKeyView.vue'
import TeamNoteView from '../components/TeamNoteView.vue'
import { back, books, fold, unfold, visit } from '../composables/useBook'
import { useLight } from '../composables/useLight'
import { useLoad, version } from '../composables/useLoad'
import { codeOf, explain, t, type Key } from '../composables/useText'
import { say } from '../composables/useUi'

// What's open goes by its sort, its project and its ID: "doc/web-shop/d1".
type Sort = 'doc' | 'note' | 'key'
type Shown = { at: string } & ({ sort: 'doc'; doc: TeamDoc } | { sort: 'note'; note: TeamNote } | { sort: 'key'; key: TeamKey; project: string } | { sort: 'bind' })

const book = books.team
const shown = shallowRef<Shown | null>(null)
const adding = ref<'' | 'doc' | 'key'>('')
// The document being changed. It's kept here, not with what's shown, so that
// nothing the page does underneath can take away what's being typed.
const editing = shallowRef<TeamDoc | null>(null)
const searchBox = useTemplateRef('searchBox')
const icons: Record<string, string> = {
  doc: 'M6 3h8l4 4v14H6zM14 3v4h4M9 12h6M9 16h6', note: 'M5 8h14v12H5zM7 5h10M9 2.5h6M9 13h6', key: 'M12 15.5a4 4 0 11-8 0 4 4 0 018 0zM11 12.5L19.5 4M16 7.5l3 3',
  repo: 'M3.5 6.5h6l2 2.5h9v10h-17z', map: 'M4 6l5-2 6 2 5-2v14l-5 2-6-2-5 2zM9 4v14M15 6v14', dot: 'M12 12h.01', ssh: 'M4 5h16v14H4zM8 10l3 2.5L8 15M13 15h3', db: 'M4 6c0-4 16-4 16 0v12c0 4-16 4-16 0zM4 6c0 4 16 4 16 0M4 12c0 4 16 4 16 0', plus: 'M12 5v14M5 12h14', link: 'M10 14a4 4 0 005.7 0l3-3a4 4 0 00-5.7-5.7l-1 1M14 10a4 4 0 00-5.7 0l-3 3a4 4 0 005.7 5.7l1-1',
}

const teams = useLoad(() => api.teams())
const shelves = useLoad(() => api.shelves())
// What's for the whole team comes first, and is there even with nothing in it:
// people should know there is such a place.
const all = computed(() => {
  const got = shelves.data.value ?? []
  const whole: Shelf = got.find((s) => !s.project) ?? { project: '', name: '', team: teams.data.value?.[0]?.id ?? '', docs: [], maps: [], memories: [], keys: [], waiting: [] }
  return (got.length || teams.data.value?.length ? [whole, ...got.filter((s) => s.project)] : got).map(of)
})
const online = computed(() => (teams.data.value ?? []).flatMap((x) => x.members).filter((m) => m.online).length)
const trouble = computed(() => (teams.data.value ?? []).find((x) => x.trouble)?.trouble ?? '')

const at = (sort: Sort, project: string, id: string) => `${sort}/${project}/${id}`

// Whose things are shown: everyone's, or one person's.
const people = computed(() => {
  const all = teams.data.value ?? []
  const me = new Set(all.map((x) => x.me))
  const seen = new Set<string>()
  const out = [{ value: '', text: t('byAnyone') }]
  for (const m of all.flatMap((x) => x.members)) {
    if (seen.has(m.id)) continue
    seen.add(m.id)
    out.push({ value: m.id, text: me.has(m.id) ? t('byMe') : m.name })
  }
  return out
})
// Someone who left the team can't be picked any more.
watch(people, (all) => {
  if (book.who && teams.data.value && !all.some((p) => p.value === book.who)) book.who = ''
})
const theirs = (x: Leaf) => !book.who || x.by === book.who
const of = (s: Shelf): Shelf => (book.who ? { ...s, docs: s.docs.filter(theirs), maps: s.maps.filter(theirs), memories: s.memories.filter(theirs), keys: s.keys.filter(theirs) } : s)

// A repository is a folder of its own: with a dozen of them open at once, nothing
// can be found. The one being read is open, the others when asked.
const repoKey = (project: string) => `repo:${project || '*'}`
const size = (s: Shelf) => s.docs.length + s.memories.length + s.keys.length + s.maps.length
const opened = (s: Shelf) => book.folders.includes(repoKey(s.project))
// "What it is: the rest" reads better on two lines than cut off on one.
// What a repository has, a folder for each sort. Each can be shut; memories
// start shut, there are many.
type Part = { kind: 'doc' | 'map' | 'key' | 'note'; sort: Sort; title: Key; note: Key; icon: string; items: Leaf[] }
const parts = (s: Shelf): Part[] =>
  (
    [
      { kind: 'doc', sort: 'doc', title: 'teamDocs', note: 'teamDocsNote', icon: icons.doc!, items: s.docs },
      { kind: 'map', sort: 'doc', title: 'teamMap', note: 'teamMapNote', icon: icons.map!, items: s.maps },
      { kind: 'key', sort: 'key', title: 'teamKeys', note: 'teamKeysNote', icon: icons.key!, items: s.keys },
      { kind: 'note', sort: 'note', title: 'teamNotes', note: 'teamNotesNote', icon: icons.note!, items: s.memories },
    ] as Part[]
  ).filter((p) => p.items.length)
const secKey = (s: Shelf, kind: string) => `${kind === 'note' ? 'open' : 'shut'}:${s.project || '*'}:${kind}`
const shut = (s: Shelf, kind: string) => (kind === 'note' ? !book.folders.includes(secKey(s, kind)) : book.folders.includes(secKey(s, kind)))
function halves(title: string): [string, string] {
  const m = /^(.{2,}?)[：:]\s*(\S.*)$/.exec(title)
  return m ? [m[1]!, m[2]!] : [title, '']
}
const name = (s: Shelf) => s.name || t('everyProject')

// Everything there is to open, in order.
const lines = computed(() =>
  all.value.flatMap((s) => {
    const line = (sort: Sort) => (x: Leaf) => ({ at: at(sort, s.project, x.id), title: x.title, icon: icons[x.kind] ?? icons[sort]! })
    return [...s.docs.map(line('doc')), ...s.memories.map(line('note')), ...s.keys.map(line('key')), ...s.maps.map(line('doc'))]
  }),
)
// What was found, and the words it was found by: those in the box may be newer.
const found = useLoad(async () => {
  const q = book.q.trim()
  return { q, items: q ? await api.findInTeam(q) : [] }
})
let timer = 0
watch(
  () => book.q,
  () => {
    clearTimeout(timer)
    timer = window.setTimeout(found.reload, 30)
  },
)
const hits = computed(() => (found.data.value?.items ?? []).map((x) => ({ ...x, at: at(x.sort, x.project, x.id), icon: icons[x.kind] ?? icons[x.sort]! })))
const partial = computed(() => hits.value.findIndex((x) => !x.all))
useLight(() => shown.value?.at ?? '', () => hits.value.find((x) => x.at === shown.value?.at)?.words ?? [])

async function fetch(where: string): Promise<Shown> {
  if (where === 'bind') return { at: where, sort: 'bind' }
  const [sort, project, id] = where.split('/') as [Sort, string, string]
  if (sort === 'doc') return { at: where, sort, doc: await api.teamDoc(id) }
  if (sort === 'note') return { at: where, sort, note: await api.teamNote(id) }
  return { at: where, sort, key: await api.teamKey(project, id), project }
}

// Showing something takes a moment. If another was picked meanwhile, that wins.
async function show(where: string): Promise<void> {
  try {
    const x = await fetch(where)
    if (book.open === where) shown.value = x
  } catch (e) {
    if (book.open !== where) return
    book.open = ''
    if (codeOf(e) === 'gone') first()
    else say(explain(codeOf(e)))
  }
}
watch(
  () => book.open,
  (where) => {
    if (!where) return
    if (where !== 'bind') unfold(book, repoKey(where.split('/')[1] ?? ''))
    if (where.startsWith('note/')) unfold(book, `open:${where.split('/')[1] || '*'}:note`)
    void show(where)
  },
  { immediate: true },
)
watch(version, () => book.open && void show(book.open))

// The first thing there is, or where to get started.
function first(): void {
  if (book.open) return
  visit(book, (lines.value.find((x) => x.at.startsWith('doc/')) ?? lines.value[0])?.at ?? 'bind')
}
watch([shelves.data, teams.data], ([s, x]) => s && x?.length && first())
// The first time the page is seen, the first repository with something in it is open.
watch(all, (now) => {
  if (book.down['seen/repos'] !== undefined || !now.length) return
  book.down['seen/repos'] = 1
  const first = now.find((s) => s.project && size(s)) ?? now.find(size)
  if (first && !book.folders.some((f) => f.startsWith('repo:'))) unfold(book, repoKey(first.project))
}, { immediate: true })

async function refresh(): Promise<void> {
  await Promise.all([teams.reload(), shelves.reload()])
  if (book.open) await show(book.open)
}

async function go(where: string): Promise<void> {
  adding.value = ''
  await refresh()
  if (where) visit(book, where)
}

async function edited(): Promise<void> {
  editing.value = null
  say(t('saved'))
  await refresh()
}

async function gone(): Promise<void> {
  const i = lines.value.findIndex((x) => x.at === book.open)
  const next = lines.value[i + 1] ?? lines.value[i - 1]
  book.past = book.past.filter((x) => x !== book.open)
  book.open = next?.at ?? 'bind'
  await refresh()
}

async function left(): Promise<void> {
  Object.assign(book, { open: '', past: [] })
  shown.value = null
  await refresh()
}

const where = computed(() => {
  const x = shown.value
  if (!x || x.sort === 'bind') return t('team')
  const s = all.value.find((y) => y.project === x.at.split('/')[1])
  const part = x.sort === 'doc' ? (x.doc.map ? t('teamMap') : t('teamDocs')) : x.sort === 'note' ? t('teamNotes') : t('teamKeys')
  return `${s ? name(s) : ''} / ${part}`
})
const projects = computed(() => all.value.filter((s) => s.project))
const teamOf = (id: string): Team | undefined => teams.data.value?.find((x) => x.id === id)
</script>

<template>
  <JoinTeam v-if="teams.data.value && !teams.data.value.length" @joined="refresh" />
  <StateNote v-else-if="teams.error.value || !teams.data.value || !shelves.data.value" class="alone" :error="teams.error.value || shelves.error.value" :slow="teams.slow.value" @retry="refresh" />
  <BookLayout v-else :book="book" :page="shown?.at ?? ''">
    <template #top>
      <div class="headline">
        <h1>{{ t('team') }}</h1>
        <span class="lamp" :class="{ off: trouble }">{{ trouble ? t('teamDown') : t('peopleOnline', { n: online }) }}</span>
      </div>
      <div class="searchbox">
        <input ref="searchBox" v-model="book.q" role="searchbox" spellcheck="false" :placeholder="t('searchTeam')" :aria-label="t('searchTeam')" />
        <button v-if="book.q" class="x" type="button" :aria-label="t('clear')" @click="((book.q = ''), searchBox?.focus())">×</button>
      </div>
      <div v-if="people.length > 2 && !book.q" class="whobar">
        <span>{{ t('byWhom') }}</span>
        <PickOne v-model="book.who" :label="t('byWhom')" :options="people" />
      </div>
    </template>
    <template #side>
      <template v-if="found.data.value?.q">
        <StateNote v-if="!hits.length" :empty="t('noMatch')" />
        <template v-for="(x, i) in hits" :key="x.at">
          <h2 v-if="i === partial">{{ t('foundPart') }}</h2>
          <FoundItem :why="x" :icon="x.icon" :now="x.at === book.open" @click="visit(book, x.at)" />
        </template>
      </template>
      <StateNote v-else-if="book.who && !all.some(size)" :empty="t('noneByThem')" />
      <template v-for="s in all" v-else :key="s.project">
        <BookItem class="repo" :class="{ none: !size(s), whole: !s.project }" :title="name(s)" :note="s.project ? '' : size(s) ? t('everyProjectNote') : t('everyProjectNone')" :icon="icons.repo" :open="size(s) ? opened(s) : undefined" :count="size(s)" :disabled="!size(s)" @click="fold(book, repoKey(s.project))" />
        <template v-if="size(s) && opened(s)">
          <template v-for="part in parts(s)" :key="part.kind">
            <!-- With one sort of thing only, a folder for it would be one click too many. -->
            <BookItem v-if="parts(s).length > 1" class="sec" :title="t(part.title)" :tip="t(part.note)" :icon="part.icon" :open="!shut(s, part.kind)" :count="part.items.length" @click="fold(book, secKey(s, part.kind))" />
            <template v-if="parts(s).length === 1 || !shut(s, part.kind)">
              <BookItem
                v-for="x in part.items" :key="x.id" :class="[parts(s).length > 1 ? 'leaf' : 'only', { stale: part.kind === 'map' && x.stale }]"
                :title="part.kind === 'key' || part.kind === 'note' ? x.title : halves(x.title)[0]" :note="part.kind === 'key' || part.kind === 'note' ? '' : halves(x.title)[1]"
                :tip="x.title" :tag="x.pending ? t('pendingMark') : ''" :icon="part.kind === 'key' ? (icons[x.kind] ?? icons.key) : part.kind === 'note' ? icons.note : icons.doc"
                :now="at(part.sort, s.project, x.id) === book.open" @click="visit(book, at(part.sort, s.project, x.id))"
              />
            </template>
          </template>
        </template>
      </template>
    </template>
    <template #ends>
      <BookItem v-if="projects.length" :title="t('addDoc')" :icon="icons.plus" @click="adding = 'doc'" />
      <BookItem v-if="projects.length" :title="t('addTeamKey')" :icon="icons.key" @click="adding = 'key'" />
      <BookItem :title="t('teamSettings')" :icon="icons.link" :now="book.open === 'bind'" @click="visit(book, 'bind')" />
    </template>
    <template v-if="shown">
      <div class="crumb">
        <button class="back" type="button" :disabled="!book.past.length" :aria-label="t('goBack')" :data-tip="t('goBack')" @click="back(book)"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M14 6l-6 6 6 6" /></svg></button>
        {{ where }}
      </div>
      <TeamDocView v-if="shown.sort === 'doc'" :doc="shown.doc" @edit="editing = $event" @gone="gone" />
      <TeamNoteView v-else-if="shown.sort === 'note'" :note="shown.note" @changed="refresh" @gone="gone" />
      <TeamKeyView v-else-if="shown.sort === 'key'" :k="shown.key" :project="shown.project" @changed="refresh" @gone="gone" />
      <TeamBind v-else :teams="teams.data.value" :shelves="all" @changed="refresh" @left="left" />
    </template>
  </BookLayout>
  <TeamDocEdit v-if="editing" :key="editing.id" :doc="editing" @close="editing = null" @saved="edited" />
  <TeamDocEdit v-if="adding === 'doc'" :projects="projects" @close="adding = ''" @saved="go(at('doc', $event.project, $event.id))" />
  <TeamKeyAdd v-if="adding === 'key'" :projects="projects" :team="teamOf(projects[0]!.team)" @close="adding = ''" @saved="go('')" />
</template>
