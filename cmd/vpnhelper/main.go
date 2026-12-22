// Command vpnhelper is the privileged half of the VPN tool: it runs as root,
// creates the tunnel and changes the routing table, and takes orders from
// the app over a Unix socket.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
)

// request is one line the app sends.
type request struct {
	Cmd   string `json:"cmd"`
	On    bool   `json:"on"`
	Socks int    `json:"socks"`
	Peer  string `json:"peer"` // the proxy server, kept out of the tunnel
}

// reply is one line the helper sends back.
type reply struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
	State string `json:"state,omitempty"`
	Iface string `json:"iface,omitempty"`
	Lease bool   `json:"lease,omitempty"`
}

func main() {
	socket := flag.String("socket", "/var/run/clm0123-vpn.sock", "where the app talks to the helper")
	uid := flag.Int("uid", -1, "the user allowed to talk to the helper")
	flag.Parse()

	if os.Geteuid() != 0 {
		log.Fatal("vpnhelper must run as root")
	}
	_ = os.Remove(*socket)
	ln, err := net.Listen("unix", *socket)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	if err := os.Chmod(*socket, 0o600); err != nil {
		log.Fatalf("chmod: %v", err)
	}
	if err := os.Chown(*socket, *uid, 0); err != nil {
		log.Printf("chown: %v", err)
	}
	log.Printf("listening on %s for uid %d", *socket, *uid)

	t := &tunnel{}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-sig
		t.off()
		_ = os.Remove(*socket)
		os.Exit(0)
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Printf("accept: %v", err)
			continue
		}
		go serve(conn, t, *uid)
	}
}

// serve reads the requests of one connection.
func serve(conn net.Conn, t *tunnel, wantUID int) {
	defer conn.Close()
	if !peerAllowed(conn, wantUID) {
		_ = json.NewEncoder(conn).Encode(reply{Error: "forbidden"})
		return
	}
	serveLease(conn, t, &t.lease)
}

type tunnelControl interface {
	on(int, string) error
	off() error
	status() reply
}

func serveLease(conn net.Conn, t tunnelControl, lease *sync.Mutex) {
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	enc := json.NewEncoder(conn)
	owns := false
	defer func() {
		if owns {
			if err := t.off(); err != nil {
				log.Printf("release tunnel: %v", err)
			}
			lease.Unlock()
		}
	}()
	for sc.Scan() {
		var req request
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			_ = enc.Encode(reply{Error: err.Error()})
			continue
		}
		var result reply
		switch req.Cmd {
		case "ping", "status":
			result = t.status()
		case "lease":
			if req.On {
				if owns || !lease.TryLock() {
					result.Error = "tunnel busy"
					break
				}
				owns = true
				if err := t.on(req.Socks, req.Peer); err != nil {
					result.Error = err.Error()
					break
				}
				result = t.status()
			} else if owns {
				if err := t.off(); err != nil {
					result.Error = err.Error()
					break
				}
				owns = false
				lease.Unlock()
				result = reply{OK: true, State: "off"}
			} else {
				result.Error = "no active lease"
			}
		default:
			result.Error = "unknown command: " + req.Cmd
		}
		if enc.Encode(result) != nil {
			return
		}
	}
}

// tunnel is the state of the tunnel: whether it is up, and what the routing
// table looked like before it changed.
type tunnel struct {
	lease sync.Mutex
	mu    sync.Mutex
	up    bool
	iface string
	saved []string // routes to put back
}

func (t *tunnel) status() reply {
	t.mu.Lock()
	defer t.mu.Unlock()
	state := "off"
	if t.up {
		state = "on"
	}
	return reply{OK: true, Lease: true, State: state, Iface: t.iface}
}

// peerAllowed checks that the other end runs as the user the app runs as.
func peerAllowed(conn net.Conn, wantUID int) bool {
	if wantUID < 0 {
		return true
	}
	uid, ok := peerUID(conn)
	if !ok {
		return false
	}
	return uid == wantUID || uid == 0
}

// run executes a command and returns its combined output.
func run(name string, args ...string) (string, error) {
	out, err := execCommand(name, args...)
	if err != nil {
		return out, fmt.Errorf("%s %s: %v: %s", name, strings.Join(args, " "), err, strings.TrimSpace(out))
	}
	return out, nil
}
