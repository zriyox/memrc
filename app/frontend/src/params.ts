import type { NewParam } from './api/types'

const line = /^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*[=:：]\s*(.+?)\s*$/
const secret = /pass|pwd|secret|token|key|credential|auth/i

// readParams understands a pasted block of settings, one NAME=value per line.
// Anything else isn't one, and gives null.
export function readParams(text: string): NewParam[] | null {
  const lines = text.split(/\r?\n/).filter((l) => l.trim() && !l.trim().startsWith('#'))
  if (lines.length < 2) return null
  const out: NewParam[] = []
  for (const l of lines) {
    const m = line.exec(l)
    if (!m) return null
    out.push({ name: m[1]!, value: m[2]!.replace(/^(["'])(.*)\1$/, '$2'), secret: secret.test(m[1]!) })
  }
  return out
}
