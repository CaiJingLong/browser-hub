# Browser Hub 按需安装

[English](INSTALL.md) · [使用手册](README.zh-CN.md) · [安全说明](SECURITY.md)

## 安装前先确认范围

这份文档可直接交给 Agent。手动安装时也可以只执行自己选中的部分。

1. **先做只读检查。** 识别系统、CPU 架构、桌面会话、已有浏览器及用户服务管理器。确认 `bh` 属于本项目再运行 `bh version`、`bh list`。检查已有 Skill、`bh-mcp`、Playwriter 和客户端配置是否可复用。不要读取网页内容。此阶段不安装依赖，不启动服务，不改文件。
2. **用普通消息询问用户并等待答复。** 简述已安装的内容和建议的最小组合。只问尚未决定的事项。用户已经明确指定的范围沿用原选择。不要把“安装 Browser Hub”解释为同意安装所有组件。
3. **按选择执行。** 只安装选中的组件。必要依赖、安装位置和影响在动手前说明。用户没选的部分保持原状。新增依赖或范围变化时先确认。不要默认修改所有 Agent、配对日常浏览器或启用登录自启。

可直接使用下面这段话，按检测结果删去无关问题。

> 这台电脑已有……。如果只需要独立浏览器和 CDP，装核心就够了。你想装哪些部分？核心可以临时运行或登录自启。还可以单选或加选 Skill、MCP、日常浏览器连接。若需要 Skill 或 MCP，请告诉我要接入哪个 Agent，以及只用于当前项目还是当前用户。你也可以直接说「只装核心，登录自启」。

| 选择 | 会得到什么 | 需要什么 |
| --- | --- | --- |
| 核心 `bh` | 本地服务、CLI、管理页面、持久化独立浏览器及原生 CDP | 运行独立实例需已有 Edge、Chrome 或 Chromium |
| 登录自启 | 当前用户登录后拉起服务，实例仍按需启动 | 选择核心后另行决定 |
| Skill | 在指定 Agent 中加入安装与管理指引 | 可单独安装。可选辅助脚本需要 Node.js 22+ |
| MCP | 指定客户端通过 stdio 操作选定实例 | 运行中的核心、另装的 `bh-mcp` 和 Playwriter CLI。独立实例无需扩展 |
| 日常浏览器连接 | 借用日常浏览器登录态（零共享起手新建受控页，或按需共享已有标签页），支持部分 CDP | 核心、Playwriter CLI、目标浏览器的扩展及明确配对。无需 Skill 或 MCP |

## 1. 获取核心

只装 Skill 可直接跳至第 3 节。已有可用服务时复用它。需要新的核心时选择一种来源。

- **发布包。** 在 [Releases](https://github.com/CaiJingLong/browser-hub/releases) 选择 `browser-hub-vX.Y.Z-系统-架构`。macOS 和 Linux 使用 `.tar.gz`，Windows 使用 `.zip`。系统名为 `macos`、`linux` 或 `windows`。Intel/AMD 64 位选 `amd64`，Apple 芯片及其他 ARM64 设备选 `arm64`。用同一版本的 `SHA256SUMS` 核对文件名与 SHA-256。macOS 可用 `shasum -a 256`，Linux 用 `sha256sum`，PowerShell 用 `Get-FileHash -Algorithm SHA256`。不一致时停止。解压进入包含 `bin` 和 `scripts` 的目录，无需 Go。
- **源码。** 缺少匹配包或明确选择源码时，复用正确的仓库或运行 `git clone https://github.com/CaiJingLong/browser-hub.git`，进入 `browser-hub`。保留本地改动，记录提交号。检查 Go 1.26+ 和安装脚本，执行 `go test ./...`。macOS/Linux 执行 `go build -trimpath -o bin/bh ./cmd/bh`，Windows 执行 `go build -trimpath -o bin/bh.exe ./cmd/bh`。

验证 `./bin/bh version` 或 `.\bin\bh.exe version`。正式版发布之前，源码版本号和 CI 构建不代表已发布。核心包不含 Skill、MCP 适配器、浏览器或 Playwriter。

### macOS 下载与可选自定义签名打包器

Browser Hub 保持纯 CLI 与后台服务形态（无发布 macOS `.app` 的计划）。CI 构建的 macOS 发布包仅带 `adhoc` 临时签名且未经过 Apple 公证：建议优先在终端使用 `curl -L` 下载并核对 `SHA256SUMS`；若通过浏览器下载后首次运行被 Gatekeeper 拦截，请在核对完 SHA-256 后于「系统设置 → 隐私与安全性」中放行。

如果用户希望在 macOS 上使用**自己的代码签名证书**（例如本机创建的个人自签代码签名证书）构建并固定 `bh` 的签名身份，Agent 应先只读列出可用证书并由用户明确指定（绝不自动挑选证书，也不要将公司所属证书用于个人项目）：

```sh
security find-identity -v -p codesigning
```

- **使用内置打包器从源码生成带个人签名的 macOS 发布包**（Intel 芯片将 `arm64` 换为 `amd64`）：

  ```sh
  BROWSER_HUB_CODESIGN_ID="<你的签名证书名称>" bash scripts/package.sh darwin arm64
  ```

  脚本会在本地编译，使用固定标识 `io.github.caijinglong.browser-hub` 签名并执行 `codesign --verify --strict` 校验，产物输出到 `dist/browser-hub-vX.Y.Z-macos-arm64.tar.gz`。
- **在安装 LaunchAgent 时直接签名**：

  ```sh
  BROWSER_HUB_CODESIGN_ID="<你的签名证书名称>" scripts/launchagent.sh install
  ```

## 2. 启动核心并验收

**临时运行**时，在当前目录执行 `./bin/bh serve` 或 `.\bin\bh.exe serve`，另开终端操作。保留原进程。结束前确认其他任务已保存，再用 `bh shutdown`。不支持用户服务管理器的环境可选此方式。

**选择登录自启**时，以当前桌面用户在包或仓库根目录执行下表命令。若已有前台服务，先保存工作再关闭，不要运行两个服务管理同一目录。

| 平台 | 安装并启动 | 之后使用的可执行文件 |
| --- | --- | --- |
| macOS LaunchAgent | `scripts/launchagent.sh install` | `~/.local/bin/bh` |
| Linux systemd 用户服务 | `scripts/systemd.sh install` | `~/.local/bin/bh` |
| Windows PowerShell 登录任务 | `.\scripts\task.ps1 install` | `& "$env:LOCALAPPDATA\BrowserHub\bh.exe"` |

下文的 `bh` 代表所选可执行文件。若未加入 PATH，使用完整路径。把上表的 `install` 换成 `status` 检查自启。保留安装脚本供维护。

- `bh list` 返回空数组也表示服务可达。用户只要服务时，到此即可。
- 若用户要独立浏览器，运行 `bh start agent`、`bh status agent`、`bh cdp agent`。核对模式、PID，以及本机 HTTP 地址的 `/json/version` 中的 WebSocket 地址。换模式或重启后重新获取地址。持久化测试使用单独的测试实例与临时本地页面，不重启用户正在使用的实例。
- 如需打开管理页，运行 `bh ui`。默认管理端口为 `19989`，可在设置里修改。不要把授权链接粘贴到聊天或日志。

## 3. 可选 Skill

仅在用户选中 Skill 时操作。使用支持的 Agent 自带安装器，来源为 [skills/browser-hub](https://github.com/CaiJingLong/browser-hub/tree/main/skills/browser-hub)。也可用下列命令单独安装到当前用户的 Codex。

```sh
npx -y skills@1.13.1 add CaiJingLong/browser-hub --skill browser-hub -g -a codex -y
```

项目级安装去掉 `-g` 并在目标项目根目录运行。其他客户端须选择对应的 Agent 标识。安装后在新会话中验证 `$browser-hub` 可发现。只安装 Skill 时无需部署服务、浏览器或 MCP。

## 4. 可选 MCP

在匹配版本的**源码仓库根目录**用 Go 1.26+ 执行 `go -C mcp install ./cmd/bh-mcp`。适配器进入 `go env GOBIN` 所示目录，未设置时通常在 `$(go env GOPATH)/bin`。在 Windows 上文件名为 `bh-mcp.exe`。验证 `bh-mcp --version`。

复用 Playwriter CLI 或经用户选择后安装。已测试的组合为 Node.js 22.23+ 和 `npm install -g playwriter@0.17.0`。仅修改选定客户端的 MCP 设置，保留原条目。[配置示例](README.md#optional-playwriter-adapter) 使用适配器和 Playwriter 的绝对路径。先启动目标实例，再由客户端调用 `browser_status` 核对绑定。不要默认运行任意网页代码。

## 5. 可选日常浏览器

**推荐：内置 Browser Hub 原生 MV3 扩展（`extension/`，零 Node.js 依赖）**

1. 运行 `bh extension path`（或在管理页点击「复制扩展路径」）获取随 `bh` 一起安装的 `extension/` 目录。
2. 在日常 Edge / Chrome 打开 `edge://extensions`（或 `chrome://extensions`），开启「开发人员模式」，点击「加载解压缩的扩展」并选中该目录。
3. 在管理页点击「配对浏览器」，或执行 `bh extensions` 与 `bh pair <StableKey>` 绑定 `bh:...` 原生扩展（`agent` 等托管实例会被自动排除，避免误配）。
4. 原生扩展直连 `bh serve` 内置中继（`127.0.0.1:19987`），采用**默认放行 + 黑名单屏蔽**（浏览器内部页与管理中台始终默认屏蔽；可通过扩展弹窗、管理页或 `bh blocklist add|remove` 屏蔽任意域名、URL 前缀或当前标签页）与按需懒附着机制（空闲时不挂载 debugger、不因休眠页卡死）。

**可选兼容：Playwriter 扩展**

如需继续使用外部 [Playwriter 扩展](https://chromewebstore.google.com/detail/playwriter/jfeammnjpkecdekppnclgkkffahnhfhe)，可通过 `bh relay install [版本]` 在 `~/.browser-hub/relay` 独立安装或用 `bh relay detect` / `bh relay use` 复用系统包，再配对 `install:...` 标识。配对完成且扩展在线后支持零共享起手新建受控页或按需共享现有页。

## 6. 完成和维护

报告选中、复用、跳过与未完成的项目，以及实际版本、路径、自启状态和已执行的验收。仅需检查版本时用 `bh update`，它不会安装。按升级请求重新核对包、保留已有环境覆盖值、保存工作，再执行新版安装脚本并恢复先前所需实例。

核心卸载时将第 2 节安装命令的 `install` 改为 `uninstall`，保留 `~/.browser-hub`。单独移除 Skill 用目标 Agent 的卸载功能。移除 MCP 时只处理已确认的客户端条目和适配器。Playwriter 可能仍供日常浏览器使用。`bh unpair` 仅忘记已保存的选择；由于零共享状态下在线的已配对扩展仍可新建受控标签页，彻底收回访问需在浏览器中断开或停用扩展。不要一并删除用户数据。
## 常见问题

| 现象 | 先检查 |
| --- | --- |
| `bh list` 找不到服务 | 检查当前用户、登录任务状态、前台进程及 `BROWSER_HUB_HOME` 是否一致。 |
| 管理页打不开 | 用 `bh ui` 重新授权。遇到端口冲突先核对进程名和 PID，不要直接结束进程。即使管理端口不可用，仍可用 CLI 管理。 |
| 无法启动或显示窗口 | 检查浏览器路径、图形会话及配置目录是否被其他进程使用。不要删除活跃实例的锁文件。 |
| 找不到 MCP 适配器 | 确认选择了 MCP，检查 `bh-mcp --version`、客户端使用的绝对路径和 Playwriter。旧配置需要另装适配器。 |
| 日常浏览器在线但没有页面 | 连接就绪和已共享网页是两种状态，先核对所选扩展和共享数量。共享数为 0 时原有标签页保持隔离不可见；需要查看现有页请手动共享，仅需借用日常登录态可直接通过 `context.newPage()` 零共享起手新建受控页。 |

管理端口默认 `19989`，内置原生扩展中继固定为 `19987`，可选 Playwriter 兼容中继固定为 `19988`，独立浏览器的 CDP 端口由系统动态分配。不要混用。
