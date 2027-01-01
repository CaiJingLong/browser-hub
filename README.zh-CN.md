# Browser Hub

[安装指南](INSTALL.zh-CN.md) · [English](README.md) · [架构设计](docs/architecture.md) · [依赖说明](docs/dependencies.md) · [安全边界](SECURITY.md)

Browser Hub 在本机管理多套持久化浏览器配置。你可以让 Agent 在独立的 Edge 中后台工作，遇到需要手动处理的步骤时打开窗口，处理完再切回无头模式。日常浏览器需要单独配对。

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

默认管理地址为 [127.0.0.1:19989](http://127.0.0.1:19989/)。首次使用请运行 `bh ui` 授权，之后可在同一浏览器中打开收藏的地址。授权有效期 8 小时，服务重启后需重新授权。`bh ui --print` 会打印私有链接，请勿分享。每次调用会更新授权。

- 「设置」可调整管理端口、刷新频率、新建实例的默认模式。保存后自动跳转到新端口。若端口被占用，保留原地址并尽可能显示进程名和 PID。不会自动结束进程。Playwriter 中继仍使用 19988。
- 「配对浏览器」可为各实例备注、置顶。若难以区分，在目标浏览器中对要共享的普通网页点击 Playwriter 图标，再回到管理页查看「新增共享」。只选择已确认的实例。请勿共享管理页。
- 管理设置和备注保存在 `~/.browser-hub/browsers.json`。点击问号查看操作指南，页脚可进入 GitHub 或检查更新。

## 安装包与版本检查

运行 `bh version` 查看版本，`bh update` 或 `bh update --check` 检查 [GitHub Releases](https://github.com/CaiJingLong/browser-hub/releases)。检查不会安装或重启服务。首次发布前，源码构建会在 Git 可用时比较 main 的提交。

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
| `bh-mcp agent` | 调用单独安装的 stdio MCP 适配器 |

每套配置位于用户主目录的 `.browser-hub/profiles/<名称>`。已持久化的网页数据会保留，未提交的表单、页面内存与旧连接可能丢失。切换前先保存工作并结束 Agent 当前操作。锁屏期间可运行无头实例，手动操作窗口仍需解锁。

## 核心配置

| 变量 | 用途 |
| --- | --- |
| `BROWSER_HUB_HOME` | 自管前台服务与客户端使用同一绝对路径。随附的登录脚本使用默认的 `~/.browser-hub`。 |
| `BROWSER_HUB_BROWSER` | 服务启动浏览器时使用的可执行文件绝对路径。默认 macOS 和 Windows 优先 Edge，Linux 优先 Google Chrome。 |
| `BROWSER_HUB_DAILY_KEY` | 服务侧覆盖日常浏览器配对，未设置时使用本机保存的选择。 |
| `BROWSER_HUB_MCP` | 兼容入口 `bh mcp NAME` 指定外部适配器的绝对路径。 |
| `BROWSER_HUB_PLAYWRITER` | 在 MCP 客户端配置中指定 Playwriter 可执行文件，默认从 PATH 查找。 |

## 接入其他 Agent

支持原生 CDP 的客户端可以直接使用 `bh cdp agent`。只有需要 MCP 时，才按[安装指南](INSTALL.zh-CN.md) 安装独立的 `bh-mcp` 与 Playwriter CLI，再按 [MCP 配置示例](README.md#optional-playwriter-adapter) 给选定的客户端配置绝对路径。旧的 `bh mcp NAME` 命令会转发给 PATH 上的 `bh-mcp` 或环境变量 `BROWSER_HUB_MCP` 指定的可执行文件，不会自动安装。

MCP 提供 `browser_status` 和 `browser_execute`。每个连接绑定一个浏览器，切换模式后需要重新连接。多个 Agent 使用相同名称时共享浏览器数据，账号需要隔离时请使用不同名称。

## 接入日常 Edge

在日常 Edge 中审核并安装 [Playwriter 扩展](https://chromewebstore.google.com/detail/playwriter/jfeammnjpkecdekppnclgkkffahnhfhe)，按需安装 Playwriter CLI 并用 `playwriter serve --host 127.0.0.1` 启动本机中继。先打开配对窗口，再在要共享的页面点击扩展图标。根据新增共享数、备注和尾号核对实例。日常连接可独立使用，不要求安装 MCP。

在 `bh ui` 中点击「配对浏览器」，核对扩展标识和共享目标数后确认。也可用 `bh pair <StableKey>`，通过 `bh status daily` 或 `bh cdp daily` 验证。选择结果保存在服务数据目录下的 `daily.key`，无需重启。显示已连接只表示扩展就绪，仍需在扩展中选择共享页面。`bh unpair` 移除保存的选择。要撤销现有连接，还需断开扩展。

如需固定日常浏览器，可在服务环境中设置 `BROWSER_HUB_DAILY_KEY`，它优先于保存的选择，设置后无法在管理页面更改配对。可选的 `BROWSER_HUB_BROWSER` 指定浏览器可执行文件绝对路径。macOS 安装或重新安装时传入环境变量。Linux 写入 `~/.config/browser-hub/service.env`，一行一个 `变量名=值`，执行 `systemctl --user restart browser-hub`。Windows 设置用户环境变量后注销并重新登录。

日常浏览器不受启停命令控制。中继只支持部分 CDP 功能，浏览器仍可能显示调试提示条。配对标识只用于选择浏览器。仅在可信单用户环境下运行，不要把本机调试端口或浏览器数据共享到网络。

[按组件卸载](INSTALL.zh-CN.md) 时保留浏览器数据目录。项目使用 [MIT 许可证](LICENSE)。
