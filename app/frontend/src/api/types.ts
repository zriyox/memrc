// What Go hands over. ../../../views.go has the other half.

export interface Page<T> {
  items: T[]
  next: string
}

export interface MemoryRow {
  id: string
  ref: string
  title: string
  project: string
  projectId: string
  kind: string
  state: string
  pinned: boolean
  at: number
}

export interface MemoryFull extends MemoryRow {
  summary: string
  body: string
  quote: string
  agent: string
  rev: string
  readOnly: boolean
  home: string
}

export interface ProjectRow {
  id: string
  name: string
  count: number
}

export interface EventRow {
  id: number
  at: number
  kind: string
  memory: string
  title: string
  project: string
  actor: string
  note: string
  undo: 'yes' | 'later' | 'done' | 'no'
}

export interface KeyRow {
  id: string
  name: string
  agents: string[]
  lastAt: number
  note: string
  words: string
}

export interface KeyParam {
  name: string
  secret: boolean
  plain: string
  shared: string[]
  canRevert: boolean
}

export interface KeyUse {
  at: number
  agent: string
  note: string
  project: string
  params: string[]
  times: number
  old: boolean
  replaced: boolean
}

export interface KeyFull extends KeyRow {
  params: KeyParam[]
  uses: KeyUse[]
}

export interface NewParam {
  name: string
  secret: boolean
  value: string
}

export type AgentState = 'missing' | 'off' | 'waiting' | 'on' | 'error'

export interface AgentRow {
  id: string
  name: string
  state: AgentState
}

export interface PlanChange {
  file: string
  kind: string
  key: string
  after: string
}

export interface CheckResult {
  what: 'config' | 'trust' | 'hook' | 'store'
  outcome: 'ok' | 'bad' | 'skip'
  n?: number
}

export interface Home {
  latest: MemoryRow[]
  keys: KeyFull[]
  agents: AgentRow[]
  total: number
  week: number
  used: number
}

export interface Report {
  changed: number
  skipped: string[]
}

export interface ScanProgress {
  done: number
  all: number
  ended: boolean
  found: number
  named: number
  broken: number
  error: string
}

export interface Update {
  current: string
  latest: string
  notes: string
  auto: boolean
  can: boolean
}

export interface UseRow {
  memory: string
  title: string
  agent: string
  project: string
  times: number
  at: number
}

export interface Api {
  version(): Promise<string>
  home(): Promise<Home>
  memories(q: string, scope: string, cursor: string): Promise<Page<MemoryRow>>
  projects(): Promise<ProjectRow[]>
  memory(id: string): Promise<MemoryFull>
  saveMemory(id: string, rev: string, title: string, body: string): Promise<MemoryFull>
  archiveMemory(id: string): Promise<void>
  setScope(id: string, scope: string): Promise<void>
  pin(id: string, on: boolean): Promise<void>
  events(cursor: string): Promise<Page<EventRow>>
  uses(): Promise<UseRow[]>
  undo(id: number): Promise<void>
  keys(): Promise<KeyRow[]>
  key(id: string): Promise<KeyFull>
  addKey(name: string, params: NewParam[], note: string): Promise<string>
  addParams(id: string, params: NewParam[], note: string): Promise<void>
  planReplace(id: string, param: string): Promise<{ files: { path: string; line: number }[]; shared: string[] }>
  replaceKey(id: string, param: string, value: string, files: string[], together: boolean): Promise<Report>
  revertKey(id: string, param: string): Promise<Report>
  renameKey(id: string, name: string): Promise<void>
  copyKey(id: string, param: string): Promise<void>
  revealKey(id: string, param: string): Promise<string>
  deleteKey(id: string): Promise<void>
  scanChats(unnamed: string): Promise<void>
  stopScan(): Promise<void>
  onScan(fn: (p: ScanProgress) => void): () => void
  exportRecovery(title: string, name: string): Promise<boolean>
  agents(): Promise<AgentRow[]>
  planAgent(id: string, on: boolean): Promise<{ token: string; items: PlanChange[] }>
  applyAgent(token: string, id: string, on: boolean): Promise<number>
  checkAgent(id: string): Promise<CheckResult[]>
  settings(): Promise<{ lang: string; theme: string; recovery: string; welcome: string }>
  saveSetting(key: string, value: string): Promise<void>
  openGitHub(): Promise<void>
  addClaudeFolder(title: string): Promise<boolean>
  openReleases(): Promise<void>
  checkUpdate(now: boolean): Promise<Update>
  installUpdate(): Promise<void>
  onUpdate(fn: (p: { done: number; all: number }) => void): () => void
}
