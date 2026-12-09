import { best, why } from './demoFind'
import type { Api, Choice, Shelf, Team, TeamDoc, TeamKey, TeamNote } from './types'

// The invented team.

const query = new URLSearchParams(location.search)
const zh = navigator.language.startsWith('zh')
const pick = (english: string, chinese: string) => (zh ? chinese : english)
const now = Date.now()
const day = 24 * 3_600_000
const wang = pick('Wendy', '小王')
const li = pick('Leo', '小李')

let teams: Team[] = query.has('team')
  ? [{
      id: 't1', url: 'http://192.168.1.10:8787', me: 'm1', admin: true, trouble: query.get('team') === 'down' ? 'teamOffline' : query.get('team') === 'locked' ? 'teamPassword' : '',
      members: [
        { id: 'm1', name: pick('Chen', '小陈'), git: 'chen-dev', admin: true, online: true, seen: now },
        { id: 'm2', name: wang, git: 'wangxx99', admin: false, online: true, seen: now },
        { id: 'm3', name: li, git: 'leo-li', admin: false, online: false, seen: now - day },
      ],
      repos: [{ project: 'web-shop', id: 'r1', name: 'acme/web-shop' }, { project: 'billing', id: 'r2', name: 'acme/billing' }],
      orgs: ['acme'],
    }]
  : []

const doc = (id: string, title: string, body: string, project: string, map = false, stale: TeamDoc['stale'] = ''): TeamDoc => ({ id, title, body, project, map, who: map ? wang : li, at: now - 2 * day, rev: 1, stale, commit: stale && '3f9a1c2' })
let docs: TeamDoc[] = [
  doc('d1', pick('The orders API', '订单接口说明'), pick('Every amount is in **cents**.\n\n## Asking for one\n\n```\nGET /v1/orders/42\n```\n\n- `total` is what they paid\n- `refund` is what they got back', '所有金额都是**分**。\n\n## 怎么查一单\n\n```\nGET /v1/orders/42\n```\n\n- `total` 是实付\n- `refund` 是退款'), 'web-shop'),
  doc('d2', pick('How to release', '上线步骤'), pick('1. Run the checks\n2. Tag it\n3. Watch the logs for ten minutes', '1. 跑检查\n2. 打标签\n3. 盯十分钟日志'), 'web-shop'),
  doc('p1', pick('Login', '登录'), pick('## Where\n\n- `src/auth/login.ts`: `login()`', '## 在哪\n\n- `src/auth/login.ts` 的 `login()`'), 'web-shop', true, 'stale'),
  doc('p2', pick('Payments', '支付'), pick('## Where\n\n- `src/pay/pay.ts`: `pay()`', '## 在哪\n\n- `src/pay/pay.ts` 的 `pay()`'), 'web-shop', true),
]
const note = (id: string, title: string, body: string, project: string, who: string, stale: TeamNote['stale'] = '', wrote = ''): TeamNote => ({
  id, ref: 'm41', title, summary: '', body, project, projectId: project, kind: 'project', state: 'live', pinned: false, at: now - day, quote: '', agent: 'claude', rev: '1', readOnly: false, home: '', who, mine: false, stale, commit: stale && '3f9a1c2', wrote,
})
const notes: TeamNote[] = [
  note('n1', pick('Use pnpm, not npm', '用 pnpm，不用 npm'), pick("The lockfile is pnpm's.", '锁文件是 pnpm 的。'), 'web-shop', wang),
  note('n2', pick('Login goes through Keycloak now', '登录改成 Keycloak 了'), pick('The old table of accounts is gone.\n\n## Where\n\n- `src/auth/login.ts`: `login()`\n\n## How we know\n\nRan `pnpm test auth`.', '登录走 Keycloak，原来那套账号表不用了。\n\n## 在哪\n\n- `src/auth/login.ts` 的 `login()`\n- 旧的 `src/auth/local.ts` 别再改\n\n## 怎么验证的\n\n跑 `pnpm test auth`，全过。'), 'web-shop', li, 'absent'),
  note('n3', pick('The orders API returns cents', '订单接口返回的是分'), pick('Divide by 100.', '先除以 100。'), 'web-shop', wang, '', query.has('clash') ? pick('It returns euros now', '现在返回的是元了') : ''),
  note('n4', pick('Invoices come from a queue', '发票是队列里生成的'), '', 'billing', li),
  note('n5', pick('Run the checks before you commit', '提交前先跑一遍检查'), '', '', wang),
  { ...note('n6', pick('Staging resets every night', '测试环境每晚重置'), '', 'web-shop', pick('Chen', '小陈')), mine: true },
]
// The member who goes by a name, and what's waiting to be sent.
const idOf = (who: string) => teams[0]?.members.find((m) => m.name === who)?.id ?? ''
const pending = new Set(['n6'])
const param = (name: string, plain = '') => ({ name, secret: !plain, plain, shared: [] as string[], canRevert: false })
const keys: (TeamKey & { project: string })[] = [
  { project: 'web-shop', id: 'k1', name: pick('Text messages', '短信接口'), kind: 'api', who: wang, at: now - 3 * day, locked: false, print: '', envs: [{ name: 'dev', params: [param('SMS_URL', 'https://sms.example.com'), param('SMS_KEY')] }, { name: 'prod', params: [param('SMS_URL', 'https://sms.example.com'), param('SMS_KEY')] }], uses: [
    { at: now - day * 0.1, who: wang, agent: 'claude', what: 'used', env: 'dev', note: pick('Sent a test', '发条测试短信') }, { at: now - day, who: li, agent: 'you', what: 'seen', env: 'prod', note: '' }, { at: now - 3 * day, who: wang, agent: 'you', what: 'shared', env: 'dev', note: '' }] },
  { project: 'web-shop', id: 'k2', name: pick('Test server', '测试服务器'), kind: 'ssh', who: li, at: now - 5 * day, locked: false, print: '', envs: [{ name: 'test', params: [param('SSH_HOST', '192.0.2.10'), param('SSH_PORT', '2222'), param('SSH_USER', 'deploy'), param('SSH_JUMP', 'jump.example.com'), param('SSH_PASSWORD')] }], uses: [] },
  { project: 'billing', id: 'k3', name: pick('Payments', '支付'), kind: 'api', who: li, at: now - 5 * day, locked: true, print: 'K7QX-2M4P', envs: [{ name: 'prod', params: [] }], uses: [] },
]
let waiting = [{ member: 'm3', name: li, print: 'R3TY-88AB' }]
const choices: Choice[] = [
  { project: 'web-shop', name: 'web-shop', repo: 'acme/web-shop', known: true, why: '' },
  { project: 'billing', name: 'billing', repo: 'acme/billing', known: true, why: '' },
  { project: 'blog', name: 'blog', repo: 'chen/blog', known: false, why: '' },
  { project: 'notes', name: 'notes', repo: '', known: false, why: 'noRemote' },
]

let found: ((f: { items: Choice[]; ended: boolean }) => void)[] = []
let finding: number[] = []
const copy = <T>(x: T): T => structuredClone(x)
const wait = () => new Promise((r) => setTimeout(r, 2))
function need<T>(x: T | undefined): T {
  if (x === undefined) throw new Error('gone')
  return x
}

export const demoTeam = {
  teams: async () => copy(teams),
  lookAtTeam: async (line, password) => {
    await wait()
    if (!/^(https?:\/\/)?[\w.-]+(:\d+)?\/?$/.test(line.trim())) throw new Error('address')
    if (line.includes('nobody')) throw new Error('teamOffline')
    return copy({ password: line.includes('secret') && !password, name: 'chen-dev', choices: choices.map((c) => ({ ...c, known: c.known && !line.includes('first') })) })
  },
  joinTeam: async (url, _password, name, nick, projects, orgs) => {
    const mine = choices.filter((c) => projects.includes(c.project))
    teams = [{ id: 't1', url, me: 'm1', admin: true, trouble: '', members: [{ id: 'm1', name: nick || name, git: name, admin: true, online: true, seen: now }], repos: mine.map((c, i) => ({ project: c.project, id: `r${i}`, name: c.repo })), orgs }]
    return 't1'
  },
  leaveTeam: async (id) => void (teams = teams.filter((x) => x.id !== id)),
  unlockTeam: async () => {},
  bindProject: async (_team, project, on) => {
    const c = need(choices.find((x) => x.project === project))
    const x = need(teams[0])
    x.repos = x.repos.filter((r) => r.project !== project)
    if (on) x.repos.push({ project, id: project, name: c.repo })
  },
  bindOrg: async (_team, name, on) => {
    const x = need(teams[0])
    x.orgs = x.orgs.filter((o) => o !== name)
    if (on) x.orgs.push(name)
  },
  nameMember: async (_team, member, nick) => {
    const x = need(teams[0]?.members.find((m) => m.id === member))
    x.name = nick || x.git
  },
  removeMember: async (_team, member) => {
    const x = need(teams[0])
    x.members = x.members.filter((m) => m.id !== member)
  },
  handOver: async (_team, member) => {
    const x = need(teams[0])
    x.members.forEach((m) => (m.admin = m.id === member))
    x.admin = false
  },
  shareMemory: async () => {},
  teamChoices: async () => copy(choices),
  scanFolder: async () => {
    finding = [1, 2, 3].map((n) => window.setTimeout(() => {
      const c = { project: `found${n}`, name: `found${n}`, repo: `chen/found${n}`, known: false, why: '' }
      choices.push(c)
      found.forEach((fn) => fn({ items: [c], ended: n === 3 }))
    }, n * 300))
    return true
  },
  stopFolder: async () => {
    finding.forEach(clearTimeout)
    found.forEach((fn) => fn({ items: [], ended: true }))
  },
  onRepos: (fn) => {
    found.push(fn)
    return () => (found = found.filter((x) => x !== fn))
  },
  shelves: async () => {
    const of = (project: string): Shelf => ({
      project, name: project, team: 't1',
      docs: docs.filter((d) => d.project === project && !d.map).map((d) => ({ id: d.id, title: d.title, kind: '', stale: '', by: idOf(d.who) })),
      maps: docs.filter((d) => d.project === project && d.map).map((d) => ({ id: d.id, title: d.title, kind: '', stale: d.stale, by: idOf(d.who) })),
      memories: notes.filter((n) => n.projectId === project && n.state === 'live').map((n) => ({ id: n.id, title: n.title, kind: '', stale: n.stale, by: idOf(n.who), pending: pending.has(n.id) })),
      keys: project ? keys.filter((k) => k.project === project).map((k) => ({ id: k.id, title: k.name, kind: k.kind, stale: '', by: idOf(k.who) })) : [],
      waiting: project === 'web-shop' ? waiting : [],
    })
    const all = teams.flatMap((x) => x.repos.map((r) => of(r.project)))
    return copy(all.length ? [...all, of('')] : [])
  },
  findInTeam: async (q) => {
    const all = [
      ...docs.map((d) => ({ sort: 'doc' as const, project: d.project, id: d.id, kind: '', title: d.title, body: d.body })),
      ...notes.filter((n) => n.state === 'live').map((n) => ({ sort: 'note' as const, project: n.projectId, id: n.id, kind: '', title: n.title, body: n.body })),
      ...keys.map((k) => ({ sort: 'key' as const, project: k.project, id: k.id, kind: k.kind, title: k.name, body: '' })),
    ]
    return best(all.flatMap(({ body, ...x }) => [why(q, x.title, body)].flatMap((y) => (y ? [{ ...x, ...y }] : []))))
  },
  teamDoc: async (id) => copy(need(docs.find((d) => d.id === id))),
  saveDoc: async (id, project, rev, title, body) => {
    let d = docs.find((x) => x.id === id)
    if (d && d.rev !== rev) throw new Error('changed')
    if (!d) docs = [...docs, (d = doc(`d${docs.length + 10}`, title, body, project))]
    Object.assign(d, { title, body, rev: d.rev + 1 })
    return copy(d)
  },
  removeDoc: async (id) => void (docs = docs.filter((d) => d.id !== id)),
  teamNote: async (id) => copy(need(notes.find((n) => n.id === id && n.state === 'live'))),
  settle: async (id, mine) => {
    const n = need(notes.find((x) => x.id === id))
    if (mine) n.title = n.wrote
    n.wrote = ''
  },
  teamKey: async (_project, id) => copy(need(keys.find((k) => k.id === id))),
  saveTeamKey: async (project, name, kind, env, params) => {
    const made = params.map((p) => ({ ...param(p.name, p.secret ? '' : p.value) }))
    const k = keys.find((x) => x.project === project && x.name === name)
    if (k) k.envs = [...k.envs.filter((e) => e.name !== env), { name: env, params: made }]
    else keys.push({ project, id: `k${keys.length + 10}`, name, kind, who: pick('Chen', '小陈'), at: now, locked: false, print: '', envs: [{ name: env, params: made }], uses: [] })
  },
  giveKey: async () => {},
  peekTeamKey: async (_project, id, env) => {
    need(keys.find((k) => k.id === id)).uses.unshift({ at: Date.now(), who: pick('Chen', '小陈'), agent: 'you', what: 'seen', env, note: '' })
    return 'EXAMPLE-value-1234'
  },
  replaceTeamKey: async (_project, id, env) => void need(keys.find((k) => k.id === id)).uses.unshift({ at: Date.now(), who: pick('Chen', '小陈'), agent: 'you', what: 'replaced', env, note: '' }),
  removeTeamKey: async (_project, id) => void keys.splice(keys.findIndex((k) => k.id === id), 1),
  allowMember: async (_project, member) => void (waiting = waiting.filter((x) => x.member !== member)),
  reach: async () => 'yes' as const,
  // Go does this properly.
  readPaste: async (words) => {
    const m = /ssh\s+(?:-p\s+(\d+)\s+)?(\w+)@(\S+)/.exec(words)
    if (m) return { ok: true, kind: 'ssh', name: m[3]!, params: [{ name: 'SSH_HOST', secret: false, value: m[3]! }, { name: 'SSH_PORT', secret: false, value: m[1] ?? '22' }, { name: 'SSH_USER', secret: false, value: m[2]! }] }
    const u = /(https?:\/\/\S+)\s+(\S{8,})/.exec(words)
    if (u) return { ok: true, kind: 'api', name: new URL(u[1]!).hostname, params: [{ name: 'API_URL', secret: false, value: u[1]! }, { name: 'API_KEY', secret: true, value: u[2]! }] }
    return { ok: false, kind: '', name: '', params: [] }
  },
  // what the rest of the window does with a shared memory
  editNote: async (id: string, title: string, body: string) => {
    const n = notes.find((x) => x.id === id)
    if (n) Object.assign(n, { title, body })
    return n && copy(n)
  },
  dropNote: (id: string) => {
    const n = notes.find((x) => x.id === id)
    if (n) n.state = 'archived'
    return !!n
  },
} satisfies Partial<Api> & Record<string, unknown>
