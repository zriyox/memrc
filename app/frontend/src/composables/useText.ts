import { computed, ref } from 'vue'
import { en } from '../text/en'
import { zh } from '../text/zh'

export type Lang = 'zh' | 'en'
export type Key = keyof typeof zh

export const lang = ref<Lang>(navigator.language.toLowerCase().startsWith('zh') ? 'zh' : 'en')

const table = computed(() => (lang.value === 'zh' ? zh : en))

// t looks a text up and fills in its {placeholders}.
export function t(key: Key, values: Record<string, string | number> = {}): string {
  return table.value[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name] ?? ''))
}

const two = (n: number) => String(n).padStart(2, '0')

// day is a short date, and clock a time if it was today.
export function day(at: number): string {
  const d = new Date(at)
  return `${two(d.getMonth() + 1)}-${two(d.getDate())}`
}

export function clock(at: number): string {
  const d = new Date(at)
  return isToday(at) ? `${two(d.getHours())}:${two(d.getMinutes())}` : day(at)
}

export function isToday(at: number): boolean {
  return new Date(at).toDateString() === new Date().toDateString()
}

const agentNames: Record<string, string> = { claude: 'Claude', codex: 'Codex', gemini: 'Gemini' }

export function who(agent: string): string {
  return agent === 'you' || !agent ? t('you') : (agentNames[agent] ?? agent)
}

const codes: Record<string, Key> = {
  busy: 'errBusy', changed: 'errChanged', gone: 'errGone', newer: 'errNewer', readOnly: 'errReadOnly', claude: 'errClaude',
  later: 'errLater', duplicate: 'errDuplicate', pinFull: 'errPinFull', looksSecret: 'errLooksSecret', unreadable: 'errUnreadable',
  missing: 'errMissing', taken: 'errTaken', exposed: 'errExposed', noKey: 'errNoKey', loose: 'errLoose', tampered: 'errTampered', offline: 'errOffline', notClaude: 'errNotClaude', untrusted: 'errUntrusted',
}

// codeOf gets Go's error code out of whatever was thrown.
export function codeOf(e: unknown): string {
  return e instanceof Error ? e.message : String(e)
}

// explain puts an error into words.
export function explain(code: string): string {
  if (code.startsWith('broken:')) {
    const date = code.slice('broken:'.length)
    return date ? t('errBroken', { day: date }) : t('errBrokenNone')
  }
  return t(codes[code] ?? 'errOther')
}
