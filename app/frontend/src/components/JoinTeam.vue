<script setup lang="ts">
import { computed, onUnmounted, ref, shallowRef, watch } from 'vue'
import { api } from '../api'
import type { Choice, TeamLook } from '../api/types'
import { still } from '../composables/useMotion'
import { face } from '../composables/useTeam'
import { codeOf, explain, t, type Key } from '../composables/useText'
import PixelArt from './PixelArt.vue'
import RepoRow from './RepoRow.vue'
import SecretInput from './SecretInput.vue'

const emit = defineEmits<{ joined: [] }>()

const steps: Key[] = ['joinAddress', 'joinRepos', 'joinName']
const at = ref(0)
const way = ref(1)
const busy = ref(false)
const error = ref('')

const line = ref('')
const password = ref('')
const look = shallowRef<TeamLook | null>(null)
const picked = ref<string[]>([])
const org = ref('')
const nick = ref('')

// A password is for one address. Another address starts from nothing, so that
// it's never sent somewhere it wasn't typed for.
watch(line, () => {
  password.value = ''
  look.value = null
})

const known = computed(() => look.value?.choices.filter((c) => c.known) ?? [])
const others = computed(() => look.value?.choices.filter((c) => !c.known) ?? [])
const name = computed(() => nick.value.trim() || look.value?.name || '')
const next = computed(() => (at.value === 0 ? t('joinConnect') : at.value === 1 ? (picked.value.length ? t('joinNextN', { n: picked.value.length }) : org.value.trim() ? t('next') : t('joinNone')) : t('joinGo')))

// Other repositories turn up one by one while a folder is searched.
const searching = ref(false)
onUnmounted(
  api.onRepos((f) => {
    if (f.ended) searching.value = false
    const have = look.value
    if (have) look.value = { ...have, choices: [...have.choices, ...f.items.filter((c) => !have.choices.some((x) => x.project === c.project))] }
  }),
)
onUnmounted(() => searching.value && void api.stopFolder())

async function folder(): Promise<void> {
  if (searching.value) return void api.stopFolder()
  searching.value = await api.scanFolder(t('pickFolder')).catch(() => false)
}

function go(step: number): void {
  way.value = step > at.value ? 1 : -1
  error.value = ''
  at.value = step
}

function flip(c: Choice): void {
  picked.value = picked.value.includes(c.project) ? picked.value.filter((p) => p !== c.project) : [...picked.value, c.project]
}

async function on(): Promise<void> {
  if (busy.value || (at.value === 0 && !line.value.trim())) return
  if (at.value === 1) return go(2)
  busy.value = true
  error.value = ''
  let before = Infinity
  try {
    if (at.value === 0) {
      const asked = look.value?.password
      const found = await api.lookAtTeam(line.value, password.value)
      look.value = found
      if (found.password) {
        if (asked) error.value = explain('teamPassword')
        return
      }
      picked.value = found.choices.filter((c) => c.known && !c.why).map((c) => c.project)
      go(1)
    } else {
      before = (await api.teams().catch(() => [])).length
      await api.joinTeam(line.value, password.value, look.value!.name || 'me', nick.value.trim(), picked.value, org.value.trim() ? [org.value.trim().toLowerCase()] : [])
      password.value = ''
      emit('joined')
    }
  } catch (e) {
    error.value = explain(codeOf(e))
    // Being in but not having shared everything is still being in. Having been
    // in another team all along isn't.
    if (at.value === 2 && (await api.teams().catch(() => [])).length > before) emit('joined')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <form class="join" @submit.prevent="on">
    <ol class="steps">
      <li v-for="(s, i) in steps" :key="s" :class="{ past: i < at }" :aria-current="i === at ? 'step' : undefined"><i aria-hidden="true" />{{ t(s) }}</li>
    </ol>
    <div class="stage" :style="{ '--way': way }" aria-live="polite">
      <Transition name="scene" mode="out-in" :css="!still()">
        <div :key="at" class="scene">
          <template v-if="at === 0">
            <PixelArt build />
            <h1>{{ t('joinTitle') }}</h1>
            <p class="sub" :class="{ bad: error }" :role="error ? 'alert' : undefined">{{ error || t('joinText') }}</p>
            <input v-model="line" class="big" autofocus spellcheck="false" autocapitalize="off" placeholder="http://192.168.1.10:8787" :aria-label="t('joinAddress')" @input="error = ''" />
            <label v-if="look?.password" class="pw">{{ t('teamPassword') }}<SecretInput v-model="password" first /></label>
          </template>
          <template v-else-if="at === 1">
            <h1>{{ t('reposTitle') }}</h1>
            <p class="sub">{{ t('reposText') }}</p>
            <div class="scroll">
              <h2 v-if="known.length">{{ t('reposKnown') }}</h2>
              <RepoRow v-for="c in known" :key="c.project" :c="c" :on="picked.includes(c.project)" @flip="flip(c)" />
              <h2 v-if="others.length">{{ t('reposOthers') }}</h2>
              <RepoRow v-for="c in others" :key="c.project" :c="c" :on="picked.includes(c.project)" @flip="flip(c)" />
              <button class="text more" type="button" @click="folder">{{ searching ? t('stop') : t('findRepos') }}</button>
              <label v-if="!known.length" class="pw">{{ t('wholeOrg') }}<input v-model="org" spellcheck="false" autocapitalize="off" placeholder="acme" /></label>
            </div>
          </template>
          <template v-else>
            <i class="who-face large" aria-hidden="true">{{ face(name) }}</i>
            <h1>{{ t('nameTitle') }}</h1>
            <p class="sub" :class="{ bad: error }" :role="error ? 'alert' : undefined">{{ error || t('nameText', { name: look?.name ?? '' }) }}</p>
            <input v-model="nick" class="big" autofocus maxlength="60" :placeholder="look?.name" :aria-label="t('nameTitle')" />
          </template>
        </div>
      </Transition>
    </div>
    <div class="turn">
      <button v-if="at > 0" class="btn" type="button" @click="go(at - 1)">{{ t('back') }}</button>
      <button class="btn main" type="submit" :disabled="busy || (at === 0 && !line.trim())">{{ busy ? t('loading') : next }}</button>
    </div>
  </form>
</template>
