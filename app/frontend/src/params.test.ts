import { expect, test } from 'vitest'
import { readParams } from './params'

test('reads a block of settings', () => {
  expect(readParams('# server\nSSH_HOST=192.0.2.1\nexport SSH_USER="deploy"\n\nSSH_PASSWORD: a=b c')).toEqual([
    { name: 'SSH_HOST', value: '192.0.2.1', secret: false },
    { name: 'SSH_USER', value: 'deploy', secret: false },
    { name: 'SSH_PASSWORD', value: 'a=b c', secret: true },
  ])
})

test('leaves everything else alone', () => {
  for (const s of ['just-a-key', 'NAME=one line', 'two\nlines of text', 'A=1\nnot a setting']) expect(readParams(s)).toBeNull()
})
