import { reactive, ref, shallowRef } from 'vue'
import { codeOf, explain } from './useText'

export const pages = ['home', 'memories', 'team', 'keys', 'activity', 'connections'] as const
export type PageName = (typeof pages)[number]

// where the user is, and what's picked there.
export const nav = reactive<{ page: PageName; memory: string; words: string[]; key: string; used: boolean }>({ page: 'home', memory: '', words: [], key: '', used: false })

export async function go(page: PageName, pick: { memory?: string; words?: string[]; key?: string; used?: boolean } = {}): Promise<void> {
  Object.assign(nav, { page, memory: '', words: [], key: '', used: false }, pick)
}

export const finding = ref(false)

// toast is the short message at the bottom.
export const toast = ref('')
let timer = 0
export function say(message: string): void {
  toast.value = message
  clearTimeout(timer)
  timer = window.setTimeout(() => (toast.value = ''), 2600)
}

// attempt runs something and says what went wrong, if anything did.
export async function attempt<T>(fn: () => Promise<T>): Promise<T | undefined> {
  try {
    return await fn()
  } catch (e) {
    say(explain(codeOf(e)))
    return undefined
  }
}

// A question for the user, with a promise for the answer.
interface Question {
  title: string
  lines: string[]
  steps?: { what: string; where: string }[]
  text?: string
  yes: string
  danger?: boolean
  answer: (ok: boolean) => void
}
export const question = shallowRef<Question | null>(null)

export function ask(q: Omit<Question, 'answer'>): Promise<boolean> {
  return new Promise((resolve) => {
    question.value = {
      ...q,
      answer: (ok) => {
        question.value = null
        resolve(ok)
      },
    }
  })
}
