<script setup lang="ts">
import { computed, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { api } from '../api'
import type { MemoryFull, MemoryRow } from '../api/types'
import EditMemoryDialog from '../components/EditMemoryDialog.vue'
import MarkdownText from '../components/MarkdownText.vue'
import PickOne from '../components/PickOne.vue'
import StateNote from '../components/StateNote.vue'
import { useLoad, version } from '../composables/useLoad'
import { codeOf, day, explain, t, type Key } from '../composables/useText'
import { attempt, nav, say } from '../composables/useUi'

const q = ref('')
const scope = ref('')
const items = shallowRef<MemoryRow[]>([])
const next = ref('')
const picked = shallowRef<MemoryFull | null>(null)
const editing = ref(false)
const searchBox = useTemplateRef('searchBox')

const projects = useLoad(() => api.projects())
const list = useLoad(
  () => api.memories(q.value.trim(), scope.value, ''),
  () => editing.value,
)
// Not in the fetch itself: answers can come back in the wrong order.
watch(list.data, (page) => {
  items.value = page?.items ?? []
  next.value = page?.next ?? ''
})

async function more(): Promise<void> {
  const page = await attempt(() => api.memories(q.value.trim(), scope.value, next.value))
  if (!page) return
  items.value = [...items.value, ...page.items]
  next.value = page.next
}

const scopes = computed(() => [
  { value: '', text: t('all') },
  { value: 'global', text: t('global') },
  ...(projects.data.value ?? []).map((p) => ({ value: p.id, text: p.name, note: String(p.count) })),
])

function clear(): void {
  q.value = ''
  searchBox.value?.focus()
}

let timer = 0
watch(q, () => {
  clearTimeout(timer)
  timer = window.setTimeout(list.reload, 30)
})
watch(scope, list.reload)

async function pick(id: string): Promise<void> {
  if (picked.value?.id !== id) await show(id)
}

async function show(id: string): Promise<void> {
  try {
    picked.value = await api.memory(id)
  } catch (e) {
    picked.value = null
    if (codeOf(e) !== 'gone') say(explain(codeOf(e)))
  }
}

// Show something as soon as there's something to show.
watch(items, (all) => {
  if (nav.memory) {
    void show(nav.memory)
    nav.memory = ''
  } else if (all[0] && !all.some((m) => m.id === picked.value?.id)) {
    void show(all[0].id)
  } else if (!all.length) {
    picked.value = null
  }
})
watch(
  () => nav.memory,
  (id) => {
    if (!id) return
    nav.memory = ''
    void pick(id)
  },
)
watch(version, () => {
  if (picked.value && !editing.value) void show(picked.value.id)
})

function saved(m: MemoryFull): void {
  picked.value = m
  editing.value = false
  say(t('saved'))
  void list.reload()
}

async function change(fn: () => Promise<void>, done: string): Promise<void> {
  const ok = await attempt(async () => {
    await fn()
    return true
  })
  if (!ok) return
  say(done)
  if (picked.value) await show(picked.value.id)
  await list.reload()
}

const move = (m: MemoryFull) =>
  m.projectId
    ? change(() => api.setScope(m.id, 'global'), t('isGlobal'))
    : change(() => api.setScope(m.id, m.home), t('isLocal', { p: projects.data.value?.find((p) => p.id === m.home)?.name ?? m.home }))

const kinds: Record<string, Key> = { feedback: 'kindFeedback', project: 'kindProject', reference: 'kindReference', user: 'kindUser' }
const about = (m: MemoryFull) => [m.project || t('global'), kinds[m.kind] ? t(kinds[m.kind]!) : m.kind, day(m.at)].join(' · ')

function arrow(e: KeyboardEvent, by: number): void {
  const to = e.currentTarget as HTMLElement
  ;((by > 0 ? to.nextElementSibling : to.previousElementSibling) as HTMLElement | null)?.focus()
}
</script>

<template>
  <h1>{{ t('memories') }}</h1>
  <div class="bar">
    <div class="searchbox">
      <input ref="searchBox" v-model="q" role="searchbox" spellcheck="false" :placeholder="t('searchHint')" :aria-label="t('search')" />
      <button v-if="q" class="x" type="button" :aria-label="t('clear')" @click="clear">×</button>
    </div>
    <PickOne v-model="scope" :label="t('project')" :options="scopes" />
  </div>
  <div class="split">
    <div class="list">
      <StateNote v-if="list.error.value || !list.data.value" :error="list.error.value" :slow="list.slow.value" @retry="list.reload" />
      <StateNote v-else-if="!items.length" :empty="scope === 'global' && !q ? t('noGlobal') : t('noMatch')" />
      <template v-else>
        <button v-for="m in items" :key="m.id" class="row" type="button" :aria-pressed="m.id === picked?.id" :data-tip="m.title" @click="pick(m.id)" @keydown.down.prevent="arrow($event, 1)" @keydown.up.prevent="arrow($event, -1)">
          <span class="t">{{ m.title }}</span><span class="r mono">{{ scope ? day(m.at) : m.project || t('global') }}</span>
        </button>
        <button v-if="next" class="text more" type="button" @click="more">{{ t('more') }}</button>
      </template>
    </div>
    <aside v-if="picked" :key="picked.id" class="pane">
      <div class="mono">{{ about(picked) }}</div>
      <h2>{{ picked.title }}</h2>
      <div class="acts">
        <button class="btn" type="button" :disabled="picked.readOnly" @click="editing = true">{{ t('edit') }}</button>
        <button v-if="picked.projectId || picked.home" class="btn" type="button" @click="move(picked)">{{ picked.projectId ? t('makeGlobal') : t('backToProject') }}</button>
        <button v-if="!picked.projectId" class="btn" type="button" @click="change(() => api.pin(picked!.id, !picked!.pinned), picked.pinned ? t('unpinned') : t('pinned'))">{{ picked.pinned ? t('unpin') : t('pin') }}</button>
        <button class="btn" type="button" @click="change(() => api.archiveMemory(picked!.id), t('archived'))">{{ t('archive') }}</button>
      </div>
      <p v-if="picked.readOnly" class="dim small">{{ t('claudeOwns') }}</p>
      <div class="words">
        <p v-if="picked.summary && picked.summary !== picked.title" class="dim">{{ picked.summary }}</p>
        <MarkdownText v-if="picked.body && picked.body !== picked.summary" :text="picked.body" />
        <blockquote v-if="picked.quote">{{ picked.quote }}</blockquote>
      </div>
    </aside>
  </div>
  <EditMemoryDialog v-if="editing && picked" :m="picked" @close="editing = false" @saved="saved" />
</template>
