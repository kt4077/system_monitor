package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"system_monitor/tools/vpn"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

// watchMemory logs what the app holds, for the question of why it does not
// give memory back.
func watchMemory() {
	go func() {
		for i := 0; ; i++ {
			time.Sleep(5 * time.Second)
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			rss := "?"
			if out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(os.Getpid())).Output(); err == nil {
				if kb, err := strconv.Atoi(strings.TrimSpace(string(out))); err == nil {
					rss = fmt.Sprintf("%.1fMB", float64(kb)/1024)
				}
			}
			line := fmt.Sprintf("mem pid=%d rss=%s alloc=%.1fMB inuse=%.1fMB idle=%.1fMB sys=%.1fMB heapObjects=%d gc=%d goroutines=%d",
				os.Getpid(), rss, mb(m.Alloc), mb(m.HeapInuse), mb(m.HeapIdle), mb(m.Sys),
				m.HeapObjects, m.NumGC, runtime.NumGoroutine())
			log.Print(line)
			if _, err := os.Stat("/tmp/clm-vmmap-on"); err == nil && i%3 == 2 {
				out, err := exec.Command("vmmap", "-summary", strconv.Itoa(os.Getpid())).Output()
				if err == nil {
					for _, l := range strings.Split(string(out), "\n") {
						t := strings.TrimSpace(l)
						for _, want := range []string{"TOTAL", "MALLOC", "Untagged", "__TEXT", "METAL", "IOKit", "CG ", "Image IO"} {
							if strings.Contains(t, want) {
								log.Print("vm ", t)
								break
							}
						}
					}
				}
			}
			if f := os.Getenv("CLM_MEM_FILE"); f != "" {
				if fh, err := os.OpenFile(f, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
					fmt.Fprintln(fh, time.Now().Format("15:04:05"), line)
					_ = fh.Close()
				}
			}
		}
	}()
}

func mb(b uint64) float64 { return float64(b) / (1 << 20) }

// setupDebug lets a script pick the page and capture the window without a
// human at the keyboard: CLM_PAGE, CLM_CAPTURE, CLM_CAPTURE_DELAY and
// CLM_QUIT. It does nothing in a normal launch.
func setupDebug(a *app) {
	// An env var for a terminal launch, a marker file for the app opened
	// from the Finder, which inherits no environment at all.
	if _, err := os.Stat("/tmp/clm-mem-on"); err == nil || os.Getenv("CLM_MEM_DIAG") != "" {
		if os.Getenv("CLM_MEM_FILE") == "" {
			_ = os.Setenv("CLM_MEM_FILE", "/tmp/clm-mem-diag.log")
		}
		watchMemory()
	}
	if sz := os.Getenv("CLM_SIZE"); sz != "" {
		if parts := strings.SplitN(sz, "x", 2); len(parts) == 2 {
			if w, err := strconv.Atoi(parts[0]); err == nil {
				if h, err := strconv.Atoi(parts[1]); err == nil {
					a.win.SetSize(w, h)
				}
			}
		}
	}
	if t := os.Getenv("CLM_TOOL"); t != "" {
		a.page = "toolbox"
		a.tool = t
		if t == "clean" {
			a.startCleanScan()
		}
		if t == "disk" {
			a.startDiskScan()
		}
		if v := os.Getenv("CLM_BACKUP_OUT"); v != "" {
			go func() {
				time.Sleep(1500 * time.Millisecond)
				if err := a.store.writeBackup(v); err != nil {
					log.Printf("backup: %v", err)
					return
				}
				log.Printf("backup: wrote %s", v)
			}()
		}
		if t == "accounts" {
			if v := os.Getenv("CLM_ACC_SETUP"); v != "" && a.acc != nil {
				_ = a.acc.SetPassword(v)
			}
			if v := os.Getenv("CLM_ACC_UNLOCK"); v != "" && a.acc != nil {
				_ = a.acc.Unlock(v)
			}
			if os.Getenv("CLM_ACC_SHOW") != "" && a.acc != nil {
				a.acc.ShowPassForScript(true)
			}
			if v := os.Getenv("CLM_ACC_EDIT"); v != "" && a.acc != nil {
				a.acc.StartNewForScript()
				a.acc.SetTitleForScript(v)
			}
			if os.Getenv("CLM_ACC_SEED") != "" && a.acc != nil {
				_ = a.acc.Add("云服务", "对象存储控制台", "demo@example.com", "Demo@2026!x", "console.example.com", "演示账号")
				_ = a.acc.Add("云服务", "域名解析", "demo@example.com", "Dns!8848demo", "dns.example.com", "")
				_ = a.acc.Add("开发工具", "代码托管", "dev", "Git#demo-2026", "git.example.com", "只读令牌")
				_ = a.acc.Add("社区", "技术论坛", "demo@example.com", "Forum-2026", "bbs.example.com", "")
				_ = a.acc.Add("", "内部测试站", "admin", "demo1234", "test.example.com", "改了记得同步")
			}
		}
		if t == "mdpage" {
			if f := os.Getenv("CLM_MP_FILE"); f != "" && a.mp != nil {
				_ = a.mp.Open(f)
			}
			if v := os.Getenv("CLM_MP_TPL"); v != "" && a.mp != nil {
				if n, err := strconv.Atoi(v); err == nil {
					a.mp.SetTemplate(n)
				}
			}
			if v := os.Getenv("CLM_MP_PLAT"); v != "" && a.mp != nil {
				if n, err := strconv.Atoi(v); err == nil {
					a.mp.SetPlatform(n)
				}
			}
			if v := os.Getenv("CLM_MP_SAVE"); v != "" && a.mp != nil {
				html, _ := a.mp.Clipboard()
				if html == "" {
					html, _ = a.mp.Clipboard()
				}
				_ = os.WriteFile(v, []byte(html), 0o644)
			}
			if v := os.Getenv("CLM_MP_SPLIT"); v != "" && a.mp != nil {
				if f, err := strconv.ParseFloat(v, 32); err == nil {
					a.mp.SetSplit(float32(f))
				}
			}
			if os.Getenv("CLM_MP_COPY") != "" && a.mp != nil {
				go func() {
					time.Sleep(2 * time.Second)
					html, text := a.mp.Clipboard()
					if err := a.copyRich(html, text); err != nil {
						log.Printf("copy: %v", err)
						return
					}
					got, err := mygo.Clipboard.ReadFormat(transfer.HTML)
					log.Printf("copy: html %d bytes on the clipboard, read back %d (%v), text %d",
						len(html), len(got), err, len(text))
				}()
			}
		}
		if t == "mindmap" {
			if f := os.Getenv("CLM_MM_FORGET"); f != "" && a.mm != nil {
				a.forgetMarkdown(f)
			}
			if f := os.Getenv("CLM_MM_FILE"); f != "" && a.mm != nil {
				_ = a.mm.Open(f)
				if v := os.Getenv("CLM_MM_PALETTE"); v != "" {
					if n, err := strconv.Atoi(v); err == nil {
						a.mm.SetPalette(n)
					}
				}
				if p := os.Getenv("CLM_MM_EXPORT"); p != "" {
					format := 0
					if f := os.Getenv("CLM_MM_FORMAT"); f != "" {
						format, _ = strconv.Atoi(f)
					}
					go func() {
						time.Sleep(3 * time.Second)
						if err := a.mm.ExportTo(p, format); err != nil {
							log.Printf("export: %v", err)
						}
					}()
				}
				if v := os.Getenv("CLM_MM_ZOOMAT"); v != "" {
					var x, y, z float32
					if _, err := fmt.Sscanf(v, "%f,%f,%f", &x, &y, &z); err == nil {
						go func() {
							time.Sleep(2 * time.Second)
							a.mm.ZoomAt(x, y, z)
						}()
					}
				}
				if v := os.Getenv("CLM_MM_LINK"); v != "" {
					if n, err := strconv.Atoi(v); err == nil {
						a.mm.SetLink(n)
					}
				}
				if v := os.Getenv("CLM_MM_PAN"); v != "" {
					var dx, dy float32
					if _, err := fmt.Sscanf(v, "%f,%f", &dx, &dy); err == nil {
						a.mm.SetPan(dx, dy)
					}
				}
				if os.Getenv("CLM_MM_FOLD") != "" {
					a.mm.FoldFirst()
				}
			}
		}
	}
	page := os.Getenv("CLM_PAGE")
	if page != "" {
		a.page = page
		go func() {
			time.Sleep(2 * time.Second)
			a.win.Update(func() { a.page = page })
		}()
	}
	if t := os.Getenv("CLM_THEME"); t != "" {
		a.settings.Theme = t
	}
	if l := os.Getenv("CLM_LANG"); l != "" {
		a.settings.Language = l
		appLang.Store(l)
	}
	if r := os.Getenv("CLM_RANGE"); r != "" {
		if n, err := strconv.Atoi(r); err == nil && n >= 0 && n <= 3 {
			a.rangeIdx = n
		}
	}
	if os.Getenv("CLM_CONFIRM") == "1" {
		go func() {
			time.Sleep(5 * time.Second)
			a.win.Update(func() {
				for _, sw := range a.software {
					if sw.Source != "system" {
						a.confirmSW = sw
						a.confirmOpen = true
						break
					}
				}
			})
		}()
	}
	if os.Getenv("CLM_SELECT_PROC") == "1" {
		go func() {
			time.Sleep(2 * time.Second)
			a.win.Update(func() {
				if len(a.procRows) > 0 {
					a.procSel = 0
				}
			})
		}()
	}
	if p := os.Getenv("CLM_SSH_DB"); p != "" {
		if st, err := openSSHStoreAt(p); err == nil {
			a.ssh.store = st
			a.ssh.tree = st.tree()
		}
	}
	if v := os.Getenv("CLM_VPN_SEED"); v != "" && a.vpn != nil {
		a.vpn.DebugSeedForScript()
		if v != "1" {
			if i, err := strconv.Atoi(v); err == nil {
				a.vpn.DebugEditFirst(i)
			}
		}
	}
	if v := os.Getenv("CLM_VPN_DIALOG"); v != "" {
		go func() {
			time.Sleep(2 * time.Second)
			a.win.Update(func() {
				switch v {
				case "sub":
					a.vpn.OpenSubDialog("机场 C", "https://c.example/api/v1/client/subscribe?token=abc")
				case "node":
					a.vpn.OpenNodeDialog(vpn.NodeForm{Name: "自建 · 新加坡", Proto: 0,
						Host: "198.51.100.7", Port: "8388", Pass: "s3cret", User: "aes-256-gcm"})
				case "edit":
					a.vpn.DebugEditFirstManual()
				case "node2":
					a.vpn.OpenNodeDialog(vpn.NodeForm{Name: "公司代理", Proto: 1,
						Host: "10.0.0.9", Port: "1080", User: "jcf", Pass: "pass"})
				}
			})
		}()
	}
	if v := os.Getenv("CLM_VPN_AUTO"); v != "" {
		go func() {
			time.Sleep(2 * time.Second)
			a.win.Update(func() {
				if a.vpn == nil {
					return
				}
				if v == "off" {
					a.vpn.DebugSetSysProxy(false)
					return
				}
				_ = a.vpn.DebugAddNode(vpn.Node{
					Name: "本地测试", Proto: "SOCKS5", Host: "127.0.0.1", Port: 1080,
				})
				a.vpn.DebugConnect()
			})
		}()
	}
	if v := os.Getenv("CLM_LT"); v != "" {
		go func() {
			time.Sleep(2 * time.Second)
			a.win.Update(func() {
				a.lt.cfg.Target = "http://127.0.0.1:8080/"
				a.lt.cfg.Name = "本地 HTTP"
				a.lt.cfg.Concurrency = 20
				a.lt.cfg.Duration = 5
				if v == "short" {
					a.lt.cfg.Duration = 1
				}
				if v == "fail" {
					a.lt.cfg.Target = "http://127.0.0.1:9/"
					a.lt.cfg.Duration = 2
				}
				a.lt.syncTexts()
				if v == "kv" {
					a.lt.cfg.Name = "带参数请求"
					a.lt.cfg.Target = "https://httpbin.org/post"
					a.lt.cfg.Method = "POST"
					a.lt.cfg.HeaderKV = []kvPair{
						{K: "Content-Type", V: "application/x-www-form-urlencoded"},
						{K: "Authorization", V: "Bearer demo-token"},
					}
					a.lt.cfg.BodyMode = ltBodyKV
					a.lt.cfg.BodyKV = []kvPair{
						{K: "name", V: "clm"},
						{K: "count", V: "3"},
					}
					a.lt.syncTexts()
					return
				}
				if v == "saves" {
					st := a.ssh.store
					if st == nil {
						return
					}
					a.lt.cfg.Name = "官网测试"
					a.lt.applyTexts()
					if id, err := st.ltSaveConfig(a.lt.cfg); err == nil {
						a.lt.cfg.ID = id
					}
					a.lt.cfg = ltConfig{Name: "内网接口", Proto: ltHTTP,
						Target: "http://10.0.0.8:9000/api", Method: "POST",
						Concurrency: 50, Duration: 30, Timeout: 3000}
					a.lt.syncTexts()
					a.lt.applyTexts()
					if id, err := st.ltSaveConfig(a.lt.cfg); err == nil {
						a.lt.cfg.ID = id
					}
					a.lt.loadConfigs(st)
					return
				}
				if v == "export" {
					a.lt.cfg.Duration = 2
					a.lt.syncTexts()
					a.lt.startRun(a.ssh.store)
					go func() {
						time.Sleep(5 * time.Second)
						a.win.Update(func() { a.lt.setExport(true) })
					}()
					return
				}
				if v == "compare" {
					a.lt.loadConfigs(a.ssh.store)
					a.lt.setCompare(true)
					return
				}
				a.lt.startRun(a.ssh.store)
			})
		}()
	}
	if os.Getenv("CLM_SSH_GROUP") == "1" {
		go func() {
			time.Sleep(2500 * time.Millisecond)
			a.win.Update(func() {
				a.ssh.groupName, a.ssh.renameID = "", 0
				a.ssh.groupOpen = true
			})
		}()
	}
	if v := os.Getenv("CLM_SSH_DIALOG"); v != "" {
		go func() {
			time.Sleep(3 * time.Second)
			a.win.Update(func() {
				switch v {
				case "xferdel":
					a.ssh.startXfer(30, 2)
					for i := 0; i < 8; i++ {
						a.ssh.stepXfer("old-build/obj" + fmt.Sprint(i) + ".o")
					}
				case "xfer":
					a.ssh.startXfer(12, 0)
					for i := 0; i < 5; i++ {
						a.ssh.stepXfer("uploading-file-" + fmt.Sprint(i) + ".png")
					}
				case "rename":
					a.ssh.renameFrom = "/tmp/go.mod"
					a.ssh.renameName = "go.mod"
					a.ssh.renaming = true
				case "delete":
					a.ssh.delFile = "/tmp/go.mod"
					a.ssh.deleting = true
				case "menu":
					a.ssh.fileMenu = "/tmp/go.mod"
				case "connecting":
					a.ssh.mu.Lock()
					a.ssh.connecting = true
					defer a.ssh.mu.Unlock()
					a.ssh.status = "连接中 demo@127.0.0.1:2222"
				}
			})
		}()
	}
	if v := os.Getenv("CLM_SSH_EDIT"); v != "" {
		go func() {
			time.Sleep(2500 * time.Millisecond)
			a.win.Update(func() {
				for _, hs := range a.ssh.tree.hosts {
					for _, x := range hs {
						if x.Name == v {
							a.ssh.editHost = x
							a.ssh.editing = true
						}
					}
				}
			})
		}()
	}
	if v := os.Getenv("CLM_SSH_MENU"); v != "" {
		go func() {
			time.Sleep(2500 * time.Millisecond)
			a.win.Update(func() {
				for _, hs := range a.ssh.tree.hosts {
					for _, x := range hs {
						if x.Name == v {
							a.ssh.menuFor = x.ID
						}
					}
				}
			})
		}()
	}
	if os.Getenv("CLM_SSH_CONNECT") != "" {
		go func() {
			time.Sleep(2500 * time.Millisecond)
			var target sshHost
			for _, h := range a.ssh.tree.hosts {
				for _, x := range h {
					if x.Name == os.Getenv("CLM_SSH_CONNECT") {
						target = x
					}
				}
			}
			if target.ID == 0 {
				return
			}
			a.win.Update(func() { a.openSSH(target) })
			time.Sleep(1200 * time.Millisecond)
			a.win.Update(func() { a.ssh.input = "uname -a" })
			time.Sleep(400 * time.Millisecond)
			a.win.Update(func() {
				cmd := a.ssh.input
				a.ssh.input = ""
				a.ssh.send(cmd)
			})
			time.Sleep(600 * time.Millisecond)
			a.win.Update(func() { a.ssh.send("cd /tmp") })
			time.Sleep(900 * time.Millisecond)
			a.win.Update(func() { a.ssh.send("ls") })
		}()
	}
	if os.Getenv("CLM_SSH") == "1" {
		go func() {
			time.Sleep(1500 * time.Millisecond)
			st := a.ssh.store
			if st == nil {
				return
			}
			if len(st.hosts()) > 0 {
				a.win.Update(func() { a.ssh.reload() })
				return
			}
			prod, _ := st.addGroup("生产环境")
			test, _ := st.addGroup("测试环境")
			_, _ = st.saveHost(sshHost{GroupID: prod, Name: "web-01", Addr: "10.0.1.11", Port: 22, User: "root", Password: "x"})
			_, _ = st.saveHost(sshHost{GroupID: prod, Name: "db-01", Addr: "10.0.1.21", Port: 2222, User: "deploy", Password: "x"})
			_, _ = st.saveHost(sshHost{GroupID: test, Name: "staging", Addr: "10.0.2.31", Port: 22, User: "ubuntu", Password: "x"})
			_, _ = st.saveHost(sshHost{Name: "local vm", Addr: "127.0.0.1", Port: 2200, User: "root", Password: "x"})
			_, _ = st.saveHost(sshHost{GroupID: test, Name: "demo", Addr: "127.0.0.1", Port: 2222, User: "demo", Password: "demo"})
			a.win.Update(func() { a.ssh.reload() })
		}()
	}
	if mode := os.Getenv("CLM_NET"); mode != "" {
		go func() {
			time.Sleep(2 * time.Second)
			a.win.Update(func() {
				a.net.server.host, a.net.server.port = "127.0.0.1", "0"
				switch mode {
				case "http":
					a.net.server.proto, a.net.client.proto = protoHTTP, protoHTTP
					a.net.server.msg = `{"ok":true,"from":"Clm0123"}`
					a.net.client.path = "/api/status"
				case "ws":
					a.net.server.proto, a.net.client.proto = protoWS, protoWS
					a.net.client.path = "/socket"
				}
				a.net.startServer()
				if a.net.server.ln != nil {
					_, port, _ := net.SplitHostPort(a.net.server.ln.Addr().String())
					a.net.client.host, a.net.client.port = "127.0.0.1", port
					a.net.connectClient()
				}
			})
			time.Sleep(900 * time.Millisecond)
			a.win.Update(func() {
				a.net.client.msg = "GET /status HTTP/1.1"
				a.net.sendClient()
			})
			if mode == "few" {
				return
			}
			if mode == "spam" {
				for i := 1; i <= 20; i++ {
					a.win.Update(func() {
						a.net.client.msg = fmt.Sprintf("message %02d", i)
						a.net.sendClient()
					})
					time.Sleep(120 * time.Millisecond)
				}
				return
			}
			time.Sleep(600 * time.Millisecond)
			a.win.Update(func() {
				a.net.server.msg = `HTTP/1.1 200 OK · {"ok":true}`
				a.net.sendServer()
			})
		}()
	}
	if v := os.Getenv("CLM_DETAIL"); v != "" {
		go func() {
			time.Sleep(3 * time.Second)
			n := 0
			fmt.Sscanf(v, "%d", &n)
			a.win.Update(func() {
				if n >= 0 && n < len(a.swRows) {
					a.swSel = n
					a.openDetail(a.swRows[n])
				}
			})
		}()
	}
	if v := os.Getenv("CLM_SELECT_SW"); v != "" {
		go func() {
			time.Sleep(3 * time.Second)
			a.win.Update(func() {
				n := 0
				fmt.Sscanf(v, "%d", &n)
				if n >= 0 && n < len(a.swRows) {
					a.swSel = n
				}
			})
		}()
	}
	if os.Getenv("CLM_CLEAN_AUTO") == "1" {
		go func() {
			time.Sleep(3 * time.Second)
			a.win.Update(func() { a.startClean() })
		}()
	}
	if os.Getenv("CLM_SCAN") == "1" {
		go func() {
			time.Sleep(time.Second)
			a.win.Update(func() { a.startDiskScan() })
		}()
	}
	if path := os.Getenv("CLM_TRAY_IMAGE"); path != "" {
		go func() {
			time.Sleep(4 * time.Second)
			if png := trayImagePNG(a); len(png) > 0 {
				_ = os.WriteFile(path, png, 0o644)
			}
		}()
	}
	if path := os.Getenv("CLM_PANEL"); path != "" {
		go func() {
			time.Sleep(2 * time.Second)
			a.win.Update(func() { a.togglePanel() })
			time.Sleep(1200 * time.Millisecond)
			if a.flyout != nil {
				if png, err := a.flyout.CapturePage(); err == nil {
					_ = os.WriteFile(path, png, 0o644)
				}
			}
			if os.Getenv("CLM_QUIT") == "1" {
				time.Sleep(200 * time.Millisecond)
				if a.vpn != nil {
					a.vpn.Close()
					fmt.Fprintf(os.Stderr, "vpn closed, proxy off done\n")
				}
				os.Exit(0)
			}
		}()
	}
	path := os.Getenv("CLM_CAPTURE")
	if path == "" {
		return
	}
	delay := 4
	if v, err := strconv.Atoi(os.Getenv("CLM_CAPTURE_DELAY")); err == nil && v > 0 {
		delay = v
	}
	go func() {
		time.Sleep(time.Duration(delay) * time.Second)
		png, err := a.win.CapturePage()
		if err != nil {
			println("capture:", err.Error())
		} else {
			// Masks what a screenshot must not carry, such as the machine
			// name in the sidebar's foot.
			if spec := os.Getenv("CLM_MOSAIC"); spec != "" {
				if masked, err := applyMosaic(png, spec); err != nil {
					println("mosaic:", err.Error())
				} else {
					png = masked
				}
			}
			if err := os.WriteFile(path, png, 0o644); err != nil {
				println("write:", err.Error())
			}
		}
		if os.Getenv("CLM_QUIT") == "1" {
			time.Sleep(200 * time.Millisecond)
			if a.vpn != nil {
				a.vpn.Close()
			}
			os.Exit(0)
		}
	}()
}
