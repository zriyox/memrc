<script setup lang="ts">
import { ref } from 'vue'
import { api } from '../api'
import type { KeyRow } from '../api/types'
import { codeOf, explain, t } from '../composables/useText'
import AppDialog from './AppDialog.vue'

const props = defineProps<{ k: KeyRow }>()
const emit = defineEmits<{ close: []; done: [] }>()
const name = ref(props.k.name)
const error = ref('')

async function save(): Promise<void> {
  if (!name.value.trim()) return void (error.value = t('needName'))
  try {
    await api.renameKey(props.k.id, name.value.trim())
    emit('done')
  } catch (e) {
    error.value = explain(codeOf(e))
  }
}
</script>

<template>
  <AppDialog :title="t('renameTitle')" @close="emit('close')">
    <form class="fields" @submit.prevent="save">
      <label>{{ t('name') }}<input v-model="name" autofocus /></label>
      <p v-if="error" class="bad" role="alert">{{ error }}</p>
      <div class="acts end">
        <button class="btn" type="button" @click="emit('close')">{{ t('cancel') }}</button>
        <button class="btn main" type="submit">{{ t('save') }}</button>
      </div>
    </form>
  </AppDialog>
</template>
