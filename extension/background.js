'use strict'

// Browser Hub 原生 MV3 后台服务：
// 1. 仅在 background.js 中运行，不向任何网页注入 content_scripts；
// 2. 默认放行普通网页，支持黑名单（域名/URL 前缀/单标签页）屏蔽；
// 3. 按需懒附着 chrome.debugger（无客户端连接时不附着，无黄色调试条；单页 2.5s 超时保护，绝不阻塞整个通道）。

const RELAY_HOST = '127.0.0.1'
const RELAY_PORT = 19987
const EXT_VERSION = chrome.runtime.getManifest().version || '0.1.0'
const KEEPALIVE_ALARM = 'bh-keepalive'
const ATTACH_TIMEOUT_MS = 2500
const CMD_TIMEOUT_MS = 20000

let ws = null
let connecting = false
let reconnectTimer = null
let pingTimer = null
let nextSessionSeq = 1

let installId = ''
let stableKey = ''
let panelPort = 19989
let blockRules = []
const blockedTabIds = new Set()

// sessionId -> { tabId, targetId, sessionId }
const sessionsById = new Map()
// tabId -> { tabId, targetId, sessionId }
const sessionsByTab = new Map()

function detectBrowser() {
  const ua = navigator.userAgent || ''
  if (ua.includes('Edg/')) return 'Edge'
  if (ua.includes('OPR/')) return 'Opera'
  if (ua.includes('Vivaldi/')) return 'Vivaldi'
  if (ua.includes('Brave/')) return 'Brave'
  if (ua.includes('Chrome/')) return 'Chrome'
  return 'Chromium'
}

async function ensureInstallId() {
  if (installId) return installId
  const saved = await chrome.storage.local.get(['bhInstallId', 'bhBlockRules', 'bhPanelPort'])
  if (Array.isArray(saved.bhBlockRules)) blockRules = saved.bhBlockRules
  if (typeof saved.bhPanelPort === 'number' && saved.bhPanelPort > 0) panelPort = saved.bhPanelPort
  if (typeof saved.bhInstallId === 'string' && saved.bhInstallId.length >= 8) {
    installId = saved.bhInstallId
    return installId
  }
  const buf = new Uint8Array(8)
  crypto.getRandomValues(buf)
  installId = Array.from(buf, b => b.toString(36).padStart(2, '0')).join('').slice(0, 12)
  await chrome.storage.local.set({ bhInstallId: installId })
  return installId
}

function normalizeRule(raw) {
  const s = String(raw || '').trim()
  if (!s || s.length > 512 || /[\r\n\0]/.test(s)) return ''
  const lower = s.toLowerCase()
  if (lower.startsWith('http://') || lower.startsWith('https://')) return s
  const dom = lower.replace(/^\*\./, '').replace(/\/+$/, '')
  if (!dom || /[ /\\]/.test(dom)) return ''
  return dom
}

function isInternalURL(rawUrl) {
  const u = String(rawUrl || '').trim()
  if (!u || u === 'about:blank') return false
  const lower = u.toLowerCase()
  const prefixes = [
    'chrome://',
    'edge://',
    'chrome-extension://',
    'extension://',
    'devtools://',
    'view-source:',
    'brave://',
    'opera://',
    'vivaldi://',
    'about:',
  ]
  return prefixes.some(p => lower.startsWith(p))
}

function isURLBlocked(rawUrl) {
  const u = String(rawUrl || '').trim()
  if (!u || u === 'about:blank') return false
  if (isInternalURL(u)) return true
  const lower = u.toLowerCase()
  let parsed
  try {
    parsed = new URL(u)
  } catch {
    return false
  }
  const host = parsed.hostname.toLowerCase()
  if (panelPort > 0 && (host === '127.0.0.1' || host === 'localhost') && parsed.port === String(panelPort)) {
    return true
  }
  for (const rawRule of blockRules) {
    const r = normalizeRule(rawRule)
    if (!r) continue
    const rl = r.toLowerCase()
    if (rl.startsWith('http://') || rl.startsWith('https://')) {
      if (lower.startsWith(rl)) return true
      continue
    }
    if (host === rl || host.endsWith('.' + rl)) return true
  }
  return false
}

function isTabBlocked(tab) {
  if (!tab) return true
  if (blockedTabIds.has(tab.id)) return true
  return isURLBlocked(tab.url || tab.pendingUrl || '')
}

function withTimeout(promise, ms, label) {
  let timer
  return Promise.race([
    promise,
    new Promise((_, reject) => {
      timer = setTimeout(() => reject(new Error(label + ' timeout')), ms)
    }),
  ]).finally(() => clearTimeout(timer))
}

function sendWS(obj) {
  if (ws && ws.readyState === WebSocket.OPEN) {
    ws.send(JSON.stringify(obj))
  }
}

async function reportStats() {
  if (!ws || ws.readyState !== WebSocket.OPEN) return
  try {
    const tabs = await chrome.tabs.query({})
    let allowed = 0
    let blocked = 0
    for (const tab of tabs) {
      if (isTabBlocked(tab)) blocked++
      else allowed++
    }
    sendWS({
      method: 'stats',
      params: { totalTabs: tabs.length, allowedTabs: allowed, blockedTabs: blocked },
    })
  } catch {
    // 忽略瞬时查询异常
  }
}

async function detachTab(tabId, notify = true) {
  const entry = sessionsByTab.get(tabId)
  if (!entry) return
  sessionsByTab.delete(tabId)
  sessionsById.delete(entry.sessionId)
  try {
    await chrome.debugger.detach({ tabId })
  } catch {
    // 标签页可能已关闭或已脱离
  }
  if (notify) {
    sendWS({
      method: 'cdpEvent',
      params: {
        method: 'Target.detachedFromTarget',
        params: { sessionId: entry.sessionId, targetId: entry.targetId },
      },
    })
  }
}

async function detachAllTabs() {
  const ids = Array.from(sessionsByTab.keys())
  await Promise.all(ids.map(id => detachTab(id, false)))
}

async function enforceBlocklistOnAttached() {
  const ids = Array.from(sessionsByTab.keys())
  for (const tabId of ids) {
    try {
      const tab = await chrome.tabs.get(tabId)
      if (isTabBlocked(tab)) {
        await detachTab(tabId, true)
      }
    } catch {
      await detachTab(tabId, true)
    }
  }
}

async function attachSingleTab(tab) {
  if (!tab || typeof tab.id !== 'number') return null
  if (isTabBlocked(tab)) return null
  // 跳过被浏览器休眠/回收的标签页，避免 chrome.debugger.attach 挂起
  if (tab.discarded) return null

  const existing = sessionsByTab.get(tab.id)
  if (existing) {
    try {
      const info = await withTimeout(
        chrome.debugger.sendCommand({ tabId: tab.id }, 'Target.getTargetInfo'),
        ATTACH_TIMEOUT_MS,
        'getTargetInfo'
      )
      return {
        sessionId: existing.sessionId,
        targetId: info?.targetInfo?.targetId || existing.targetId,
        targetInfo: {
          ...(info?.targetInfo || {}),
          targetId: info?.targetInfo?.targetId || existing.targetId,
          type: 'page',
          title: info?.targetInfo?.title || tab.title || '',
          url: info?.targetInfo?.url || tab.url || '',
          attached: true,
          canAccessOpener: false,
          browserContextId: 'default',
        },
      }
    } catch {
      await detachTab(tab.id, false)
    }
  }

  try {
    await withTimeout(chrome.debugger.attach({ tabId: tab.id }, '1.3'), ATTACH_TIMEOUT_MS, 'attach')
    const info = await withTimeout(
      chrome.debugger.sendCommand({ tabId: tab.id }, 'Target.getTargetInfo'),
      ATTACH_TIMEOUT_MS,
      'getTargetInfo'
    )
    const targetId = info?.targetInfo?.targetId || `bh-target-${tab.id}`
    const sessionId = `bh-sess-${nextSessionSeq++}`
    const rec = { tabId: tab.id, targetId, sessionId, runtimeEnabled: false }
    sessionsByTab.set(tab.id, rec)
    sessionsById.set(sessionId, rec)
    return {
      sessionId,
      targetId,
      targetInfo: {
        ...(info?.targetInfo || {}),
        targetId,
        type: 'page',
        title: info?.targetInfo?.title || tab.title || '',
        url: info?.targetInfo?.url || tab.url || '',
        attached: true,
        canAccessOpener: false,
        browserContextId: 'default',
      },
    }
  } catch {
    try {
      await chrome.debugger.detach({ tabId: tab.id })
    } catch {
      // 忽略清理失败
    }
    return null
  }
}

async function handleAttachAll() {
  const tabs = await chrome.tabs.query({})
  const results = await Promise.all(tabs.map(tab => attachSingleTab(tab)))
  const targets = results.filter(Boolean)
  void reportStats()
  return { targets }
}

async function handleGetTargets() {
  const tabs = await chrome.tabs.query({})
  const targetInfos = []
  for (const tab of tabs) {
    if (isTabBlocked(tab) || tab.discarded) continue
    const existing = sessionsByTab.get(tab.id)
    targetInfos.push({
      targetId: existing?.targetId || `bh-target-${tab.id}`,
      type: 'page',
      title: tab.title || '',
      url: tab.url || '',
      attached: Boolean(existing),
      canAccessOpener: false,
      browserContextId: 'default',
    })
  }
  return { targetInfos }
}

async function handleCreateTarget(params) {
  const targetUrl = params?.url || 'about:blank'
  if (isURLBlocked(targetUrl)) {
    throw new Error('目标地址已被 Browser Hub 黑名单屏蔽')
  }
  // 默认后台新建标签页，不抢用户焦点
  const tab = await chrome.tabs.create({ url: targetUrl, active: false })
  const attached = await attachSingleTab(tab)
  if (!attached) {
    try {
      await chrome.tabs.remove(tab.id)
    } catch {}
    throw new Error('无法附着到新建标签页')
  }
  void reportStats()
  return attached
}

async function handleCloseTarget(params) {
  const targetId = params?.targetId
  if (!targetId) throw new Error('missing targetId')
  for (const [tabId, rec] of sessionsByTab.entries()) {
    if (rec.targetId === targetId) {
      await detachTab(tabId, true)
      await chrome.tabs.remove(tabId)
      void reportStats()
      return { success: true }
    }
  }
  return { success: false }
}

async function handleActivateTarget(params) {
  const targetId = params?.targetId
  for (const [tabId, rec] of sessionsByTab.entries()) {
    if (rec.targetId === targetId) {
      await chrome.tabs.update(tabId, { active: true })
      return {}
    }
  }
  return {}
}

async function handleCDPCommand(sessionId, params) {
  const method = params?.method
  const cmdParams = params?.params
  if (!method) throw new Error('missing CDP method')
  if (!sessionId) {
    return {}
  }
  const rec = sessionsById.get(sessionId)
  if (!rec) {
    throw new Error('Target session not found or detached')
  }
  // 执行前再次核验黑名单，确保运行中新增规则立即生效
  const tab = await chrome.tabs.get(rec.tabId).catch(() => null)
  if (!tab || isTabBlocked(tab)) {
    await detachTab(rec.tabId, true)
    throw new Error('当前标签页已被 Browser Hub 黑名单屏蔽')
  }
  if (method === 'Page.navigate' && cmdParams?.url && isURLBlocked(cmdParams.url)) {
    throw new Error('目标地址已被 Browser Hub 黑名单屏蔽')
  }
  // Playwright 初始化每个 Page 时会调用页面级 Target.setAutoAttach；扩展层直接返回空对象避免子帧挂起
  if (method === 'Target.setAutoAttach') {
    return {}
  }
  // 复用已附着会话（如多客户端并发或旧会话未卸载完成）时，先 Runtime.disable 再 Runtime.enable，
  // 确保 Chromium 重新触发 Runtime.executionContextCreated，防止 evaluate() 永久等待主上下文。
  if (method === 'Runtime.enable' && rec.runtimeEnabled) {
    try {
      await withTimeout(chrome.debugger.sendCommand({ tabId: rec.tabId }, 'Runtime.disable'), 3000, 'Runtime.disable')
    } catch {
      // 忽略 disable 瞬时失败，继续尝试 enable
    }
  }
  const result = await withTimeout(
    chrome.debugger.sendCommand({ tabId: rec.tabId }, method, cmdParams || undefined),
    CMD_TIMEOUT_MS,
    method
  )
  if (method === 'Runtime.enable') {
    rec.runtimeEnabled = true
  } else if (method === 'Runtime.disable') {
    rec.runtimeEnabled = false
  }
  return result || {}
}

async function handleServerMessage(msg) {
  if (msg.method === 'pong') return
  if (msg.method === 'blocklist') {
    const p = msg.params || {}
    if (Array.isArray(p.rules)) {
      blockRules = p.rules
      await chrome.storage.local.set({ bhBlockRules: blockRules })
    }
    if (typeof p.panelPort === 'number' && p.panelPort > 0) {
      panelPort = p.panelPort
      await chrome.storage.local.set({ bhPanelPort: panelPort })
    }
    if (typeof p.stableKey === 'string' && p.stableKey) {
      stableKey = p.stableKey
    }
    await enforceBlocklistOnAttached()
    void reportStats()
    return
  }

  if (!msg.id) return
  try {
    let result = {}
    switch (msg.method) {
      case 'attachAll':
        result = await handleAttachAll()
        break
      case 'getTargets':
        result = await handleGetTargets()
        break
      case 'createTarget':
        result = await handleCreateTarget(msg.params)
        break
      case 'closeTarget':
        result = await handleCloseTarget(msg.params)
        break
      case 'activateTarget':
        result = await handleActivateTarget(msg.params)
        break
      case 'cdpCommand':
        result = await handleCDPCommand(msg.sessionId, msg.params)
        break
      case 'clientIdle':
        await detachAllTabs()
        result = { detached: true }
        break
      default:
        throw new Error('unknown extension method: ' + msg.method)
    }
    sendWS({ id: msg.id, result })
  } catch (err) {
    sendWS({ id: msg.id, error: err instanceof Error ? err.message : String(err) })
  }
}

function scheduleReconnect() {
  if (reconnectTimer) return
  reconnectTimer = setTimeout(() => {
    reconnectTimer = null
    void connect()
  }, 3000)
}

async function connect() {
  if (connecting || (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING))) {
    return
  }
  connecting = true
  try {
    const id = await ensureInstallId()
    const browser = detectBrowser()
    const url = `ws://${RELAY_HOST}:${RELAY_PORT}/extension?browser=${encodeURIComponent(browser)}&installId=${encodeURIComponent(id)}&version=${encodeURIComponent(EXT_VERSION)}`
    const socket = new WebSocket(url)
    socket.onopen = () => {
      connecting = false
      ws = socket
      clearInterval(pingTimer)
      pingTimer = setInterval(() => {
        if (ws && ws.readyState === WebSocket.OPEN) {
          sendWS({ method: 'ping' })
        }
      }, 20000)
      void reportStats()
    }
    socket.onmessage = ev => {
      let msg
      try {
        msg = JSON.parse(String(ev.data))
      } catch {
        return
      }
      void handleServerMessage(msg)
    }
    socket.onclose = () => {
      connecting = false
      if (ws === socket) {
        ws = null
        clearInterval(pingTimer)
        pingTimer = null
        void detachAllTabs()
      }
      scheduleReconnect()
    }
    socket.onerror = () => {
      connecting = false
      try {
        socket.close()
      } catch {}
    }
  } catch {
    connecting = false
    scheduleReconnect()
  }
}

// 转发 chrome.debugger 事件到 Browser Hub 中继
chrome.debugger.onEvent.addListener((source, method, params) => {
  if (!source?.tabId) return
  const rec = sessionsByTab.get(source.tabId)
  if (!rec) return
  sendWS({
    method: 'cdpEvent',
    params: { method, params: params || {}, sessionId: rec.sessionId },
  })
})

chrome.debugger.onDetach.addListener(source => {
  if (!source?.tabId) return
  const rec = sessionsByTab.get(source.tabId)
  if (!rec) return
  sessionsByTab.delete(source.tabId)
  sessionsById.delete(rec.sessionId)
  sendWS({
    method: 'cdpEvent',
    params: {
      method: 'Target.detachedFromTarget',
      params: { sessionId: rec.sessionId, targetId: rec.targetId },
    },
  })
})

chrome.tabs.onRemoved.addListener(tabId => {
  blockedTabIds.delete(tabId)
  if (sessionsByTab.has(tabId)) {
    void detachTab(tabId, true)
  }
  void reportStats()
})

chrome.tabs.onUpdated.addListener((tabId, changeInfo, tab) => {
  if (changeInfo.url) {
    if (sessionsByTab.has(tabId) && isTabBlocked(tab)) {
      void detachTab(tabId, true)
    }
    void reportStats()
  }
})

chrome.tabs.onCreated.addListener(() => {
  void reportStats()
})

// 与 popup.js 交互：查询状态、切换当前标签页屏蔽、增删域名黑名单
chrome.runtime.onMessage.addListener((req, _sender, sendResponse) => {
  ;(async () => {
    await ensureInstallId()
    const [activeTab] = await chrome.tabs.query({ active: true, currentWindow: true })
    if (req?.type === 'getState') {
      let host = ''
      try {
        if (activeTab?.url) host = new URL(activeTab.url).hostname.toLowerCase()
      } catch {}
      sendResponse({
        connected: Boolean(ws && ws.readyState === WebSocket.OPEN),
        stableKey: stableKey || `bh:${detectBrowser()}:${installId}`,
        panelUrl: `http://127.0.0.1:${panelPort}/`,
        rules: blockRules,
        activeTab: activeTab
          ? {
              id: activeTab.id,
              title: activeTab.title || '',
              url: activeTab.url || '',
              host,
              internal: isInternalURL(activeTab.url || ''),
              tabBlocked: blockedTabIds.has(activeTab.id),
              urlBlocked: isURLBlocked(activeTab.url || ''),
              blocked: isTabBlocked(activeTab),
            }
          : null,
      })
      return
    }
    if (req?.type === 'toggleTabBlock' && activeTab) {
      if (blockedTabIds.has(activeTab.id)) {
        blockedTabIds.delete(activeTab.id)
      } else {
        blockedTabIds.add(activeTab.id)
        await detachTab(activeTab.id, true)
      }
      void reportStats()
      sendResponse({ ok: true })
      return
    }
    if (req?.type === 'addRule') {
      const rule = normalizeRule(req.rule)
      if (!rule) {
        sendResponse({ ok: false, error: '规则格式无效' })
        return
      }
      if (!blockRules.includes(rule)) {
        blockRules = [...blockRules, rule].sort()
        await chrome.storage.local.set({ bhBlockRules: blockRules })
      }
      sendWS({ method: 'blocklistAdd', params: { rule } })
      await enforceBlocklistOnAttached()
      void reportStats()
      sendResponse({ ok: true })
      return
    }
    if (req?.type === 'removeRule') {
      const rule = normalizeRule(req.rule)
      blockRules = blockRules.filter(r => normalizeRule(r) !== rule)
      await chrome.storage.local.set({ bhBlockRules: blockRules })
      sendWS({ method: 'blocklistRemove', params: { rule } })
      void reportStats()
      sendResponse({ ok: true })
      return
    }
    if (req?.type === 'reconnect') {
      void connect()
      sendResponse({ ok: true })
      return
    }
    sendResponse({ ok: false })
  })()
  return true
})

// MV3 Service Worker 保活：每分钟检查并重连
chrome.alarms.create(KEEPALIVE_ALARM, { periodInMinutes: 1 })
chrome.alarms.onAlarm.addListener(alarm => {
  if (alarm.name === KEEPALIVE_ALARM) {
    void connect()
  }
})

chrome.runtime.onStartup.addListener(() => {
  void connect()
})
chrome.runtime.onInstalled.addListener(() => {
  void connect()
})

void connect()
