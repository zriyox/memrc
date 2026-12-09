import { best, why } from './demoFind'
import { demoTeam } from './demoTeam'
import type { AgentRow, Api, EventRow, KeyFull, MemoryFull, ScanProgress } from './types'

// Invented data, for working on the window without Go, and for screenshots.

const now = Date.now()
const hour = 3_600_000
const day = 24 * hour

const zh = navigator.language.startsWith('zh')
const pick = (english: string, chinese: string) => (zh ? chinese : english)

const titles: [string, string, string, string, number][] = [
  [pick('Orders API returns cents, not dollars', '订单接口返回的是分，不是元'), pick('Divide by 100 before showing a price.', '显示价格之前要先除以 100。'), 'web-shop', 'project', 0.1],
  [pick('Use pnpm, not npm', '用 pnpm，不用 npm'), pick("The lockfile is pnpm's. npm install breaks CI.", '锁文件是 pnpm 的，用 npm 会把自动检查弄坏。'), 'web-shop', 'feedback', 0.2],
  [pick('Staging database is read-only on weekends', '测试库周末只能读'), pick('Migrations run Monday morning.', '周一早上才能改表。'), 'web-shop', 'project', 1],
  [pick('Reply in short sentences', '回复要短'), pick('Conclusion first.', '先说结论。'), '', 'feedback', 1.2],
  [pick('Run go vet before every commit', '提交前先跑 go vet'), pick('CI fails on warnings.', '有警告就过不了。'), 'billing', 'feedback', 2],
  [pick('Invoice PDFs are built by a queue worker', '发票是队列里生成的'), pick('Restart it after changing the template.', '改完模板要重启它。'), 'billing', 'project', 3],
  [pick('Never force-push to main', '别强推 main'), pick("Broke two people's branches in October.", '十月份弄坏过两个人的分支。'), 'billing', 'feedback', 6],
  [pick('Feature flags live in flags.yaml', '功能开关在 flags.yaml'), pick('Not in the database any more.', '不在数据库里了。'), 'web-shop', 'project', 8],
  [pick('Works in UTC+8', '在东八区'), pick('Schedule reminders accordingly.', '约时间按这个来。'), '', 'user', 12],
  [pick('Image uploads go to the EU bucket', '图片传到欧洲的 bucket'), pick('Legal asked for it.', '法务要求的。'), 'web-shop', 'project', 20],
]

let memories: MemoryFull[] = titles.map(([title, body, project, kind, days], i) => ({
  id: `m-${i}`, ref: `m${i + 1}`, title, summary: '', body, project, projectId: project, kind, state: 'live', pinned: i === 3, team: new URLSearchParams(location.search).has('team') && i % 3 === 0,
  at: now - days * day, quote: i === 1 ? pick('always pnpm please', '以后都用 pnpm 啊') : '', agent: i % 2 ? 'codex' : 'claude', rev: '1', readOnly: false, home: 'web-shop',
}))

const added: MemoryFull[] = []
const query = new URLSearchParams(location.search)
if (query.has('many')) {
  for (let i = 0; i < 5000; i++) added.push({ ...memories[i % 10]!, id: `x-${i}`, ref: `m${i + 11}`, title: `${memories[i % 10]!.title} ${i}`, at: now - 30 * day - i * hour })
  memories = [...memories, ...added]
}

let events: EventRow[] = memories.slice(0, 10).map((m, i) => ({
  id: 100 - i, at: m.at, kind: i === 4 ? 'update' : 'add', memory: m.id, title: m.title, project: m.project, actor: m.agent, note: '', undo: i === 5 ? 'later' : 'yes',
}))
events.push({ id: 50, at: now - 40 * day, kind: 'import', memory: '', title: '', project: '', actor: 'claude', note: '12', undo: 'yes' })
events.splice(1, 0, { id: 99.5, at: now - 0.15 * day, kind: 'key_replace', memory: '', title: '', project: '', actor: 'you', note: pick('Voice API', '配音接口'), undo: 'no' })

const use = (agent: string, note: string, days: number, project: string, params: string, times = 1) => ({ at: now - days * day, agent, note, project, params: params.split(' '), times, old: false, replaced: false })
const param = (name: string, plain = '') => ({ name, secret: !plain, plain, shared: [] as string[], canRevert: false })

const some: Omit<KeyFull, 'note' | 'words' | 'kind'>[] = [
  { id: 'k1', name: pick('Voice API', '配音接口'), agents: ['codex', 'claude'], lastAt: now - day, params: [param('VOICE_URL', 'https://api.example.com'), param('VOICE_API_KEY')], uses: [use('codex', pick('Ran a voice test', '试了一段配音'), 1, 'web-shop', 'VOICE_API_KEY'), use('claude', pick('Set up the voice API', '接好配音接口'), 4, 'web-shop', 'VOICE_URL VOICE_API_KEY')] },
  { id: 'k2', name: pick('Test server', '测试服务器'), agents: ['claude'], lastAt: now - 3 * day, params: [param('SSH_HOST', '192.0.2.10'), param('SSH_USER', 'deploy'), param('SSH_PASSWORD')], uses: [use('claude', pick('Read the logs', '看日志'), 3, 'billing', 'SSH_HOST SSH_USER SSH_PASSWORD', 3), ...Array.from({ length: 9 }, (_, i) => use(i % 2 ? 'codex' : 'claude', pick(`Deploy ${9 - i}`, `第 ${9 - i} 次发布`), 4 + i, i % 2 ? 'web-shop' : 'billing', 'SSH_HOST SSH_USER SSH_PASSWORD'))] },
  { id: 'k3', name: 'GitHub', agents: [], lastAt: 0, params: [param('GITHUB_TOKEN')], uses: [] },
  ...Array.from({ length: Number(query.get('keys')) || 0 }, (_, i) => ({ id: `x${i}`, name: pick(`Unnamed key ${i + 1}`, `没起名的密钥 ${i + 1}`), agents: [i % 2 ? 'codex' : 'claude'], lastAt: now - (5 + i) * day, params: [param('value')], uses: [use(i % 2 ? 'codex' : 'claude', pick(`here is the key for service ${i + 1}: ***`, `第 ${i + 1} 个服务的 key 给你 ***`), 5 + i, '', '')] })),
]
let keys: KeyFull[] = some.map((k) => ({ ...k, kind: k.params.some((p) => p.name.startsWith('SSH_')) ? 'ssh' : 'api', note: k.uses[0]?.note ?? '', words: [...k.params.map((p) => `${p.name} ${p.plain}`), ...k.uses.map((u) => u.project)].join(' ') }))

let agents: AgentRow[] = [
  { id: 'claude', name: 'Claude Code', state: 'off' },
  { id: 'codex', name: 'Codex', state: 'off' },
  { id: 'gemini', name: 'Gemini', state: 'off' },
]

let version = 1
let scanning: ((p: ScanProgress) => void)[] = []
let updating: ((p: { done: number; all: number }) => void)[] = []
const copy = <T>(v: T): T => JSON.parse(JSON.stringify(v)) as T
const fail = (code: string): never => {
  throw new Error(code)
}
const find = <T extends { id: string }>(all: T[], id: string): T => all.find((x) => x.id === id) ?? fail('gone')
const log = (kind: string, note: string) => events.unshift({ id: now + version, at: Date.now(), kind, memory: '', title: '', project: '', actor: 'you', note, undo: 'no' })
const live = () => memories.filter((m) => m.state !== 'archived')

const { editNote, dropNote, ...team } = demoTeam

export const demo: Api = {
  ...team,
  version: async () => String(version),
  home: async () => copy({ latest: live().slice(0, 7), keys: keys.slice(0, 3), agents, total: live().length, week: 8, used: 23 }),
  memories: async (q, scope, cursor, personal) => {
    const words = q.toLowerCase().split(/\s+/).filter(Boolean)
    const all = live().filter((m) => !(personal && m.team) && (!scope || (scope === 'global' ? !m.projectId : m.projectId === scope)) && words.every((w) => `${m.title} ${m.body}`.toLowerCase().includes(w)))
    const from = Number(cursor) || 0
    return copy({ items: all.slice(from, from + 100), next: from + 100 < all.length ? String(from + 100) : '' })
  },
  find: async (q) => {
    const items = best(live().flatMap((m) => [why(q, m.title, m.body)].flatMap((x) => (x ? [{ ...m, ...x }] : []))))
    return copy({ items: items.slice(0, 100), total: items.length })
  },
  projects: async (personal) => ['web-shop', 'billing', ...(query.has('long') ? Array.from({ length: 30 }, (_, i) => `a-project-with-quite-a-long-name-${i}`) : [])].map((id) => ({ id, name: id, count: live().filter((m) => m.projectId === id && !(personal && m.team)).length })),
  memory: async (id) => copy(find(memories, id)),
  saveMemory: async (id, rev, title, body) => {
    const shared = await editNote(id, title, body)
    if (shared) return shared
    const m = find(memories, id)
    if (m.rev !== rev) fail('changed')
    Object.assign(m, { title, body, rev: String(++version) })
    return copy(m)
  },
  archiveMemory: async (id) => {
    if (dropNote(id)) return
    find(memories, id).state = 'archived'
    version++
  },
  setScope: async (id, scope) => {
    const m = find(memories, id)
    m.projectId = m.project = scope === 'global' ? '' : scope
    version++
  },
  pin: async (id, on) => {
    find(memories, id).pinned = on
    version++
  },
  uses: async () => live().slice(0, 4).map((m, i) => ({ team: m.team, memory: m.id, title: m.title, agent: ['claude', 'codex', 'gemini', ''][i]!, project: m.project, times: i === 1 ? 3 : 1, at: now - i * day * 0.4 })),
  events: async () => copy({ items: events, next: '' }),
  undo: async (id) => {
    const e = events.find((x) => x.id === id) ?? fail('gone')
    if (e.undo === 'later') fail('later')
    e.undo = e.undo === 'done' ? 'yes' : 'done'
    if (e.memory) find(memories, e.memory).state = e.undo === 'done' ? 'archived' : 'live'
    version++
  },
  keys: async () => copy(keys),
  key: async (id) => copy(find(keys, id)),
  addKey: async (name, params) => {
    if (keys.some((k) => k.name === name)) fail('taken')
    const id = `k${++version}`
    keys.unshift({ id, name, agents: [], lastAt: 0, note: '', words: '', kind: params.some((p) => p.name.startsWith('SSH_')) ? 'ssh' : 'api', uses: [], params: params.map((p) => param(p.name, p.secret ? '' : p.value)) })
    return id
  },
  addParams: async (id, params) => {
    const k = find(keys, id)
    if (params.some((p) => k.params.some((q) => q.name === p.name))) fail('taken')
    k.params.push(...params.map((p) => param(p.name, p.secret ? '' : p.value)))
    version++
  },
  planReplace: async () => ({ files: [{ path: '~/web-shop/.env', line: 3 }, { path: '~/.zshrc', line: 41 }], shared: [] }),
  replaceKey: async (id, name, _value, files) => {
    const k = find(keys, id)
    k.uses.forEach((u) => (u.old = !u.replaced))
    k.uses.unshift({ at: Date.now(), agent: 'memrc', note: String(files.length), project: '', params: [], times: 1, old: false, replaced: true })
    k.params.forEach((p) => p.name === name && (p.canRevert = true))
    k.agents = []
    log('key_replace', k.name)
    version++
    return { changed: files.length, skipped: [] }
  },
  revertKey: async (id, name) => {
    find(keys, id).params.forEach((p) => p.name === name && (p.canRevert = false))
    version++
    return { changed: 2, skipped: [] }
  },
  renameKey: async (id, name) => {
    if (keys.some((k) => k.name === name && k.id !== id)) fail('taken')
    find(keys, id).name = name
    version++
  },
  copyKey: async () => {},
  revealKey: async () => 'not-a-real-key-4a7f',
  deleteKey: async (id) => {
    keys = keys.filter((k) => k.id !== id)
    version++
  },
  scanChats: async () => {
    let done = 0
    const tick = () => {
      done += 25
      const ended = done >= 200
      scanning.forEach((fn) => fn({ done, all: 200, ended, found: 0, named: 0, broken: 0, error: '' }))
      if (!ended) setTimeout(tick, 120)
    }
    tick()
  },
  stopScan: async () => scanning.forEach((fn) => fn({ done: 0, all: 0, ended: true, found: 0, named: 0, broken: 0, error: '' })),
  onScan: (fn) => {
    scanning.push(fn)
    return () => (scanning = scanning.filter((x) => x !== fn))
  },
  exportRecovery: async () => true,
  agents: async () => copy(agents),
  planAgent: async (id, on) => ({
    token: `${id}:${on}`,
    items: id === 'gemini'
      ? [{ file: '~/.gemini/config/hooks.json', kind: 'hooks', key: 'memrc', after: '' }, { file: '~/.gemini/config/skills/memrc/SKILL.md', kind: 'file', key: 'skill', after: '' }, { file: '~/.gemini/GEMINI.md', kind: 'note', key: 'note', after: '' }]
      : id === 'codex'
      ? [{ file: '~/.codex/config.toml', kind: 'toml', key: 'features.memories', after: on ? 'false' : 'true' }, { file: '~/.codex/hooks.json', kind: 'hook', key: 'SessionStart', after: '' }, { file: '~/.codex/hooks.json', kind: 'hook', key: 'UserPromptSubmit', after: '' }, { file: '~/.codex/skills/memrc/SKILL.md', kind: 'file', key: 'skill', after: '' }, { file: '~/.codex/AGENTS.md', kind: 'note', key: 'note', after: '' }]
      : [{ file: '~/.claude/settings.json', kind: 'json', key: 'autoMemoryEnabled', after: on ? 'false' : '' }, { file: '~/.claude/settings.json', kind: 'hook', key: 'SessionStart', after: '' }, { file: '~/.claude/settings.json', kind: 'hook', key: 'UserPromptSubmit', after: '' }, { file: '~/.claude/skills/memrc/SKILL.md', kind: 'file', key: 'skill', after: '' }, { file: '~/.claude/CLAUDE.md', kind: 'note', key: 'note', after: '' }],
  }),
  applyAgent: async (_token, id, on) => {
    agents = agents.map((a) => (a.id === id ? { ...a, state: !on ? 'off' : id === 'codex' ? 'waiting' : 'on' } : a))
    version++
    return id === 'codex' && on ? 20 : 0
  },
  checkAgent: async (id) => {
    const a = find(agents, id)
    if (a.state === 'off') return [{ what: 'config', outcome: 'skip' }, { what: 'store', outcome: 'ok', n: live().length }]
    if (a.state === 'waiting') a.state = 'on'
    version++
    return [{ what: 'config', outcome: 'ok' }, ...(id === 'codex' ? [{ what: 'trust' as const, outcome: 'ok' as const }] : []), { what: 'hook', outcome: 'ok' }, { what: 'store', outcome: 'ok', n: live().length }]
  },
  settings: async () => ({ lang: '', theme: '', recovery: '', welcome: query.get('welcome') ?? 'done' }),
  saveSetting: async () => {},
  addClaudeFolder: async () => true,
  openReleases: async () => void window.open('https://github.com/zriyox/memrc/releases'),
  checkUpdate: async () => ({ current: '0.1.0', latest: query.get('update') ?? '', notes: '- Faster search\n\n### 中文\n\n- 搜索更快', auto: true, can: !query.has('byhand') }),
  installUpdate: async () => {
    for (let done = 1; done <= 10; done++) {
      await new Promise((r) => setTimeout(r, 80))
      updating.forEach((fn) => fn({ done, all: 10 }))
    }
  },
  onChanged: () => () => {},
  onUpdate: (fn) => {
    updating.push(fn)
    return () => (updating = updating.filter((x) => x !== fn))
  },
  openGitHub: async () => void window.open('https://github.com/zriyox/memrc'),
}

// Tests break things on purpose: ?fail=busy makes every call fail that way.
const broken = query.get('fail')
if (broken) {
  for (const name of Object.keys(demo) as (keyof Api)[]) {
    if (!name.startsWith('on') && name !== 'settings') (demo as unknown as Record<string, () => Promise<never>>)[name] = async () => fail(broken)
  }
}
