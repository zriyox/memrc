<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { api } from '../api'
import type { EventRow } from '../api/types'
import StateNote from '../components/StateNote.vue'
import { useLoad } from '../composables/useLoad'
import { day, isToday, t, who, type Key } from '../composables/useText'
import { attempt, go, say } from '../composables/useUi'

const older = shallowRef<EventRow[]>([])
const next = shallowRef('')
const { data, error, slow, reload } = useLoad(async () => {
  const page = await api.events('')
  older.value = []
  next.value = page.next
  return page.items
})

async function more(): Promise<void> {
  const page = await attempt(() => api.events(next.value))
  if (!page) return
  older.value = [...older.value, ...page.items]
  next.value = page.next
}

const days = computed(() => {
  const out: { name: string; events: EventRow[] }[] = []
  for (const e of [...(data.value ?? []), ...older.value]) {
    const name = isToday(e.at) ? t('today') : day(e.at)
    const last = out.at(-1)
    if (last?.name === name) last.events.push(e)
    else out.push({ name, events: [e] })
  }
  return out
})

const kinds: Record<string, Key> = {
  add: 'evAdd', update: 'evUpdate', archive: 'evArchive', restore: 'evRestore', scope: 'evScope', pin: 'evPin', import: 'evImport',
  key_add: 'evKeyAdd', key_replace: 'evKeyReplace', key_delete: 'evKeyDelete',
}
const word = (e: EventRow) => (kinds[e.kind] ? t(kinds[e.kind]!) : e.kind)
const title = (e: EventRow) => (e.kind === 'import' ? t('importedFrom', { who: who(e.actor), n: e.note }) : e.title || e.note)

function open(e: EventRow): void {
  if (e.kind.startsWith('key_')) void go('keys')
  else void go('memories', e.memory ? { memory: e.memory } : {})
}

async function flip(e: EventRow): Promise<void> {
  const ok = await attempt(async () => {
    await api.undo(e.id)
    return true
  })
  if (ok) say(e.undo === 'done' ? t('redone') : t('undone'))
  await reload()
}
</script>

<template>
  <h1>{{ t('activity') }}</h1>
  <p class="sub">{{ t('activityText') }}</p>
  <StateNote v-if="error || !data" :error="error" :slow="slow" @retry="reload" />
  <StateNote v-else-if="!data.length" :empty="t('noActivity')" />
  <template v-else>
    <section v-for="d in days" :key="d.name">
      <h2 class="mono dayh">{{ d.name }}</h2>
      <div v-for="e in d.events" :key="e.id" class="ev" :class="{ off: e.undo === 'done' }">
        <span class="mono">{{ word(e) }}</span>
        <button class="t" type="button" :data-tip="title(e)" @click="open(e)">{{ title(e) }}</button>
        <span class="mono r">{{ e.memory ? e.project || t('global') : '' }}</span>
        <button v-if="e.undo !== 'no'" class="mono u" type="button" :class="{ later: e.undo === 'later' }" :data-tip="e.undo === 'later' ? t('undoLater') : undefined" @click="flip(e)">{{ e.undo === 'done' ? t('redo') : t('undo') }}</button>
      </div>
    </section>
    <button v-if="next" class="text more" type="button" @click="more">{{ t('more') }}</button>
  </template>
</template>
