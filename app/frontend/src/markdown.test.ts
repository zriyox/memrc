import { expect, test } from 'vitest'
import { cells, inline, markdown } from './markdown'

const kinds = (s: string) => markdown(s).map((b) => b.kind).join(' ')

test('tells the parts of a memory apart', () => {
  expect(kinds('# Title\n\nwords\nmore words\n\n- one\n- two\n1. first\n> said\n```\n# not a title\n```')).toBe('heading text item item item quote code')
})

test('finds bold text, code and links', () => {
  expect(inline('use **pnpm**, see `a.md` and [[other]] or [docs](http://x)').map((p) => `${p.kind}:${p.text}`)).toEqual([
    'text:use ', 'bold:pnpm', 'text:, see ', 'code:a.md', 'text: and ', 'text:other', 'text: or ', 'text:docs',
  ])
})

test('loses nothing it does not understand', () => {
  for (const s of ['2 * 3 * 4', '**never closed', '`', '<b>hi</b>', '```\nno end', '[[', '*']) {
    const all = markdown(s).map((b) => (b.kind === 'code' ? b.text : 'parts' in b ? b.parts.map((p) => p.text).join('') : '')).join('')
    expect(all).toBe(s.replace('```\n', ''))
  }
})

test('reads a table, with what is in its cells', () => {
  const [before, table, after] = markdown('Repos:\n\n| Name | Branch |\n|---|:--:|\n| `a/b` | **main** |\n| c \\| d | x<br>y |\nand then')
  expect(before!.kind).toBe('text')
  if (table?.kind !== 'table') throw new Error(`not a table: ${table?.kind}`)
  const say = (cell: { kind: string; text: string }[]) => cell.map((p) => `${p.kind}:${p.text}`).join(' ')
  expect(table.head.map(say)).toEqual(['text:Name', 'text:Branch'])
  expect(table.rows.map((r) => r.map(say))).toEqual([['code:a/b', 'bold:main'], ['text:c | d', 'text:x\ny']])
  expect(after!.kind).toBe('text')
})

test('a bar in code is not the end of a cell', () => {
  expect(cells('| `a | b` | c |')).toEqual(['`a | b`', 'c'])
  expect(cells('|  |x|')).toEqual(['', 'x'])
})

test('lines with bars that are no table stay text', () => {
  expect(kinds('| just | a line |')).toBe('text')
  expect(kinds('a | b\n--- | ---')).toBe('text')
})

test('headings know how big they are, and a line is a line', () => {
  const all = markdown('# One\n### Three\n\n---\nwords')
  expect(all.map((b) => (b.kind === 'heading' ? `h${b.level}` : b.kind))).toEqual(['h1', 'h3', 'rule', 'text'])
})
