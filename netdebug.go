package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	netLogCap = 300
	// netLogVisibleRows is about what the log card shows at once, under
	// which its rows stay at the top rather than at its end.
	netLogVisibleRows = 6
)

// The protocols both ends speak.
const (
	protoTCP = iota
	protoUDP
	protoHTTP
	protoWS
)

// Kinds of log entries.
const (
	netInfo = iota
	netSent
	netRecv
	netError
)

type netEntry struct {
	seq  int64
	at   time.Time
	kind int
	ok   int // 0 nothing to say, 1 success, 2 failure
	who  string
	text string
}

// Outcomes an entry can carry, which the log shows as success or fail.
const (
	netNone = iota
	netOK
	netFail
)

// netSide is one end of the tool: a server that listens, or a client that
// dials.
type netSide struct {
	proto  int
	host   string
	port   string
	path   string
	method int // 0 GET, 1 POST
	msg    string
	on     bool
	err    string
	peers  int

	ln   net.Listener
	pc   net.PacketConn
	conn net.Conn
	srv  *http.Server

	mu       sync.Mutex
	clients  map[net.Conn]string
	udpPeers map[string]net.Addr
	wsConns  map[net.Conn]bool
	resp     string // what an HTTP or WebSocket server answers, copied from msg
	shown    int    // the protocol the panel shows, to stop a socket it leaves
	started  int    // the protocol the socket was started with
}

func (s *netSide) protoName() string {
	switch s.proto {
	case protoUDP:
		return "UDP"
	case protoHTTP:
		return "HTTP"
	case protoWS:
		return "WS"
	}
	return "TCP"
}

// response is what a server answers, safe to read off the main thread.
func (s *netSide) response() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.resp
}

func (s *netSide) setResponse(v string) {
	s.mu.Lock()
	s.resp = v
	s.mu.Unlock()
}

// netTool holds the network debugger: both ends and the log they write.
type netTool struct {
	server netSide
	client netSide

	mu       sync.Mutex
	seq      int64
	entries  []netEntry
	lastNote time.Time
	notify   func()
}

func newNetTool() netTool {
	return netTool{
		server: netSide{host: "0.0.0.0", port: "9000", path: "/", msg: "hello from Clm0123"},
		client: netSide{host: "127.0.0.1", port: "9000", path: "/", msg: "ping"},
	}
}

// log appends to the log and asks the window for a frame, at most every
// eighth of a second so a busy socket cannot flood it.
func (t *netTool) log(kind int, who, text string) { t.logWith(netNone, kind, who, text) }

// logWith records an entry that also says whether what it tells worked.
func (t *netTool) logWith(ok, kind int, who, text string) {
	if text == "" {
		return
	}
	t.mu.Lock()
	t.seq++
	t.entries = append(t.entries, netEntry{seq: t.seq, at: time.Now(), kind: kind, ok: ok, who: who, text: text})
	if len(t.entries) > netLogCap {
		t.entries = t.entries[len(t.entries)-netLogCap:]
	}
	due := time.Since(t.lastNote) > 120*time.Millisecond
	if due {
		t.lastNote = time.Now()
	}
	t.mu.Unlock()
	if due && t.notify != nil {
		t.notify()
	}
}

// chrono copies the log in the order it happened, as a list that follows
// its end shows it.
func (t *netTool) chrono() []netEntry {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]netEntry(nil), t.entries...)
}

// snapshot copies the log, newest first.
func (t *netTool) snapshot() []netEntry {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]netEntry, len(t.entries))
	for i, e := range t.entries {
		out[len(t.entries)-1-i] = e
	}
	return out
}

func (t *netTool) clear() {
	t.mu.Lock()
	t.entries = nil
	t.mu.Unlock()
	if t.notify != nil {
		t.notify()
	}
}

func netAddr(host, port string) string {
	if host == "" {
		host = "0.0.0.0"
	}
	if port == "" {
		port = "0"
	}
	return net.JoinHostPort(host, port)
}

// netJoin is a dialable address: no wildcard host.
func netJoin(host, port string) string {
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	if port == "" {
		port = "80"
	}
	return net.JoinHostPort(host, port)
}

// ---- Server

func (t *netTool) startServer() {
	s := &t.server
	if s.on {
		t.stopServer()
		return
	}
	s.err = ""
	s.started = s.proto
	addr := netAddr(s.host, s.port)
	switch s.proto {
	case protoUDP:
		pc, err := net.ListenPacket("udp", addr)
		if err != nil {
			s.err = err.Error()
			t.logWith(netFail, netError, "server", err.Error())
			return
		}
		s.pc = pc
		s.on = true
		t.logWith(netOK, netInfo, "server", "UDP "+pc.LocalAddr().String())
		go t.readUDP(pc)
	case protoHTTP, protoWS:
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			s.err = err.Error()
			t.logWith(netFail, netError, "server", err.Error())
			return
		}
		mux := http.NewServeMux()
		if s.proto == protoHTTP {
			mux.HandleFunc("/", t.httpHandler)
		} else {
			mux.HandleFunc("/", t.wsHandler)
		}
		srv := &http.Server{Handler: mux}
		s.ln, s.srv, s.on = ln, srv, true
		t.logWith(netOK, netInfo, "server", s.protoName()+" "+ln.Addr().String())
		go func() { _ = srv.Serve(ln) }()
	default:
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			s.err = err.Error()
			t.logWith(netFail, netError, "server", err.Error())
			return
		}
		s.ln = ln
		s.on = true
		t.logWith(netOK, netInfo, "server", "TCP "+ln.Addr().String())
		go t.acceptTCP(ln)
	}
}

func (t *netTool) stopServer() {
	s := &t.server
	if s.srv != nil {
		_ = s.srv.Close()
		s.srv = nil
	}
	if s.ln != nil {
		_ = s.ln.Close()
		s.ln = nil
	}
	if s.pc != nil {
		_ = s.pc.Close()
		s.pc = nil
	}
	s.mu.Lock()
	for c := range s.clients {
		_ = c.Close()
	}
	for c := range s.wsConns {
		_ = c.Close()
	}
	s.clients, s.udpPeers, s.wsConns = nil, nil, nil
	s.peers = 0
	s.mu.Unlock()
	if s.on {
		t.log(netInfo, "server", "stopped")
	}
	s.on = false
}

func (t *netTool) acceptTCP(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		s := &t.server
		s.mu.Lock()
		if s.clients == nil {
			s.clients = map[net.Conn]string{}
		}
		s.clients[c] = c.RemoteAddr().String()
		s.peers = len(s.clients)
		s.mu.Unlock()
		t.log(netInfo, "server", "client "+c.RemoteAddr().String())
		go t.readConn(c, "server")
	}
}

func (t *netTool) readConn(c net.Conn, who string) {
	buf := make([]byte, 8192)
	for {
		n, err := c.Read(buf)
		if n > 0 {
			t.log(netRecv, who+" "+c.RemoteAddr().String(), trimPayload(buf[:n]))
		}
		if err != nil {
			if who == "server" {
				s := &t.server
				s.mu.Lock()
				if s.clients != nil {
					delete(s.clients, c)
					s.peers = len(s.clients)
				}
				s.mu.Unlock()
				t.log(netInfo, "server", "gone "+c.RemoteAddr().String())
			} else {
				t.log(netInfo, "client", "closed")
				cl := &t.client
				cl.on = false
				cl.conn = nil
			}
			_ = c.Close()
			return
		}
	}
}

func (t *netTool) readUDP(pc net.PacketConn) {
	buf := make([]byte, 65535)
	for {
		n, addr, err := pc.ReadFrom(buf)
		if err != nil {
			return
		}
		s := &t.server
		s.mu.Lock()
		if s.udpPeers == nil {
			s.udpPeers = map[string]net.Addr{}
		}
		s.udpPeers[addr.String()] = addr
		s.peers = len(s.udpPeers)
		s.mu.Unlock()
		t.log(netRecv, "server "+addr.String(), trimPayload(buf[:n]))
	}
}

// httpHandler answers every request with the server's message, logging both
// sides of it.
func (t *netTool) httpHandler(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	line := r.Method + " " + r.URL.RequestURI()
	if len(body) > 0 {
		line += "  " + trimPayload(body)
	}
	t.log(netRecv, "server "+r.RemoteAddr, line)
	resp := t.server.response()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	_, _ = io.WriteString(w, resp)
	t.logWith(netOK, netSent, "server HTTP", "200  "+trimPayload([]byte(resp)))
}

// wsHandler upgrades a request to a WebSocket and logs what it reads.
func (t *netTool) wsHandler(w http.ResponseWriter, r *http.Request) {
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		http.Error(w, "websocket handshake expected", http.StatusBadRequest)
		t.log(netError, "server WS", "not a websocket handshake")
		return
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	hj, ok := w.(http.Hijacker)
	if key == "" || !ok {
		http.Error(w, "bad handshake", http.StatusBadRequest)
		return
	}
	conn, brw, err := hj.Hijack()
	if err != nil {
		return
	}
	answer := "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + wsAccept(key) + "\r\n\r\n"
	if _, err := io.WriteString(conn, answer); err != nil {
		_ = conn.Close()
		return
	}
	s := &t.server
	s.mu.Lock()
	if s.wsConns == nil {
		s.wsConns = map[net.Conn]bool{}
	}
	s.wsConns[conn] = true
	s.peers = len(s.wsConns)
	s.mu.Unlock()
	t.log(netInfo, "server WS", "client "+conn.RemoteAddr().String())
	defer func() {
		s.mu.Lock()
		delete(s.wsConns, conn)
		s.peers = len(s.wsConns)
		s.mu.Unlock()
		_ = conn.Close()
		t.log(netInfo, "server WS", "gone "+conn.RemoteAddr().String())
	}()
	for {
		op, payload, err := wsRead(brw.Reader, conn, false)
		if err != nil {
			return
		}
		if op == wsBinary {
			t.log(netRecv, "server WS", fmt.Sprintf("%d bytes", len(payload)))
			continue
		}
		t.log(netRecv, "server WS "+conn.RemoteAddr().String(), trimPayload(payload))
	}
}

// sendServer writes to every client, or to the peers heard from.
func (t *netTool) sendServer() {
	s := &t.server
	if !s.on || strings.TrimSpace(s.msg) == "" {
		return
	}
	data := []byte(s.msg)
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.pc != nil:
		if len(s.udpPeers) == 0 {
			t.log(netError, "server", "no peer yet")
			return
		}
		for _, addr := range s.udpPeers {
			if _, err := s.pc.WriteTo(data, addr); err != nil {
				t.logWith(netFail, netError, "server", err.Error())
			}
		}
	case s.srv != nil && s.proto == protoWS:
		if len(s.wsConns) == 0 {
			t.log(netError, "server WS", "no client connected")
			return
		}
		for c := range s.wsConns {
			if err := wsWrite(c, wsText, data, false); err != nil {
				t.logWith(netFail, netError, "server WS", err.Error())
			}
		}
	case s.srv != nil:
		t.log(netError, "server HTTP", "the client asks; the server answers")
		return
	default:
		if len(s.clients) == 0 {
			t.log(netError, "server", "no client connected")
			return
		}
		for c, addr := range s.clients {
			if _, err := c.Write(data); err != nil {
				t.logWith(netFail, netError, "server "+addr, err.Error())
			}
		}
	}
	t.log(netSent, "server "+s.protoName(), trimPayload(data))
}

// ---- Client

func (t *netTool) connectClient() {
	c := &t.client
	if c.on {
		t.disconnectClient()
		return
	}
	if c.proto == protoHTTP {
		t.sendHTTP()
		return
	}
	c.err = ""
	addr := netJoin(c.host, c.port)
	proto := "tcp"
	if c.proto == protoUDP {
		proto = "udp"
	}
	c.started = c.proto
	go func() {
		conn, err := net.DialTimeout(proto, addr, 3*time.Second)
		if err != nil {
			c.err = err.Error()
			t.logWith(netFail, netError, "client", err.Error())
			return
		}
		if c.proto == protoWS {
			if err := wsHandshake(conn, c.host, c.port, c.path); err != nil {
				c.err = err.Error()
				t.logWith(netFail, netError, "client WS", err.Error())
				_ = conn.Close()
				return
			}
			c.conn = conn
			c.on = true
			t.logWith(netOK, netInfo, "client", "WS "+wsURL(c.host, c.port, c.path))
			go t.readWS(conn)
			return
		}
		c.conn = conn
		c.on = true
		t.logWith(netOK, netInfo, "client", c.protoName()+" "+addr)
		go t.readConn(conn, "client")
	}()
}

// wsHandshake asks the server to switch to WebSocket, checking its answer.
func wsHandshake(conn net.Conn, host, port, path string) error {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	key := wsKey()
	req := "GET " + path + " HTTP/1.1\r\n" +
		"Host: " + netJoin(host, port) + "\r\n" +
		"Upgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Sec-WebSocket-Key: " + key + "\r\nSec-WebSocket-Version: 13\r\n\r\n"
	if _, err := io.WriteString(conn, req); err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		return fmt.Errorf("handshake: %s", resp.Status)
	}
	if got := resp.Header.Get("Sec-WebSocket-Accept"); got != wsAccept(key) {
		return fmt.Errorf("handshake: bad accept")
	}
	_ = conn.SetDeadline(time.Time{})
	return nil
}

// readWS logs the frames the server sends, until it closes.
func (t *netTool) readWS(conn net.Conn) {
	br := bufio.NewReader(conn)
	for {
		op, payload, err := wsRead(br, conn, true)
		if err != nil {
			t.log(netInfo, "client WS", "closed")
			t.client.on = false
			t.client.conn = nil
			_ = conn.Close()
			return
		}
		if op == wsBinary {
			t.log(netRecv, "client WS", fmt.Sprintf("%d bytes", len(payload)))
			continue
		}
		t.log(netRecv, "client WS", trimPayload(payload))
	}
}

// sendHTTP makes the request the client panel describes.
func (t *netTool) sendHTTP() {
	c := &t.client
	url := httpURL(c.host, c.port, c.path)
	method := http.MethodGet
	var body io.Reader
	if c.method == 1 {
		method = http.MethodPost
		body = strings.NewReader(c.msg)
	}
	c.err = ""
	go func() {
		req, err := http.NewRequest(method, url, body)
		if err != nil {
			c.err = err.Error()
			t.logWith(netFail, netError, "client HTTP", err.Error())
			return
		}
		if method == http.MethodPost {
			req.Header.Set("Content-Type", "text/plain; charset=utf-8")
		}
		t.logWith(netOK, netSent, "client HTTP", method+" "+url)
		client := &http.Client{Timeout: 10 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			c.err = err.Error()
			t.logWith(netFail, netError, "client HTTP", err.Error())
			return
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		outcome := netOK
		if resp.StatusCode >= 400 {
			outcome = netFail
		}
		t.logWith(outcome, netRecv, "client HTTP", resp.Status+"  "+trimPayload(data))
	}()
}

func (t *netTool) disconnectClient() {
	c := &t.client
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
	}
	if c.on {
		t.log(netInfo, "client", "closed")
	}
	c.on = false
}

func (t *netTool) sendClient() {
	c := &t.client
	if c.proto == protoHTTP {
		t.sendHTTP()
		return
	}
	if !c.on || c.conn == nil || strings.TrimSpace(c.msg) == "" {
		return
	}
	if c.proto == protoWS {
		if err := wsWrite(c.conn, wsText, []byte(c.msg), true); err != nil {
			c.err = err.Error()
			t.logWith(netFail, netError, "client WS", err.Error())
			return
		}
		t.logWith(netOK, netSent, "client WS", trimPayload([]byte(c.msg)))
		return
	}
	if _, err := c.conn.Write([]byte(c.msg)); err != nil {
		c.err = err.Error()
		t.logWith(netFail, netError, "client", err.Error())
		return
	}
	t.logWith(netOK, netSent, "client "+c.protoName(), trimPayload([]byte(c.msg)))
}

// trimPayload keeps a payload on one line, as the log shows it.
func trimPayload(b []byte) string {
	s := strings.TrimRight(string(b), "\r\n")
	s = strings.ReplaceAll(s, "\r\n", " ⏎ ")
	s = strings.ReplaceAll(s, "\n", " ⏎ ")
	if len(s) > 400 {
		s = s[:400] + "…"
	}
	return s
}
// netDebugPage draws the tool: a server and a client side by side, with
// their log under them.
func (a *app) netDebugPage(c *ui.Context) {
	ui.Column(c).Fill().Padding(14, 20, 14).Gap(10).Children(func() {
		a.diskBackRow(c)
		ui.Row(c).Grow(1).MinHeight(0).Gap(12).Children(func() {
			a.netServerCard(c)
			a.netClientCard(c)
		})
		a.netLogCard(c)
	})
}

// netProtoColor is the color a protocol shows in, to tell the four apart at
// a glance.
func (a *app) netProtoColor(proto int) ui.Color {
	switch proto {
	case protoUDP:
		return a.pal.teal
	case protoHTTP:
		return a.pal.amber
	case protoWS:
		return a.pal.pink
	}
	return a.pal.accent
}

func (a *app) netServerCard(c *ui.Context) {
	p := a.pal
	t := &a.net
	s := &t.server
	ui.Column(c).Grow(1).Basis(0).MinWidth(0).FillHeight().Background(p.card).Border(1, p.border).
		Radius(10).Padding(14).Gap(10).Justify(ui.Start).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				pc := a.netProtoColor(s.proto)
				a.iconTile(c, iconArrowUp, pc, 26)
				ui.Text(c, a.T("Server")).FontSize(13).Bold().TextColor(p.text)
				a.pill(c, s.protoName(), pc)
				ui.Spacer(c)
				if s.on {
					a.pill(c, a.T("Listening"), p.green)
				} else {
					a.pill(c, a.T("Stopped"), p.muted)
				}
			})
			// A socket speaks one protocol: choosing another closes it.
			if s.proto != s.shown {
				if s.on && s.started != s.proto {
					t.stopServer()
				}
				s.shown = s.proto
			}
			ui.Segmented(c, &s.proto, "TCP", "UDP", "HTTP", "WS").Label(a.T("Protocol"))
			ui.Row(c).Gap(8).AlignItems(ui.End).Children(func() {
				ui.Column(c).Gap(4).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, a.T("Host")).FontSize(10).TextColor(p.muted)
					ui.TextInput(c, &s.host).Label(a.T("Host"))
				})
				ui.Column(c).Gap(4).Width(84).Children(func() {
					ui.Text(c, a.T("Port")).FontSize(10).TextColor(p.muted)
					ui.TextInput(c, &s.port).Label(a.T("Port"))
				})
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				label := a.T("Start Listening")
				if s.on {
					label = a.T("Stop")
				}
				if ui.PrimaryButton(c, label).Clicked() {
					t.startServer()
				}
				if s.peers > 0 {
					ui.Text(c, fmt.Sprintf(a.T("Peers"), s.peers)).FontSize(10).TextColor(p.muted)
				}
			})
			ui.Divider(c)
			label := a.T("Payload")
			if s.proto == protoHTTP {
				label = a.T("Response Body")
			}
			ui.Text(c, label).FontSize(10).TextColor(a.netProtoColor(s.proto).Alpha(0.9))
			ui.TextArea(c, &s.msg).Grow(1).MinHeight(64).Background(p.bg).Label(label)
			s.setResponse(s.msg)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if s.proto == protoHTTP {
					ui.Text(c, a.T("Answers Requests")).FontSize(10).TextColor(p.muted)
				} else if s.on {
					if ui.PrimaryButton(c, a.T("Send")).Clicked() {
						t.sendServer()
					}
				} else {
					ui.Button(c, a.T("Send")).Disabled(true)
				}
				if s.err != "" {
					ui.Text(c, s.err).FontSize(9.5).TextColor(p.red).SingleLine()
				}
			})
		})
}

func (a *app) netClientCard(c *ui.Context) {
	p := a.pal
	t := &a.net
	cl := &t.client
	ui.Column(c).Grow(1).Basis(0).MinWidth(0).FillHeight().Background(p.card).Border(1, p.border).
		Radius(10).Padding(14).Gap(10).Justify(ui.Start).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				pc := a.netProtoColor(cl.proto)
				a.iconTile(c, iconLink, pc, 26)
				ui.Text(c, a.T("Client")).FontSize(13).Bold().TextColor(p.text)
				a.pill(c, cl.protoName(), pc)
				ui.Spacer(c)
				if cl.on {
					a.pill(c, a.T("Connected"), p.green)
				} else {
					a.pill(c, a.T("Disconnected"), p.muted)
				}
			})
			if cl.proto != cl.shown {
				if cl.on && cl.started != cl.proto {
					t.disconnectClient()
				}
				cl.shown = cl.proto
			}
			ui.Segmented(c, &cl.proto, "TCP", "UDP", "HTTP", "WS").Label(a.T("Protocol"))
			ui.Row(c).Gap(8).AlignItems(ui.End).Children(func() {
				ui.Column(c).Gap(4).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, a.T("Remote Host")).FontSize(10).TextColor(p.muted)
					ui.TextInput(c, &cl.host).Label(a.T("Remote Host"))
				})
				ui.Column(c).Gap(4).Width(84).Children(func() {
					ui.Text(c, a.T("Port")).FontSize(10).TextColor(p.muted)
					ui.TextInput(c, &cl.port).Label(a.T("Port"))
				})
			})
			if cl.proto == protoHTTP || cl.proto == protoWS {
				ui.Row(c).Gap(8).AlignItems(ui.End).Children(func() {
					if cl.proto == protoHTTP {
						ui.Column(c).Gap(4).Width(96).Children(func() {
							ui.Text(c, a.T("Method")).FontSize(10).TextColor(p.muted)
							ui.Segmented(c, &cl.method, "GET", "POST").Label(a.T("Method"))
						})
					}
					ui.Column(c).Gap(4).Grow(1).MinWidth(0).Children(func() {
						ui.Text(c, a.T("Path")).FontSize(10).TextColor(p.muted)
						ui.TextInput(c, &cl.path).Label(a.T("Path"))
					})
				})
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if cl.proto == protoHTTP {
					ui.Text(c, httpURL(cl.host, cl.port, cl.path)).FontSize(10).TextColor(p.muted).SingleLine()
				} else {
					label := a.T("Connect")
					if cl.on {
						label = a.T("Disconnect")
					}
					if ui.PrimaryButton(c, label).Clicked() {
						t.connectClient()
					}
				}
			})
			ui.Divider(c)
			label := a.T("Payload")
			if cl.proto == protoHTTP {
				label = a.T("Request Body")
			}
			ui.Text(c, label).FontSize(10).TextColor(a.netProtoColor(cl.proto).Alpha(0.9))
			ui.TextArea(c, &cl.msg).Grow(1).MinHeight(64).Background(p.bg).Label(label)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				sendLabel := a.T("Send")
				enabled := cl.on
				if cl.proto == protoHTTP {
					sendLabel, enabled = a.T("Send Request"), true
				}
				if enabled {
					if ui.PrimaryButton(c, sendLabel).Clicked() {
						t.sendClient()
					}
				} else {
					ui.Button(c, sendLabel).Disabled(true)
				}
				if cl.err != "" {
					ui.Text(c, cl.err).FontSize(9.5).TextColor(p.red).SingleLine()
				}
			})
		})
}

func (a *app) netLogCard(c *ui.Context) {
	p := a.pal
	entries := a.net.snapshot() // newest first
	live := a.net.server.on || a.net.client.on
	ui.Column(c).Height(200).Background(p.card).Border(1, p.border).Radius(10).Padding(12, 12, 10).
		Justify(ui.Start).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				dot := p.muted
				if live {
					dot = p.green
				}
				ui.Box(c).Size(6, 6).Radius(3).Background(dot)
				ui.Text(c, a.T("Log")).FontSize(11).Bold().LetterSpacing(0.4).TextColor(p.muted)
				a.pill(c, fmt.Sprintf("%d", len(entries)), p.accent)
				ui.Spacer(c)
				if ui.Button(c, a.T("Clear")).Clicked() {
					a.net.clear()
				}
			})
			ui.Box(c).Height(6).Shrink(0)
			if len(entries) == 0 {
				ui.Box(c).Grow(1).MinHeight(0).Center().Children(func() {
					ui.Text(c, a.T("No messages")).FontSize(11).TextColor(p.muted)
				})
				return
			}
			// Newest first: what just came shows at the top, and the list
			// goes back there as it comes, unless the user reads below it.
			a.netLogList.Key = func(i int) any { return entries[i].seq }
			a.netLogList.FollowEnd = false
			if top := entries[0].seq; top != a.netLogTop {
				a.netLogTop = top
				a.netLogList.ScrollTo(0, ui.Start)
			}
			ui.List(c, &a.netLogList, len(entries), func(i int) {
				a.netLogRow(c, entries[i])
			}).Grow(1).MinHeight(0).Gap(2).ScrollbarAxes(true, false)
		})
}

func (a *app) netLogRow(c *ui.Context, e netEntry) {
	p := a.pal
	color, mark := p.muted, "·"
	switch e.kind {
	case netSent:
		color, mark = p.accent, "↑"
	case netRecv:
		color, mark = p.green, "↓"
	case netError:
		color, mark = p.red, "!"
	}
	bg := ui.Color{}
	switch e.kind {
	case netSent:
		bg = p.accent.Alpha(0.07)
	case netRecv:
		bg = p.green.Alpha(0.07)
	case netError:
		bg = p.red.Alpha(0.09)
	}
	row := ui.Row(c).Gap(7).Height(18).Shrink(0).AlignItems(ui.Center).Padding(0, 6).Radius(5)
	if e.kind != netInfo {
		row.Background(bg)
	}
	row.Children(func() {
		ui.Text(c, e.at.Format("15:04:05")).FontSize(9.5).TextColor(p.muted).Width(58).Shrink(0)
		ui.Text(c, mark).FontSize(10).Bold().TextColor(color).Width(10).Shrink(0)
		ui.Text(c, e.who).FontSize(9.5).TextColor(p.muted).Width(150).Shrink(0).SingleLine()
		text := e.text
		textColor := p.text
		if e.ok == netFail {
			textColor = p.red
		}
		ui.Text(c, text).FontSize(10.5).TextColor(textColor).Grow(1).MinWidth(0).SingleLine()
		// The outcome at the end of the line, as a word: a glance tells
		// whether it worked.
		if e.ok != netNone {
			label, c2 := "success", p.green
			if e.ok == netFail {
				label, c2 = "fail", p.red
			}
			ui.Text(c, label).FontSize(9).Bold().TextColor(c2).Shrink(0)
		}
	})
}
