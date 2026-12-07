<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api } from '../api'
import type { KeyFull, Report } from '../api/types'
import { codeOf, explain, t } from '../composables/useText'
import AppDialog from './AppDialog.vue'
import PickOne from './PickOne.vue'
import SecretInput from './SecretInput.vue'
import TickBox from './TickBox.vue'

const props = defineProps<{ k: KeyFull }>()
const emit = defineEmits<{ close: []; done: [report: Report] }>()

const secrets = computed(() => props.k.params.filter((p) => p.secret))
const param = ref(secrets.value[0]?.name ?? '')
const value = ref('')
const files = ref<{ path: string; line: number; on: boolean }[] | null>(null)
const shared = ref<string[]>([])
const together = ref(true)
const error = ref('')
const busy = ref(false)

watch(
  param,
  async (name) => {
    files.value = null
    try {
      const plan = await api.planReplace(props.k.id, name)
      if (name !== param.value) return
      files.value = plan.files.map((f) => ({ ...f, on: true }))
      shared.value = plan.shared
    } catch (e) {
      if (name !== param.value) return
      error.value = explain(codeOf(e))
      files.value = []
    }
  },
  { immediate: true },
)

async function replace(): Promise<void> {
  error.value = value.value ? '' : t('needValue')
  if (error.value || busy.value) return
  busy.value = true
  try {
    const picked = (files.value ?? []).filter((f) => f.on).map((f) => f.path)
    const report = await api.replaceKey(props.k.id, param.value, value.value, picked, shared.value.length > 0 && together.value)
    value.value = ''
    emit('done', report)
  } catch (e) {
    error.value = explain(codeOf(e))
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AppDialog :title="t('replaceTitle', { name: k.name })" wide @close="emit('close')">
    <form class="fields" autocomplete="off" @submit.prevent="replace">
      <PickOne v-if="secrets.length > 1" v-model="param" :label="t('which')" :options="secrets.map((p) => ({ value: p.name, text: p.name }))" />
      <label>{{ secrets.length > 1 ? t('newValue') : `${t('newValue')} ${param}` }}<SecretInput v-model="value" first /></label>
      <TickBox v-if="shared.length" v-model="together">{{ t('alsoFor', { who: shared.join(t('and')) }) }}</TickBox>
      <p v-if="files === null" role="status">{{ t('searching') }}</p>
      <p v-else-if="!files.length">{{ t('noOldFiles') }}</p>
      <template v-else>
        <p>{{ t('oldFiles') }}</p>
        <div class="files">
          <TickBox v-for="f in files" :key="f.path" v-model="f.on" class="mono">{{ f.path }}:{{ f.line }}</TickBox>
        </div>
      </template>
      <p class="dim">{{ t('replaceNote') }}</p>
      <p v-if="error" class="bad" role="alert">{{ error }}</p>
      <div class="acts end">
        <button class="btn" type="button" @click="emit('close')">{{ t('cancel') }}</button>
        <button class="btn main" type="submit" :disabled="files === null || busy">{{ t('replace') }}</button>
      </div>
    </form>
  </AppDialog>
</template>
