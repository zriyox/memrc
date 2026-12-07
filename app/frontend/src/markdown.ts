// Just enough Markdown to make memories readable. It never turns into HTML
// source, so nothing in a memory can be anything but text.

export type Inline = { kind: 'text' | 'bold' | 'code'; text: string }
export type Block =
  | { kind: 'text' | 'heading' | 'quote'; parts: Inline[] }
  | { kind: 'item'; mark: string; depth: number; parts: Inline[] }
  | { kind: 'code'; text: string }

const pieces = /(`[^`\n]+`|\*\*[^*\n]+\*\*|\[\[[^\]\n]+\]\]|\[[^\]\n]+\]\([^)\n]+\))/

export function inline(text: string): Inline[] {
  return text
    .split(pieces)
    .filter(Boolean)
    .map((s) => {
      if (/^`.+`$/.test(s)) return { kind: 'code', text: s.slice(1, -1) }
      if (/^\*\*.+\*\*$/.test(s)) return { kind: 'bold', text: s.slice(2, -2) }
      if (/^\[\[.+\]\]$/.test(s)) return { kind: 'text', text: s.slice(2, -2) }
      const link = /^\[(.+)\]\(.+\)$/.exec(s)
      return { kind: 'text', text: link ? link[1]! : s }
    })
}

export function markdown(source: string): Block[] {
  const out: Block[] = []
  let lines: string[] = []
  const flush = () => {
    if (lines.length) out.push({ kind: 'text', parts: inline(lines.join('\n')) })
    lines = []
  }
  let code: string[] | null = null
  for (const line of source.replace(/\r\n/g, '\n').split('\n')) {
    if (/^\s*```/.test(line)) {
      if (code) out.push({ kind: 'code', text: code.join('\n') })
      else flush()
      code = code ? null : []
      continue
    }
    if (code) {
      code.push(line)
      continue
    }
    const heading = /^#{1,6}\s+(.+)/.exec(line)
    const item = /^(\s*)([-*+]|\d+[.)])\s+(.+)/.exec(line)
    const quote = /^>\s?(.*)/.exec(line)
    const last = out.at(-1)
    if (heading || item || quote || !line.trim()) flush()
    if (heading) out.push({ kind: 'heading', parts: inline(heading[1]!) })
    else if (item) out.push({ kind: 'item', mark: /\d/.test(item[2]!) ? item[2]! : '•', depth: Math.min(3, Math.floor(item[1]!.length / 2)), parts: inline(item[3]!) })
    else if (quote) out.push({ kind: 'quote', parts: inline(quote[1]!) })
    else if (line.trim() && !lines.length && last?.kind === 'item' && /^\s/.test(line)) last.parts.push({ kind: 'text', text: '\n' }, ...inline(line.trim()))
    else if (line.trim()) lines.push(line)
  }
  if (code) out.push({ kind: 'code', text: code.join('\n') }) // never closed
  flush()
  return out
}
