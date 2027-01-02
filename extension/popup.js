'use strict'

const $ = id => document.getElementById(id)

function send(msg) {
  return new Promise(resolve => chrome.runtime.sendMessage(msg, resolve))
}

async function render() {
  const s = await send({ type: 'getState' })
  if (!s) return

  $('conn').textContent = s.connected ? '已连上本机服务' : '未连接 · 点击重试'
  $('conn').className = 'badge ' + (s.connected ? 'ok' : 'warn')
  $('conn').style.cursor = s.connected ? 'default' : 'pointer'
  $('conn').onclick = s.connected ? null : async () => { await send({ type: 'reconnect' }); setTimeout(render, 600) }

  $('openPanel').href = s.panelUrl || 'http://127.0.0.1:19989/'
  $('keyHint').textContent = s.stableKey ? '标识 …' + s.stableKey.slice(-6) : ''

  const tab = s.activeTab
  if (!tab) {
    $('tabUrl').textContent = '无活动标签页'
    $('tabBadge').textContent = ''
    $('toggleDomain').disabled = true
    $('toggleTab').disabled = true
  } else {
    $('tabUrl').textContent = tab.url || tab.title || '空白页'
    if (tab.internal) {
      $('tabBadge').textContent = '内置保护屏蔽'
      $('tabBadge').className = 'badge block'
      $('toggleDomain').disabled = true
      $('toggleTab').disabled = true
    } else if (tab.blocked) {
      $('tabBadge').textContent = tab.tabBlocked ? '已屏蔽（当前页）' : '黑名单已屏蔽'
      $('tabBadge').className = 'badge block'
      const domainInRules = tab.host && s.rules.includes(tab.host)
      $('toggleDomain').disabled = !tab.host
      $('toggleDomain').textContent = domainInRules ? '取消屏蔽域名' : '屏蔽当前域名'
      $('toggleDomain').className = domainInRules ? 'danger' : 'primary'
      $('toggleDomain').onclick = async () => {
        await send({ type: domainInRules ? 'removeRule' : 'addRule', rule: tab.host })
        render()
      }
      $('toggleTab').disabled = false
      $('toggleTab').textContent = tab.tabBlocked ? '恢复当前页' : '仅屏蔽当前页'
      $('toggleTab').onclick = async () => {
        await send({ type: 'toggleTabBlock' })
        render()
      }
    } else {
      $('tabBadge').textContent = '已允许 Agent 访问'
      $('tabBadge').className = 'badge ok'
      $('toggleDomain').disabled = !tab.host
      $('toggleDomain').textContent = tab.host ? '屏蔽 ' + tab.host : '屏蔽当前域名'
      $('toggleDomain').className = 'primary'
      $('toggleDomain').onclick = async () => {
        await send({ type: 'addRule', rule: tab.host })
        render()
      }
      $('toggleTab').disabled = false
      $('toggleTab').textContent = '仅屏蔽当前页'
      $('toggleTab').onclick = async () => {
        await send({ type: 'toggleTabBlock' })
        render()
      }
    }
  }

  const rules = s.rules || []
  $('ruleCount').textContent = rules.length ? rules.length + ' 条' : '默认全放行'
  const list = $('rules')
  if (!rules.length) {
    const empty = document.createElement('div')
    empty.className = 'muted'
    empty.textContent = '暂无自定义黑名单（浏览器内部页与管理中台默认屏蔽）'
    list.replaceChildren(empty)
  } else {
    list.replaceChildren(...rules.map(rule => {
      const row = document.createElement('div')
      row.className = 'rule'
      const span = document.createElement('span')
      span.textContent = rule
      const btn = document.createElement('button')
      btn.className = 'danger'
      btn.textContent = '移除'
      btn.onclick = async () => {
        await send({ type: 'removeRule', rule })
        render()
      }
      row.append(span, btn)
      return row
    }))
  }
}

$('addForm').onsubmit = async e => {
  e.preventDefault()
  const val = $('ruleInput').value.trim()
  if (!val) return
  const res = await send({ type: 'addRule', rule: val })
  if (res?.ok) {
    $('ruleInput').value = ''
    render()
  }
}

render()
