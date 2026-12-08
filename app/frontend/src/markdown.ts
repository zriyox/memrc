// Just enough Markdown to make memories and documents readable. It never turns
// into HTML source, so nothing in a memory can be anything but text.

export type Inline = { kind: 'text' | 'bold' | 'code'; text: string }
export type Block =
  | { kind: 'text' | 'quote'; parts: Inline[] }
  | { kind: 'heading'; level: number; parts: Inline[] }
  | { kind: 'item'; mark: string; depth: number; parts: Inline[] }
  | { kind: 'code'; text: string }
  | { kind: 'table'; head: Inline[][]; rows: Inline[][][] }
  | { kind: 'rule' }

const pieces = /(`[^`\n]+`|\*\*[^*\n]+\*\*|\[\[[^\]\n]+\]\]|\[[^\]\n]+\]\([^)\n]+\))/
// People who write tables break lines in them the only way a table lets them.
const lineBreak = /<br\s*\/?>/gi

export function inline(text: string): Inline[] {
  return text
    .split(pieces)
    .filter(Boolean)
    .map((s) => {
      if (/^`.+`$/.test(s)) return { kind: 'code', text: s.slice(1, -1) }
      if (/^\*\*.+\*\*$/.test(s)) return { kind: 'bold', text: s.slice(2, -2).replace(lineBreak, '\n') }
      if (/^\[\[.+\]\]$/.test(s)) return { kind: 'text', text: s.slice(2, -2) }
      const link = /^\[(.+)\]\(.+\)$/.exec(s)
      return { kind: 'text', text: (link ? link[1]! : s).replace(lineBreak, '\n') }
    })
}

const row = /^\s*\|.*\|\s*$/
const underHead = /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$/

// cells splits a table's line where its bars are, but not the ones inside code
// or after a backslash.
export function cells(line: string): string[] {
  const out: string[] = []
  let now = ''
  let code = false
  const s = line.trim().replace(/^\|/, '').replace(/\|$/, '')
  for (let i = 0; i < s.length; i++) {
    const c = s[i]!
    if (c === '\\' && s[i + 1] === '|') {
      now += '|'
      i++
    } else if (c === '|' && !code) {
      out.push(now.trim())
      now = ''
    } else {
      if (c === '`') code = !code
      now += c
    }
  }
  return [...out, now.trim()]
}

export function markdown(source: string): Block[] {
  const out: Block[] = []
  let lines: string[] = []
  const flush = () => {
    if (lines.length) out.push({ kind: 'text', parts: inline(lines.join('\n')) })
    lines = []
  }
  let code: string[] | null = null
  const all = source.replace(/\r\n/g, '\n').split('\n')
  for (let n = 0; n < all.length; n++) {
    const line = all[n]!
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
    if (row.test(line) && underHead.test(all[n + 1] ?? '') && (all[n + 1] ?? '').includes('-')) {
      flush()
      const table: Block = { kind: 'table', head: cells(line).map(inline), rows: [] }
      for (n += 2; n < all.length && row.test(all[n]!); n++) table.rows.push(cells(all[n]!).map(inline))
      n--
      out.push(table)
      continue
    }
    const heading = /^(#{1,6})\s+(.+)/.exec(line)
    const item = /^(\s*)([-*+]|\d+[.)])\s+(.+)/.exec(line)
    const quote = /^>\s?(.*)/.exec(line)
    const rule = /^\s*(-{3,}|\*{3,}|_{3,})\s*$/.test(line)
    const last = out.at(-1)
    if (heading || item || quote || rule || !line.trim()) flush()
    if (heading) out.push({ kind: 'heading', level: heading[1]!.length, parts: inline(heading[2]!) })
    else if (rule) out.push({ kind: 'rule' })
    else if (item) out.push({ kind: 'item', mark: /\d/.test(item[2]!) ? item[2]! : '•', depth: Math.min(3, Math.floor(item[1]!.length / 2)), parts: inline(item[3]!) })
    else if (quote) out.push({ kind: 'quote', parts: inline(quote[1]!) })
    else if (line.trim() && !lines.length && last?.kind === 'item' && /^\s/.test(line)) last.parts.push({ kind: 'text', text: '\n' }, ...inline(line.trim()))
    else if (line.trim()) lines.push(line)
  }
  if (code) out.push({ kind: 'code', text: code.join('\n') }) // never closed
  flush()
  return out
}
