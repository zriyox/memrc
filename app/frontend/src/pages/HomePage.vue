<script setup lang="ts">
import { command } from '../system'
import { api } from '../api'
import AgentIcon from '../components/AgentIcon.vue'
import CountUp from '../components/CountUp.vue'
import KeyWay from '../components/KeyWay.vue'
import PixelArt from '../components/PixelArt.vue'
import StateNote from '../components/StateNote.vue'
import { useLoad } from '../composables/useLoad'
import { clock, t, type Key } from '../composables/useText'
import { finding, go } from '../composables/useUi'
import type { AgentState } from '../api/types'

const { data, error, slow, reload } = useLoad(() => api.home())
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
        <div class="hd mono"><h2>{{ t('latest') }}</h2><button type="button" @click="go('memories')">{{ t('toAll') }}</button></div>
        <template v-if="!data.latest.length">
          <p class="empty">{{ t('firstTime') }}</p>
          <button class="btn" type="button" @click="go('connections')">{{ t('goConnect') }}</button>
        </template>
        <button v-for="m in data.latest" :key="m.id" class="row dated" type="button" @click="go('memories', { memory: m.id })">
          <span class="mono">{{ clock(m.at) }}</span><span class="t">{{ m.title }}</span><span class="r mono"><i v-if="m.team" class="tm">{{ t('teamMark') }}</i>{{ m.project || t('global') }}</span>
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
