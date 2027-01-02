// Optional Node 22+ helper. Never echo private URLs or raw child output.
import { spawnSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { homedir } from 'node:os'
import { isAbsolute, join } from 'node:path'

const win = process.platform === 'win32'
const home = process.env.BROWSER_HUB_HOME || join(homedir(), '.browser-hub')
const installed = win
  ? join(process.env.LOCALAPPDATA || join(homedir(), 'AppData', 'Local'), 'BrowserHub', 'bh.exe')
  : join(homedir(), '.local', 'bin', 'bh')
const bin = process.env.BH_BIN || (existsSync(installed) ? installed : win ? 'bh.exe' : 'bh')
const [command = 'doctor', ...args] = process.argv.slice(2)
function check(ok, message) {
  if (!ok) throw new Error(message)
}
function run(...argv) {
  const p = spawnSync(bin, argv, { encoding: 'utf8', timeout: 60000, windowsHide: true })
  check(p.status === 0, p.error?.code === 'ENOENT' ? 'Browser Hub executable missing' :
    'bh ' + argv[0] + ' failed. Check the service and selected profile.')
  return p.stdout.trim()
}
function localURL(value, protocol) {
  const u = new URL(value)
  check(u.protocol === protocol && u.hostname === '127.0.0.1' && u.port && !u.username && !u.password,
    'Expected a loopback URL')
  return u
}
async function verify(name) {
  check(/^[a-z][a-z0-9_-]{0,39}$/.test(name || '') && name !== 'daily', 'Specify one managed profile')
  const p = JSON.parse(run('status', name))
  const origin = localURL(p.HTTP, 'http:').origin
  check(p.Name === name && p.PID > 0 && ['headed','headless'].includes(p.Mode), 'Unexpected profile')
  const res = await fetch(origin + '/json/version', { redirect: 'error', signal: AbortSignal.timeout(5000) })
  check(res.ok, 'CDP discovery unavailable')
  const url = (await res.json()).webSocketDebuggerUrl
  check(localURL(url, 'ws:').host === new URL(origin).host && url === p.WS && url === run('cdp', name),
    'CDP endpoint changed or did not match the selected browser')
  return { profile: name, mode: p.Mode, pid: p.PID, cdpReady: true }
}
function doctor(version) {
  const report = { platform: process.platform, arch: process.arch, executable: bin, version, service: 'unreachable' }
  let profiles
  try { profiles = JSON.parse(run('list')) } catch {
    process.exitCode = 1
    return report
  }
  report.service = 'reachable'
  report.running = profiles.map(p => ({ name:p.Name, mode:p.Mode, pid:p.PID }))
  const path = join(home, 'browsers.json')
  const prefs = existsSync(path) ? JSON.parse(readFileSync(path, 'utf8')) : {}
  report.settings = {
    port: prefs.Port ?? 19989,
    refresh: prefs.Refresh ?? 10,
    mode: prefs.StartMode ?? 'headless',
    relayAutoStart: Boolean(prefs.RelayAutoStart),
    playwriterSource: prefs.PlaywriterBin || 'auto',
  }
  return report
}
function settings(args) {
  const patch = {}
  check(args.length, 'Specify port=N, refresh=N, mode=headless|headed, relay_auto_start=true|false or playwriter=auto|managed|PATH')
  for (const arg of args) {
    const eq = arg.indexOf('=')
    check(eq > 0 && eq < arg.length - 1, 'Use key=value')
    const key = arg.slice(0, eq)
    const value = arg.slice(eq + 1)
    if (key === 'mode' && ['headed','headless'].includes(value)) patch.StartMode = value
    else if (key === 'refresh' && /^(0|5|10|30|60)$/.test(value)) patch.Refresh = Number(value)
    else if (key === 'port' && /^\d{4,5}$/.test(value) && +value >= 1024 && +value <= 65535 && ![8770,19987,19988].includes(+value)) patch.Port = Number(value)
    else if (key === 'relay_auto_start' && ['true','false'].includes(value)) patch.RelayAutoStart = value === 'true'
    else if (key === 'playwriter') patch.PlaywriterBin = value === 'auto' ? '' : value
    else throw new Error('Invalid setting or reserved port')
  }
  return patch
}
async function change() {
  let patch
  if (command === 'settings') patch = settings(args)
  else check((args.length === 2 || args.length === 3 && ['--pin','--unpin'].includes(args[2])) &&
    args[0] && Array.from(args[1].trim()).length <= 32, 'Use label STABLE_KEY NAME [--pin|--unpin]')
  // This owner-only CLI call rotates the dashboard link. Keep it in process.
  let panel = localURL(run('ui', '--print'), 'http:')
  async function api(Op, fields = {}) {
    check(panel.hash.length > 1, 'Dashboard authorization unavailable')
    const res = await fetch(panel.origin + '/api', {
      method: 'POST', redirect:'error', signal:AbortSignal.timeout(15000),
      headers: { Origin:panel.origin, Authorization:'Bearer ' + panel.hash.slice(1), 'Content-Type':'application/json' },
      body:JSON.stringify({ Op, ...fields }),
    })
    check(res.ok, 'Dashboard rejected ' + Op + ' (HTTP ' + res.status + '). Verify settings and port availability.')
    return res.json()
  }
  const state = await api('state')
  if (command === 'label') {
    const [Name, text, flag] = args
    check(state.Candidates?.some(c => c.StableKey === Name), 'Select a ready extension from bh extensions')
    const Label = text.trim()
    const Pin = flag ? flag === '--pin' : state.Pinned === Name
    const saved = await api('label', { Name, Label, Pin })
    check((saved.Labels[Name] || '') === Label && (saved.Pinned === Name) === Pin, 'Label verification failed')
    return { label: Label, pinned: Pin, pairingChanged:false }
  }
  const target = {
    Port: state.Port,
    Refresh: state.Refresh,
    StartMode: state.StartMode,
    RelayAutoStart: Boolean(state.RelayAutoStart),
    PlaywriterBin: state.PlaywriterBin || '',
    ...patch,
  }
  const changed = await api('settings', target)
  if (changed.Redirect) {
    panel = localURL(changed.Redirect, 'http:')
    check(+panel.port === target.Port, 'Unexpected dashboard destination')
  }
  const saved = await api('state')
  check(Object.keys(target).every(k => (saved[k] ?? '') === (target[k] ?? '')), 'Settings verification failed')
  return {
    port: saved.Port,
    refresh: saved.Refresh,
    mode: saved.StartMode,
    relayAutoStart: Boolean(saved.RelayAutoStart),
    playwriterSource: saved.PlaywriterBin || 'auto',
  }
}

async function main() {
  check(!process.env.BH_BIN || isAbsolute(bin), 'BH_BIN must be an absolute path')
  const version = run('version')
  check(version.startsWith('Browser Hub v'), 'Unexpected bh executable')
  if (command === 'doctor' && !args.length) return doctor(version)
  if (command === 'verify' && args.length === 1) return verify(args[0])
  if (command === 'settings' || command === 'label') return change()
  throw new Error('Use doctor | verify NAME | settings key=value ... | label STABLE_KEY NAME [--pin|--unpin]')
}
try {
  console.log(JSON.stringify(await main(), null, 2))
} catch (err) {
  console.error(err instanceof SyntaxError || err instanceof TypeError ? 'Invalid or unavailable local response' : err.message)
  process.exitCode = 1
}
