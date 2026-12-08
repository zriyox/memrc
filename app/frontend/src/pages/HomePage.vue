<script setup lang="ts">
import { command } from '../system'
import { api } from '../api'
import AgentIcon from '../components/AgentIcon.vue'
import CountUp from '../components/CountUp.vue'
import KeyWay from '../components/KeyWay.vue'
import PixelArt from '../components/PixelArt.vue'
import StateNote from '../components/StateNote.vue'
import { useLoad } from '../composables/useLoad'
import { computed } from 'vue'
import { clock, t, who, type Key } from '../composables/useText'
import { finding, go } from '../composables/useUi'
import type { AgentState } from '../api/types'

const { data, error, slow, reload } = useLoad(() => api.home())
// What happened lately: what was saved, and what an AI went and read.
const uses = useLoad(() => api.uses())
const lately = computed(() => {
  const saved = (data.value?.latest ?? []).map((m) => ({ key: `s${m.id}`, at: m.at, memory: m.id, title: m.title, project: m.project, team: !!m.team, agent: '', used: false }))
  const shared = new Set(saved.filter((m) => m.team).map((m) => m.memory))
  const used = (uses.data.value ?? []).filter((u) => u.agent).map((u) => ({ key: `u${u.memory}${u.agent}${u.at}`, at: u.at, memory: u.memory, title: u.title, project: u.project, team: shared.has(u.memory), agent: u.agent, used: true }))
  return [...saved, ...used].sort((a, b) => b.at - a.at).slice(0, 8)
})
const stateWord: Record<AgentState, Key> = { missing: 'off', off: 'off', waiting: 'waiting', on: 'on', error: 'error' }
</script>

<template>
  <button class="seek" type="button" @click="finding = true">
    <span class="q">{{ t('seek') }}</span><span class="kk" aria-hidden="true"><kbd>{{ command }}</kbd><kbd>K</kbd></span><PixelArt />
  </button>
  <p class="sub">{{ t('tagline') }}</p>
  <StateNote v-if="!data" class="gap" :error="error" :slow="slow" @retry="reload" />
  <template v-else>
    <div class="two">
      <section>
        <div class="hd mono"><h2>{{ t('latest') }}</h2><button type="button" @click="go('activity')">{{ t('toAll') }}</button></div>
        <template v-if="!data.latest.length">
          <p class="empty">{{ t('firstTime') }}</p>
          <button class="btn" type="button" @click="go('connections')">{{ t('goConnect') }}</button>
        </template>
        <button v-for="x in lately" :key="x.key" class="row dated did" type="button" @click="go('memories', { memory: x.memory })">
          <span class="mono">{{ clock(x.at) }}</span>
          <span class="what" :class="{ used: x.used }"><AgentIcon v-if="x.used" :id="x.agent" />{{ x.used ? t('homeUsed', { who: who(x.agent) }) : t('homeSaved') }}</span>
          <span class="t">{{ x.title }}</span>
          <span class="r mono"><i v-if="x.team" class="tm">{{ t('teamMark') }}</i>{{ x.project || t('global') }}</span>
        </button>
      </section>
      <section>
        <div class="hd mono"><h2>{{ t('keyWent') }}</h2><button type="button" @click="go('keys')">{{ t('toAll') }}</button></div>
        <p v-if="!data.keys.length" class="empty">{{ t('noKeys') }}</p>
        <button v-for="k in data.keys" :key="k.id" class="kt" type="button" @click="go('keys', { key: k.id })">
          <b>{{ k.name }}</b><KeyWay :k="k" />
        </button>
      </section>
    </div>
    <div class="foot">
      <div class="stats">
        <div v-for="[label, n, unit] in [['statTotal', data.total, 'unitItems'], ['statWeek', data.week, 'unitItems']] as [Key, number, Key][]" :key="label">
          <div class="mono">{{ t(label) }}</div><CountUp :n="n" /><small>{{ t(unit) }}</small>
        </div>
        <button type="button" :data-tip="t('statUsedTip')" @click="go('activity', { used: true })">
          <span class="mono">{{ t('statUsed') }}</span><CountUp :n="data.used" /><small>{{ t('unitTimes') }}</small>
        </button>
      </div>
      <div class="ais">
        <button v-for="a in data.agents" :key="a.id" type="button" :class="a.state" @click="go('connections')"><span class="face"><AgentIcon :id="a.id" /></span>{{ a.name }} <span>{{ t(stateWord[a.state]) }}</span></button>
      </div>
    </div>
  </template>
</template>
