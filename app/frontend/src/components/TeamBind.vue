<script setup lang="ts">
import { reactive, ref, shallowRef } from 'vue'
import { api } from '../api'
import type { Member, Shelf, Team } from '../api/types'
import { when } from '../composables/useTeam'
import { explain, t } from '../composables/useText'
import { ask, attempt, say } from '../composables/useUi'
import AddRepo from './AddRepo.vue'
import AppDialog from './AppDialog.vue'
import FaceName from './FaceName.vue'
import JoinTeam from './JoinTeam.vue'
import SecretInput from './SecretInput.vue'
import ToggleSwitch from './ToggleSwitch.vue'

defineProps<{ teams: Team[]; shelves: Shelf[] }>()
const emit = defineEmits<{ changed: []; left: [] }>()
const adding = shallowRef<Team | null>(null)
const naming = shallowRef<{ team: Team; who: Member } | null>(null)
const unlocking = shallowRef<Team | null>(null)
const joining = ref(false)
// Each box has its own words: a password must never show up in another one.
const orgs = reactive<Record<string, string>>({})
const nick = ref('')
const password = ref('')

async function act(fn: () => Promise<void>, done = t('saved')): Promise<void> {
  const ok = await attempt(async () => {
    await fn()
    return true
  })
  if (!ok) return
  say(done)
  emit('changed')
}

async function leave(x: Team): Promise<void> {
  if (!(await ask({ title: t('leaveTitle'), text: t('leaveText'), lines: [], yes: t('leave') }))) return
  await act(() => api.leaveTeam(x.id), t('leftTeam'))
  emit('left')
}

async function remove(x: Team, m: Member): Promise<void> {
  if (!(await ask({ title: t('removeMember', { name: m.name }), text: t('removeMemberText'), lines: [], yes: t('removeYes'), danger: true }))) return
  await act(() => api.removeMember(x.id, m.id), t('memberRemoved'))
}

async function handOver(x: Team, m: Member): Promise<void> {
  if (await ask({ title: t('handOver', { name: m.name }), text: t('handOverText'), lines: [], yes: t('handOverYes') })) await act(() => api.handOver(x.id, m.id))
}

async function unbind(x: Team, project: string, name: string): Promise<void> {
  if (await ask({ title: t('unbindTitle', { name }), text: t('unbindText'), lines: [], yes: t('unbindYes') })) await act(() => api.bindProject(x.id, project, false), t('unbound'))
}

async function rename(): Promise<void> {
  const x = naming.value!
  naming.value = null
  await act(() => api.nameMember(x.team.id, x.who.id, nick.value.trim()))
}

async function unlock(): Promise<void> {
  const x = unlocking.value!
  const typed = password.value
  shut()
  await act(() => api.unlockTeam(x.id, typed))
}

// shut closes the password window, and forgets what was typed into it.
function shut(): void {
  unlocking.value = null
  password.value = ''
}

async function addOrg(x: Team): Promise<void> {
  const name = (orgs[x.id] ?? '').trim().toLowerCase()
  orgs[x.id] = ''
  if (name) await act(() => api.bindOrg(x.id, name, true))
}
</script>

<template>
  <h2>{{ t('teamSettings') }}</h2>
  <div v-for="x in teams" :key="x.id" class="bind">
    <h3>{{ t('server') }}</h3>
    <div class="line">
      <span class="grow mono">{{ x.url }}<small :class="{ bad: x.trouble }">{{ x.trouble ? explain(x.trouble) : t('connected') }}</small></span>
      <button v-if="x.trouble === 'teamPassword'" class="btn" type="button" @click="((password = ''), (unlocking = x))">{{ t('typePassword') }}</button>
      <button class="btn" type="button" @click="leave(x)">{{ t('leave') }}</button>
    </div>
    <template v-for="s in shelves.filter((y) => y.team === x.id)" :key="s.project">
      <div v-for="w in s.waiting" :key="w.member" class="line ask">
        <FaceName :name="w.name" /><span class="grow">{{ t('wantsKeys', { name: w.name, project: s.name }) }}<small>{{ t('wantsKeysText', { print: w.print }) }}</small></span>
        <button class="btn main" type="button" @click="act(() => api.allowMember(s.project, w.member), t('allowed', { name: w.name }))">{{ t('allow') }}</button>
      </div>
    </template>
    <h3>{{ t('sharedRepos') }}</h3>
    <div class="line top"><span class="grow dim">{{ t('sharedReposText') }}</span><button class="btn" type="button" @click="adding = x">{{ t('plusRepo') }}</button></div>
    <div v-for="o in x.orgs" :key="o" class="line">
      <span class="grow">{{ o }}<small>{{ t('wholeOrgText') }}</small></span>
      <ToggleSwitch on :label="o" text="" @flip="act(() => api.bindOrg(x.id, o, false))" />
    </div>
    <div v-for="r in x.repos" :key="r.id" class="line">
      <span class="grow">{{ r.name }}<small v-if="!r.project">{{ t('notHere') }}</small></span>
      <ToggleSwitch v-if="r.project" on :label="r.name" text="" @flip="unbind(x, r.project, r.name)" />
    </div>
    <form v-if="x.admin" class="line" @submit.prevent="addOrg(x)">
      <input v-model="orgs[x.id]" class="grow" spellcheck="false" autocapitalize="off" :placeholder="t('wholeOrg')" :aria-label="t('wholeOrg')" />
      <button class="btn" type="submit" :disabled="!orgs[x.id]?.trim()">{{ t('bindOrg') }}</button>
    </form>
    <h3>{{ t('colleagues') }}</h3>
    <p class="dim">{{ t('colleaguesText') }}</p>
    <div v-for="m in x.members" :key="m.id" class="line">
      <FaceName :name="m.name" /><span class="grow">{{ m.name }}<small>{{ t('inGit', { name: m.git }) }}{{ m.admin ? ` · ${t('isAdmin')}` : '' }}</small></span>
      <span class="dim small">{{ m.id === x.me ? t('you') : m.online ? t('isOnline') : when(m.seen) }}</span>
      <button class="btn" type="button" @click="((nick = m.name), (naming = { team: x, who: m }))">{{ t('nick') }}</button>
      <template v-if="x.admin && m.id !== x.me">
        <button class="btn" type="button" @click="handOver(x, m)">{{ t('makeAdmin') }}</button>
        <button class="btn" type="button" @click="remove(x, m)">{{ t('removeYes') }}</button>
      </template>
    </div>
  </div>
  <button class="text" type="button" @click="joining = true">{{ t('anotherTeam') }}</button>
  <AddRepo v-if="adding" :team="adding" @close="adding = null" @saved="((adding = null), say(t('saved')), emit('changed'))" />
  <AppDialog v-if="naming" :title="t('nick')" @close="naming = null">
    <form class="fields" @submit.prevent="rename"><label>{{ t('inGit', { name: naming.who.git }) }}<input v-model="nick" autofocus maxlength="60" /></label><div class="acts end"><button class="btn main" type="submit">{{ t('save') }}</button></div></form>
  </AppDialog>
  <AppDialog v-if="unlocking" :title="t('teamPassword')" @close="shut">
    <form class="fields" @submit.prevent="unlock"><label>{{ t('newPassword') }}<SecretInput v-model="password" first /></label><div class="acts end"><button class="btn main" type="submit">{{ t('joinConnect') }}</button></div></form>
  </AppDialog>
  <AppDialog v-if="joining" class="joining" :title="t('anotherTeam')" wide @close="joining = false"><JoinTeam @joined="((joining = false), emit('changed'))" /></AppDialog>
</template>
