<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { api } from '../api'
import type { FoundRow, MemoryRow } from '../api/types'
import { codeOf, explain, t, type Key } from '../composables/useText'
import { finding, go } from '../composables/useUi'
import AppDialog from './AppDialog.vue'
import PieceText from './PieceText.vue'

type Row = MemoryRow & Partial<FoundRow>

const most = 50
const parts: Record<string, Key> = { body: 'bodyField', summary: 'inSummary', quote: 'quoteField' }
const q = ref('')
const found = shallowRef<{ q: string; items: Row[]; total: number }>({ q: '', items: [], total: 0 })
const error = ref('')
const at = ref(0)
const list = useTemplateRef('list')
let timer = 0

async function look(): Promise<void> {
  const asked = q.value.trim()
  try {
    const got = asked ? await api.find(asked) : { items: (await api.memories('', '', '', false)).items.slice(0, 8), total: 0 }
    if (asked !== q.value.trim()) return
    found.value = { q: asked, items: got.items.slice(0, most), total: got.total }
    at.value = 0
    error.value = ''
    list.value?.scrollTo(0, 0)
  } catch (e) {
    if (asked === q.value.trim()) error.value = explain(codeOf(e))
  }
}

watch(q, () => {
  clearTimeout(timer)
  timer = window.setTimeout(look, 30)
})
void look()

// Those that only have some of what was typed come last, and it says so.
const partial = computed(() => (found.value.q ? found.value.items.findIndex((m) => !m.all) : -1))

function open(m: Row | undefined): void {
  if (!m) return
  finding.value = false
  void go('memories', { memory: m.id, words: m.words ?? [] })
}

function press(e: KeyboardEvent): void {
  if (e.isComposing || e.keyCode === 229) return
  if (e.key === 'Enter') return open(found.value.items[at.value])
  const by = e.key === 'ArrowDown' ? 1 : e.key === 'ArrowUp' ? -1 : 0
  if (!by) return
  e.preventDefault()
  at.value = Math.min(Math.max(at.value + by, 0), found.value.items.length - 1)
  void nextTick(() => list.value?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' }))
}
</script>

<template>
  <AppDialog class="find" :title="t('search')" @close="finding = false">
    <input
      v-model="q" autofocus spellcheck="false" role="combobox" aria-expanded="true" aria-controls="find-list" :aria-activedescendant="`find-${at}`" :placeholder="t('searchAll')"
      :aria-label="t('searchAll')" @keydown="press"
    />
    <div id="find-list" ref="list" class="list" role="listbox" :aria-label="t('search')">
      <p v-if="error || (!found.items.length && found.q)" class="empty">{{ error || t('noMatch') }}</p>
      <template v-for="(m, i) in found.items" :key="m.id">
        <h4 v-if="i === partial">{{ t('foundPart') }}</h4>
        <button :id="`find-${i}`" class="row" type="button" role="option" tabindex="-1" :aria-selected="i === at" @pointermove="at = i" @click="open(m)">
          <span class="t">
            <span class="name"><PieceText :of="m.name ?? [{ text: m.title }]" /></span>
            <small v-if="m.snippet?.length"><i>{{ t(parts[m.in ?? ''] ?? 'bodyField') }}</i><PieceText :of="m.snippet" /></small>
          </span>
          <span class="r mono"><i v-if="m.team" class="tm">{{ t('teamMark') }}</i>{{ m.project || t('global') }}</span>
        </button>
      </template>
    </div>
    <p class="hint"><span>{{ found.q ? t('foundN', { n: found.total }) : t('latest') }}</span><span>{{ t('findKeys') }}</span></p>
  </AppDialog>
</template>
