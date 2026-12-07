import { onUnmounted, shallowRef } from 'vue'
import { api } from '../api'
import type { ScanProgress } from '../api/types'
import { codeOf, explain, t } from './useText'
import { attempt, say } from './useUi'

// useScan looks for keys in old conversations. ended gets to hear how it went.
export function useScan(ended: (outcome: string) => void) {
  const scan = shallowRef<ScanProgress | null>(null)
  let stopping = false

  function outcome(p: ScanProgress): string {
    if (p.error) return explain(p.error)
    if (stopping) return t('scanStopped')
    return (p.found ? t('scanFound', { n: p.found }) : t('scanNothing')) + (p.named ? t('scanNamed', { n: p.named }) : '') + (p.broken ? t('scanBroken', { n: p.broken }) : '')
  }

  onUnmounted(
    api.onScan((p) => {
      scan.value = p.ended ? null : p
      if (!p.ended) return
      ended(outcome(p))
      stopping = false
    }),
  )

  async function start(): Promise<void> {
    await attempt(() => api.scanChats(t('unnamedKey')))
  }

  async function stop(): Promise<void> {
    stopping = true
    await api.stopScan().catch((e) => say(explain(codeOf(e))))
  }

  return { scan, start, stop }
}
