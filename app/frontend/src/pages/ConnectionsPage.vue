<script setup lang="ts">
import { ref } from 'vue'
import AgentList from '../components/AgentList.vue'
import ToggleSwitch from '../components/ToggleSwitch.vue'
import { t } from '../composables/useText'
import { look, setAuto, update } from '../composables/useUpdate'

const looking = ref(false)

async function check(): Promise<void> {
  looking.value = true
  await look(true)
  looking.value = false
}
</script>

<template>
  <h1>{{ t('connections') }}</h1>
  <p class="sub">{{ t('connectionsText') }}</p>
  <AgentList />
  <section v-if="update" class="about" :aria-label="t('updates')">
    <div class="grow"><b>memrc {{ update.current }}</b><p>{{ t('updatesText') }}</p></div>
    <div class="right">
      <button class="btn" type="button" :disabled="looking" @click="check">{{ t('checkUpdate') }}</button>
      <ToggleSwitch :on="update.auto" :label="t('autoUpdate')" :text="t('autoUpdate')" @flip="setAuto(!update.auto)" />
    </div>
  </section>
</template>
