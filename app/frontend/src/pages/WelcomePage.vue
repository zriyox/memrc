<script setup lang="ts">
import { command } from '../system'
import { ref } from 'vue'
import { api } from '../api'
import AgentIcon from '../components/AgentIcon.vue'
import AgentList from '../components/AgentList.vue'
import PixelArt from '../components/PixelArt.vue'
import { useLoad } from '../composables/useLoad'
import { still } from '../composables/useMotion'
import { useScan } from '../composables/useScan'
import { t, type Key } from '../composables/useText'

const props = defineProps<{ start: number }>()
const emit = defineEmits<{ done: []; step: [at: number] }>()

const steps: Key[] = ['stepStart', 'stepLook', 'stepConnect', 'stepKeys', 'stepDone']
const last = steps.length - 1
const at = ref(Math.min(Math.max(props.start, 0), last))
const scanned = ref('')
const way = ref(1) // 1 going on, -1 going back

const home = useLoad(() => api.home())
const { scan, start, stop } = useScan((outcome) => (scanned.value = outcome))

// Someone who quits halfway carries on from there.
function go(step: number): void {
  way.value = step > at.value ? 1 : -1
  at.value = step
  emit('step', step)
  void api.saveSetting('welcome', String(step)).catch(() => {})
  void home.reload()
}

async function finish(): Promise<void> {
  await api.saveSetting('welcome', 'done').catch(() => {})
  emit('done')
}

const agents = () => home.data.value?.agents ?? []
const nobody = () => agents().length > 0 && agents().every((a) => a.state === 'missing')
</script>

<template>
  <main class="welcome">
    <ol class="steps">
      <li v-for="(s, i) in steps" :key="s" :class="{ past: i < at }" :aria-current="i === at ? 'step' : undefined"><i aria-hidden="true" />{{ t(s) }}</li>
    </ol>
    <div class="stage" :style="{ '--way': way }" aria-live="polite">
      <!-- Nothing moves in a window nobody can see, and waiting for it would get stuck. -->
      <Transition name="scene" mode="out-in" :css="!still()">
      <div :key="at" class="scene">
      <template v-if="at === 0">
        <PixelArt build />
        <h1>{{ t('hello') }}</h1>
        <p class="sub">{{ t('tagline') }}</p>
      </template>
      <template v-else-if="at === 1">
        <h1>{{ t('lookTitle') }}</h1>
        <p class="sub">{{ t('lookText') }}</p>
        <ul v-if="home.data.value" class="checks">
          <li v-for="a in agents()" :key="a.id" :class="a.state === 'missing' ? 'skip' : 'ok'"><AgentIcon :id="a.id" />{{ a.name }} <span class="dim">{{ a.state === 'missing' ? t('stateMissing') : t('found') }}</span></li>
          <li :class="home.data.value.total ? 'ok' : 'skip'">{{ home.data.value.total ? t('lookTotal', { n: home.data.value.total }) : t('lookNone') }}</li>
        </ul>
        <p v-if="nobody()" class="dim">{{ t('lookNobody') }}</p>
      </template>
      <template v-else-if="at === 2">
        <h1>{{ t('connectTitle') }}</h1>
        <p class="sub">{{ t('connectText') }}</p>
        <AgentList />
      </template>
      <template v-else-if="at === 3">
        <PixelArt art="key" build />
        <div class="veil mono" aria-hidden="true"><span>my-voice-api-key</span><span>••••••••••••••••</span></div>
        <h1>{{ t('keysTitle') }}</h1>
        <p class="sub">{{ t('keysText2') }}</p>
        <div class="acts">
          <template v-if="scan">
            <span role="status">{{ t('scanning', { done: scan.done, all: scan.all }) }}</span>
            <button class="btn" type="button" @click="stop">{{ t('stop') }}</button>
          </template>
          <button v-else class="btn" type="button" @click="start">{{ t('scanChats') }}</button>
        </div>
        <p v-if="scanned && !scan" class="dim">{{ scanned }}</p>
      </template>
      <template v-else>
        <PixelArt class="walk" />
        <h1>{{ t('doneTitle') }}</h1>
        <ul class="checks">
          <li>{{ t('doneTip1') }}</li>
          <li>{{ t('doneTip2', { key: command }) }}</li>
          <li>{{ t('doneTip3') }}</li>
        </ul>
        <p v-if="agents().some((a) => a.state === 'waiting')" class="warn">{{ t('stateWaiting') }}</p>
      </template>
      </div>
      </Transition>
    </div>
    <div class="turn">
      <button v-if="at > 0" class="btn" type="button" @click="go(at - 1)">{{ t('back') }}</button>
      <button v-if="at < last" class="text" type="button" @click="finish">{{ t('skip') }}</button>
      <button class="btn main" type="button" @click="at === last ? finish() : go(at + 1)">{{ at === 0 ? t('begin') : at === last ? t('enter') : t('next') }}</button>
    </div>
  </main>
</template>
