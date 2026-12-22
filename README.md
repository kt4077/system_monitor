# Clm0123 — 系统监视器

基于本仓库的 MyGo 框架（原生 UI，无 webview、无 Bun 依赖）实现的跨平台系统监视器，
界面布局参考 `参考图/` 中的截图：侧边栏 + 卡片 + 点阵面积图，支持 macOS、Windows、Linux。

## 功能

- **概览**：CPU / 内存 / GPU / 磁盘 / 网络 / 电池六张卡片，内存构成、应用内存、CPU 占用榜。
- **进程**：搜索、全部/应用/系统筛选、按列排序、虚拟化表格（800+ 进程不卡）、
  右侧检查器、退出 / 强制退出 / 在文件管理器中显示。
- **连接**：已建立的 TCP 连接（macOS `lsof`、Linux `/proc/net/tcp`、Windows `netstat -ano`），每 5 秒刷新。
- **CPU**：用户/系统点阵图、逐核心占用（macOS 区分性能核/能效核）、负载、线程数、运行时间。
- **内存**：应用/联动/压缩/缓存/可用构成、堆叠条、压力环、Swap、进程内存榜。
- **GPU**：利用率、渲染器/分块器、显存、GPU 型号与核心数。
- **磁盘**：读写速率与累计量、卷容量、文件系统、设备。
- **网络**：上下行速率、累计收发、峰值、每张网卡的 IPv4/IPv6/MAC。
- **能源**：电池环、健康度、循环次数、容量（mAh）、适配器功率、温度。
- **软件**：已安装应用/软件包列表，显示真实应用图标（macOS 解析 `.icns`，Linux 查 hicolor/pixmaps），
  支持卸载（macOS 移到废纸篓；Windows 调卸载程序；Linux 删除用户级 .desktop / flatpak，
  系统包经 `pkexec` 提权卸载）。
- **工具箱**：九宫格式工具入口，可持续增加；当前包含「磁盘空间分析」「磁盘清理」「网络调试」「SSH 连接」「压测」和「虚拟专用网络」。
  - 磁盘空间分析：落地页 → 扫描进度（可取消）→ 目录列表 + 矩形树图（可下钻、面包屑、前进后退、可视化模式切换、重新扫描）。
  - 磁盘清理：扫描缓存、日志、废纸篓、下载与开发缓存，按项显示大小和状态（建议清理 / 谨慎清理 / 很干净），
    复选框选择后确认清理；谨慎项默认不勾选。
  - 网络调试：左侧服务端、右侧客户端，支持 **TCP / UDP / HTTP / WebSocket** 四种协议，
    下方按时间倒序记录收发报文与连接事件，最多保留 300 条。服务端可监听端口（TCP 广播给全部客户端、
    UDP 回发给已知 peer、HTTP 按请求返回面板内容、WS 接收帧）；客户端可连接任意服务端
    （HTTP 支持 GET/POST 与路径，WS 走标准握手与文本帧）。
  - SSH 连接支持多标签。点击服务器会新建会话，同一台服务器可以打开多个终端。中间的 Ghostty 终端把按键交给远程 Shell 处理，支持 Tab、方向键、Ctrl+C、中文输入和窗口尺寸同步。右侧 SFTP 可选跟随远程 Shell 通过 OSC 7 报告的路径。没有上报时请手动浏览。
  - 首次连接请核对服务器的 SHA256 指纹。信任记录在应用数据目录的 `known_hosts` 中，指纹变化会拒绝连接。管理员确认更换密钥后，才能移除对应的旧记录。可使用密码、私钥和提供 `SSH_AUTH_SOCK` 的 SSH Agent。
  - 新保存的 SSH 密码和私钥口令使用系统凭据库。旧密码在成功登录后迁移，凭据库不可用时保留原记录并提示错误。应用不再记录终端命令。新导出的 ZIP 不含 SSH 密码、凭据引用和命令历史，导入后需要重新填写凭据。ZIP 仍含其他工具的数据，请妥善保管。
  - 虚拟网络的「核心运行中」表示本地 Xray 已经启动，TCP 延迟只测节点端口。切换节点、国内直连和多路复用在重新连接后生效。启用系统代理时，应用把原配置记录在 `proxy-restore.json` 中。断开、退出及异常退出后再次启动时，只恢复仍匹配应用写入值的设置。
  - 压测：HTTP / TCP / UDP / WebSocket 四种协议，支持固定并发与目标 RPS 限速，按时长或总请求数运行；
    实时显示 RPS、成功率、P50/P99 与每秒请求柱状图，结束后生成报告（延迟分布、结果分布、错误样本），
    可导出 JSON / CSV / HTML。配置与每次运行结果都存在同一个 SQLite 库，删除配置会连带删除其记录，支持两次运行并排对比。
- **设置**：主题（跟随系统 / 浅色 / 深色）、语言（中文 / English）、开机自动启动（开关）、
  刷新间隔（1s/2s/5s）、菜单栏显示指标（CPU / 内存 / 网络 / 磁盘 / GPU / 电池，可多选）。
  主题、语言等写入 `~/Library/Application Support/Clm0123/settings.json`（Linux/Windows 为各自配置目录）。
- **菜单栏 / 托盘**：可多选指标，macOS 上渲染成双行指标条（数值在上、标签在下，上传/下载各占一列），
  宽度比长字符串更紧凑；点击弹出内存面板，按应用聚合占用最高的应用，可一键释放内存
  （macOS 首次授权后复用，Linux 走 `pkexec`）。关闭主窗口会隐藏到菜单栏。
- **自适应布局**：默认 1200×800，一屏展示概览；窗口变窄或变矮时自动进入紧凑模式（图表、间距、字号、榜单条数同步收缩），最小 1024×700。

## 运行

```sh
cd system_monitor
go run .
```

源码运行不需要 Bun。首次使用 SSH 时，MyGo 会按需下载并校验 libghostty-vt。发布应用请用 MyGo CLI 将终端动态库一起打包。

构建可分发的应用（可选）：

```sh
cd ..                      # 仓库根目录
go run ./cmd/mygo build system_monitor   # macOS 产出 .app 与 .dmg
```

三平台交叉编译检查：

```sh
cd system_monitor
go build ./...
GOOS=linux  GOARCH=amd64 go build ./...
GOOS=windows GOARCH=amd64 go build ./...
```

## 各平台数据来源

| 指标 | macOS | Linux | Windows |
|---|---|---|---|
| CPU 逐核 | `host_processor_info`（purego/Mach） | `/proc/stat` | `NtQuerySystemInformation` |
| 内存 | `host_statistics64` + `sysctl` | `/proc/meminfo` | `GlobalMemoryStatusEx` |
| 磁盘 IO | `ioreg` IOBlockStorageDriver | `/proc/diskstats` | 不提供（容量正常） |
| 网络 | `netstat -ibn` | `/proc/net/dev` | `GetIfTable` |
| GPU | `ioreg` IOAccelerator | `nvidia-smi` / sysfs | 仅型号，利用率不提供 |
| 电池 | `pmset` + `AppleSmartBattery` | `/sys/class/power_supply` | `GetSystemPowerStatus` |
| 进程 | libproc（purego） | `/proc/[pid]` | Toolhelp32 + `GetProcessTimes` |
| 温度 | 不提供（需 SMC/root） | thermal/hwmon | 不提供 |

说明：macOS 上 CPU 温度、Windows 上 GPU 利用率与磁盘吞吐属于平台限制，界面显示 `—` 或“不可用”，
不伪造数据。Linux 卸载系统软件包需要 `pkexec`（PolicyKit），否则会提示对应的 `sudo` 命令。

## 代码结构

```
main.go              应用入口、窗口选项
app.go               状态、采样循环、侧边栏、标题栏、路由
pages_monitor.go     概览 / CPU / 内存 / 磁盘 / 网络 / GPU / 能源
pages_procs.go       进程与连接
pages_software.go    软件管理与设置
toolbox.go           工具箱、磁盘分析与磁盘清理界面
netdebug.go          网络调试：TCP/UDP/HTTP/WebSocket 服务端与客户端、收发日志
wsproto.go           WebSocket 握手与帧编解码（RFC 6455，无外部依赖）
storage.go           应用数据库及各工具初始化
sshtool_store.go     SSH 连接与分组的 SQLite 存储和系统凭据库
ssh_session.go       SSH 认证、主机指纹、PTY 和 Ghostty 终端
sshtool.go           会话界面状态和 SFTP 文件管理
tools/vpn/           虚拟专用网络（独立包）
  store.go           订阅、节点、设置存 SQLite（vpn_sub / vpn_node / vpn_setting）
  sub.go             订阅抓取与解析：base64 URI 列表、Clash YAML、sing-box JSON
  core.go            Xray 内核：按节点生成配置，起本地 HTTP/SOCKS 入站
  stats.go           直接读取 Xray 进程内的流量计数器
  proxy_darwin.go    系统代理（networksetup），启动时清理上次残留
  tun.go             特权 helper 的客户端
cmd/vpnhelper/       特权服务：root 运行，建 utun、改路由、跑 tun2socks
sshtool_ui.go        SSH 工具的三栏界面
loadtest.go          压测引擎：四种协议的 worker、限速、延迟直方图
loadtest_store.go    压测配置与运行记录的 SQLite 存储
loadtest_ui.go       压测页面：配置、实时、报告、对比、导出弹窗
loadtest_export.go   报告导出 JSON / CSV / HTML
clean.go             垃圾扫描、选择与清理逻辑
clean_darwin.go      macOS 清理项
clean_linux.go       Linux 清理项
clean_windows.go     Windows 清理项
diskscan.go          磁盘扫描器与目录树
treemap.go           矩形树图布局
widgets.go           卡片、点阵图、环形图、导航项等自绘组件
theme.go             浅色/深色主题与设置持久化
i18n.go              中英文文案
icons.go             SVG 图标
format.go            字节/速率/时长格式化
model.go             所有数据类型
collect_darwin.go    macOS 采集 + 软件/连接/进程操作
collect_linux.go     Linux 采集 + 软件/连接/进程操作
collect_windows.go   Windows 采集 + 软件/连接/进程操作
debug.go             仅由环境变量触发的截图/选页钩子（正常运行无影响）
```

## 调试钩子

用于无头验收，正常启动不会触发：

```sh
CLM_PAGE=cpu CLM_THEME=dark CLM_LANG=en \
CLM_CAPTURE=/tmp/clm.png CLM_CAPTURE_DELAY=3 CLM_QUIT=1 go run .

# 打开菜单栏面板并截图（不需要点菜单栏）
CLM_PANEL=/tmp/panel.png go run .
```

- `CLM_PAGE`：overview / processes / connections / cpu / memory / gpu / disk / network / energy / software / settings
- `CLM_THEME`：light / dark / system
- `CLM_LANG`：zh / en
- `CLM_CAPTURE`：用 `Window.CapturePage` 把窗口写成 PNG（不需要屏幕录制权限）
- `CLM_PANEL`：打开菜单栏面板并写成 PNG；`CLM_TOOL=disk|clean`：直接打开磁盘分析/清理；
  `CLM_CLEAN_TEST=1` 使用临时测试目录，`CLM_CLEAN_AUTO=1` 自动执行清理；
  `CLM_SCAN=1` 自动开始扫描，`CLM_SCAN_ROOT` 指定调试扫描目录，`CLM_SCAN_SLOW=1` 放慢扫描；
  `CLM_CONFIRM=1`：自动打开一次卸载确认框；
  `CLM_SELECT_PROC=1`：自动选中第一个进程

## 已知边界

- **按应用归因的网络/能耗**未实现：macOS 需要私有接口或 root 权限，Windows 需要 ETW/PDH；
  因此“应用内存/CPU 榜”有，按应用的网络与能耗榜没有。
- 进程列表仍用**首字母色块**；软件列表在 macOS/Linux 上显示真实图标，Windows 暂用首字母色块。
  macOS 少数系统应用的 `.icns` 只是空白模板（真实图标在 `Assets.car`），也会回退为首字母色块。
- macOS 的 CPU 温度需要 SMC 或 `powermetrics`（root），界面显示 `—`；Windows 的 GPU 利用率与磁盘吞吐同理。
- Linux 卸载用户级软件只移除 `.desktop` 启动项；系统包通过 `pkexec` 调 `apt/dnf`，无 PolicyKit 时提示 `sudo` 命令。
- 释放内存：macOS 用 `purge`，首次需要管理员授权，之后复用授权引用，避免每次输入密码（系统可能定期要求重新确认）；
  Linux 用 `pkexec`；Windows 暂不支持。菜单栏标题只在 macOS 显示，Windows/Linux 用托盘提示文字。
- 主题“跟随系统”在启动时读取系统外观；运行中系统切换外观需要重启应用（未接 `mygo.Theme` 的变更事件）。
- 磁盘清理只处理缓存、日志、废纸篓、下载和开发缓存等已知目录；废纸篓、下载、iOS 备份、Xcode 归档默认不勾选，
  清理为永久删除，执行前会二次确认。未实现“无用语言文件”和“损坏的启动项”的自动删除，避免破坏应用签名或启动配置。
- 磁盘分析扫描启动卷，跳过 `/System/Volumes`、`/Volumes`、`/dev` 等伪挂载和符号链接；
  无权限目录跳过，硬链接会重复计算。每个目录最多保留 2000 个条目，其余合并为“其他”。
  全盘扫描可能耗时较长，界面可取消。

## 打包

各平台的安装包由 `scripts/package.sh`（Windows 用 `scripts/package.ps1`）生成，它调用 MyGo 的 `build`：

```sh
./scripts/package.sh              # 全部平台，产物在 /tmp/clm0123-dist
./scripts/package.sh --current    # 只打本机
./scripts/package.sh -v 1.2.0     # 指定版本
./scripts/package.sh -p linux/amd64,windows/amd64
./scripts/package.sh --skip-dmg --skip-installer
```

| 平台 | 产物 |
|---|---|
| macOS | `Clm0123.app`、`clm0123-<版本>.dmg`（universal，ad-hoc 签名） |
| Linux amd64 / arm64 | 可执行文件、`.tar.gz`（含 install.sh）、`.deb`、`.rpm`、`PKGBUILD` |
| Windows amd64 / arm64 | `Clm0123.exe`、`clm0123-<版本>-windows-<架构>.zip` |

TUN 目前只支持 macOS 的 IPv4 路由。连接节点后开启 TUN，首次使用或更新旧版 `vpn-helper` 时需要管理员授权。应用和助手通过持续连接的 Unix 套接字管理隧道。客户端断开后助手会尝试撤销路由。

开机自动启动的实现：macOS 写 `~/Library/LaunchAgents/dev.clm0123.monitor.plist` 并 `launchctl bootstrap`，
Linux 写 `~/.config/autostart/clm0123.desktop`，Windows 写 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`。
从源码运行（`go run .`）时没有 .app 包，macOS 上该开关会提示需要在安装后的应用里开启。

开机自动启动的实现：macOS 写 `~/Library/LaunchAgents/dev.clm0123.monitor.plist` 并 `launchctl bootstrap`，
Linux 写 `~/.config/autostart/clm0123.desktop`，Windows 写 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`。
从源码运行（`go run .`）时没有 .app 包，macOS 上该开关会提示需要在安装后的应用里开启。

`/tmp/clm0123-dist/checksums.txt` 是全部产物的 SHA-256。产物不放进仓库：500 MB 的构建输出留在工作区里，编辑器每次写文件都会快照一份。MyGo 不需要 cgo，任何机器都能交叉编译；
但 `.app`、`.dmg` 只能在 macOS 上生成，Windows 的 NSIS 安装程序（`*-setup-*.exe`）需要在 Windows 上打，
或在 PATH 里放一个 `makensis`（`brew install makensis`）。
