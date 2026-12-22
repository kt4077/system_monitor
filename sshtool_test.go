package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pkg/sftp"
	"github.com/zalando/go-keyring"
	"golang.org/x/crypto/ssh"
)

func TestSSHStore(t *testing.T) {
	keyring.MockInit()
	defer keyring.MockRestore()
	dir := t.TempDir()
	db, err := openSSHStoreAt(filepath.Join(dir, "ssh.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.close()

	g1, err := db.addGroup("prod")
	if err != nil {
		t.Fatal(err)
	}
	g2, _ := db.addGroup("staging")

	id, err := db.saveHost(sshHost{GroupID: g1, Name: "web", Addr: "10.0.0.1", Port: 22, User: "root", Password: "x"})
	if err != nil {
		t.Fatal(err)
	}
	tree := db.tree()
	if len(tree.groups) != 2 {
		t.Fatalf("groups = %d, want 2", len(tree.groups))
	}
	if got := len(tree.hosts[g1]); got != 1 {
		t.Fatalf("hosts of prod = %d, want 1", got)
	}

	saved := tree.hosts[g1][0]
	if pass, err := saved.secret(); err != nil || pass != "x" || saved.Password != "" || saved.Credential == "" {
		t.Fatalf("credential storage: %v", err)
	}
	// moving a connection to another group
	if err := db.moveHost(id, g2); err != nil {
		t.Fatal(err)
	}
	tree = db.tree()
	if len(tree.hosts[g1]) != 0 || len(tree.hosts[g2]) != 1 {
		t.Fatalf("move failed: %+v", tree.hosts)
	}

	// a deleted group leaves its connections ungrouped
	if err := db.deleteGroup(g2); err != nil {
		t.Fatal(err)
	}
	tree = db.tree()
	if len(tree.loose) != 1 {
		t.Fatalf("loose = %d, want 1", len(tree.loose))
	}
	if tree.loose[0].GroupID != 0 {
		t.Fatalf("host kept group %d after the group went", tree.loose[0].GroupID)
	}

	// history keeps the newest first
	db.addHistory(id, "ls", 1)
	db.addHistory(id, "pwd", 2)
	if h := db.history(id, 10); len(h) != 2 || h[0] != "pwd" {
		t.Fatalf("history = %v", h)
	}

	if err := db.deleteHost(id); err != nil {
		t.Fatal(err)
	}
	if got := len(db.hosts()); got != 0 {
		t.Fatalf("hosts after delete = %d", got)
	}
}

// testSSHServer is a shell that echoes what it reads, and serves SFTP.
func testSSHServer(t *testing.T) (host string, port int, stop func()) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if c.User() == "tester" && string(pass) == "secret" {
				return nil, nil
			}
			return nil, io.EOF
		},
	}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			go serveTestSSH(nc, cfg)
		}
	}()
	addr := ln.Addr().(*net.TCPAddr)
	return addr.IP.String(), addr.Port, func() { _ = ln.Close() }
}

func serveTestSSH(nc net.Conn, cfg *ssh.ServerConfig) {
	sc, chans, reqs, err := ssh.NewServerConn(nc, cfg)
	if err != nil {
		return
	}
	defer sc.Close()
	go ssh.DiscardRequests(reqs)
	for nch := range chans {
		if nch.ChannelType() != "session" {
			_ = nch.Reject(ssh.UnknownChannelType, "only sessions")
			continue
		}
		ch, chReqs, err := nch.Accept()
		if err != nil {
			continue
		}
		go func() {
			for req := range chReqs {
				switch req.Type {
				case "pty-req":
					_ = req.Reply(true, nil)
				case "shell":
					_ = req.Reply(true, nil)
					go func() {
						_, _ = io.WriteString(ch, "ready")
						buf := make([]byte, 1024)
						for {
							n, err := ch.Read(buf)
							if n > 0 {
								text := strings.NewReplacer("\x03", "[INT]", "\t", "[TAB]", "\x1b[A", "[UP]", "\r", "[ENTER]").Replace(string(buf[:n]))
								_, _ = io.WriteString(ch, "echo: "+text)
							}
							if err != nil {
								return
							}
						}
					}()
				case "subsystem":
					_ = req.Reply(true, nil)
					go func() {
						srv, err := sftp.NewServer(ch, sftp.WithServerWorkingDirectory("/"))
						if err == nil {
							_ = srv.Serve()
						}
					}()
				default:
					_ = req.Reply(false, nil)
				}
			}
		}()
	}
}

func awaitSSH(t *testing.T, tool *sshTool, what string, ok func() bool) {
	t.Helper()
	guard := time.NewTimer(time.Minute)
	defer guard.Stop()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for !ok() {
		if tool.errNow() {
			t.Fatalf("%s: %s", what, tool.statusNow())
		}
		select {
		case <-tick.C:
		case <-guard.C:
			t.Fatalf("%s: %s", what, tool.statusNow())
		}
	}
}
func connectTestSSH(t *testing.T) *sshTool {
	t.Helper()
	t.Setenv("CLM_DATA_DIR", t.TempDir())
	host, port, stop := testSSHServer(t)
	t.Cleanup(stop)
	tool := newSSHTool()
	t.Cleanup(tool.close)
	tool.dial(sshHost{Name: "test", Addr: host, Port: port, User: "tester", Password: "secret"})
	var prompt *hostPrompt
	awaitSSH(t, tool, "fingerprint", func() bool { tool.mu.Lock(); defer tool.mu.Unlock(); prompt = tool.prompt; return prompt != nil })
	prompt.answer <- true
	awaitSSH(t, tool, "shell", tool.ready)
	return tool
}
func TestSSHToolDial(t *testing.T) {
	tool := connectTestSSH(t)
	term := tool.connection().term
	awaitSSH(t, tool, "prompt without newline", func() bool { return strings.Contains(term.Text(), "ready") })
	tool.send("hello")
	awaitSSH(t, tool, "echo", func() bool { return strings.Contains(term.Text(), "echo: hello") })
	tool.close()
	if tool.ready() {
		t.Fatal("still ready after close")
	}
}

func TestCDTarget(t *testing.T) {
	cases := []struct {
		cmd, cwd, home, want string
		ok                   bool
	}{
		{"cd /root", "/", "/home/u", "/root", true},
		{"cd", "/root", "/home/u", "/home/u", true},
		{"cd ~", "/root", "/home/u", "/home/u", true},
		{"cd ~/work", "/", "/home/u", "/home/u/work", true},
		{"cd logs", "/var", "/home/u", "/var/logs", true},
		{"cd ..", "/var/log", "/home/u", "/var", true},
		{"cd /etc && ls", "/", "/home/u", "/etc", true},
		{"ls -la", "/", "/home/u", "", false},
		{"cdrom", "/", "/home/u", "", false},
		{"echo cd", "/", "/home/u", "", false},
	}
	for _, c := range cases {
		got, ok := cdTarget(c.cmd, c.cwd, c.home)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("cdTarget(%q, %q) = %q, %v; want %q, %v", c.cmd, c.cwd, got, ok, c.want, c.ok)
		}
	}
}

func TestSSHUpload(t *testing.T) {
	tool := connectTestSSH(t)
	awaitSSH(t, tool, "sftp", func() bool { c := tool.connection(); return c != nil && c.sftp != nil })
	// a local directory and the one it goes to are different: uploading a
	// file onto itself would truncate it
	local := filepath.Join(t.TempDir(), "hello.txt")
	if err := os.WriteFile(local, []byte("uploaded from the test"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	remote := filepath.Join(dir, "hello.txt")
	tool.upload([]string{local}, dir)

	awaitSSH(t, tool, "upload", func() bool {
		data, err := os.ReadFile(remote)
		return err == nil && string(data) == "uploaded from the test"
	})
	tool.close()
}

func TestSSHDirHistory(t *testing.T) {
	tool := &sshTool{status: "test", histAt: -1}
	// no server: the listing fails, the history is what is checked
	tool.goDir("/a")
	tool.goDir("/a/b")
	tool.goDir("/a/b/c")
	if !tool.canBack() || tool.canForward() {
		t.Fatal("history after three dirs")
	}
	tool.goBack()
	if tool.hist[tool.histAt] != "/a/b" {
		t.Fatalf("back went to %q", tool.hist[tool.histAt])
	}
	tool.goBack()
	if tool.hist[tool.histAt] != "/a" {
		t.Fatalf("back went to %q", tool.hist[tool.histAt])
	}
	tool.goForward()
	if tool.hist[tool.histAt] != "/a/b" {
		t.Fatalf("forward went to %q", tool.hist[tool.histAt])
	}
	// a new dir drops what was ahead
	tool.goDir("/x")
	if tool.canForward() || tool.hist[tool.histAt] != "/x" {
		t.Fatalf("history after a new dir: %v at %d", tool.hist, tool.histAt)
	}
}

func TestSSHNativeInput(t *testing.T) {
	tool := connectTestSSH(t)
	term := tool.connection().term
	a := &app{ssh: tool, sshTabs: []*sshTool{tool}, pal: paletteFor(false), sshLeftW: 262, sshRightW: 300, tool: "ssh"}
	tt := ui.NewTester(a.sshPage, 1200, 800)
	tt.Frame()
	tt.Type("你好")
	tt.Key(0, ui.KeyEnter)
	tt.Key(0, ui.KeyTab)
	tt.Key(ui.Ctrl, ui.KeyC)
	tt.Key(0, ui.KeyUp)
	awaitSSH(t, tool, "native input", func() bool {
		output := term.Text()
		return strings.Contains(output, "你好") && strings.Contains(output, "[INT]") && strings.Contains(output, "[TAB]") && strings.Contains(output, "[UP]") && strings.Contains(output, "[ENTER]")
	})
	tt.Frame()
	if cols, rows := term.Size(); cols <= 0 || rows <= 0 || (cols == 80 && rows == 24) {
		t.Fatalf("size %dx%d", cols, rows)
	}
}
func TestSSHHostKeyChange(t *testing.T) {
	file := filepath.Join(t.TempDir(), "known_hosts")
	addr := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 2222}
	key := func() ssh.PublicKey {
		_, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		signer, err := ssh.NewSignerFromKey(priv)
		if err != nil {
			t.Fatal(err)
		}
		return signer.PublicKey()
	}
	first := key()
	if err := checkHost(file, addr.String(), addr, first, true); err != nil {
		t.Fatal(err)
	}
	if err := checkHost(file, addr.String(), addr, first, false); err != nil {
		t.Fatal(err)
	}
	if err := checkHost(file, addr.String(), addr, key(), true); err == nil {
		t.Fatal("accepted changed key")
	}
}
func TestSSHCancelledDownload(t *testing.T) {
	tool := connectTestSSH(t)
	awaitSSH(t, tool, "files", func() bool { c := tool.connection(); return c != nil && c.sftp != nil })
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	if err := os.WriteFile(src, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	tool.cancelXfer()
	if err := downloadFile(tool.connection(), src, dst, tool); err != errXferCancelled {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "old" {
		t.Fatal("existing file was truncated")
	}
}

func TestSSHLegacyPasswordMigration(t *testing.T) {
	keyring.MockInit()
	defer keyring.MockRestore()
	st, err := openSSHStoreAt(filepath.Join(t.TempDir(), "legacy.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.close()
	if _, err = st.db.Exec("INSERT INTO hosts(name,addr,user,password) VALUES('old','local','test','old-password')"); err != nil {
		t.Fatal(err)
	}
	h := st.hosts()[0]
	if err = st.migratePassword(h); err != nil {
		t.Fatal(err)
	}
	migrated := st.hosts()[0]
	pass, err := migrated.secret()
	if migrated.Password != "" || pass != "old-password" || err != nil {
		t.Fatal("legacy password migration failed")
	}
}

func TestSSHTabsIndependent(t *testing.T) {
	first := connectTestSSH(t)
	h := first.connection().host
	h.Password = "secret"
	a := &app{ssh: first, sshTabs: []*sshTool{first}}
	a.openSSH(h)
	second := a.ssh
	defer a.closeSSH()
	awaitSSH(t, second, "same host in a second tab", second.ready)
	a.closeTab(0)
	if a.ssh != second || first.ready() || len(a.sshTabs) != 1 {
		t.Fatal("wrong tab closed")
	}
	second.send("still-here")
	awaitSSH(t, second, "second tab after closing first", func() bool { return strings.Contains(second.connection().term.Text(), "still-here") })
}
