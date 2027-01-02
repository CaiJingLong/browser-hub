# Browser Hub

[![Release](https://img.shields.io/github/v/release/CaiJingLong/browser-hub)](https://github.com/CaiJingLong/browser-hub/releases/latest)
[![CI](https://github.com/CaiJingLong/browser-hub/actions/workflows/ci.yml/badge.svg)](https://github.com/CaiJingLong/browser-hub/actions/workflows/ci.yml)
[![Optional integrations](https://github.com/CaiJingLong/browser-hub/actions/workflows/integrations.yml/badge.svg)](https://github.com/CaiJingLong/browser-hub/actions/workflows/integrations.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Platforms](https://img.shields.io/badge/Platform-macOS%20%7C%20Windows%20%7C%20Linux-lightgrey.svg)](INSTALL.zh-CN.md)

[安装指南](INSTALL.zh-CN.md) · [English](README.md) · [更新日志](CHANGELOG.md) · [架构设计](docs/architecture.md) · [依赖说明](docs/dependencies.md) · [安全边界](SECURITY.md)

Browser Hub 在本机为 AI Agent、Playwright 脚本与各类 CDP 客户端管理多套持久化浏览器配置。你可以让 Agent 在独立的 Edge / Chrome / Chromium 中后台工作，遇到登录或验证码等手动步骤时切换成可见窗口，处理完再切回无头模式；需要借用日常浏览器登录态时，也可通过显式配对的 `daily` 通道零共享起手新建受控标签页，或按需共享指定已有标签页，全程无需复制个人配置目录。

## 核心能力

- **持久化独立实例**：每套配置独立存放于 `~/.browser-hub/profiles/<名称>`，Cookie 与登录态互不干扰，由轻量级本地 Go 守护进程（`bh`）统一管理。
- **无头 / 有头随时切换**：`bh start` 后台无头运行，`bh show` 弹出可见窗口完成人工操作，`bh hide` 切回无头继续执行。
- **标准原生 CDP**：`bh cdp <名称>` 直接返回本机 CDP WebSocket 地址，开箱适配 Playwright、Puppeteer 等任意客户端。
- **日常浏览器零共享起手（`daily`）**：配对日常浏览器一次后，平时保持 `0` 个共享标签页让原有个人页面全程隔离不可见；客户端可通过 `context.newPage()` 直接新建受控标签页复用登录态，任务结束只关闭自建标签页。
- **本地中文管理中台**：运行 `bh ui` 即可管理实例启停、模式切换、CDP 地址复制、配置设置与日常浏览器配对。
- **按需组合**：核心仅单个二进制文件、不依赖 Node.js；[Agent Skill](skills/browser-hub/SKILL.md) 与 [MCP 适配器](mcp/) 均为独立可选项。

## 一句话交给 Agent 安装

> 请阅读 https://github.com/CaiJingLong/browser-hub/blob/main/INSTALL.zh-CN.md ，先只读检查这台电脑，告诉我已有的组件，询问我需要安装哪些内容、是否登录自启。等我选择后，只安装并验证我选中的部分。

[安装指南](INSTALL.zh-CN.md) 包含各系统的下载、编译、临时运行、自启和卸载步骤。核心提供 CLI、服务和管理页面。独立浏览器可直接使用原生 CDP。Skill、MCP、日常浏览器连接分别按需选择。

如果只想给当前用户的 Codex 安装 [Skill](https://github.com/CaiJingLong/browser-hub/tree/main/skills/browser-hub)，可以使用下面的 [Skills CLI](https://github.com/vercel-labs/skills) 命令。仅限当前项目时去掉 `-g`。

```sh
npx -y skills@1.13.1 add CaiJingLong/browser-hub --skill browser-hub -g -a codex -y
```

其他客户端可将 `codex` 换成 Skills CLI 支持的 Agent 名。安装后可直接说「用 $browser-hub 检查服务和 agent 实例」「把刷新间隔改成 30 秒」或「检查新版，暂不升级」。需要手动操作时让 Agent 把指定实例切到有头模式，处理完再切回无头。

要让某个 Agent 默认使用 Browser Hub，可以把下面这段话加入它的用户级提示词。希望继续使用原生控制的 Agent（例如使用 Computer Use 的 Codex）可保留原设置。多个 Agent 共用技能目录时，建议只在目标客户端的专属目录安装或链接[共享 Skill](skills/browser-hub/SKILL.md#choose-and-control-a-browser)。

> 公开信息优先使用原生搜索。需要操作网页或查看动态渲染结果时，除非我另有指定，否则按 browser-hub Skill 的流程优先使用 Browser Hub。仅在我要求使用日常登录态或已有标签页时连接日常浏览器。

## 打开管理中台

服务启动后运行 `bh ui`，在默认浏览器中打开中文管理页面。页面可新建、启停独立实例，切换有头与无头模式，复制 CDP 地址，以及配对或取消配对日常浏览器。停止的实例可从原目录重新启动。切换模式会重启浏览器，请先保存工作。

![管理中台截图](docs/dashboard.png)

默认管理地址为 [127.0.0.1:19989](http://127.0.0.1:19989/)。服务运行后可直接在本机浏览器打开或收藏该地址（也可运行 `bh ui` 打开），同源页面会自动获取并续签本机会话 token，服务重启后直接刷新即可继续使用，无需回到终端重新授权。`bh ui --print` 会打印带令牌的链接，请勿分享。

- 「设置」可调整管理端口、刷新频率、新建实例的默认模式。保存后自动跳转到新端口。若端口被占用，保留原地址并尽可能显示进程名和 PID。不会自动结束进程。Playwriter 中继仍使用 19988。
- 「配对浏览器」可为各实例备注、置顶。若难以区分，在目标浏览器中对要共享的普通网页点击 Playwriter 图标，再回到管理页查看「新增共享」。只选择已确认的实例。请勿共享管理页。
- 管理设置和备注保存在 `~/.browser-hub/browsers.json`。点击问号查看操作指南，页脚可进入 GitHub 或检查更新。

## 安装包与版本检查

运行 `bh version` 查看版本，`bh update` 或 `bh update --check` 检查 [GitHub Releases](https://github.com/CaiJingLong/browser-hub/releases)。检查不会安装或重启服务。无对应发布标签的源码构建会在 Git 可用时回退比较 main 的提交。

从[安装指南](INSTALL.zh-CN.md) 选择发布包或源码。启用登录自启后只启动服务，浏览器按需启动。各平台的核心包不含 Skill 或 MCP 适配器。

## 用独立浏览器跑通 CDP

以下命令假设服务已经启动，且 `bh` 在 PATH 上。已有实例执行 `start` 时保持当前模式。名称以小写字母开头，最多 40 个字符，允许小写字母、数字、下划线和连字符。`daily` 为保留名称。

```sh
bh start agent
bh status agent
bh cdp agent
```

`bh cdp agent` 输出标准 CDP WebSocket 地址，交给 Playwright、Puppeteer 或其他客户端使用。`bh status agent` 中的 HTTP 地址可以追加 `/json/version` 或 `/json/list`。每次重启后重新查询地址。

| 命令 | 作用 |
| --- | --- |
| `bh list` | 查看运行中的受管浏览器 |
| `bh start work` | 启动另一套独立的浏览器配置 |
| `bh show agent` | 使用原目录重启为有窗口的浏览器 |
| `bh hide agent` | 使用原目录重启为无头浏览器 |
| `bh stop agent` | 停止浏览器，保留数据 |
| `bh extensions` | 列出本机 Playwriter 中继已连接的浏览器标识 |
| `bh relay [status\|start\|stop]` | 查看、启动或停止由 Browser Hub 托管的本机 Playwriter 中继 |
| `bh relay detect` | 检测本机可用 Playwriter 包（独立目录 / bun / npm / pnpm / yarn / PATH） |
| `bh relay install [版本]` | 在 `~/.browser-hub/relay` 独立安装或更新指定版本的 `playwriter` |
| `bh relay use auto\|managed\|路径` | 在自动、独立管理包与系统/自定义路径之间切换来源 |
| `bh-mcp agent` | 调用单独安装的 stdio MCP 适配器 |

每套配置位于用户主目录的 `.browser-hub/profiles/<名称>`。已持久化的网页数据会保留，未提交的表单、页面内存与旧连接可能丢失。切换前先保存工作并结束 Agent 当前操作。锁屏期间可运行无头实例，手动操作窗口仍需解锁。

## 核心配置

| 变量 | 用途 |
| --- | --- |
| `BROWSER_HUB_HOME` | 自管前台服务与客户端使用同一绝对路径。随附的登录脚本使用默认的 `~/.browser-hub`。 |
| `BROWSER_HUB_BROWSER` | 服务启动浏览器时使用的可执行文件绝对路径。默认 macOS 和 Windows 优先 Edge，Linux 优先 Google Chrome。 |
| `BROWSER_HUB_DAILY_KEY` | 服务侧覆盖日常浏览器配对，未设置时使用本机保存的选择。 |
| `BROWSER_HUB_MCP` | 兼容入口 `bh mcp NAME` 指定外部适配器的绝对路径。 |
| `BROWSER_HUB_PLAYWRITER` | 可选：固定指定 `playwriter` 可执行文件绝对路径（同时作用于 `bh serve` 中继托管与 MCP 适配器）；未设置时按 `browsers.json` 选择独立管理包或系统已安装包。 |

## 接入其他 Agent

支持原生 CDP 的客户端可以直接使用 `bh cdp agent`。只有需要 MCP 时，才按[安装指南](INSTALL.zh-CN.md) 安装独立的 `bh-mcp` 与 Playwriter CLI，再按 [MCP 配置示例](README.md#optional-playwriter-adapter) 给选定的客户端配置绝对路径。旧的 `bh mcp NAME` 命令会转发给 PATH 上的 `bh-mcp` 或环境变量 `BROWSER_HUB_MCP` 指定的可执行文件，不会自动安装。

MCP 提供 `browser_status` 和 `browser_execute`。每个连接绑定一个浏览器，切换模式后需要重新连接。多个 Agent 使用相同名称时共享浏览器数据，账号需要隔离时请使用不同名称。

## 接入日常浏览器（daily）

### 推荐方式：内置 Browser Hub 原生扩展（黑名单默认放行、零外部依赖）

`bh serve` 内置了纯 Go 的本地扩展中继（`127.0.0.1:19987`），无需安装 Node.js 或 Playwriter，也不向网页注入任何悬浮工具条：

1. 执行 `bh extension path`（或在 `bh ui` 中点击「复制扩展路径」）获取本机内置 MV3 扩展目录（`extension/`）。
2. 在日常 Edge / Chrome 打开 `edge://extensions`（或 `chrome://extensions`），开启「开发者模式」，点击「加载解压缩的扩展」并选中该目录。
3. 在 `bh ui` 点击「配对浏览器」（或运行 `bh extensions` 与 `bh pair <StableKey>`）即可将日常浏览器绑定为 `daily`（托管实例如 `agent` 会被自动排除，防止误配）。
4. **黑名单模式**：除浏览器内部页（`edge://`、`chrome://` 等）和 Browser Hub 管理页始终默认屏蔽外，其余普通网页默认允许 Agent 访问；需要屏蔽隐私站点时，可在扩展弹窗一键屏蔽当前域名/当前页，或在 `bh ui`「黑名单」与 CLI（`bh blocklist list|add|remove`）统一管理。
5. **按需懒附着**：平时无 Agent 连接时不挂载 `chrome.debugger`（无黄色调试条、不会因休眠标签页卡死握手）；Agent 接入时按需附着且具备单页超时保护，断开后自动卸载 debugger。

### 兼容方式：Playwriter 扩展与中继

如需继续沿用既有 Playwriter 扩展（白名单共享模式），Browser Hub 仍保持完整兼容：

在日常 Edge / Chrome 中审核并安装 [Playwriter 扩展](https://chromewebstore.google.com/detail/playwriter/jfeammnjpkecdekppnclgkkffahnhfhe)。日常连接可独立使用，不要求安装 MCP。

Playwriter 中继支持由 Browser Hub 直接管理，也支持复用系统已有安装，按需任选其一：

- **Browser Hub 独立管理（版本独立可控）**：在 `bh ui` 的「设置 → 日常浏览器（Playwriter 中继）」中一键安装/更新，或执行 `bh relay install [版本号]`，包将独立存放在 `~/.browser-hub/relay/`（与 `browsers.json`、`profiles/` 同级），不污染全局环境；不再需要时可随时用「移除独立包」或 `bh relay remove` 释放空间。
- **复用系统包管理器已安装的包（省空间）**：内置上游包检测服务会自动扫描 `bun`、`npm`、`pnpm`、`yarn` 与 `PATH` 中的 `playwriter` 并读取版本号（执行 `bh relay detect` 或在设置页点击「重新检测」）。可在设置页下拉选择任意已检测来源、选「自动选择」（优先独立包，其次系统包），或手动指定绝对路径（`bh relay use <auto|managed|路径>`）。
- **UI 控启与随服务自启**：在 `bh ui` 的「日常浏览器」卡片右上角可直接点击「启动中继 / 停止中继」（或运行 `bh relay start|stop|status`），并在「设置」中勾选「随 Browser Hub 启动时自动开启中继」（写入 `browsers.json`），无需额外配置第二个系统自启项。若 `127.0.0.1:19988` 已有外部中继运行，Browser Hub 会直接复用且不会停止外部进程。

在 `bh ui` 中点击「配对浏览器」或运行 `bh extensions` 确认目标扩展标识。若同时连接了多个浏览器实例难以区分，可先打开配对窗口再在任意普通网页点击扩展图标，根据新增共享数、备注和尾号核对目标（完成配对后可取消该页共享，保持零共享状态）。确认后在界面配对或执行 `bh pair <StableKey>`，再用 `bh status daily` 或 `bh cdp daily` 验证。选择结果保存在服务数据目录下的 `daily.key`，无需重启。配对完成且扩展在线后，支持两种使用方式：

- **零共享起手（仅需借用日常登录态时推荐）**：平时无需把自己的个人标签页共享出来（共享目标数为 `0`）。客户端连接 `bh cdp daily` 后可直接调用 `context.newPage()` 新建受控标签页，自动复用日常浏览器的 Cookie 与登录态，同时保持你原有未共享标签页全程隔离不可见；任务完成后只关闭新建的标签页即可。
- **按需共享现有页**：仅当需要客户端查看或接着操作你当前正在浏览的某个页面时，再点击该标签页的 Playwriter 扩展图标进行共享。

```js
import { chromium } from 'playwright'
import { execFileSync } from 'node:child_process'

const endpoint = execFileSync('bh', ['cdp', 'daily'], { encoding: 'utf8' }).trim()
const browser = await chromium.connectOverCDP(endpoint)
const page = await browser.contexts()[0].newPage()
try {
  await page.goto('https://github.com/notifications', { waitUntil: 'domcontentloaded' })
  console.log(await page.title())
} finally {
  await page.close()    // 仅关闭本次新建的受控标签页
  await browser.close() // 断开 CDP 连接，不会关闭日常浏览器
}
```

`bh unpair` 仅移除保存的选择。正因零共享前提下只要扩展在线且已配对仍可新建复用日常登录态的标签页，若要彻底收回访问权限，还需在浏览器中断开或停用 Playwriter 扩展。

如需固定日常浏览器，可在服务环境中设置 `BROWSER_HUB_DAILY_KEY`，它优先于保存的选择，设置后无法在管理页面更改配对。可选的 `BROWSER_HUB_BROWSER` 指定浏览器可执行文件绝对路径。macOS 安装或重新安装时传入环境变量。Linux 写入 `~/.config/browser-hub/service.env`，一行一个 `变量名=值`，执行 `systemctl --user restart browser-hub`。Windows 设置用户环境变量后注销并重新登录。

日常浏览器不受启停命令控制。中继只支持部分 CDP 功能，浏览器仍可能显示调试提示条。配对标识只用于选择浏览器。仅在可信单用户环境下运行，不要把本机调试端口或浏览器数据共享到网络。

[按组件卸载](INSTALL.zh-CN.md) 时保留浏览器数据目录。项目使用 [MIT 许可证](LICENSE)。
