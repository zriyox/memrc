import { ref, shallowRef } from 'vue'
import { api } from '../api'
import type { Update } from '../api/types'
import { codeOf, explain, t } from './useText'
import { say } from './useUi'

export const update = shallowRef<Update | null>(null)
export const showUpdate = ref(false)

// look checks for a new version. Failing is only worth mentioning to someone
// who asked.
export async function look(asked: boolean): Promise<void> {
  try {
    update.value = await api.checkUpdate(asked)
    if (!asked) return
    if (update.value.latest) showUpdate.value = true
    else say(t('upToDate'))
  } catch (e) {
    if (asked) say(explain(codeOf(e)))
  }
}

export async function setAuto(on: boolean): Promise<void> {
  await api.saveSetting('update', on ? 'on' : 'off').catch((e) => say(explain(codeOf(e))))
  if (update.value) update.value = { ...update.value, auto: on }
}
