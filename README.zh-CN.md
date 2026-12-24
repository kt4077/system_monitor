# Clm0123 — 系统监视器与工具箱

**简体中文** | [English](README.md)

用 [MyGo](https://github.com/egoist/mygo) 框架（原生 UI，不嵌 webview，源码运行不依赖 Bun）写的跨平台桌面工具：
一半是**实时系统监视器**，一半是**一排常用的本地工具**。支持 macOS、Windows、Linux。

![概览](docs/images/overview.png)

> 截图是实际界面；左下角的主机名做了马赛克处理。

## 界面一览

<table>
  <tr>
    <td width="50%" align="center"><img src="docs/images/processes.png" width="100%"><br><sub>进程</sub></td>
    <td width="50%" align="center"><img src="docs/images/connections.png" width="100%"><br><sub>连接</sub></td>
  </tr>
  <tr>
    <td width="50%" align="center"><img src="docs/images/cpu.png" width="100%"><br><sub>处理器</sub></td>
    <td width="50%" align="center"><img src="docs/images/memory.png" width="100%"><br><sub>内存</sub></td>
  </tr>
  <tr>
    <td width="50%" align="center"><img src="docs/images/gpu.png" width="100%"><br><sub>图形</sub></td>
    <td width="50%" align="center"><img src="docs/images/disk.png" width="100%"><br><sub>磁盘</sub></td>
  </tr>
  <tr>
    <td width="50%" align="center"><img src="docs/images/network.png" width="100%"><br><sub>网络</sub></td>
    <td width="50%" align="center"><img src="docs/images/energy.png" width="100%"><br><sub>能源</sub></td>
  </tr>
</table>

## 目录

- [界面一览](#界面一览)
- [系统监控](#系统监控)
- [工具箱](#工具箱)
  - [磁盘空间分析](#磁盘空间分析) · [磁盘清理](#磁盘清理) · [网络调试](#网络调试) · [SSH 连接](#ssh-连接)
  - [压测](#压测) · [虚拟专用网络](#虚拟专用网络) · [MD 转导图](#md-转导图) · [MD 渲染网页](#md-渲染网页) · [账号管理](#账号管理)
- [设置与数据](#设置与数据)
- [运行与打包](#运行与打包)
- [各平台数据来源](#各平台数据来源)
- [项目结构](#项目结构)
- [调试钩子](#调试钩子)
- [已知边界](#已知边界)

---

## 系统监控

### 概览

一屏六张卡片：CPU、内存、GPU、磁盘、网络、电池；下面三张榜单：内存构成（环形图 + 图例）、应用内存、CPU 占用最高。
所有图表都是点阵自绘，支持 1m / 5m / 15m / 1h 时间窗切换。

### 进程与连接

- **进程**：搜索、全部 / 应用 / 系统筛选、按列排序、虚拟化表格（800+ 进程不卡）；右侧检查器；退出 / 强制退出 / 在文件管理器中显示。
- **连接**：已建立的 TCP 连接（macOS `lsof`、Linux `/proc/net/tcp`、Windows `netstat -ano`），每 5 秒刷新。

### 硬件详情

| 页面 | 内容 |
|---|---|
| CPU | 用户 / 系统点阵图、逐核心占用（macOS 区分性能核与能效核）、负载、线程数、运行时间 |
| 内存 | 应用 / 联动 / 压缩 / 缓存 / 可用构成、堆叠条、压力环、Swap、进程内存榜 |
| GPU | 利用率、渲染器 / 分块器、显存、型号与核心数 |
| 磁盘 | 读写速率与累计量、卷容量、文件系统、设备 |
| 网络 | 上下行速率、累计收发、峰值、每张网卡的 IPv4 / IPv6 / MAC |
| 能源 | 电池环、健康度、循环次数、容量（mAh）、适配器功率 |

### 软件

已安装应用 / 软件包列表，macOS 解析 `.icns`、Linux 查 hicolor / pixmaps 显示真实图标。
支持卸载：macOS 移到废纸篓；Windows 调卸载程序；Linux 删除用户级 `.desktop` / flatpak，系统包经 `pkexec` 提权卸载。

---

## 工具箱

九宫格式入口，可持续增加工具；每个工具是独立目录（`tools/<名字>/`）。目前九个：

![工具箱](docs/images/toolbox.png)

### 磁盘空间分析

落地页 → 扫描进度（可取消）→ 目录列表 + 矩形树图。支持下钻、面包屑、前进后退、可视化模式切换、重新扫描。
跳过伪挂载与符号链接，无权限目录跳过；每个目录最多保留 2000 个条目，其余合并为「其他」。

### 磁盘清理

扫描缓存、日志、废纸篓、下载与开发缓存，按项显示大小和状态（建议清理 / 谨慎清理 / 很干净），
复选框选择后确认清理；谨慎项默认不勾选，清理为永久删除，执行前二次确认。

### 网络调试

左侧服务端、右侧客户端，支持 **TCP / UDP / HTTP / WebSocket** 四种协议，下方按时间倒序记录收发报文与连接事件（最多 300 条）。
服务端可监听端口（TCP 广播、UDP 回发已知 peer、HTTP 返回面板、WS 接收帧）；客户端可连接任意服务端（HTTP 支持 GET/POST 与路径，WS 走标准握手与文本帧）。

### SSH 连接

三栏界面，多标签终端。中间是 Ghostty 终端（Tab、方向键、Ctrl+C、中文输入、窗口尺寸同步），右侧 SFTP 可跟随远程 Shell 的 OSC 7 路径。

- 首次连接核对 SHA256 指纹，记录在 `known_hosts`；指纹变化会拒绝连接。
- 支持密码、私钥、SSH Agent（`SSH_AUTH_SOCK`）；新保存的密码与口令进系统凭据库，不再记录命令历史。
- 导出的备份 ZIP 不含 SSH 密码与命令历史，导入后需重新填写凭据。

### 压测

HTTP / TCP / UDP / WebSocket 四种协议；固定并发或目标 RPS 限速；按时长或总请求数运行。
实时显示 RPS、成功率、P50 / P99 与每秒请求柱状图；结束后生成报告（延迟分布、结果分布、错误样本），
可导出 JSON / CSV / HTML。配置与运行记录同存一个 SQLite 库，支持两次运行并排对比。

### 虚拟专用网络

基于本地 Xray 内核（HTTP + SOCKS 入站），订阅与节点存 SQLite。

- **订阅**：抓取并解析 base64 URI 列表、Clash YAML、sing-box JSON；支持刷新、删除。
- **节点**：SS / VMess / VLESS / Trojan / SOCKS5 / HTTP；延迟测试；可编辑任意节点（含订阅节点，刷新订阅时保留你的修改），删除。
- **协议细节**：REALITY（公钥 / 短 ID / 指纹）、ALPN、httpupgrade / h2、多路复用（mux）、域名嗅探、IPv4-only DNS 查询。
- **连接**：国内直连、系统代理（记录原配置，异常退出后自动恢复）、TUN 全局（macOS，特权 helper 建 utun 与路由）、实时流量统计。
- 「核心运行中」只表示本地 Xray 已启动；TCP 延迟只测节点端口。切换节点、国内直连和多路复用在重新连接后生效。

### MD 转导图

把 Markdown 的标题层级画成思维导图。

- 解析：标题按级别、列表按缩进、段落挂最深节点；跳过代码块、表格、frontmatter；去掉 `**`、链接等标记。
- 显示：节点按分支取色，自动换行；点击节点折叠 / 展开（`+N` 徽标）；滚轮以指针为锚缩放；拖拽平移。
- 样式：11 套配色 × 6 种连线（曲线 / 直角 / 直线，各分实线虚线）。
- 导出：SVG、PNG、JPEG、HTML、大纲 Markdown；图片用离屏窗口分块渲染 2 倍图，大图也完整。

![MD 转导图](docs/images/mindmap.png)

### MD 渲染网页

把 Markdown 渲染成可直接粘进自媒体编辑器的带样式页面。

- **主题 × 模板**：6 套配色（极简白 / 古典纸 / 商务蓝 / 暖橙 / 森系绿 / 夜间）× 4 套版式（标准 / 杂志 / 卡片 / 清单）。
- **按平台复制**：网页（通用）、微信公众号、知乎、头条号、掘金 / CSDN（直接复制 Markdown 原文）——按各平台编辑器能保留的样式生成 HTML（全部内联样式，按需去掉圆角、底色、列表标记等）。
- 复制富文本 / 复制纯文本 / 存为网页；左右分栏可拖拽调宽；右侧用 WebView 实时显示将粘贴的那份 HTML。

### 账号管理

带主密码的本地账号本：分类管理，进入需要输入主密码。

- **密码学**：主密码经 PBKDF2-SHA256（12 万次、随机盐）派生 32 字节密钥；库里只存盐和密钥哈希，密码不落盘；每条账号密码用 AES-256-GCM 单独加密。
- 功能：分组（全部 / 自定义分组）、增删改、搜索、复制密码、显示 / 隐藏密码、生成 20 位随机密码、一键锁定。

![账号管理](docs/images/accounts.png)

---

## 设置与数据

![设置](docs/images/settings.png)

- **外观**：跟随系统 / 浅色 / 深色；**语言**：中文 / English（即时生效）；**开机自动启动**；**菜单栏指标**多选；**刷新间隔**。
- **数据与备份**：所有工具的数据都在一个 SQLite 库（`ssh.db`）里，旁边是 `settings.json`。
  - **导出数据**：用 `VACUUM INTO` 取一致快照，连同设置打成一个 ZIP。
  - **导入数据**：先校验，再替换；当前文件会留一份 `.before-<时间>` 副本。导入后 SSH 凭据需重新填写。
- **菜单栏 / 托盘**：macOS 渲染双行指标条（数值在上、标签在下）；点击弹出内存面板，可一键释放内存；关闭主窗口隐藏到菜单栏。
- **自适应布局**：默认 1200×800；窗口变窄 / 变矮自动进入紧凑模式；最小 1024×700。
- 数据目录默认在系统配置目录下的 `Clm0123/`（macOS 为 `~/Library/Application Support/Clm0123/`），可用环境变量 `CLM_DATA_DIR` 改写。

---

## 运行与打包

```sh
cd system_monitor
go run .
```

构建可分发的应用（在仓库根目录）：

```sh
go run ./cmd/mygo build system_monitor   # macOS 产出 .app 与 .dmg
```

各平台安装包由 `scripts/package.sh` 生成（调用 MyGo 的 `build`）：

```sh
./scripts/package.sh              # 全部平台，产物在 /tmp/clm0123-dist
./scripts/package.sh --current    # 只打本机
./scripts/package.sh -v 1.2.0     # 指定版本
./scripts/package.sh -p linux/amd64,windows/amd64
```

三平台交叉编译检查：

```sh
go build ./... && GOOS=linux go build ./... && GOOS=windows go build ./...
```

| 平台 | 产物 |
|---|---|
| macOS | `Clm0123.app`、`clm0123-<版本>.dmg`（universal，ad-hoc 签名） |
| Linux amd64 / arm64 | 可执行文件、`.tar.gz`（含 install.sh）、`.deb`、`.rpm`、`PKGBUILD` |
| Windows amd64 / arm64 | `Clm0123.exe`、`clm0123-<版本>-windows-<架构>.zip` |

### 自动打包

合并到 `main` 会触发 [`.github/workflows/build.yml`](.github/workflows/build.yml)：先 `go vet` 与 `go test`，再打 macOS（universal `.dmg`）、Linux（amd64 / arm64）、Windows（amd64 / arm64）三端安装包，作为 GitHub Release 发布。版本号自动递增：取最新的 `v*` 标签，补丁号 +1（`v1.0.0` → `v1.0.1`），随发布一起打上标签；还没有任何标签时用 `mygo.json` 里的版本作为第一个。想升次版本或主版本，自己推一个标签（如 `v1.1.0`），下一次合并会从它继续递增。其他分支不会触发。

开机自动启动：macOS 写 `~/Library/LaunchAgents/dev.clm0123.monitor.plist` 并 `launchctl bootstrap`，
Linux 写 `~/.config/autostart/clm0123.desktop`，Windows 写 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`。

---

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

平台不提供的指标显示 `—`，不伪造数据。Linux 卸载系统软件包需要 `pkexec`（PolicyKit），否则会提示对应的 `sudo` 命令。

---

## 项目结构

```
main.go              应用入口、窗口选项
app.go               状态、采样循环、侧边栏、标题栏、路由
backup.go            数据导出 / 导入（ZIP、VACUUM 快照、替换前留副本）
pages_monitor.go     概览 / CPU / 内存 / 磁盘 / 网络 / GPU / 能源
pages_procs.go       进程与连接
pages_software.go    软件管理与设置
toolbox.go           工具箱入口、各工具的页面外壳
widgets.go           卡片、点阵图、环形图、导航项等自绘组件
theme.go             浅色 / 深色主题、设置持久化、数据目录
i18n.go              中英文文案
icons.go             SVG 图标
format.go            字节 / 速率 / 时长格式化
model.go             所有数据类型
collect_*.go         macOS / Linux / Windows 采集
storage.go           应用数据库及各工具初始化

tools/vpn/           虚拟专用网络（独立包）
  store.go           订阅、节点、设置的 SQLite 存储（节点支持编辑并跨刷新保留）
  sub.go             订阅抓取与解析：base64 URI、Clash YAML、sing-box JSON
  core.go            Xray 内核：按节点生成配置（REALITY / mux / 嗅探 / DNS），本地 HTTP/SOCKS 入站
  stats.go           读取 Xray 进程内流量计数器
  proxy_*.go         系统代理
  tun.go             特权 helper 客户端
tools/mindmap/       MD 转导图（独立包）
  parse.go           Markdown → 树
  layout.go          右向整齐树布局、文本折行
  palette.go         11 套配色
  link.go            6 种连线形状
  page.go            页面与交互（折叠 / 缩放 / 拖拽）
  svg.go / export.go 导出：SVG、PNG、JPEG、HTML、大纲
tools/mdpage/        MD 渲染网页（独立包）
  md.go              Markdown → 内联样式 HTML
  platform.go        平台规则（网页 / 公众号 / 知乎 / 头条 / 掘金）
  theme.go / template.go  6 套主题 × 4 套模板
  html.go            整页 HTML 与剪贴板 HTML
tools/accounts/      账号管理（独立包）
  store.go           分组与账号的 SQLite 存储
  crypto.go          PBKDF2-SHA256 + AES-256-GCM 封装
  accounts.go        主密码门、锁定、增删改

sshtool*.go          SSH 连接：存储、会话、三栏界面
ssh_session.go       SSH 认证、主机指纹、PTY 与 Ghostty 终端
loadtest*.go         压测引擎、存储、界面、报告导出
netdebug.go          网络调试：TCP/UDP/HTTP/WebSocket 服务端与客户端
wsproto.go           WebSocket 握手与帧编解码（RFC 6455，无外部依赖）
clean*.go            磁盘清理逻辑与各平台清理项
diskscan.go / treemap.go  磁盘扫描器、矩形树图布局
cmd/vpnhelper/       特权服务：root 运行，建 utun、改路由、跑 tun2socks
debug.go             仅由环境变量触发的截图 / 选页钩子（正常运行无影响）
docs/                设计文档与截图
```

---

## 调试钩子

用于无头验收，正常启动不会触发：

```sh
CLM_PAGE=cpu CLM_THEME=dark CLM_LANG=en \
CLM_CAPTURE=/tmp/clm.png CLM_CAPTURE_DELAY=3 CLM_QUIT=1 go run .

# 用隔离的数据目录跑，不碰真实数据
CLM_DATA_DIR=/tmp/clm-data CLM_TOOL=vpn ... go run .
```

| 变量 | 作用 |
|---|---|
| `CLM_PAGE` | overview / processes / connections / cpu / memory / gpu / disk / network / energy / software / settings / toolbox |
| `CLM_TOOL` | 直接打开某个工具：disk / clean / netdebug / ssh / loadtest / vpn / mindmap / mdpage / accounts |
| `CLM_THEME` / `CLM_LANG` | light / dark / system；zh / en |
| `CLM_SIZE` | 窗口尺寸，如 `1280x840` |
| `CLM_CAPTURE` / `CLM_CAPTURE_DELAY` / `CLM_QUIT` | 截图、延迟秒数、截图后退出 |
| `CLM_DATA_DIR` | 覆盖数据目录（测试隔离用） |
| `CLM_PANEL` | 打开菜单栏面板并截图 |

各工具还有自己的钩子（如 `CLM_MM_FILE` 指定导图文件、`CLM_MP_FILE` 指定网页源码、`CLM_VPN_SEED` 填演示节点等），见 `debug.go`。

---

## 已知边界

- **按应用归因的网络 / 能耗**未实现（需要私有接口或 root），因此有应用内存 / CPU 榜，没有按应用的网络与能耗榜。
- 进程列表用**首字母色块**；软件列表在 macOS / Linux 显示真实图标，Windows 暂用首字母色块。
- macOS 的 CPU 温度需要 SMC 或 `powermetrics`（root），界面显示 `—`；Windows 的 GPU 利用率与磁盘吞吐同理。
- Linux 卸载用户级软件只移除 `.desktop` 启动项；系统包通过 `pkexec` 调 `apt/dnf`，无 PolicyKit 时提示 `sudo` 命令。
- 释放内存：macOS 用 `purge`，首次需管理员授权；Linux 用 `pkexec`；Windows 暂不支持。
- 主题「跟随系统」在启动时读取系统外观；运行中系统切换外观需重启应用。
- 磁盘清理只处理已知目录；废纸篓、下载、iOS 备份、Xcode 归档默认不勾选；未做「无用语言文件」「损坏启动项」的自动删除。
- TUN 目前只支持 macOS 的 IPv4 路由，首次使用或更新 `vpn-helper` 时需要管理员授权。
- 账号管理的主密码只用于派生密钥，不保存；忘记后无法恢复，只能清空重设。
- 备份 ZIP 含其他工具的数据，请妥善保管。

---

## 文档

- [docs/md2card-功能说明.md](docs/md2card-功能说明.md)：自媒体卡片工具的功能调研与产品说明。
