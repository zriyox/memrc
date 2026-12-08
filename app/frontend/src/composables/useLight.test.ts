import { expect, test } from 'vitest'
import { spots } from './useLight'

test('finds words where they start, and Chinese anywhere', () => {
  const at = (text: string, ...words: string[]) => spots(text, words).map(([a, b]) => text.slice(a, b))
  expect(at('Use pnpm, not PNPM-x', 'pnpm')).toEqual(['pnpm', 'PNPM'])
  expect(at('blog log', 'log')).toEqual(['log'])
  expect(spots('blog log', ['log'])).toEqual([[5, 8]])
  expect(at('跑测试和测试集', '测试')).toEqual(['测试', '测试'])
  expect(at('用pnpm装', 'pnpm')).toEqual(['pnpm'])
  expect(at('nothing', '')).toEqual([])
})
