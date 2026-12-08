<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import { api } from '../api'
import type { EventRow } from '../api/types'
import StateNote from '../components/StateNote.vue'
import UseList from '../components/UseList.vue'
import { useLoad } from '../composables/useLoad'
import { byDay, t, who, type Key } from '../composables/useText'
import { attempt, go, nav, say } from '../composables/useUi'

const used = ref(nav.used)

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

const days = computed(() => byDay([...(data.value ?? []), ...older.value]))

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
  <p class="sub">{{ used ? t('usesText') : t('activityText') }}</p>
  <div class="tabs" role="group" :aria-label="t('activity')">
    <button type="button" :aria-pressed="!used" @click="used = false">{{ t('tabChanged') }}</button>
    <button type="button" :aria-pressed="used" @click="used = true">{{ t('tabUsed') }}</button>
  </div>
  <UseList v-if="used" />
  <StateNote v-else-if="error || !data" :error="error" :slow="slow" @retry="reload" />
  <StateNote v-else-if="!data.length" :empty="t('noActivity')" />
  <template v-else>
    <section v-for="d in days" :key="d.name">
      <h2 class="mono dayh">{{ d.name }}</h2>
      <div v-for="e in d.items" :key="e.id" class="ev" :class="{ off: e.undo === 'done' }">
        <span class="mono">{{ word(e) }}</span>
        <button class="t" type="button" :data-tip="title(e)" @click="open(e)">{{ title(e) }}</button>
        <span class="mono r"><i v-if="e.team" class="tm">{{ t('teamMark') }}</i>{{ e.memory ? e.project || t('global') : '' }}</span>
        <button v-if="e.undo !== 'no'" class="mono u" type="button" :class="{ later: e.undo === 'later' }" :data-tip="e.undo === 'later' ? t('undoLater') : undefined" @click="flip(e)">{{ e.undo === 'done' ? t('redo') : t('undo') }}</button>
      </div>
    </section>
    <button v-if="next" class="text more" type="button" @click="more">{{ t('more') }}</button>
  </template>
</template>
