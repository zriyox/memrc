import { expect, test } from 'vitest'
import { inline, markdown } from './markdown'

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
    const all = markdown(s).map((b) => (b.kind === 'code' ? b.text : b.parts.map((p) => p.text).join(''))).join('')
    expect(all).toBe(s.replace('```\n', ''))
  }
})
