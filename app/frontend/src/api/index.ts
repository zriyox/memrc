import type { Api } from './types'

const bridge = (window as { webkit?: { messageHandlers?: { external?: unknown } } }).webkit?.messageHandlers?.external

// Inside the app Go answers. In a plain browser the demo does.
export const inApp = import.meta.env.MODE !== 'demo' && (location.protocol === 'wails:' || !!bridge)

export const api: Api = inApp ? (await import('./real')).real : (await import('./demo')).demo
