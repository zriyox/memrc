// Opens the app on Windows and uses it: node try-window.mjs memrc.exe memrc-cli.exe pictures
// The app has to be built with the e2e tag.
// Everything happens in a made-up home folder.
import { spawn, execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const [app, cli, pictures] = process.argv.slice(2)
const port = 9333
const home = mkdtempSync(join(tmpdir(), 'some one '))
const settings = join(home, '.claude', 'settings.json')
for (const dir of ['.claude/projects/x/memory', 'app/.git']) mkdirSync(join(home, dir), { recursive: true })
mkdirSync(pictures, { recursive: true })
writeFileSync(settings, '{\n  "model": "opus"\n}\n')
const before = readFileSync(settings, 'utf8')
const env = { ...process.env, USERPROFILE: home, MEMRC_E2E: String(port) }
execFileSync(cli, ['add', '--title', 'Zebras are striped', '--body', 'black on white'], { cwd: join(home, 'app'), env })

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
async function until(what, fn, ms = 20000) {
  for (const end = Date.now() + ms; ; await sleep(100)) {
    const got = await Promise.resolve().then(fn).catch(() => null)
    if (got) return got
    if (Date.now() > end) throw new Error(`gave up waiting for ${what}`)
  }
}
const ok = (what) => console.log(`ok  ${what}`)

const child = spawn(app, [], { env, stdio: 'inherit' })
let gone = false
child.on('exit', () => (gone = true))
try {
  const page = await until('the window', async () => {
    if (gone) throw new Error('it closed')
    const all = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json()
    return all.find((p) => p.type === 'page')
  }, 60000)
  const socket = new WebSocket(page.webSocketDebuggerUrl)
  await new Promise((yes, no) => ((socket.onopen = yes), (socket.onerror = no)))
  const waiting = new Map()
  const problems = []
  let next = 0
  socket.onmessage = ({ data }) => {
    const m = JSON.parse(data)
    if (m.id) waiting.get(m.id)?.(m)
    if (m.method === 'Runtime.exceptionThrown') problems.push(m.params.exceptionDetails.exception?.description ?? m.params.exceptionDetails.text)
  }
  const send = (method, params = {}) => new Promise((r) => (waiting.set(++next, r), socket.send(JSON.stringify({ id: next, method, params }))))
  const run = async (js) => {
    const { result } = await send('Runtime.evaluate', { expression: `(async () => { ${js} })()`, awaitPromise: true, returnByValue: true })
    if (result.exceptionDetails) throw new Error(result.exceptionDetails.exception?.description)
    return result.result.value
  }
  const see = (selector) => until(selector, () => run(`return !!document.querySelector(${JSON.stringify(selector)})`))
  const click = (selector) => run(`document.querySelector(${JSON.stringify(selector)}).click()`)
  const picture = async (name) => {
    await sleep(1500)
    const { result } = await send('Page.captureScreenshot')
    writeFileSync(join(pictures, `${name}.png`), Buffer.from(result.data, 'base64'))
  }
  await send('Runtime.enable')

  await see('.welcome .main')
  ok('the window opens, and welcomes a new user')
  await picture('1-welcome')
  for (let i = 0; i < 6 && !(await run(`return !!document.querySelector('.foot')`)); i++) {
    await click('.turn .main')
    await sleep(700)
  }
  await see('.foot')
  ok('the welcome can be clicked through')
  await picture('2-home')

  // In the order they're in on the left, after home.
  const pages = { memories: '.tree .it', team: '.join', keys: '.ends .it', activity: '.ev', connections: '.card .sw' }
  for (const [i, [name, selector]] of Object.entries(pages).entries()) {
    await run(`document.querySelectorAll('.rail button')[${i + 1}].click()`)
    await see(selector)
    if (name === 'memories' && !(await run(`return document.body.innerText`)).includes('Zebras')) throw new Error('the memory is missing')
    await picture(`${i + 3}-${name}`)
    ok(name)
  }

  execFileSync(cli, ['show', 'm1'], { cwd: join(home, 'app'), env: { ...env, MEMRC_AGENT: 'codex' } })
  await run(`document.querySelectorAll('.rail button')[0].click()`)
  await until('the count', () => run(`return document.querySelector('.stats button b')?.textContent === '1'`))
  await click('.stats button')
  await see('.ev.use')
  if (!(await run(`return document.querySelector('.ev.use').innerText`)).includes('Codex')) throw new Error('it should say who read it')
  await picture('8-used')
  ok('what AIs read')
  await run(`document.querySelectorAll('.rail button')[5].click()`)
  await see('.card .sw')

  await click('.card .sw')
  await see('dialog .main')
  await picture('7-connect')
  await click('dialog .main')
  await until('the hooks', () => readFileSync(settings, 'utf8').includes('session-start'))
  ok('Claude can be connected')
  await sleep(1500)
  await click('.card .sw')
  await see('dialog .main')
  await click('dialog .main')
  await until('the old settings', () => readFileSync(settings, 'utf8') === before)
  ok('and disconnected, leaving its settings as they were')
  if (problems.length) throw new Error(problems.join('\n'))
} finally {
  child.kill()
}
process.exit()
