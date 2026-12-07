<script setup lang="ts">
import { ref, watch } from 'vue'
import { api } from '../api'
import type { MemoryRow } from '../api/types'
import { codeOf, explain, t } from '../composables/useText'
import { finding, go } from '../composables/useUi'
import AppDialog from './AppDialog.vue'

const q = ref('')
const hits = ref<MemoryRow[]>([])
const error = ref('')
let timer = 0

async function look(): Promise<void> {
  const asked = q.value
  try {
    const page = await api.memories(asked, '', '')
    if (asked !== q.value) return
    hits.value = page.items.slice(0, 8)
    error.value = ''
  } catch (e) {
    if (asked === q.value) error.value = explain(codeOf(e))
  }
}

watch(q, () => {
  clearTimeout(timer)
  timer = window.setTimeout(look, 30)
})
void look()

function open(m: MemoryRow | undefined): void {
  if (!m) return
  finding.value = false
  void go('memories', { memory: m.id })
}

function enter(e: KeyboardEvent): void {
  if (!e.isComposing && e.keyCode !== 229) open(hits.value[0])
}
</script>

<template>
  <AppDialog class="find" :title="t('search')" @close="finding = false">
    <input v-model="q" autofocus :placeholder="t('search')" :aria-label="t('search')" @keydown.enter="enter" />
    <div class="list">
      <p v-if="error || !hits.length" class="empty">{{ error || t('noMatch') }}</p>
      <button v-for="m in hits" :key="m.id" class="row" type="button" @click="open(m)">
        <span class="t">{{ m.title }}</span><span class="r mono">{{ m.project || t('global') }}</span>
      </button>
    </div>
  </AppDialog>
</template>
