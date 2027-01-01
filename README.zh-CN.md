# Browser Hub

[English](README.md) · [架构设计](docs/architecture.md) · [依赖说明](docs/dependencies.md) · [安全边界](SECURITY.md)

Browser Hub 在本机管理多套持久化浏览器配置。你可以让 Agent 在独立的 Edge 中后台工作，遇到需要手动处理的步骤时打开窗口，处理完再切回无头模式。日常浏览器需要单独配对。

## 一句话交给 Agent 安装

> 请把 https://github.com/CaiJingLong/browser-hub/tree/main/skills/browser-hub 中的 browser-hub Skill 安装到当前 Agent，立即读取 SKILL.md 并按本机系统安装或复用 Browser Hub，启用当前用户登录自启，启动独立无头实例 agent，验证本机 CDP 和重启后数据保留，报告版本、安装路径和自启状态。不要配对日常浏览器或改动其他 Agent。

也可以用 [Skills CLI](https://github.com/vercel-labs/skills) 单独为 Codex 安装 [Skill](skills/browser-hub/SKILL.md)。这条终端命令只安装 Skill，服务由 Agent 按需部署。

```sh
npx -y skills@1.13.1 add CaiJingLong/browser-hub --skill browser-hub -g -a codex -y
```

其他客户端可将 `codex` 换成 Skills CLI 支持的 Agent 名。安装后可直接说「用 $browser-hub 检查服务和 agent 实例」「把刷新间隔改成 30 秒」或「检查新版，暂不升级」。需要手动操作时让 Agent 把指定实例切到有头模式，处理完再切回无头。

## 打开管理中台

服务启动后运行 `bh ui`，在默认浏览器中打开中文管理页面。页面可新建、启停独立实例，切换有头与无头模式，复制 CDP 地址，以及配对或取消配对日常浏览器。停止的实例可从原目录重新启动。切换模式会重启浏览器，请先保存工作。

![管理中台截图](docs/dashboard.png)

默认管理地址为 [127.0.0.1:19989](http://127.0.0.1:19989/)。首次使用请运行 `bh ui` 授权，之后可在同一浏览器中打开收藏的地址。授权有效期 8 小时，服务重启后需重新授权。`bh ui --print` 会打印私有链接，请勿分享。每次调用会更新授权。

- 「设置」可调整管理端口、刷新频率、新建实例的默认模式。保存后自动跳转到新端口。若端口被占用，保留原地址并尽可能显示进程名和 PID。不会自动结束进程。Playwriter 中继仍使用 19988。
- 「配对浏览器」可为各实例备注、置顶。若难以区分，在目标浏览器中对要共享的普通网页点击 Playwriter 图标，再回到管理页查看「新增共享」。只选择已确认的实例。请勿共享管理页。
- 管理设置和备注保存在 `~/.browser-hub/browsers.json`。点击问号查看操作指南，页脚可进入 GitHub 或检查更新。

## 安装包与版本检查

运行 `bh version` 查看版本，`bh update` 或 `bh update --check` 检查 [GitHub Releases](https://github.com/CaiJingLong/browser-hub/releases)。检查不会安装或重启服务。首次发布前，源码构建会在 Git 可用时比较 main 的提交。

从发布页下载与系统和 CPU 匹配的压缩包，按 SHA256SUMS 校验，解压后直接运行下表中的安装命令，无需编译。Intel、AMD 64 位选 amd64，Apple 芯片或其他 ARM64 设备选 arm64。升级前保存工作并停止受管浏览器，再用新版安装脚本重新安装。

## 用独立浏览器跑通 CDP

安装 Go 1.26 或更新版本及 Edge、Chromium 或 Chrome。在仓库根目录执行 `go test ./...`。下面是各平台的命令速查。安装脚本均支持 `install`、`status` 和 `uninstall`。使用普通用户运行，启动服务后再按需打开浏览器。

| 系统 | 编译 | 安装并启用登录自启 | 命令路径 |
| --- | --- | --- | --- |
| macOS | `make build` | `scripts/launchagent.sh install` | `~/.local/bin/bh` |
| Linux | `make build` | `scripts/systemd.sh install` | `~/.local/bin/bh` |
| Windows PowerShell | `go build -trimpath -o bin/bh.exe ./cmd/bh` | `.\scripts\task.ps1 install` | `$env:LOCALAPPDATA\BrowserHub\bh.exe` |

把命令所在目录加入 PATH，或使用绝对路径。macOS 和 Windows 优先选择 Edge，Linux 优先选择 Google Chrome。需要指定浏览器时，在服务环境中设置 `BROWSER_HUB_BROWSER` 为可执行文件的绝对路径。没有服务管理器时用 `bh serve` 在前台运行，另开终端操作。Linux 有头模式需要可用的图形会话。更新或卸载服务前先保存工作。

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
| `bh mcp agent` | 启动绑定到指定浏览器的 stdio MCP 适配器 |

每套配置位于用户主目录的 `.browser-hub/profiles/<名称>`。已持久化的网页数据会保留，未提交的表单、页面内存与旧连接可能丢失。切换前先保存工作并结束 Agent 当前操作。锁屏期间可运行无头实例，手动操作窗口仍需解锁。

## 接入其他 Agent

原生 CDP 路径不依赖扩展。需要 MCP 时另行安装 [Playwriter](https://github.com/remorses/playwriter)，本项目测试版本为 `0.17.0`。先启动浏览器，再按 [MCP 配置示例](README.md#optional-playwriter-adapter) 为客户端填入两个可执行文件的绝对路径。

MCP 提供 `browser_status` 和 `browser_execute`。每个连接绑定一个浏览器，切换模式后需要重新连接。多个 Agent 使用相同名称时共享浏览器数据，账号需要隔离时请使用不同名称。

## 接入日常 Edge

在日常 Edge 安装 [Playwriter 扩展](https://chromewebstore.google.com/detail/playwriter/jfeammnjpkecdekppnclgkkffahnhfhe)，按需用 `playwriter serve --host 127.0.0.1` 启动本机中继。在要共享的页面点击扩展图标，用 `bh extensions` 确认对应的 `StableKey`。如果难以辨认，先断开其他扩展实例。

在 `bh ui` 中点击「配对浏览器」，核对扩展标识和共享目标数后确认。也可用 `bh pair <StableKey>`，通过 `bh status daily` 或 `bh cdp daily` 验证。选择结果保存在服务数据目录下的 `daily.key`，无需重启。显示已连接只表示扩展就绪，仍需在扩展中选择共享页面。`bh unpair` 移除保存的选择。要撤销现有连接，还需断开扩展。

如需固定日常浏览器，可在服务环境中设置 `BROWSER_HUB_DAILY_KEY`，它优先于保存的选择，设置后无法在管理页面更改配对。可选的 `BROWSER_HUB_BROWSER` 指定浏览器可执行文件绝对路径。macOS 安装或重新安装时传入环境变量。Linux 写入 `~/.config/browser-hub/service.env`，一行一个 `变量名=值`，执行 `systemctl --user restart browser-hub`。Windows 设置用户环境变量后注销并重新登录。

日常浏览器不受启停命令控制。中继只支持部分 CDP 功能，浏览器仍可能显示调试提示条。配对标识只用于选择浏览器。仅在可信单用户环境下运行，不要把本机调试端口或浏览器数据共享到网络。

需要卸载时，将上表安装命令的 `install` 换为 `uninstall`，浏览器数据目录会保留。项目使用 [MIT 许可证](LICENSE)。
