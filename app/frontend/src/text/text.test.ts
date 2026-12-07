import { expect, test } from 'vitest'
import { en } from './en'
import { zh } from './zh'

const keys = Object.keys(zh) as (keyof typeof zh)[]
const slots = (s: string) => (s.match(/\{\w+\}/g) ?? []).sort().join()

test('both languages have the same placeholders', () => {
  expect(keys.filter((k) => slots(zh[k]) !== slots(en[k]))).toEqual([])
})

test('no Chinese in the English text', () => {
  expect(keys.filter((k) => k !== 'switchLang' && /[一-鿿]/.test(en[k]))).toEqual([])
})

test('no em dashes', () => {
  expect(keys.filter((k) => /—/.test(zh[k] + en[k]))).toEqual([])
})

test('only units may be empty', () => {
  expect(keys.filter((k) => !zh[k] || (!en[k] && !k.startsWith('unit')))).toEqual([])
})
