<script setup lang="ts">
import { computed } from 'vue'
import { api } from '../api'
import type { UseRow } from '../api/types'
import { useLoad } from '../composables/useLoad'
import { byDay, t, time, who } from '../composables/useText'
import { go } from '../composables/useUi'
import AgentIcon from './AgentIcon.vue'
import StateNote from './StateNote.vue'

// The memories AIs have read: which, who, where and when.
const { data, error, slow, reload } = useLoad(() => api.uses())
const days = computed(() => byDay(data.value ?? []))
const reader = (u: UseRow) => (u.agent ? who(u.agent) : t('someone')) + (u.times > 1 ? t('times', { n: u.times }) : '')
</script>

<template>
  <StateNote v-if="error || !data" :error="error" :slow="slow" @retry="reload" />
  <StateNote v-else-if="!data.length" :empty="t('noUses')" />
  <section v-for="d in days" v-else :key="d.name">
    <h2 class="mono dayh">{{ d.name }}</h2>
    <div v-for="u in d.items" :key="`${u.memory} ${u.agent} ${u.project} ${u.at}`" class="ev use">
      <span class="by"><AgentIcon v-if="u.agent" :id="u.agent" />{{ reader(u) }}</span>
      <button class="t" type="button" :data-tip="u.title" @click="go('memories', { memory: u.memory })">{{ u.title }}</button>
      <span class="mono r"><i v-if="u.team" class="tm">{{ t('teamMark') }}</i>{{ u.project }}</span>
      <span class="mono u">{{ u.agent ? time(u.at) : '' }}</span>
    </div>
  </section>
</template>
