'use strict'
const $ = id => document.getElementById(id)
const metaToken = document.querySelector('meta[name="hub-token"]')?.content || ''
const metaVersion = document.querySelector('meta[name="hub-version"]')?.content || ''
let token = metaToken || location.hash.slice(1) || localStorage.getItem('hub') || ''
if (metaVersion) {
  $('headerVersion').textContent = 'v' + metaVersion
  $('version').textContent = 'v' + metaVersion
}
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
  relay: 'M4 6h16v4H4zM4 14h16v4H4zM8 8h.01M8 16h.01',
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
  const unready = [...(s.UnreadyCandidates || [])]
  const pinned = k => k === s.Pinned
  entries.sort((a, b) => {
    const nativeDiff = Number(b.Source === 'native') - Number(a.Source === 'native')
    if (nativeDiff !== 0) return nativeDiff
    return Number(pinned(b.StableKey)) - Number(pinned(a.StableKey))
  })
  $('copyExtDir').hidden = !s.ExtensionDir
  $('hint').textContent = !entries.length && !unready.length
    ? (s.ExtensionDir
      ? '尚未检测到已连接的日常浏览器扩展。推荐在 Edge/Chrome 扩展页加载内置扩展目录：' + s.ExtensionDir + '（已自动排除托管实例）。'
      : '未检测到就绪的扩展，请加载 Browser Hub 原生扩展或启用 Playwriter。')
    : !entries.length && unready.length
    ? '检测到未就绪的 Playwriter 扩展（见下方提示）；推荐改用 Browser Hub 原生扩展，或先在浏览器重载 Playwriter 扩展。'
    : '请选择你的日常浏览器（Browser Hub 托管实例已自动排除，优先推荐使用「原生扩展 · 黑名单模式」）。'

  const nodes = entries.map(item => {
    const k = item.StableKey
    const isNative = item.Source === 'native'
    const name = s.Labels[k] || (item.Browser + (isNative ? '（原生扩展）' : ''))
    const added = !isNative && item.ActiveTargets > baseline?.get(k)
    const box = el('div', '', 'candidate' + (pinned(k) || isNative ? ' pinned' : ''))
    const identity = el('div', '', 'identity')
    identity.title = k
    const meta = (pinned(k) ? '置顶 · ' : '')
      + (isNative ? '原生扩展 · 可访问 ' + item.ActiveTargets + ' 页' : 'Playwriter · 共享 ' + item.ActiveTargets + ' 项')
      + (item.PlaywriterVersion ? ' · v' + item.PlaywriterVersion : '')
      + ' · …' + k.slice(-4)
    identity.append(el('b', name), el('small', meta))
    if (isNative) identity.append(el('span', '黑名单模式', 'badge online'))
    else if (added) identity.append(el('span', '新增共享', 'badge online'))
    const edit = button('备注', () => {
      editing = k
      $('identity').textContent = item.Browser + ' · ' + k
      $('label').value = s.Labels[k] || ''
      $('pin').checked = pinned(k)
      $('labelDialog').showModal()
    }, 'plain')
    const choose = button('配对', () => {
      $('pairing').close()
      confirmAction('配对「' + name + '」？', '扩展尾号 ' + k.slice(-4) + ' 将用于 daily。' + (isNative ? '默认放行非黑名单网页，可随时在扩展或中台添加黑名单。' : '本机客户端可以操作该通道允许的页面。'), 'pair', k)
    }, (isNative || pinned(k)) ? 'primary' : '')
    box.append(identity, edit, choose)
    return box
  })

  for (const item of unready) {
    const k = item.StableKey
    const name = s.Labels[k] || item.Browser
    const box = el('div', '', 'candidate unready')
    const identity = el('div', '', 'identity')
    identity.title = k
    identity.append(
      el('b', name),
      el('small', 'Playwriter 未就绪（共享 ' + item.ActiveTargets + ' 项 · …' + k.slice(-4) + '）· 请在浏览器取消共享页或重载扩展，或改用内置原生扩展')
    )
    const badge = el('span', '握手未就绪', 'badge wait')
    box.append(identity, badge)
    nodes.push(box)
  }

  $('candidates').replaceChildren(...nodes)
}
function renderBlocklist(s) {
  const rules = s.Blocklist || []
  const box = $('blocklistItems')
  if (!rules.length) {
    box.replaceChildren(el('small', '当前没有自定义黑名单规则（浏览器内部页与本管理中台始终默认屏蔽）。', 'secondary'))
    return
  }
  box.replaceChildren(...rules.map(rule => {
    const item = el('div', '', 'candidate')
    const id = el('div', '', 'identity')
    id.append(el('b', rule))
    const rm = button('移除', () => request('blocklist-remove', rule), 'danger')
    item.append(id, rm)
    return item
  }))
}
$('labelForm').onsubmit = e => {
  e.preventDefault()
  $('labelDialog').close()
  request('label', editing, {Label:$('label').value, Pin:$('pin').checked})
}
function render(s) {
  const verText = 'v' + s.Version
  $('version').textContent = verText
  $('headerVersion').textContent = verText
  $('newMode').textContent = (s.StartMode === 'headed' ? '以有头模式' : '以无头模式') + '启动，浏览器数据保存在独立目录中。'
  $('count').textContent = s.Profiles.filter(p => p.PID).length + ' 个运行中 / 共 ' + s.Profiles.length + ' 个'
  const rows = s.Profiles.map(managed)
  if (!rows.length) rows.push(row('window', '创建第一个实例', '未启动', '', '使用独立的持久化数据目录。', [button('启动 agent', () => request(s.StartMode === 'headed' ? 'show' : 'start', 'agent'), 'primary', 'play')]))
  $('profiles').replaceChildren(...rows)

  // 日常浏览器卡片顶部总状态徽章
  const pkgs = s.RelayPackages || {}
  const managers = pkgs.Managers || []
  const nativeList = s.NativeExtensions || []
  const blockCount = (s.Blocklist || []).length
  const relayBadge = $('relay')
  if (s.NativeRelay) {
    relayBadge.className = 'badge online'
    relayBadge.textContent = nativeList.length
      ? '内置扩展中继在线 · 已连 ' + nativeList.length + ' 个浏览器'
      : '内置扩展中继在线 · ' + (s.NativeRelayAddr || '127.0.0.1:19987')
  } else {
    relayBadge.className = 'badge ' + (s.Relay ? 'online' : 'wait')
    relayBadge.textContent = s.Relay
      ? 'Playwriter 兼容中继在线' + (s.RelayRuntimeVersion ? ' · v' + s.RelayRuntimeVersion : '')
      : '中继未启动'
  }

  // 主界面第 1 行：daily 日常浏览器连接状态（支持原生黑名单模式 + 托管实例误配保护）
  const actions = []
  if (s.Daily) actions.push(copy(s.Daily.WS))
  actions.push(button('黑名单' + (blockCount ? ' (' + blockCount + ')' : ''), () => {
    renderBlocklist(s)
    $('blockRuleInput').value = ''
    $('blocklistDialog').showModal()
  }, 'plain'))
  if (s.ExtensionDir) {
    actions.push(button('复制扩展路径', async () => {
      try {
        await navigator.clipboard.writeText(s.ExtensionDir)
        notify('已复制内置扩展目录路径')
      } catch { window.prompt('请手动复制扩展目录路径', s.ExtensionDir) }
    }, 'plain'))
  }
  if (!s.Managed) {
    if (s.Key) actions.push(button('取消配对', () => confirmAction('取消日常浏览器配对？', '取消后 daily 路由将解除绑定，可随时重新配对。', 'unpair', ''), 'danger'))
    else actions.push(button('配对浏览器', pairDialog, nativeList.length ? 'primary' : ''))
  }
  const selected = s.Candidates?.find(item => item.StableKey === s.Key)
  const extInfo = selected || s.DailyExt
  const isNativeKey = s.Key?.startsWith('bh:')
  const notReady = Boolean(!isNativeKey && s.Relay && s.Key && !s.Daily && s.DailyExt && !s.DailyExt.InventoryReady)
  const dailyStatus = s.DailyManagedConflict ? '误配到托管实例'
    : s.Daily ? (s.Daily.Mode === 'native' ? '已连接 · 原生' : '已连接 · 兼容')
    : !s.Key ? '未配对'
    : isNativeKey ? '已配对 · 等待扩展'
    : !s.Relay ? '已配对 · 等待中继'
    : notReady ? '已配对 · 扩展未就绪'
    : '已配对 · 离线'
  let detail
  if (s.DailyManagedConflict) {
    detail = '当前配对指向了托管实例 ' + s.DailyManagedConflict + '（…' + s.Key.slice(-4) + '），已自动拦截。请点右侧「取消配对」后重新选择日常浏览器。'
  } else if (s.Key) {
    detail = (s.Labels[s.Key] || extInfo?.Browser || (isNativeKey ? '原生扩展' : '扩展')) + ' · …' + s.Key.slice(-4)
    if (isNativeKey) {
      detail += ' · 黑名单模式（默认全放行，黑名单 ' + blockCount + ' 条）'
      if (extInfo) detail += ' · 可访问 ' + extInfo.ActiveTargets + ' 页'
    } else {
      if (extInfo?.PlaywriterVersion) detail += ' · 扩展 v' + extInfo.PlaywriterVersion
      if (extInfo) detail += ' · 已共享 ' + extInfo.ActiveTargets + ' 项'
      if (!s.Relay) detail += ' · 上游中继未启动，请先点击下方「启动中继」或改用内置原生扩展'
      else if (notReady) detail += ' · Playwriter 扩展握手未就绪，请重载扩展或改用内置原生扩展'
    }
    if (s.Managed) detail += ' · 由服务环境变量指定'
  } else {
    detail = nativeList.length
      ? '已检测到 ' + nativeList.length + ' 个 Browser Hub 原生扩展在线，点击右侧「配对浏览器」即可启用（黑名单默认放行）。'
      : '推荐使用内置 Browser Hub Bridge 扩展（免外部中继、默认放行 + 黑名单屏蔽）；点击「复制扩展路径」在浏览器开发者模式加载。'
  }
  const dailyRow = row('link', 'daily', dailyStatus, s.Daily ? 'online' : 'wait', detail, actions)

  // 主界面第 2 行：Playwriter 兼容中继状态（可按需启停或忽略）
  const autoTag = s.RelayAutoStart ? '随服务自启：开' : '随服务自启：关'
  const selectedTag = pkgs.ActiveLabel
    ? pkgs.ActiveLabel + (pkgs.ActiveVersion ? ' v' + pkgs.ActiveVersion : '')
    : '未检测到可用包'
  let relayStatusText, relayStatusCls, relayDetail
  if (s.Relay && s.RelayManaged) {
    relayStatusText = '运行中 · 托管'
    relayStatusCls = 'online'
    const runVer = s.RelayRuntimeVersion || pkgs.ActiveVersion
    relayDetail = (runVer ? 'v' + runVer + ' · ' : '') + selectedTag + ' · PID ' + s.RelayPID + ' · ' + autoTag
  } else if (s.Relay) {
    relayStatusText = '运行中 · 外部'
    relayStatusCls = 'online'
    const runVer = s.RelayRuntimeVersion ? '运行版本 v' + s.RelayRuntimeVersion : '外部进程'
    const pidPart = s.RelayRuntimePID ? ' · PID ' + s.RelayRuntimePID : ''
    relayDetail = runVer + pidPart + ' · 本机已选 ' + selectedTag + ' · ' + autoTag
  } else if (s.RelayAvailable) {
    relayStatusText = '未启动'
    relayStatusCls = 'wait'
    relayDetail = '兼容通道（127.0.0.1:19988 未监听）· 已选 ' + selectedTag + ' · ' + autoTag
  } else {
    relayStatusText = '未安装'
    relayStatusCls = 'wait'
    relayDetail = '可选兼容通道（使用内置原生扩展时无需安装 Playwriter）'
  }
  const relayActions = []
  if (!s.Relay) {
    if (s.RelayAvailable) {
      relayActions.push(button('启动中继', () => request('relay-start'), '', 'play'))
    } else if (managers.length) {
      relayActions.push(button('安装独立包', () => request('relay-install', '', { Version: '', Manager: managers[0].Name })))
    }
  } else if (s.RelayManaged) {
    relayActions.push(button('停止中继', () => confirmAction('停止 Playwriter 中继？', '停止后 Playwriter 兼容通道将断开，内置原生扩展不受影响。', 'relay-stop', ''), 'danger', 'stop'))
  }
  relayActions.push(button(s.RelayAutoStart ? '自启：开' : '自启：关', () => request('settings', '', {
    Port: s.Port,
    Refresh: s.Refresh,
    StartMode: s.StartMode,
    RelayAutoStart: !s.RelayAutoStart,
    PlaywriterBin: s.PlaywriterBin || '',
  }), s.RelayAutoStart ? '' : 'plain'))
  relayActions.push(button('包与来源', () => openSettings(), 'plain'))
  const relayRow = row('relay', 'Playwriter 中继（兼容）', relayStatusText, relayStatusCls, relayDetail, relayActions)
  relayRow.classList.add('relay-row')

  $('daily').replaceChildren(dailyRow, relayRow)
  candidates(s)
  if ($('blocklistDialog').open) renderBlocklist(s)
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
function openSettings() {
  if (!state) return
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
$('settings').onclick = openSettings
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
async function fetchAPI(op, name, extra, allowRetry = true) {
  const res = await fetch('/api', {
    method: 'POST',
    headers: { Authorization: 'Bearer ' + token, 'Content-Type': 'application/json' },
    body: JSON.stringify({ Op: op, Name: name, ...extra }),
  })
  if (res.status === 403 && allowRetry) {
    // 服务重启或 token 轮换时，通过本机同源 /session 自动静默续签并重试
    const sres = await fetch('/session', { cache: 'no-store' })
    if (sres.ok) {
      const info = await sres.json()
      if (info.Version) {
        $('headerVersion').textContent = 'v' + info.Version
        $('version').textContent = 'v' + info.Version
      }
      if (info.Token) {
        token = info.Token
        localStorage.setItem('hub', token)
        return fetchAPI(op, name, extra, false)
      }
    }
  }
  return res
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
    const res = await fetchAPI(op, name, extra)
    if (res.status === 403) throw Error('管理页会话已失效，请刷新当前页面重试。')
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
    if (op === 'settings' && $('options').open) $('options').close()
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
    if (op === 'settings' && $('options').open || op === 'update' || op === 'relay-install' && $('options').open || op === 'relay-detect' || op === 'relay-remove' || op === 'relay-latest') {
      const targetId = op === 'update' ? 'updateStatus' : (op === 'relay-latest' ? 'relayLatestInfo' : 'settingsError')
      const info = $(targetId)
      info.textContent = e.message
      info.hidden = false
      $('health').textContent = '操作失败'
      return
    }
    if (op === 'label') $('pairing').close()
    $('error').hidden = false
    $('error').textContent = e instanceof TypeError ? '无法连接管理服务，请确认 bh serve 正在运行后刷新页面。' : e.message
    $('health').className = 'badge wait'
    $('health').textContent = write ? '操作失败' : '连接异常'
    if (!write) {
      state = null
      for (const id of ['profiles','daily','count','relay','candidates','time']) $(id).replaceChildren()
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
$('copyExtDir').onclick = async () => {
  if (!state?.ExtensionDir) return
  try {
    await navigator.clipboard.writeText(state.ExtensionDir)
    notify('已复制内置扩展目录路径')
  } catch { window.prompt('请手动复制扩展目录路径', state.ExtensionDir) }
}
$('blocklistForm').onsubmit = e => {
  e.preventDefault()
  const rule = $('blockRuleInput').value.trim()
  if (!rule) return
  $('blockRuleInput').value = ''
  request('blocklist-add', rule)
}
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
