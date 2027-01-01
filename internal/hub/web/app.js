'use strict'
const $ = id => document.getElementById(id)
let token = location.hash.slice(1) || localStorage.getItem('hub')
history.replaceState(null, '', '/')
window.addEventListener('storage', e => {
  if (e.key === 'hub' && e.newValue) { token = e.newValue; request() }
})
let baseline, editing, poll
$('address').textContent = location.host
$('help').onclick = () => $('guide').showModal()
let state, busy = false, timer, pending, queued
const icons = {
  window: 'M5 4h14q2 0 2 2v12q0 2-2 2H5q-2 0-2-2V6q0-2 2-2M3 9h18M7 6.5h.1M10 6.5h.1',
  link: 'M9 15l6-6M8 10l-3 3a4.24 4.24 0 0 0 6 6l3-3M10 8l3-3a4.24 4.24 0 0 1 6 6l-3 3',
  copy: 'M9 9h11v12H9zM15 6V3H4v12h2',
  stop: 'M5 5h14v14H5z',
  play: 'M6 4l13 8-13 8z',
}
function el(tag, text = '', cls = '') {
  const node = document.createElement(tag)
  node.textContent = text
  node.className = cls
  return node
}
function icon(name) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
  svg.setAttribute('viewBox', '0 0 24 24')
  svg.setAttribute('aria-hidden', 'true')
  const path = document.createElementNS(svg.namespaceURI, 'path')
  path.setAttribute('d', icons[name])
  svg.append(path)
  return svg
}
function button(text, fn, cls, symbol) {
  const b = el('button', text, cls)
  if (symbol) b.prepend(icon(symbol))
  b.onclick = fn
  return b
}
function notify(text) {
  clearTimeout(timer)
  $('toast').textContent = text
  $('toast').hidden = false
  timer = setTimeout(() => { $('toast').hidden = true }, 2600)
}
function confirmAction(title, detail, op, name) {
  pending = {op, name}
  $('question').textContent = title
  $('detail').textContent = detail
  $('confirm').showModal()
}
function row(symbol, title, status, cls, detail, actions) {
  const box = el('div', '', 'row')
  const mark = el('div', '', 'icon')
  mark.append(icon(symbol))
  const identity = el('div', '', 'identity')
  const label = el('div', '', 'name')
  label.append(el('b', title), el('span', status, 'badge ' + cls))
  identity.append(label, el('div', detail, 'secondary'))
  const buttons = el('div', '', 'actions')
  buttons.append(...actions)
  box.append(mark, identity, buttons)
  return box
}
function copy(ws) {
  return button('复制 CDP', async () => {
    try {
      await navigator.clipboard.writeText(ws)
      notify('已复制 CDP 地址')
    } catch { window.prompt('请手动复制 CDP 地址', ws) }
  }, '', 'copy')
}
function managed(p) {
  const name = p.Name
  if (p.Mode === 'stopped') return row('window', name, '已停止', '', '本地数据已保留',
    [button('启动', () => request('start', name), 'primary', 'play')])
  const headless = p.Mode === 'headless'
  const label = headless ? '显示窗口' : '切为无头'
  const detail = '操作将重启浏览器，保留已保存的数据。请先保存工作，再让 Agent 重新连接。'
  const actions = [
    button(label, () => confirmAction(name + ' · ' + label, detail, headless ? 'show' : 'hide', name)),
    button('停止', () => confirmAction('停止 ' + name + '？', '未保存的工作可能丢失。已保存的浏览器数据将保留。', 'stop', name), 'danger', 'stop'),
  ]
  if (p.WS) actions.unshift(copy(p.WS))
  return row('window', name, '运行中', 'online', (headless ? '无头模式' : '有头模式') + '  ·  PID ' + p.PID, actions)
}
function pairDialog() {
  baseline = new Map((state.Candidates || []).map(c => [c.StableKey, c.ActiveTargets]))
  candidates(state)
  $('pairing').showModal()
}
function candidates(s) {
  const entries = [...(s.Candidates || [])]
  const pinned = k => k === s.Pinned
  entries.sort((a,b) => Number(pinned(b.StableKey)) - Number(pinned(a.StableKey)))
  $('hint').textContent = !s.Relay ? 'Playwriter 中继尚未启动，请先点击「启动中继」或运行 playwriter serve --host 127.0.0.1。' :
    !entries.length ? '未检测到就绪的扩展，请在日常浏览器安装并启用 Playwriter。' :
    entries.every(c => s.Labels[c.StableKey]) ? '请选择日常使用的浏览器。备注和置顶仅保存在本机。' :
    '分不清？在要共享的普通网页点一次 Playwriter 扩展，再回来查看「新增共享」标记。请勿共享本管理页。'
  $('candidates').replaceChildren(...entries.map(item => {
    const k = item.StableKey
    const name = s.Labels[k] || item.Browser
    const added = item.ActiveTargets > baseline?.get(k)
    const box = el('div', '', 'candidate' + (pinned(k) ? ' pinned' : ''))
    const identity = el('div', '', 'identity')
    identity.title = k
    identity.append(el('b', name), el('small', (pinned(k) ? '置顶 · ' : '') + '共享 ' + item.ActiveTargets + ' 项 · …' + k.slice(-4)))
    if (added) identity.append(el('span', '新增共享', 'badge online'))
    const edit = button('备注', () => {
      editing = k
      $('identity').textContent = item.Browser + ' · ' + k
      $('label').value = s.Labels[k] || ''
      $('pin').checked = pinned(k)
      $('labelDialog').showModal()
    }, 'plain')
    const choose = button('配对', () => {
      $('pairing').close()
      confirmAction('配对「' + name + '」？', '扩展尾号 ' + k.slice(-4) + ' 将用于 daily。本机客户端可以操作共享的页面。', 'pair', k)
    }, pinned(k) ? 'primary' : '')
    box.append(identity,edit,choose)
    return box
  }))
}
$('labelForm').onsubmit = e => {
  e.preventDefault()
  $('labelDialog').close()
  request('label', editing, {Label:$('label').value, Pin:$('pin').checked})
}
function render(s) {
  $('version').textContent = 'v' + s.Version
  $('newMode').textContent = (s.StartMode === 'headed' ? '以有头模式' : '以无头模式') + '启动，浏览器数据保存在独立目录中。'
  $('count').textContent = s.Profiles.filter(p => p.PID).length + ' 个运行中 / 共 ' + s.Profiles.length + ' 个'
  const rows = s.Profiles.map(managed)
  if (!rows.length) rows.push(row('window', '创建第一个实例', '未启动', '', '使用独立的持久化数据目录。', [button('启动 agent', () => request(s.StartMode === 'headed' ? 'show' : 'start', 'agent'), 'primary', 'play')]))
  $('profiles').replaceChildren(...rows)
  const pkgs = s.RelayPackages || {}
  const activeTag = pkgs.ActiveLabel ? ' · ' + pkgs.ActiveLabel + (pkgs.ActiveVersion ? ' v' + pkgs.ActiveVersion : '') : ''
  $('relay').textContent = s.Relay
    ? (s.RelayManaged ? 'Playwriter 中继在线 · Browser Hub 托管 (PID ' + s.RelayPID + ')' : 'Playwriter 中继在线 · 外部中继') + activeTag
    : 'Playwriter 中继离线' + (pkgs.ActivePath ? activeTag : ' · 未检测到 playwriter')
  const relayBtns = []
  if (!s.Relay) {
    relayBtns.push(button('启动中继', () => request('relay-start'), 'primary', 'play'))
  } else if (s.RelayManaged) {
    relayBtns.push(button('停止中继', () => confirmAction('停止 Playwriter 中继？', '停止后日常浏览器连接将断开，需要时可随时重新启动。', 'relay-stop', ''), 'danger', 'stop'))
  }
  $('relayActions').replaceChildren(...relayBtns)
  const actions = []
  if (s.Daily) actions.push(copy(s.Daily.WS))
  if (!s.Managed) {
    if (s.Key) actions.push(button('取消配对', () => confirmAction('取消日常浏览器配对？', '现有连接可能继续有效。如需撤销访问，请同时在浏览器中断开扩展。', 'unpair', ''), 'danger'))
    else actions.push(button('配对浏览器', pairDialog))
  }
  const selected = s.Candidates?.find(item => item.StableKey === s.Key)
  let detail = s.Key ? (s.Labels[s.Key] || selected?.Browser || '扩展') + ' · …' + s.Key.slice(-4) : '通过 Playwriter 扩展连接，支持零共享起手新建受控页或按需共享现有标签页。'
  if (selected) detail += ' · 已共享 ' + selected.ActiveTargets + ' 项'
  if (s.Managed) detail += ' · 由服务环境变量指定'
  $('daily').replaceChildren(row('link', 'daily', s.Daily ? '已连接' : s.Key ? '已配对 · 离线' : '未配对', s.Daily ? 'online' : 'wait', detail, actions))
  candidates(s)
  if ($('options').open) syncRelaySettings(s)
}
function syncRelaySettings(s, keepCustom = false) {
  const pkgs = s.RelayPackages || {}
  const detected = pkgs.Detected || []
  const managers = pkgs.Managers || []
  const sel = $('playwriterSource')
  const currentVal = keepCustom ? sel.value : (s.PlaywriterBin || '')
  const options = []
  const addOpt = (value, text) => {
    const o = document.createElement('option')
    o.value = value
    o.textContent = text
    options.push(o)
  }
  addOpt('', '自动选择（优先独立管理，其次系统已安装）')
  addOpt('managed', 'Browser Hub 独立管理' + (pkgs.ManagedVersion ? ' (v' + pkgs.ManagedVersion + ')' : '（未安装）'))
  for (const item of detected) {
    if (item.Source === 'managed' || item.Source === 'env') continue
    const ver = item.Version ? ' v' + item.Version : ''
    addOpt(item.Path, item.Label + ver + ' · ' + item.Path)
  }
  addOpt('__custom__', '手动指定绝对路径…')
  sel.replaceChildren(...options)

  const envLocked = Boolean(pkgs.EnvOverride)
  sel.disabled = envLocked
  if (envLocked) {
    sel.value = ''
    $('playwriterCustom').hidden = true
    $('playwriterHint').textContent = '当前由服务环境变量 BROWSER_HUB_PLAYWRITER 固定指定：' + pkgs.EnvOverride
  } else {
    const hasMatch = options.some(o => o.value === currentVal)
    if (currentVal && !hasMatch) {
      sel.value = '__custom__'
      $('playwriterCustom').hidden = false
      if (!keepCustom) $('playwriterCustom').value = currentVal
    } else {
      sel.value = currentVal
      $('playwriterCustom').hidden = sel.value !== '__custom__'
      if (sel.value !== '__custom__' && !keepCustom) $('playwriterCustom').value = ''
    }
    $('playwriterHint').textContent = pkgs.ActivePath
      ? '当前生效：' + (pkgs.ActiveLabel || '已配置') + (pkgs.ActiveVersion ? ' v' + pkgs.ActiveVersion : '') + ' (' + pkgs.ActivePath + ')'
      : '尚未检测到可用的 Playwriter，可安装独立包或先用 bun / npm / pnpm / yarn 全局安装。'
  }

  $('managedInfo').textContent = pkgs.ManagedPath
    ? '独立包：已安装' + (pkgs.ManagedVersion ? ' v' + pkgs.ManagedVersion : '') + '（' + pkgs.ManagedDir + '）'
    : '独立包：未安装（安装目录 ' + (pkgs.ManagedDir || '~/.browser-hub/relay') + '）'
  $('removeRelay').hidden = !pkgs.ManagedPath

  const mgrSel = $('relayManager')
  const prevMgr = mgrSel.value
  const mgrOpts = []
  if (managers.length) {
    for (const m of managers) {
      const o = document.createElement('option')
      o.value = m.Name
      o.textContent = m.Name
      mgrOpts.push(o)
    }
  } else {
    const o = document.createElement('option')
    o.value = ''
    o.textContent = '未检测到包管理器'
    mgrOpts.push(o)
  }
  mgrSel.replaceChildren(...mgrOpts)
  if (prevMgr && managers.some(m => m.Name === prevMgr)) mgrSel.value = prevMgr
  mgrSel.disabled = !managers.length
  $('installRelay').disabled = !managers.length
}
$('playwriterSource').onchange = () => {
  const custom = $('playwriterSource').value === '__custom__'
  $('playwriterCustom').hidden = !custom
  if (custom) $('playwriterCustom').focus()
}
function preview() {
  const port = Number($('port').value)
  const moved = port !== state.Port
  $('preview').textContent = moved ? '保存成功后自动跳转到 http://127.0.0.1:' + port + '/' : '仅监听本机，不影响 CDP 和中继端口。'
  $('save').textContent = moved ? '保存并跳转' : '保存'
  $('settingsError').hidden = true
}
$('settings').onclick = () => {
  $('port').value = state.Port
  $('refreshRate').value = state.Refresh
  $('startMode').value = state.StartMode
  $('relayAutoStart').checked = Boolean(state.RelayAutoStart)
  $('relayVersion').value = ''
  $('relayLatestInfo').hidden = true
  syncRelaySettings(state)
  preview()
  $('options').showModal()
}
$('detectRelay').onclick = () => request('relay-detect')
$('checkRelayLatest').onclick = () => {
  $('relayLatestInfo').textContent = '正在查询 npm 上的最新版本…'
  $('relayLatestInfo').hidden = false
  request('relay-latest')
}
$('installRelay').onclick = () => {
  $('settingsError').hidden = true
  request('relay-install', '', {
    Version: $('relayVersion').value.trim(),
    Manager: $('relayManager').value,
  })
}
$('removeRelay').onclick = () => {
  confirmAction('移除独立管理的 Playwriter 包？', '将删除 Browser Hub 独立目录中的 playwriter 以释放空间；如当前由独立包运行中继会先停止。', 'relay-remove', '')
}
$('port').oninput = preview
$('preferences').onsubmit = e => {
  e.preventDefault()
  const src = $('playwriterSource').value
  const PlaywriterBin = src === '__custom__' ? $('playwriterCustom').value.trim() : src
  request('settings', '', {
    Port: Number($('port').value),
    Refresh: Number($('refreshRate').value),
    StartMode: $('startMode').value,
    RelayAutoStart: $('relayAutoStart').checked,
    PlaywriterBin,
  })
}
$('update').onclick = () => {
  $('updateStatus').textContent = '正在检查 GitHub…'
  $('releaseLink').hidden = true
  $('updates').showModal()
  request('update')
}
function showUpdate(r) {
  const messages = {
    available:'发现新版 v' + r.Latest,
    current:'已是最新正式版。',
    unpublished:'尚无正式版。',
    'source-current':'暂无正式版，当前构建基于最新 main 提交 ' + r.Latest,
    'source-different':'暂无正式版，main 提交 ' + r.Latest + ' 与本机构建不同。'
  }
  $('updateStatus').textContent = '当前版本 v' + r.Current + '。' + messages[r.Status]
  $('releaseLink').href = r.URL
  $('releaseLink').textContent = r.Status.startsWith('source') ? '查看提交 ↗' : '查看版本 ↗'
  $('releaseLink').hidden = false
}
async function request(op = 'state', name = '', extra = {}) {
  if (busy) {
    if (op !== 'state') queued = [op, name, extra]
    return
  }
  busy = true
  const write = op !== 'state'
  if (write) {
    document.querySelectorAll('button').forEach(b => { b.disabled = true })
    $('health').textContent = '处理中…'
  }
  try {
    const res = await fetch('/api', {method:'POST', headers:{Authorization:'Bearer ' + token, 'Content-Type':'application/json'}, body:JSON.stringify({Op:op,Name:name,...extra})})
    if (res.status === 403) throw Error('请在本机终端运行 bh ui 打开授权页面。')
    if (!res.ok) throw Error(await res.text())
    const s = await res.json()
    if (op === 'update') {
      $('health').textContent = '服务在线'
      showUpdate(s)
      return
    }
    if (op === 'relay-latest') {
      $('health').textContent = '服务在线'
      const cur = s.Managed ? '独立包 v' + s.Managed : (s.Active ? '当前生效 v' + s.Active : '尚未安装独立包')
      $('relayLatestInfo').textContent = 'npm 最新版：v' + s.Latest + '（' + cur + '）'
      $('relayLatestInfo').hidden = false
      return
    }
    if (s.Redirect) {
      const url = new URL(s.Redirect)
      if (url.origin !== 'http://127.0.0.1:' + extra.Port) throw Error('管理地址异常')
      localStorage.removeItem('hub')
      location.replace(url.href)
      return
    }
    if (op === 'settings') $('options').close()
    if (localStorage.getItem('hub') !== token) localStorage.setItem('hub', token)
    if (JSON.stringify(s) !== JSON.stringify(state)) render(s)
    state = s
    if (op === 'relay-detect' || op === 'relay-install' || op === 'relay-remove') {
      syncRelaySettings(s)
      $('settingsError').hidden = true
    }
    $('error').hidden = true
    $('health').className = 'badge online'
    $('health').textContent = '服务在线'
    $('time').textContent = '更新于 ' + new Date().toLocaleTimeString('zh-CN', {hour12:false})
    if (write) notify(op === 'relay-install' ? '独立包安装/更新完成' : op === 'relay-detect' ? '已刷新系统包检测结果' : '操作成功')
  } catch (e) {
    if (op === 'settings' || op === 'update' || op === 'relay-install' || op === 'relay-detect' || op === 'relay-remove' || op === 'relay-latest') {
      const targetId = op === 'update' ? 'updateStatus' : (op === 'relay-latest' ? 'relayLatestInfo' : 'settingsError')
      const info = $(targetId)
      info.textContent = e.message
      info.hidden = false
      $('health').textContent = '操作失败'
      return
    }
    if (op === 'label') $('pairing').close()
    $('error').hidden = false
    $('error').textContent = e instanceof TypeError ? '无法连接管理服务，请重新运行 bh ui。' : e.message
    $('health').className = 'badge wait'
    $('health').textContent = write ? '操作失败' : '连接异常'
    if (!write) {
      state = null
      for (const id of ['profiles','daily','count','relay','relayActions','candidates','time']) $(id).replaceChildren()
      $('hint').textContent = $('error').textContent
    }
  } finally {
    busy = false
    document.querySelectorAll('button').forEach(b => { b.disabled = false })
    for (const id of ['add','update','settings']) $(id).disabled = !state
    if ($('installRelay')) $('installRelay').disabled = !(state?.RelayPackages?.Managers?.length)
    clearTimeout(poll)
    if (state?.Refresh && $('error').hidden) poll = setTimeout(tick, state.Refresh * 1000)
    if (queued) {
      const next = queued
      queued = null
      request(...next)
    }
  }
}
$('add').onclick = () => { $('create').reset(); $('name').setCustomValidity(''); $('new').showModal() }
$('create').onsubmit = event => {
  event.preventDefault()
  const name = $('name').value
  if (name === 'daily' || state.Profiles.some(p => p.Name === name)) {
    $('name').setCustomValidity('名称已被使用，请换一个。')
    $('name').reportValidity()
    return
  }
  $('new').close()
  request(state.StartMode === 'headed' ? 'show' : 'start', name)
}
$('name').oninput = () => $('name').setCustomValidity('')
$('ok').onclick = () => { $('confirm').close(); request(pending.op, pending.name) }
document.querySelectorAll('.cancel').forEach(b => { b.onclick = () => b.closest('dialog').close() })
$('refresh').onclick = $('rescan').onclick = () => request()
request()
function tick() {
  if (!document.hidden && !document.querySelector('dialog[open]:not(#pairing)')) request()
  else if (state?.Refresh) poll = setTimeout(tick, state.Refresh * 1000)
}
document.addEventListener('visibilitychange', () => {
  if (!document.hidden && $('pairing').open && state?.Refresh) request()
})
