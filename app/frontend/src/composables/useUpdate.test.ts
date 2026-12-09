import { expect, test, vi } from 'vitest'

// GitHub is the outside world here: what it says is made up, the rest is real.
const said = { current: '0.2.3', latest: '', notes: '', auto: true, can: true }
vi.mock('../api', () => ({ api: { checkUpdate: async () => ({ ...said }) } }))
const { look, showUpdate } = await import('./useUpdate')

test('a new version pops up by itself, once', async () => {
  await look(false)
  expect(showUpdate.value).toBe(false)

  said.latest = '0.2.4'
  await look(false)
  expect(showUpdate.value).toBe(true)

  showUpdate.value = false // closed: the hourly look leaves it be
  await look(false)
  expect(showUpdate.value).toBe(false)

  await look(true) // asked for it: it's shown again
  expect(showUpdate.value).toBe(true)

  showUpdate.value = false
  said.latest = '0.2.5' // a newer one still: offered again
  await look(false)
  expect(showUpdate.value).toBe(true)
})
