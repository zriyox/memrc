import { Call, Events } from '@wailsio/runtime'
import type { Api } from './types'

// Go's methods are called by name, so there's no generated code to keep in step.
const go =
  (method: string) =>
  async (...args: unknown[]): Promise<any> =>
    await Call.ByName(`main.API.${method}`, ...args)

const on =
  (name: string) =>
  <T>(fn: (data: T) => void): (() => void) =>
    Events.On(name, (e: { data: unknown }) => fn((Array.isArray(e.data) ? e.data[0] : e.data) as T))

export const real: Api = {
  version: go('Version'),
  home: go('Home'),
  memories: go('Memories'),
  projects: go('Projects'),
  memory: go('Memory'),
  saveMemory: go('SaveMemory'),
  archiveMemory: go('ArchiveMemory'),
  setScope: go('SetScope'),
  pin: go('Pin'),
  events: go('Events'),
  uses: go('Uses'),
  undo: go('Undo'),
  keys: go('Keys'),
  key: go('Key'),
  addKey: go('AddKey'),
  addParams: go('AddParams'),
  planReplace: go('PlanReplace'),
  replaceKey: go('ReplaceKey'),
  revertKey: go('RevertKey'),
  renameKey: go('RenameKey'),
  copyKey: go('CopyKey'),
  revealKey: go('RevealKey'),
  deleteKey: go('DeleteKey'),
  scanChats: go('ScanChats'),
  stopScan: go('StopScan'),
  onScan: on('scan'),
  exportRecovery: go('ExportRecovery'),
  agents: go('Agents'),
  planAgent: go('PlanAgent'),
  applyAgent: go('ApplyAgent'),
  checkAgent: go('CheckAgent'),
  settings: go('Settings'),
  saveSetting: go('SaveSetting'),
  openGitHub: go('OpenGitHub'),
  addClaudeFolder: go('AddClaudeFolder'),
  openReleases: go('OpenReleases'),
  checkUpdate: go('CheckUpdate'),
  installUpdate: go('InstallUpdate'),
  onUpdate: on('update'),
}
