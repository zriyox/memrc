import type { Piece, Why } from './types'

// Go does this properly.
export function why(q: string, title: string, body: string): Why | null {
  const words = q.toLowerCase().split(/\s+/).filter(Boolean)
  const cut = (text: string): Piece[] => {
    const at = new RegExp(`(${words.map((x) => x.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|')})`, 'i')
    return text.split(at).filter(Boolean).map((x) => (words.includes(x.toLowerCase()) ? { text: x, hit: true } : { text: x }))
  }
  const has = (x: string) => `${title}\n${body}`.toLowerCase().includes(x)
  if (!words.some(has)) return null
  const inBody = words.some((x) => body.toLowerCase().includes(x))
  return { name: cut(title), snippet: inBody ? cut(body.replace(/[#`*-]/g, '').replace(/\s+/g, ' ').slice(0, 80)) : [], in: inBody ? 'body' : '', all: words.every(has), words: words.filter(has) }
}

export const best = <T extends Why>(all: T[]): T[] => [...all.filter((x) => x.all), ...all.filter((x) => !x.all)]
