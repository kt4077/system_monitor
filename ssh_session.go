package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
)

// Every tab owns a single transport for its lifetime. The terminal plugin
// serializes writes (keystrokes, paste and VT replies) off the UI thread.
type sshPTY struct {
	io.Reader
	io.Writer
	client  *ssh.Client
	session *ssh.Session
}

func (p *sshPTY) Close() error                { return p.client.Close() }
func (p *sshPTY) Resize(cols, rows int) error { return p.session.WindowChange(rows, cols) }

type sshConn struct {
	host sshHost
	term *terminal.Terminal
	sftp *sftp.Client
}

type hostPrompt struct {
	address, fingerprint string
	answer               chan bool
}

var knownHostsMu sync.Mutex

func checkHost(file, address string, remote net.Addr, key ssh.PublicKey, save bool) error {
	knownHostsMu.Lock()
	defer knownHostsMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	verify, err := knownhosts.New(file)
	if err != nil {
		return err
	}
	err = verify(address, remote, key)
	var unknown *knownhosts.KeyError
	if save && errors.As(err, &unknown) && len(unknown.Want) == 0 {
		_, err = fmt.Fprintln(f, knownhosts.Line([]string{address}, key))
	}
	return err
}

func (t *sshTool) verify(ctx context.Context, address string, remote net.Addr, key ssh.PublicKey) error {
	file := filepath.Join(dataDir(), "known_hosts")
	err := checkHost(file, address, remote, key, false)
	var unknown *knownhosts.KeyError
	if !errors.As(err, &unknown) {
		return err
	}
	if len(unknown.Want) != 0 {
		return fmt.Errorf("%s %s · %s", T("SSH Key Changed"), address, ssh.FingerprintSHA256(key))
	}
	p := &hostPrompt{address, ssh.FingerprintSHA256(key), make(chan bool, 1)}
	t.mu.Lock()
	if ctx.Err() != nil {
		t.mu.Unlock()
		return ctx.Err()
	}
	t.prompt = p
	t.mu.Unlock()
	t.wake()
	defer func() { t.mu.Lock(); t.prompt = nil; t.mu.Unlock(); t.wake() }()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case ok := <-p.answer:
		if !ok {
			return errors.New(T("SSH Untrusted"))
		}
		return checkHost(file, address, remote, key, true)
	}
}

func sshAuth(h sshHost) (ssh.AuthMethod, error) {
	pass, err := h.secret()
	if err != nil {
		return nil, err
	}
	if h.Auth == 0 {
		return ssh.Password(pass), nil
	}
	data, err := os.ReadFile(expandHome(h.KeyPath))
	if err != nil {
		return nil, err
	}
	signer, err := ssh.ParsePrivateKey(data)
	var required *ssh.PassphraseMissingError
	if errors.As(err, &required) && pass != "" {
		signer, err = ssh.ParsePrivateKeyWithPassphrase(data, []byte(pass))
	}
	if err != nil {
		return nil, err
	}
	return ssh.PublicKeys(signer), nil
}

func (t *sshTool) wake() {
	if t.notify != nil {
		t.notify()
	}
}
func (t *sshTool) setNotify(fn func()) { t.notify = fn }
func (t *sshTool) setStatus(s string, bad bool) {
	t.mu.Lock()
	t.status, t.err = s, bad
	t.mu.Unlock()
	t.wake()
}
func (t *sshTool) connection() *sshConn { t.mu.Lock(); defer t.mu.Unlock(); return t.conn }
func (t *sshTool) ready() bool          { return t.connection() != nil }
func (t *sshTool) connectingNow() bool  { t.mu.Lock(); defer t.mu.Unlock(); return t.connecting }
func (t *sshTool) dial(h sshHost) {
	t.mu.Lock()
	if t.cancel != nil {
		t.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.cancel = cancel
	t.sel = h.ID
	t.connecting = true
	t.status, t.err = T("SSH Connecting")+h.String(), false
	t.mu.Unlock()
	t.wake()
	go func() {
		err := t.runSession(ctx, h)
		t.mu.Lock()
		t.connecting = false
		t.conn = nil
		t.files = nil
		t.cwd = ""
		t.listID++
		t.status, t.err = T("SSH Disconnected"), false
		if err != nil && ctx.Err() == nil {
			t.status, t.err = T("SSH Connect Failed")+err.Error(), true
		}
		t.mu.Unlock()
		cancel()
		t.wake()
	}()
}

func (t *sshTool) runSession(ctx context.Context, h sshHost) error {
	if err := terminal.Load(); err != nil {
		return err
	}
	var auth ssh.AuthMethod
	var agentConn net.Conn
	if h.Auth == 2 {
		socket := os.Getenv("SSH_AUTH_SOCK")
		if socket == "" {
			return errors.New(T("SSH No Agent"))
		}
		conn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "unix", socket)
		if err != nil {
			return err
		}
		agentConn = conn
		defer agentConn.Close()
		stopAgent := context.AfterFunc(ctx, func() { _ = conn.Close() })
		defer stopAgent()
		auth = ssh.PublicKeysCallback(agent.NewClient(conn).Signers)
	} else {
		method, err := sshAuth(h)
		if err != nil {
			return err
		}
		auth = method
	}
	legacy := h
	h.Password = ""
	addr := net.JoinHostPort(h.Addr, strconv.Itoa(h.Port))
	raw, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer raw.Close()
	stop := context.AfterFunc(ctx, func() { _ = raw.Close() })
	defer stop()
	_ = raw.SetDeadline(time.Now().Add(15 * time.Second))
	cfg := &ssh.ClientConfig{User: h.User, Auth: []ssh.AuthMethod{auth},
		HostKeyCallback: func(address string, remote net.Addr, key ssh.PublicKey) error {
			confirm, done := context.WithTimeout(ctx, 2*time.Minute)
			defer done()
			_ = raw.SetDeadline(time.Time{})
			err := t.verify(confirm, address, remote, key)
			_ = raw.SetDeadline(time.Now().Add(15 * time.Second))
			return err
		}}
	transport, chans, reqs, err := ssh.NewClientConn(raw, addr, cfg)
	if err != nil {
		return err
	}
	if agentConn != nil {
		_ = agentConn.Close()
	}
	client := ssh.NewClient(transport, chans, reqs)
	defer client.Close()
	sess, err := client.NewSession()
	if err != nil {
		return err
	}
	if err = sess.RequestPty("xterm-256color", 24, 80, ssh.TerminalModes{ssh.ECHO: 1}); err != nil {
		return err
	}
	in, err := sess.StdinPipe()
	if err != nil {
		return err
	}
	out, err := sess.StdoutPipe()
	if err != nil {
		return err
	}
	if err = sess.Shell(); err != nil {
		return err
	}
	_ = raw.SetDeadline(time.Time{})
	term, err := terminal.New(terminal.Options{Conn: &sshPTY{out, in, client, sess}})
	if err != nil {
		return err
	}
	defer term.Close()
	t.mu.Lock()
	if ctx.Err() != nil {
		t.mu.Unlock()
		return ctx.Err()
	}
	t.conn = &sshConn{host: h, term: term}
	t.connecting = false
	t.status, t.err = T("SSH Connected")+h.String(), false
	t.mu.Unlock()
	t.wake()
	// A missing or slow SFTP subsystem must not hold up the shell.
	go t.openFiles(ctx, client, h, term)
	if t.store != nil && legacy.Password != "" && legacy.Auth == 0 {
		go func() {
			if err := t.store.migratePassword(legacy); err != nil {
				t.setStatus(err.Error(), true)
			} else if t.refreshHosts != nil {
				t.refreshHosts()
			}
		}()
	}
	<-term.Done()
	_ = sess.Wait()
	return nil
}

func (t *sshTool) openFiles(ctx context.Context, client *ssh.Client, h sshHost, term *terminal.Terminal) {
	sc, err := sftp.NewClient(client)
	if err != nil {
		t.setFileErr(T("SSH No SFTP"))
		return
	}
	home, err := sc.Getwd()
	if err != nil || home == "" {
		home = "/"
	}
	t.mu.Lock()
	if ctx.Err() != nil || t.conn == nil {
		t.mu.Unlock()
		_ = sc.Close()
		return
	}
	t.conn = &sshConn{host: h, term: term, sftp: sc}
	t.home = home
	t.mu.Unlock()
	t.refreshFiles(home)
}

func (t *sshTool) close() {
	t.mu.Lock()
	if t.cancel != nil {
		t.cancel()
	}
	t.conn = nil
	t.connecting = false
	t.prompt = nil
	t.listID++
	t.files = nil
	t.cwd = ""
	t.xferCancel = true
	t.mu.Unlock()
	t.wake()
}
func (t *sshTool) send(cmd string) {
	if c := t.connection(); c != nil {
		c.term.Send([]byte(cmd + "\r"))
	}
}
func (t *sshTool) directory() string { t.mu.Lock(); defer t.mu.Unlock(); return t.cwd }
func expandHome(p string) string {
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[2:])
		}
	}
	return p
}
