import { t, time, isToday, day, type Key } from './useText'

const envNames: Record<string, Key> = { dev: 'envDev', test: 'envTest', prod: 'envProd' }

// envName is what people call an environment.
export const envName = (env: string) => (envNames[env] ? t(envNames[env]!) : env)
export const envs = ['dev', 'test', 'prod'] as const

// when is a time that's precise for today, and a day otherwise.
export const when = (at: number) => (isToday(at) ? time(at) : day(at))

// face is the letter in the circle next to a name.
// 小王 is 王 for short.
export function face(name: string): string {
  const letters = [...name.trim()]
  if (letters.length > 1 && /[小阿老]/.test(letters[0]!)) return letters[1]!
  return letters[0]?.toUpperCase() ?? '?'
}

// sshCommand puts together what to type to get onto a server.
export function sshCommand(params: { name: string; plain: string }[]): string {
  const of = (name: string) => params.find((p) => p.name === name)?.plain ?? ''
  if (!of('SSH_HOST')) return ''
  const parts = ['ssh']
  if (of('SSH_JUMP')) parts.push('-J', of('SSH_JUMP'))
  if (of('SSH_KEY_FILE')) parts.push('-i', of('SSH_KEY_FILE'))
  if (of('SSH_PORT') && of('SSH_PORT') !== '22') parts.push('-p', of('SSH_PORT'))
  parts.push(of('SSH_USER') ? `${of('SSH_USER')}@${of('SSH_HOST')}` : of('SSH_HOST'))
  return parts.join(' ')
}

export const paramNames: Record<string, Key> = {
  SSH_HOST: 'pHost', SSH_PORT: 'pPort', SSH_USER: 'pUser', SSH_PASSWORD: 'pPassword', SSH_JUMP: 'pJump', SSH_KEY_FILE: 'pKeyFile', SSH_PRIVATE_KEY: 'pPrivateKey',
  API_URL: 'pUrl', API_KEY: 'pKey', DB_TYPE: 'pType', DB_HOST: 'pUrl', DB_NAME: 'pDatabase', DB_USER: 'pUser', DB_PASSWORD: 'pPassword',
}
export const paramName = (name: string) => (paramNames[name] ? t(paramNames[name]!) : name)

export const copyText = async (text: string) => navigator.clipboard.writeText(text)
