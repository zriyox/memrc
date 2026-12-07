import type { Api } from './types'

// Go answers, always. Made-up data is for working on the window in a browser,
// and has to be asked for when building: the app must never have it.
export const inApp = import.meta.env.MODE !== 'demo'

export const api: Api = import.meta.env.MODE === 'demo' ? (await import('./demo')).demo : (await import('./real')).real
