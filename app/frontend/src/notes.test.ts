import { expect, test } from 'vitest'
import { notesIn } from './notes'

const both = '- Faster search\n- Less memory\n\n### 中文\n\n- 搜索更快\n- 更省内存\n'

test('shows the notes in the language of the window', () => {
  expect(notesIn(both, 'en')).toBe('- Faster search\n- Less memory')
  expect(notesIn(both, 'zh')).toBe('- 搜索更快\n- 更省内存')
})

test('does not mind how GitHub ends its lines', () => {
  expect(notesIn(both.replace(/\n/g, '\r\n'), 'zh')).toBe('- 搜索更快\r\n- 更省内存')
})

test('shows everything if there is only one language', () => {
  expect(notesIn('- 支持中文', 'zh')).toBe('- 支持中文')
  expect(notesIn('- Faster search', 'zh')).toBe('- Faster search')
})
