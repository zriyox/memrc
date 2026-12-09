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
  team?: boolean // colleagues have it too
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
  team?: boolean
}

export interface KeyRow {
  id: string
  name: string
  agents: string[]
  lastAt: number
  note: string
  words: string
  kind: 'api' | 'ssh' | 'db'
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
  team?: boolean // colleagues have that memory too
}

export interface Member {
  id: string
  name: string
  git: string
  admin: boolean
  online: boolean
  seen: number
}

export interface TeamRepo {
  project: string
  id: string
  name: string
}

export interface Team {
  id: string
  url: string
  me: string
  admin: boolean
  trouble: string
  members: Member[]
  repos: TeamRepo[]
  orgs: string[]
}

export interface Choice {
  project: string
  name: string
  repo: string
  known: boolean
  why: string
}

export interface TeamLook {
  password: boolean
  name: string
  choices: Choice[]
}

export interface Leaf {
  id: string
  title: string
  kind: string
  stale: '' | 'stale' | 'absent'
  by?: string // who wrote it: a member's ID
  pending?: boolean // shared here, not on the team's server yet
}

export interface Asking {
  member: string
  name: string
  print: string
}

export interface Shelf {
  project: string
  name: string
  team: string
  docs: Leaf[]
  maps: Leaf[]
  memories: Leaf[]
  keys: Leaf[]
  waiting: Asking[]
}

export interface TeamDoc {
  id: string
  title: string
  body: string
  project: string
  map: boolean
  who: string
  at: number
  rev: number
  stale: '' | 'stale' | 'absent'
  commit: string
  branch?: string
}

export interface TeamNote extends MemoryFull {
  who: string
  mine: boolean
  stale: '' | 'stale' | 'absent'
  commit: string
  branch?: string
  wrote: string
}

export interface TeamUse {
  at: number
  who: string
  agent: string
  what: 'used' | 'seen' | 'replaced' | 'shared'
  env: string
  note: string
}

export interface TeamKey {
  id: string
  name: string
  kind: string
  who: string
  at: number
  locked: boolean
  print: string
  envs: { name: string; params: KeyParam[] }[]
  uses: TeamUse[]
}

export interface Pasted {
  ok: boolean
  kind: string
  name: string
  params: NewParam[]
}

export interface Piece {
  text: string
  hit?: boolean
}

// Why something was found.
export interface Why {
  name: Piece[]
  snippet: Piece[]
  in: '' | 'body' | 'summary' | 'quote'
  all: boolean
  words: string[]
}

export interface FoundRow extends MemoryRow, Why {}

export interface TeamHit extends Why {
  sort: 'doc' | 'note' | 'key'
  project: string
  id: string
  kind: string
  title: string
}

export interface Api {
  find(q: string): Promise<{ items: FoundRow[]; total: number }>
  findInTeam(q: string): Promise<TeamHit[]>
  version(): Promise<string>
  home(): Promise<Home>
  memories(q: string, scope: string, cursor: string, personal: boolean): Promise<Page<MemoryRow>>
  projects(personal: boolean): Promise<ProjectRow[]>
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
  onChanged(fn: () => void): () => void
  teams(): Promise<Team[]>
  lookAtTeam(line: string, password: string): Promise<TeamLook>
  joinTeam(line: string, password: string, name: string, note: string, projects: string[], orgs: string[]): Promise<string>
  leaveTeam(id: string): Promise<void>
  unlockTeam(id: string, password: string): Promise<void>
  bindProject(team: string, project: string, on: boolean): Promise<void>
  bindOrg(team: string, name: string, on: boolean): Promise<void>
  nameMember(team: string, member: string, note: string): Promise<void>
  removeMember(team: string, member: string): Promise<void>
  handOver(team: string, member: string): Promise<void>
  shareMemory(id: string, on: boolean): Promise<void>
  teamChoices(team: string): Promise<Choice[]>
  scanFolder(title: string): Promise<boolean>
  stopFolder(): Promise<void>
  onRepos(fn: (found: { items: Choice[]; ended: boolean }) => void): () => void
  shelves(): Promise<Shelf[]>
  teamDoc(id: string): Promise<TeamDoc>
  saveDoc(id: string, project: string, rev: number, title: string, body: string): Promise<TeamDoc>
  removeDoc(id: string): Promise<void>
  teamNote(id: string): Promise<TeamNote>
  settle(id: string, mine: boolean): Promise<void>
  teamKey(project: string, id: string): Promise<TeamKey>
  saveTeamKey(project: string, name: string, kind: string, env: string, params: NewParam[]): Promise<void>
  giveKey(id: string, project: string, name: string, env: string): Promise<void>
  peekTeamKey(project: string, id: string, env: string, param: string): Promise<string>
  replaceTeamKey(project: string, id: string, env: string, param: string, value: string): Promise<void>
  removeTeamKey(project: string, id: string): Promise<void>
  allowMember(project: string, member: string): Promise<void>
  readPaste(words: string): Promise<Pasted>
  reach(project: string, id: string, env: string): Promise<'yes' | 'no' | 'jump'>
}
