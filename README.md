# Clm0123 — System Monitor & Toolbox

**English** | [简体中文](README.zh-CN.md)

A cross-platform desktop app built with the [MyGo](https://github.com/egoist/mygo) framework (native UI, no embedded webview, no Bun needed to run from source):
half of it is a **real-time system monitor**, the other half is a **row of everyday local tools**. Runs on macOS, Windows and Linux.

![Overview](docs/images/overview.png)

> Screenshots are the real UI; the host name in the bottom-left corner is pixelated.

## Screenshots

<table>
  <tr>
    <td width="50%" align="center"><img src="docs/images/processes.png" width="100%"><br><sub>Processes</sub></td>
    <td width="50%" align="center"><img src="docs/images/connections.png" width="100%"><br><sub>Connections</sub></td>
  </tr>
  <tr>
    <td width="50%" align="center"><img src="docs/images/cpu.png" width="100%"><br><sub>CPU</sub></td>
    <td width="50%" align="center"><img src="docs/images/memory.png" width="100%"><br><sub>Memory</sub></td>
  </tr>
  <tr>
    <td width="50%" align="center"><img src="docs/images/gpu.png" width="100%"><br><sub>GPU</sub></td>
    <td width="50%" align="center"><img src="docs/images/disk.png" width="100%"><br><sub>Disk</sub></td>
  </tr>
  <tr>
    <td width="50%" align="center"><img src="docs/images/network.png" width="100%"><br><sub>Network</sub></td>
    <td width="50%" align="center"><img src="docs/images/energy.png" width="100%"><br><sub>Energy</sub></td>
  </tr>
</table>

## Contents

- [Screenshots](#screenshots)
- [System Monitoring](#system-monitoring)
- [Toolbox](#toolbox)
  - [Disk Space Analyzer](#disk-space-analyzer) · [Disk Cleanup](#disk-cleanup) · [Network Debug](#network-debug) · [SSH Manager](#ssh-manager)
  - [Load Test](#load-test) · [VPN](#vpn) · [MD to Mindmap](#md-to-mindmap) · [MD to Page](#md-to-page) · [Accounts](#accounts)
- [Settings & Data](#settings--data)
- [Running & Packaging](#running--packaging)
- [Platform Data Sources](#platform-data-sources)
- [Project Layout](#project-layout)
- [Debug Hooks](#debug-hooks)
- [Known Limits](#known-limits)

---

## System Monitoring

### Overview

Six cards in one screen — CPU, memory, GPU, disk, network, battery — followed by three lists: memory composition (donut + legend), memory by app, top CPU consumers.
All charts are drawn as dot matrices, with a 1m / 5m / 15m / 1h time window.

### Processes & Connections

- **Processes**: search, filter (all / apps / system), sortable columns, virtualised table (smooth with 800+ processes); inspector on the right; quit / force quit / reveal in file manager.
- **Connections**: established TCP connections (macOS `lsof`, Linux `/proc/net/tcp`, Windows `netstat -ano`), refreshed every 5 seconds.

### Hardware Pages

| Page | What it shows |
|---|---|
| CPU | User / system dot chart, per-core usage (macOS distinguishes performance and efficiency cores), load, thread count, uptime |
| Memory | App / wired / compressed / cached / free composition, stacked bar, pressure ring, swap, top memory processes |
| GPU | Utilisation, renderer / tiler, VRAM, model and core count |
| Disk | Read / write rates and totals, volume capacity, filesystem, devices |
| Network | Up / down rates, totals, peak, IPv4 / IPv6 / MAC per interface |
| Energy | Battery ring, health, cycle count, capacity (mAh), adapter wattage |

### Software

Installed applications / packages, with real icons on macOS (`.icns`) and Linux (hicolor / pixmaps).
Uninstall support: macOS moves to Trash; Windows launches the uninstaller; Linux removes user-level `.desktop` / flatpak entries and runs system package managers through `pkexec`.

---

## Toolbox

A grid of entries that keeps growing; each tool is its own directory (`tools/<name>/`). Nine at the moment:

![Toolbox](docs/images/toolbox.png)

### Disk Space Analyzer

Landing page → scan progress (cancellable) → directory list + treemap. Drill down, breadcrumbs, back / forward, switch visualisation mode, rescan.
Pseudo mounts and symlinks are skipped, unreadable directories are skipped; each directory keeps up to 2000 entries, the rest are merged into "Other".

### Disk Cleanup

Scans caches, logs, Trash, Downloads and developer caches. Each item shows its size and a verdict (safe to clean / clean with care / already clean).
Select with checkboxes and confirm; risky items start unchecked. Cleaning is permanent and asks for confirmation.

### Network Debug

Server on the left, client on the right, supporting **TCP / UDP / HTTP / WebSocket**, with a reverse-chronological log of messages and connection events (last 300 entries).
The server can listen on a port (TCP broadcast, UDP reply to known peers, HTTP serves the panel, WS receives frames); the client can connect to any server (HTTP supports GET/POST with a path, WS uses the standard handshake and text frames).

### SSH Manager

Three-pane UI with multi-tab terminal. In the middle is a Ghostty terminal (Tab, arrows, Ctrl+C, Chinese input, window size sync); on the right an SFTP browser that can follow the remote shell's OSC 7 path.

- First connection verifies the SHA256 fingerprint and records it in `known_hosts`; a changed fingerprint is refused.
- Supports password, private key and SSH agent (`SSH_AUTH_SOCK`); new passwords and passphrases go to the system keychain, and command history is no longer recorded.
- Exported backup ZIPs contain no SSH passwords or command history; credentials must be re-entered after an import.

### Load Test

HTTP / TCP / UDP / WebSocket; fixed concurrency or a target RPS; run by duration or total request count.
Live RPS, success rate, P50 / P99 and a per-second bar chart; a report at the end (latency distribution, result distribution, error samples) exportable as JSON / CSV / HTML.
Configurations and run records share the same SQLite database; two runs can be compared side by side.

### VPN

Runs a local Xray core (HTTP + SOCKS inbounds); subscriptions and nodes live in SQLite.

- **Subscriptions**: fetches and parses base64 URI lists, Clash YAML and sing-box JSON; refresh and delete.
- **Nodes**: SS / VMess / VLESS / Trojan / SOCKS5 / HTTP; latency test; every node is editable (subscription nodes too — edits survive a refresh); delete.
- **Protocol details**: REALITY (public key / short ID / fingerprint), ALPN, httpupgrade / h2, multiplexing (mux), domain sniffing, IPv4-only DNS queries.
- **Connection**: direct for mainland China, system proxy (original settings recorded and restored after an abnormal exit), TUN mode (macOS, a privileged helper creates utun and routes), live traffic stats.
- "Core running" only means the local Xray is up; TCP latency probes the node's port. Switching node, direct routing and multiplexing take effect after reconnecting.

### MD to Mindmap

Turns a Markdown document's heading hierarchy into a mind map.

- Parsing: headings by level, list items by indentation, paragraphs hang under the deepest node; code blocks, tables and frontmatter are skipped; `**`, links and other marks are stripped.
- Display: nodes are coloured by branch, text wraps; click a node to fold / unfold (a `+N` badge); mouse wheel zooms around the pointer; drag to pan.
- Styles: 11 palettes × 6 connector styles (curve / elbow / straight, each solid or dashed).
- Export: SVG, PNG, JPEG, HTML, Markdown outline; images are rendered off-screen in tiles at 2× so even large maps come out whole.

![MD to Mindmap](docs/images/mindmap.png)

### MD to Page

Renders Markdown into a styled page that can be pasted into self-media editors.

- **Themes × templates**: 6 palettes (Plain / Classic / Business / Warm / Forest / Night) × 4 layouts (Article / Magazine / Cards / Guide).
- **Copy per platform**: Web (general), WeChat Official Accounts, Zhihu, Toutiao, Juejin / CSDN (copies the Markdown source instead) — the HTML is generated according to what each editor keeps (all inline styles; radii, backgrounds and list markers dropped where needed).
- Copy rich text / copy plain text / save as HTML; the split between editor and preview is draggable; the right side is a WebView showing the exact HTML that will be pasted.

### Accounts

A local password vault with a master password: groups, and the list only opens after the master password is entered.

- **Cryptography**: the master password goes through PBKDF2-SHA256 (120,000 rounds, random salt) to derive a 32-byte key; only the salt and a hash of the key are stored, never the password; every account password is sealed with AES-256-GCM individually.
- Features: groups (All / custom), add / edit / delete, search, copy password, show / hide password, generate a 20-character random password, lock.

![Accounts](docs/images/accounts.png)

---

## Settings & Data

![Settings](docs/images/settings.png)

- **Appearance**: follow system / light / dark; **Language**: 中文 / English (applies immediately); **Launch at login**; **menu bar metrics** (multi-select); **refresh interval**.
- **Data & backups**: every tool's data lives in one SQLite database (`ssh.db`), with `settings.json` beside it.
  - **Export**: a consistent snapshot via `VACUUM INTO`, zipped together with the settings.
  - **Import**: validated first, then replaces the files; the previous files are kept as `.before-<time>`. SSH credentials have to be re-entered afterwards.
- **Menu bar / tray**: macOS renders a two-line metric strip (value above, label below); clicking opens a memory panel with a one-click purge; closing the main window hides it to the menu bar.
- **Adaptive layout**: 1200×800 by default; narrower or shorter windows switch to a compact mode; minimum 1024×700.
- Data lives under the system config directory in `Clm0123/` (macOS: `~/Library/Application Support/Clm0123/`); override it with the `CLM_DATA_DIR` environment variable.

---

## Running & Packaging

```sh
cd system_monitor
go run .
```

Build a distributable app (from the repository root):

```sh
go run ./cmd/mygo build system_monitor   # macOS: .app and .dmg
```

Installers for each platform come from `scripts/package.sh` (which calls MyGo's `build`):

```sh
./scripts/package.sh              # all platforms, output in /tmp/clm0123-dist
./scripts/package.sh --current    # this machine only
./scripts/package.sh -v 1.2.0     # set the version
./scripts/package.sh -p linux/amd64,windows/amd64
```

Cross-compile check for the three platforms:

```sh
go build ./... && GOOS=linux go build ./... && GOOS=windows go build ./...
```

| Platform | Artifacts |
|---|---|
| macOS | `Clm0123.app`, `clm0123-<version>.dmg` (universal, ad-hoc signed) |
| Linux amd64 / arm64 | binary, `.tar.gz` (with install.sh), `.deb`, `.rpm`, `PKGBUILD` |
| Windows amd64 / arm64 | `Clm0123.exe`, `clm0123-<version>-windows-<arch>.zip` |

### Continuous packaging

A merge into `main` runs [`.github/workflows/build.yml`](.github/workflows/build.yml): it vets and tests the tree, packages macOS (universal `.dmg`), Linux (amd64 / arm64) and Windows (amd64 / arm64), and publishes them as a GitHub Release. The version goes up by itself — the latest `v*` tag is bumped by its patch number (`v1.0.0` → `v1.0.1`) and created with the release; with no tag yet, the version in `mygo.json` seeds the first one. Push a tag yourself (e.g. `v1.1.0`) to bump the minor or major number. Other branches run nothing.

Launch at login: macOS writes `~/Library/LaunchAgents/dev.clm0123.monitor.plist` and runs `launchctl bootstrap`;
Linux writes `~/.config/autostart/clm0123.desktop`; Windows writes `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`.

---

## Platform Data Sources

| Metric | macOS | Linux | Windows |
|---|---|---|---|
| Per-core CPU | `host_processor_info` (purego/Mach) | `/proc/stat` | `NtQuerySystemInformation` |
| Memory | `host_statistics64` + `sysctl` | `/proc/meminfo` | `GlobalMemoryStatusEx` |
| Disk IO | `ioreg` IOBlockStorageDriver | `/proc/diskstats` | not provided (capacity works) |
| Network | `netstat -ibn` | `/proc/net/dev` | `GetIfTable` |
| GPU | `ioreg` IOAccelerator | `nvidia-smi` / sysfs | model only, no utilisation |
| Battery | `pmset` + `AppleSmartBattery` | `/sys/class/power_supply` | `GetSystemPowerStatus` |
| Processes | libproc (purego) | `/proc/[pid]` | Toolhelp32 + `GetProcessTimes` |
| Temperature | not provided (needs SMC/root) | thermal/hwmon | not provided |

Metrics a platform does not provide show `—`; nothing is faked. On Linux, removing system packages needs `pkexec` (PolicyKit), otherwise the matching `sudo` command is shown.

---

## Project Layout

```
main.go              entry point, window options
app.go               state, sampling loop, sidebar, title bar, routing
backup.go            data export / import (ZIP, VACUUM snapshot, copy before replace)
pages_monitor.go     overview / CPU / memory / disk / network / GPU / energy
pages_procs.go       processes and connections
pages_software.go    software manager and settings
toolbox.go           toolbox entry and the page shell of each tool
widgets.go           cards, dot charts, rings, nav items and other drawn widgets
theme.go             light / dark theme, settings persistence, data directory
i18n.go              Chinese / English strings
icons.go             SVG icons
format.go            byte / rate / duration formatting
model.go             all data types
collect_*.go         collectors for macOS / Linux / Windows
storage.go           app database and tool initialisation
mosaic.go            pixelates regions of a screenshot (host name, addresses)

tools/vpn/           VPN (own package)
  store.go           SQLite for subscriptions, nodes, settings (node edits survive refresh)
  sub.go             subscription fetch and parse: base64 URI, Clash YAML, sing-box JSON
  core.go            Xray core: config per node (REALITY / mux / sniffing / DNS), local HTTP/SOCKS inbounds
  stats.go           traffic counters inside the Xray process
  proxy_*.go         system proxy
  tun.go             privileged helper client
tools/mindmap/       MD to Mindmap (own package)
  parse.go           Markdown → tree
  layout.go          tidy right-growing tree layout, text wrapping
  palette.go         11 palettes
  link.go            6 connector shapes
  page.go            page and interaction (fold / zoom / drag)
  svg.go / export.go export: SVG, PNG, JPEG, HTML, outline
tools/mdpage/        MD to Page (own package)
  md.go              Markdown → inline-styled HTML
  platform.go        platform rules (web / WeChat / Zhihu / Toutiao / Juejin)
  theme.go / template.go  6 themes × 4 templates
  html.go            full-page HTML and clipboard HTML
tools/accounts/      Accounts (own package)
  store.go           SQLite for groups and accounts
  crypto.go          PBKDF2-SHA256 + AES-256-GCM sealing
  accounts.go        master password gate, lock, CRUD

sshtool*.go          SSH manager: store, session, three-pane UI
ssh_session.go       SSH auth, host fingerprint, PTY and Ghostty terminal
loadtest*.go         load test engine, store, UI, report export
netdebug.go          network debug: TCP/UDP/HTTP/WebSocket server and client
wsproto.go           WebSocket handshake and frames (RFC 6455, no dependencies)
clean*.go            cleanup logic and per-platform items
diskscan.go / treemap.go  disk scanner, treemap layout
cmd/vpnhelper/       privileged helper: runs as root, creates utun, routes, tun2socks
debug.go             env-triggered screenshot / page hooks (inactive in normal runs)
docs/                design notes and screenshots
```

---

## Debug Hooks

For headless checks; nothing triggers in a normal launch:

```sh
CLM_PAGE=cpu CLM_THEME=dark CLM_LANG=en \
CLM_CAPTURE=/tmp/clm.png CLM_CAPTURE_DELAY=3 CLM_QUIT=1 go run .

# run against an isolated data directory, never touching real data
CLM_DATA_DIR=/tmp/clm-data CLM_TOOL=vpn ... go run .
```

| Variable | Effect |
|---|---|
| `CLM_PAGE` | overview / processes / connections / cpu / memory / gpu / disk / network / energy / software / settings / toolbox |
| `CLM_TOOL` | open a tool directly: disk / clean / netdebug / ssh / loadtest / vpn / mindmap / mdpage / accounts |
| `CLM_THEME` / `CLM_LANG` | light / dark / system; zh / en |
| `CLM_SIZE` | window size, e.g. `1280x840` |
| `CLM_CAPTURE` / `CLM_CAPTURE_DELAY` / `CLM_QUIT` | screenshot path, delay in seconds, quit after capture |
| `CLM_MOSAIC` | pixelate part of the screenshot before writing: `host` (the sidebar foot with the machine name) or `x,y,w,h;...` |
| `CLM_DATA_DIR` | override the data directory (for isolated tests) |
| `CLM_PANEL` | open the menu bar panel and capture it |

Each tool also has its own hooks (e.g. `CLM_MM_FILE` for the map's Markdown, `CLM_MP_FILE` for the page's source, `CLM_VPN_SEED` for demo nodes); see `debug.go`.

---

## Known Limits

- **Per-app network / energy attribution** is not implemented (needs private APIs or root), so there are per-app memory / CPU lists but no per-app network or energy lists.
- The process list uses **initial-letter tiles**; the software list shows real icons on macOS / Linux, Windows still uses tiles.
- CPU temperature on macOS needs SMC or `powermetrics` (root), so the UI shows `—`; same for GPU utilisation and disk throughput on Windows.
- On Linux, uninstalling a user-level app only removes its `.desktop` entry; system packages go through `pkexec` with `apt`/`dnf`, and without PolicyKit the `sudo` command is shown instead.
- Purging memory: macOS uses `purge` (asks for admin rights the first time); Linux uses `pkexec`; Windows is not supported.
- The "follow system" theme is read at launch; changing the system appearance while running needs a restart.
- Disk Cleanup only touches known directories; Trash, Downloads, iOS backups and Xcode archives are unchecked by default; "unused language files" and "broken login items" are not auto-removed.
- TUN currently supports IPv4 routing on macOS only; the first use or an update of `vpn-helper` asks for admin rights.
- The master password in Accounts is only used to derive a key and is never stored; if forgotten, the only way back is a reset.
- Backup ZIPs contain the data of every tool — keep them safe.

---

## Docs

- [docs/md2card-功能说明.md](docs/md2card-功能说明.md) (Chinese): product notes and feature survey for a Markdown-to-card tool.
