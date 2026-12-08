<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api } from '../api'
import type { KeyParam } from '../api/types'
import { copyText, sshCommand } from '../composables/useTeam'
import { t } from '../composables/useText'
import { attempt, say } from '../composables/useUi'

// What to type to get onto a server, and whether it's there.
const props = defineProps<{ params: KeyParam[]; id: string; project?: string; env?: string }>()
const command = computed(() => sshCommand(props.params))
const state = ref<'' | 'busy' | 'yes' | 'no' | 'jump'>('')
watch(
  () => [props.id, props.env],
  () => (state.value = ''),
)

async function test(): Promise<void> {
  state.value = 'busy'
  state.value = (await attempt(() => api.reach(props.project ?? '', props.id, props.env ?? ''))) ?? ''
}

async function copy(): Promise<void> {
  await attempt(async () => {
    await copyText(command.value)
    say(t('copied1'))
  })
}
</script>

<template>
  <template v-if="command">
    <pre class="command">{{ command }}</pre>
    <div class="acts ssh">
      <button class="btn" type="button" @click="copy">{{ t('copyCommand') }}</button>
      <button class="btn" type="button" :disabled="state === 'busy'" @click="test">{{ t('testServer') }}</button>
      <span v-if="state" role="status" :class="{ bad: state === 'no' }">{{ { busy: t('loading'), yes: t('serverYes'), no: t('serverNo'), jump: t('serverJump') }[state] }}</span>
    </div>
  </template>
</template>
