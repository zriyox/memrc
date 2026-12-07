<script setup lang="ts">
import { reactive, ref } from 'vue'
import { api } from '../api'
import type { KeyRow, NewParam } from '../api/types'
import { codeOf, explain, t } from '../composables/useText'
import { readParams } from '../params'
import AppDialog from './AppDialog.vue'
import SecretInput from './SecretInput.vue'
import TickBox from './TickBox.vue'

// Adds a key, or more parameters to one there is already.
const props = defineProps<{ to?: KeyRow }>()
const emit = defineEmits<{ close: []; saved: [id: string] }>()
const name = ref('')
const blank = (): NewParam => ({ name: '', secret: true, value: '' })
const params = reactive<NewParam[]>([blank()])
const error = ref('')

function paste(e: ClipboardEvent): void {
  const found = readParams(e.clipboardData?.getData('text') ?? '')
  if (!found) return
  e.preventDefault()
  const typed = params.filter((p) => p.name || p.value)
  params.splice(0, params.length, ...typed, ...found)
}

function problem(): string {
  const names = params.map((p) => p.name.trim())
  if (!props.to && !name.value.trim()) return t('needName')
  if (names.some((n) => (n || params.length > 1 || props.to) && !/^[A-Za-z_]\w*$/.test(n))) return t('badParam')
  if (new Set(names).size < names.length) return t('sameParam')
  return params.some((p) => !p.value) ? t('needValue') : ''
}

async function save(): Promise<void> {
  error.value = problem()
  if (error.value) return
  const sending = params.map((p) => ({ ...p, name: p.name.trim() || 'value' }))
  try {
    if (props.to) await api.addParams(props.to.id, sending, t('addedByHand'))
    const id = props.to?.id ?? (await api.addKey(name.value.trim(), sending, t('addedByHand')))
    params.forEach((p) => (p.value = '')) // it's Go's now
    emit('saved', id)
  } catch (e) {
    error.value = explain(codeOf(e))
  }
}
</script>

<template>
  <AppDialog :title="to ? t('moreParams', { name: to.name }) : t('newKey')" wide @close="emit('close')">
    <form class="fields" autocomplete="off" @submit.prevent="save" @paste="paste">
      <label v-if="!to">{{ t('name') }}<input v-model="name" autofocus :placeholder="t('namePh')" /></label>
      <p class="dim small">{{ t('pasteHint') }}</p>
      <div v-for="(p, i) in params" :key="i" class="param">
        <label>{{ t('param') }}<input v-model="p.name" placeholder="API_KEY" spellcheck="false" autocapitalize="off" /></label>
        <label>{{ t('value') }}<SecretInput v-model="p.value" :secret="p.secret" /></label>
        <TickBox v-model="p.secret">{{ t('isSecret') }}</TickBox>
        <button v-if="params.length > 1" class="x" type="button" :aria-label="t('removeParam')" @click="params.splice(i, 1)">×</button>
      </div>
      <button class="text" type="button" @click="params.push(blank())">{{ t('addParam') }}</button>
      <p v-if="error" class="bad" role="alert">{{ error }}</p>
      <div class="acts end">
        <button class="btn" type="button" @click="emit('close')">{{ t('cancel') }}</button>
        <button class="btn main" type="submit">{{ t('saveKey') }}</button>
      </div>
    </form>
  </AppDialog>
</template>
