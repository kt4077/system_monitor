//go:build darwin

package main

import (
	"errors"
	"fmt"
	"net"
	"os/exec"
	"strings"
	"time"

	"github.com/xjasonlyu/tun2socks/v2/engine"
)

func execCommand(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	return string(out), err
}

// peerUID reads the user id of the other end of a Unix socket.
func peerUID(conn net.Conn) (int, bool) {
	uc, ok := conn.(*net.UnixConn)
	if !ok {
		return 0, false
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return 0, false
	}
	uid := -1
	var credErr error
	_ = raw.Control(func(fd uintptr) {
		cred, err := getPeerCred(fd)
		if err != nil {
			credErr = err
			return
		}
		uid = cred
	})
	if credErr != nil || uid < 0 {
		return 0, false
	}
	return uid, true
}

// on brings the tunnel up: tun2socks takes the traffic, the routing table
// sends everything into it except the proxy server itself.
func (t *tunnel) on(socksPort int, peer string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.up {
		return nil
	}
	if socksPort <= 0 {
		return fmt.Errorf("没有本地代理端口")
	}
	gw, ip := defaultGateway(), resolveFirst(peer)
	if gw == "" || ip == "" {
		return fmt.Errorf("无法确定节点地址或默认网关")
	}
	before := utuns()

	engine.Insert(&engine.Key{
		Device:   "utun",
		Proxy:    fmt.Sprintf("socks5://127.0.0.1:%d", socksPort),
		MTU:      1500,
		LogLevel: "warning",
	})
	go engine.Start()

	// tun2socks picks the unit itself; the new one is the interface that
	// was not there a moment ago.
	iface := ""
	for i := 0; i < 50; i++ {
		time.Sleep(100 * time.Millisecond)
		for name := range utuns() {
			if !before[name] {
				iface = name
				break
			}
		}
		if iface != "" {
			break
		}
	}
	if iface == "" {
		engine.Stop()
		return fmt.Errorf("虚拟网卡没有创建")
	}
	t.iface = iface

	// Resolve and protect the peer before changing any default routes.
	if _, err := run("route", "add", "-host", ip, gw); err != nil {
		engine.Stop()
		return err
	}
	t.saved = append(t.saved, "-host "+ip)
	// Half the address space each: the default route itself stays, so a
	// crash of the helper does not take the network down with it.
	for _, cidr := range []string{"0.0.0.0/1", "128.0.0.0/1"} {
		if _, err := run("route", "add", "-net", cidr, "-interface", iface); err != nil {
			cleanup := t.removeRoutes()
			engine.Stop()
			return errors.Join(err, cleanup)
		}
		t.saved = append(t.saved, cidr)
	}
	t.up = true
	return nil
}

// off takes the tunnel down and puts the routing table back.
func (t *tunnel) off() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.up {
		return nil
	}
	err := t.removeRoutes()
	engine.Stop()
	t.up = false
	t.iface = ""
	return err
}

// removeRoutes deletes what on added.
func (t *tunnel) removeRoutes() error {
	var failures error
	for i := len(t.saved) - 1; i >= 0; i-- {
		kind, r := "-net", t.saved[i]
		if strings.HasPrefix(r, "-host ") {
			kind, r = "-host", strings.TrimPrefix(r, "-host ")
		}
		_, err := run("route", "delete", kind, r)
		failures = errors.Join(failures, err)
	}
	t.saved = nil
	return failures
}

// utuns is the set of tunnel interfaces the system has now.
func utuns() map[string]bool {
	out, err := exec.Command("ifconfig", "-l").Output()
	if err != nil {
		return map[string]bool{}
	}
	set := map[string]bool{}
	for _, name := range strings.Fields(string(out)) {
		if strings.HasPrefix(name, "utun") {
			set[name] = true
		}
	}
	return set
}

// defaultGateway is the gateway of the default route, which the proxy
// server keeps using.
func defaultGateway() string {
	out, err := exec.Command("route", "-n", "get", "default").Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "gateway:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "gateway:"))
		}
	}
	return ""
}

// resolveFirst is the first address a host name resolves to.
func resolveFirst(host string) string {
	addrs, err := net.LookupIP(host)
	if err == nil {
		for _, ip := range addrs {
			if ip.To4() != nil {
				return ip.String()
			}
		}
	}
	return ""
}
