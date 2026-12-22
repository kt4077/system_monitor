// Package vpn is the VPN tool of the toolbox: subscriptions and manual
// servers on one side, nodes in the middle, the connection on the right.
package vpn

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

// Theme is the part of the app's palette the tool draws with.
type Theme struct {
	Dark   bool
	Bg     ui.Color
	Card   ui.Color
	Hover  ui.Color
	Border ui.Color
	Text   ui.Color
	Muted  ui.Color
	Accent ui.Color
	Green  ui.Color
	Amber  ui.Color
	Pink   ui.Color
	Teal   ui.Color
	Red    ui.Color
	Track  ui.Color
}

// Env is what the app lends the tool: its theme and its language.
type Env struct {
	Theme Theme
	Lang  string
}

// Subscription is a server that hands out a list of nodes.
type Subscription struct {
	ID      int64
	Name    string
	URL     string
	Nodes   int
	Updated time.Time
	Used    int64 // bytes
	Total   int64 // bytes, 0 when the server does not say
	Expire  time.Time
}

// Node is one server the tool can connect through, with the details its
// protocol needs.
type Node struct {
	ID      int64
	SubID   int64 // 0 for a node entered by hand
	Name    string
	Proto   string // SS, VMess, VLESS, Trojan, SOCKS5, HTTP
	Host    string
	Port    int
	Latency int // milliseconds, -1 before it is measured
	Sort    int

	Method     string // SS
	Password   string // SS, Trojan, SOCKS5, HTTP
	Username   string // SOCKS5, HTTP
	UUID       string // VMess, VLESS
	AlterID    int    // VMess
	Security   string // VMess
	Flow       string // VLESS
	Network    string // tcp, ws, grpc
	Path       string
	HostHeader string
	SNI        string
	TLS        bool

	// REALITY and its keys, which a client that ignores them cannot reach
	// the server at all: the handshake is the server's own.
	Reality     bool
	PublicKey   string // pbk
	ShortID     string // sid
	Fingerprint string // fp
	ALPN        string // alpn, as "h2,http/1.1"

	// Edited marks a subscription node the user changed, and Origin is the
	// key it had before the first change: a refresh finds it by that key and
	// keeps the edits over the fresh copy.
	Edited bool
	Origin string
}

// Addr is host:port, as the list shows it.
func (n Node) Addr() string {
	if n.Port == 0 {
		return n.Host
	}
	return fmt.Sprintf("%s:%d", n.Host, n.Port)
}

// SubForm is a subscription being added.
type SubForm struct {
	Name string
	URL  string
}

// NodeForm is a node entered by hand, or one being changed: a non-zero ID
// updates the node it names.
type NodeForm struct {
	ID    int64
	Name  string
	Proto int // an index into protoNames
	Host  string
	Port  string
	User  string
	Pass  string

	// The fields of the tunneled protocols, which a subscription node has
	// and an edit must keep: an edit that dropped them would break it.
	UUID        string
	Flow        string
	Network     string
	Path        string
	HostHeader  string
	SNI         string
	TLS         bool
	Reality     bool
	PublicKey   string
	ShortID     string
	Fingerprint string
}

// protoNames are the protocols in the order the form indexes them.
var protoNames = []string{"SS", "SOCKS5", "HTTP", "VMess", "VLESS", "Trojan"}

// ProtoName is the protocol of the form as the list shows it.
func (f NodeForm) ProtoName() string {
	if f.Proto < 0 || f.Proto >= len(protoNames) {
		return "SS"
	}
	return protoNames[f.Proto]
}

// protoIndex is where a protocol sits in the form's list, 0 for an unknown
// one.
func protoIndex(name string) int {
	for i, n := range protoNames {
		if n == name {
			return i
		}
	}
	return 0
}

// tunneled says whether a protocol carries a transport of its own (ws, grpc,
// tls) and a UUID or password to authenticate with.
func tunneled(proto int) bool { return proto >= 3 }

// Tool is the state of the VPN page, and the engine behind it.
type Tool struct {
	// editing is the node the form was opened on: saving writes the form over
	// it, so the fields the form does not show survive.
	editing Node
	mu      sync.Mutex
	store   *Store
	notify  func()

	subs   []Subscription
	nodes  []Node
	picked int64
	query  string

	connected  bool
	connecting bool
	tun        bool
	sysProxy   bool
	cnDirect   bool
	mux        bool

	upRate    float64
	downRate  float64
	upTotal   int64
	downTotal int64

	logs []string

	lang      string
	subFilter int64
	subOpen   bool
	nodeOpen  bool
	subForm   SubForm
	nodeForm  NodeForm
	testing   bool
	notice    string
	noticeBad bool

	core       *Core
	generation uint64
	active     Node
	tail       chan struct{}
	closed     bool
	proxy      proxyLease
	start      func(Node, Options) (*Core, error)
	tunnel     func(bool, int, string) error
	watchDone  chan struct{}
	stopCh     chan struct{}
}

// New opens the tool over the app's database and loads what it kept.
func New(db *sql.DB, dir string, notify func()) (*Tool, error) {
	store, err := NewStore(db)
	if err != nil {
		return nil, err
	}
	t := &Tool{store: store, notify: notify, start: startCore, tunnel: (&helperSession{}).switchTun,
		proxy: proxyLease{filepath.Join(dir, "proxy-restore.json"), readProxy, writeProxy}}
	t.reload()
	t.sysProxy = store.Setting("sysproxy", "1") == "1"
	t.cnDirect = store.Setting("cndirect", "1") == "1"
	t.mux = store.Setting("mux", "1") == "1"
	t.picked = atoi64(store.Setting("picked", "0"))
	t.upTotal = atoi64(store.Setting("up", "0"))
	t.downTotal = atoi64(store.Setting("down", "0"))
	t.enqueueLocked(func() {
		if err := t.proxy.restore(); err != nil {
			t.logtr("Log Proxy Failed", err.Error())
		}
	})
	return t, nil
}

func atoi64(s string) int64 {
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			return n
		}
		n = n*10 + int64(c-'0')
	}
	return n
}

// reload reads the lists from the store.
func (t *Tool) reload() {
	subs := t.store.Subs()
	nodes := t.store.Nodes()
	count := map[int64]int{}
	for _, n := range nodes {
		count[n.SubID]++
	}
	for i := range subs {
		subs[i].Nodes = count[subs[i].ID]
	}
	t.mu.Lock()
	t.subs, t.nodes = subs, nodes
	if t.picked == 0 && len(nodes) > 0 {
		t.picked = nodes[0].ID
	}
	t.mu.Unlock()
	t.wake()
}

func (t *Tool) wake() {
	if t.notify != nil {
		t.notify()
	}
}

// lists copies what the page draws.
func (t *Tool) lists() ([]Subscription, []Node) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]Subscription(nil), t.subs...), append([]Node(nil), t.nodes...)
}

func (t *Tool) state() (connected, connecting, tun, sysProxy bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.connected, t.connecting, t.tun, t.sysProxy
}

// SetMux turns multiplexing on or off: over one connection or many.
func (t *Tool) SetMux(on bool) {
	t.mu.Lock()
	t.mux = on
	t.mu.Unlock()
	_ = t.store.SetSetting("mux", boolSetting(on))
	if on {
		t.logtr("Log Mux On")
	} else {
		t.logtr("Log Mux Off")
	}
	t.wake()
}

func (t *Tool) muxOn() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.mux
}

func (t *Tool) directChina() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.cnDirect
}

// SetCnDirect turns the direct route for Chinese traffic on or off. It takes
// effect on the next connection: the routing table is part of the engine's
// configuration.
func (t *Tool) SetCnDirect(on bool) {
	t.mu.Lock()
	t.cnDirect = on
	t.mu.Unlock()
	_ = t.store.SetSetting("cndirect", boolSetting(on))
	if on {
		t.logtr("Log CnDirect On")
	} else {
		t.logtr("Log CnDirect Off")
	}
	t.wake()
}

func (t *Tool) rates() (up, down float64, upTotal, downTotal int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.upRate, t.downRate, t.upTotal, t.downTotal
}

func (t *Tool) logLines() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]string(nil), t.logs...)
}

func (t *Tool) pickedID() int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.picked
}

func (t *Tool) noticeNow() (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.notice, t.noticeBad
}

// tr is a word in the language the page is drawn in.
func (t *Tool) tr(key string) string {
	t.mu.Lock()
	lang := t.lang
	t.mu.Unlock()
	return lookup(lang, key)
}

// logtr writes a translated line of the page's activity.
func (t *Tool) logtr(key string, args ...any) {
	t.logf(fmt.Sprintf(t.tr(key), args...))
}

// logf writes a line of the page's activity.
func (t *Tool) logf(line string) {
	t.mu.Lock()
	t.logs = append([]string{line}, t.logs...)
	if len(t.logs) > 60 {
		t.logs = t.logs[:60]
	}
	t.mu.Unlock()
	t.wake()
}

// ---- Nodes and subscriptions

// Pick chooses the node to connect through.
func (t *Tool) Pick(id int64) {
	t.mu.Lock()
	t.picked = id
	t.mu.Unlock()
	_ = t.store.SetSetting("picked", fmt.Sprint(id))
	t.wake()
}

// AddSub fetches a subscription and keeps its nodes.
func (t *Tool) AddSub(name, rawURL string) error {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return fmt.Errorf("%s", t.tr("Err Need URL"))
	}
	nodes, meta, err := FetchSub(rawURL)
	if err != nil {
		return err
	}
	if name == "" {
		name = rawURL
	}
	id, err := t.store.SaveSub(Subscription{
		Name: name, URL: rawURL, Updated: time.Now(),
		Used: meta.Used, Total: meta.Total, Expire: meta.Expire,
	})
	if err != nil {
		return err
	}
	if err := t.store.ReplaceSubNodes(id, nodes); err != nil {
		return err
	}
	t.reload()
	t.logtr("Log Sub Added", name, len(nodes))
	return nil
}

// RefreshSub fetches a subscription again.
func (t *Tool) RefreshSub(id int64) error {
	subs, _ := t.lists()
	var sub Subscription
	for _, s := range subs {
		if s.ID == id {
			sub = s
		}
	}
	if sub.ID == 0 {
		return fmt.Errorf("%s", t.tr("Err No Sub"))
	}
	nodes, meta, err := FetchSub(sub.URL)
	if err != nil {
		return err
	}
	sub.Updated = time.Now()
	sub.Used, sub.Total, sub.Expire = meta.Used, meta.Total, meta.Expire
	if _, err := t.store.SaveSub(sub); err != nil {
		return err
	}
	if err := t.store.ReplaceSubNodes(id, nodes); err != nil {
		return err
	}
	t.reload()
	t.logtr("Log Sub Updated", sub.Name, len(nodes))
	return nil
}

// DeleteSub removes a subscription and its nodes.
func (t *Tool) DeleteSub(id int64) error {
	if err := t.store.DeleteSub(id); err != nil {
		return err
	}
	t.reload()
	t.logtr("Log Sub Deleted")
	return nil
}

// AddNode keeps a node entered by hand.
func (t *Tool) AddNode(n Node) error {
	if n.Host == "" || n.Port == 0 {
		return fmt.Errorf("%s", t.tr("Err Need Address"))
	}
	n.SubID = 0
	n.Latency = -1
	n.Network = firstNonEmpty(n.Network, "tcp")
	if _, err := t.store.SaveNode(n); err != nil {
		return err
	}
	t.reload()
	t.logtr("Log Node Added", n.Name)
	return nil
}

// DeleteNode removes a node entered by hand.
func (t *Tool) DeleteNode(id int64) error {
	if err := t.store.DeleteNode(id); err != nil {
		return err
	}
	t.reload()
	return nil
}

// TestAll measures every node at once and keeps what it finds.
func (t *Tool) TestAll() {
	t.mu.Lock()
	if t.testing {
		t.mu.Unlock()
		return
	}
	t.testing = true
	nodes := append([]Node(nil), t.nodes...)
	t.mu.Unlock()
	t.wake()

	go func() {
		sem := make(chan struct{}, 16)
		var wg sync.WaitGroup
		for _, n := range nodes {
			wg.Add(1)
			go func(n Node) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				ms := pingNode(n)
				_ = t.store.SetLatency(n.ID, ms)
				t.mu.Lock()
				for i := range t.nodes {
					if t.nodes[i].ID == n.ID {
						t.nodes[i].Latency = ms
					}
				}
				t.mu.Unlock()
				t.wake()
			}(n)
		}
		wg.Wait()
		t.mu.Lock()
		t.testing = false
		t.mu.Unlock()
		t.logtr("Log Pinged", len(nodes))
	}()
}

// ---- The connection

// Connect starts the engine for the chosen node, and points the system at
// it.
func (t *Tool) Connect() {
	t.mu.Lock()
	if t.closed || t.connecting || t.connected {
		t.mu.Unlock()
		return
	}
	node, ok := t.pickedNodeLocked()
	if !ok {
		t.mu.Unlock()
		t.logtr("Log Failed", t.tr("Err No Node"))
		return
	}
	t.generation++
	id := t.generation
	t.connecting = true
	t.active = node
	opts := Options{DirectPrivate: true, DirectChina: t.cnDirect, Mux: t.mux, Sniff: true}
	t.enqueueLocked(func() {
		if !t.current(id) {
			return
		}
		core, err := t.start(node, opts)
		t.mu.Lock()
		// Reconcile toggles that arrived while the core or system settings
		// were starting, before publishing the connection.
		applied := false
		for err == nil && t.generation == id && t.sysProxy != applied {
			applied = t.sysProxy
			t.mu.Unlock()
			if applied {
				err = t.enableProxy(core)
			} else {
				err = t.proxy.restore()
			}
			t.mu.Lock()
		}
		if t.generation != id || err != nil {
			valid := t.generation == id
			if valid {
				t.connecting = false
				t.active = Node{}
			}
			t.mu.Unlock()
			if core != nil {
				_ = core.Close()
			}
			if valid {
				t.logtr("Log Failed", err.Error())
			}
			return
		}
		t.core = core
		t.connecting = false
		t.connected = true
		t.stopCh = make(chan struct{})
		t.watchDone = make(chan struct{})
		go t.watch(t.stopCh, t.watchDone, core)
		t.mu.Unlock()
		t.logtr("Log Connected", node.Name)
	})
	t.mu.Unlock()
	t.wake()
}

// Queue OS changes in click order. Never hold mu across external commands.
func (t *Tool) enqueueLocked(f func()) <-chan struct{} {
	prev := t.tail
	done := make(chan struct{})
	t.tail = done
	go func() {
		defer close(done)
		if prev != nil {
			<-prev
		}
		f()
	}()
	return done
}
func (t *Tool) current(id uint64) bool { t.mu.Lock(); defer t.mu.Unlock(); return t.generation == id }
func (t *Tool) enableProxy(c *Core) error {
	changes, err := proxyChanges(c.HTTPPort, c.SOCKSPort)
	if err == nil {
		err = t.proxy.apply(changes)
	}
	if err == nil {
		t.logtr("Log Proxy Set", c.HTTPPort)
	}
	return err
}

func (t *Tool) watch(stop, done chan struct{}, core *Core) {
	defer close(done)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	last := time.Now()
	saved := last
	for {
		final := false
		select {
		case <-stop:
			final = true
		case <-tick.C:
		}
		st := core.Stats()
		now := time.Now()
		t.mu.Lock()
		t.upTotal += st.Up
		t.downTotal += st.Down
		if elapsed := now.Sub(last).Seconds(); elapsed > 0 && t.core == core {
			t.upRate = float64(st.Up) / elapsed
			t.downRate = float64(st.Down) / elapsed
		}
		up, down := t.upTotal, t.downTotal
		t.mu.Unlock()
		last = now
		if final || now.Sub(saved) >= 30*time.Second {
			if t.store != nil {
				_ = t.store.SetSetting("up", fmt.Sprint(up))
				_ = t.store.SetSetting("down", fmt.Sprint(down))
			}
			saved = now
		}
		if final {
			return
		}
		t.wake()
	}
}

func (t *Tool) Disconnect() { t.disconnect(false) }
func (t *Tool) disconnect(quit bool) <-chan struct{} {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return t.tail
	}
	t.closed = quit
	t.generation++
	core, done := t.core, t.watchDone
	if t.stopCh != nil {
		close(t.stopCh)
	}
	t.core, t.stopCh, t.watchDone = nil, nil, nil
	t.connected, t.connecting = false, false
	t.active = Node{}
	t.upRate, t.downRate = 0, 0
	return t.enqueueLocked(func() {
		if done != nil {
			<-done
		}
		t.mu.Lock()
		tun := t.tun
		t.mu.Unlock()
		if tun {
			t.changeTun(false, 0, "")
		}
		if err := t.proxy.restore(); err != nil {
			t.logtr("Log Proxy Failed", err.Error())
		}
		if core != nil {
			_ = core.Close()
		}
		t.logtr("Log Disconnected")
	})
}

func (t *Tool) SetSysProxy(on bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || t.sysProxy == on {
		return
	}
	t.sysProxy = on
	id, c := t.generation, t.core
	t.enqueueLocked(func() {
		if t.store != nil {
			_ = t.store.SetSetting("sysproxy", boolSetting(on))
		}
		if c == nil || !t.current(id) {
			return
		}
		var err error
		if on {
			err = t.enableProxy(c)
		} else {
			err = t.proxy.restore()
		}
		if err != nil {
			t.mu.Lock()
			rollback := t.generation == id && t.sysProxy == on
			if rollback {
				t.sysProxy = !on
			}
			t.mu.Unlock()
			if rollback && t.store != nil {
				_ = t.store.SetSetting("sysproxy", boolSetting(!on))
			}
			t.logtr("Log Proxy Failed", err.Error())
		} else if !on {
			t.logtr("Log Proxy Cleared")
		}
	})
}

func (t *Tool) SetTun(on bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	id, c, peer := t.generation, t.core, t.active.Host
	if on && c == nil {
		go t.logtr("Log Tun Failed", lookup(t.lang, "Connect first"))
		return
	}
	t.enqueueLocked(func() {
		if !t.current(id) {
			return
		}
		port := 0
		if c != nil {
			port = c.SOCKSPort
		}
		t.changeTun(on, port, peer)
	})
}
func (t *Tool) changeTun(on bool, port int, peer string) {
	if err := t.tunnel(on, port, peer); err != nil {
		t.logtr("Log Tun Failed", err.Error())
		return
	}
	t.mu.Lock()
	t.tun = on
	t.mu.Unlock()
	if on {
		t.logtr("Log Tun On")
	} else {
		t.logtr("Log Tun Off")
	}
}

// pickedNodeLocked is the chosen node, for callers that already hold the
// lock.
func (t *Tool) pickedNodeLocked() (Node, bool) {
	for _, n := range t.nodes {
		if n.ID == t.picked {
			return n, true
		}
	}
	return Node{}, false
}

func boolSetting(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// Close stops everything the tool started, when the app quits.
func (t *Tool) Close() {
	<-t.disconnect(true)
}

// UpdateNode writes over a node already kept.
func (t *Tool) UpdateNode(n Node) error {
	if n.Host == "" || n.Port == 0 {
		return fmt.Errorf("%s", t.tr("Err Need Address"))
	}
	if _, err := t.store.SaveNode(n); err != nil {
		return err
	}
	t.reload()
	t.logtr("Log Node Updated", n.Name)
	return nil
}

// DebugSeedForScript fills the store with a subscription and nodes of every
// protocol, for a script that draws the list.
func (t *Tool) DebugSeedForScript() {
	sub, err := t.store.SaveSub(Subscription{Name: "机场 A", URL: "https://a.example/sub"})
	if err != nil {
		return
	}
	nodes := []Node{
		{Name: "香港 01", Proto: "VLESS", Host: "hk.example.com", Port: 443, UUID: "u-1",
			Flow: "xtls-rprx-vision", Network: "tcp", SNI: "hk.example.com", TLS: true},
		{Name: "日本 01", Proto: "VMess", Host: "jp.example.com", Port: 443, UUID: "u-2",
			Network: "ws", Path: "/ray", HostHeader: "jp.example.com", TLS: true},
		{Name: "新加坡 01", Proto: "Trojan", Host: "sg.example.com", Port: 443, Password: "p",
			Network: "grpc", Path: "svc", TLS: true},
		{Name: "美国 01", Proto: "SS", Host: "us.example.com", Port: 8388, Method: "aes-256-gcm", Password: "p"},
		{Name: "英国 01", Proto: "VLESS", Host: "uk.example.com", Port: 443, UUID: "u-3",
			Network: "tcp", SNI: "www.apple.com", TLS: true, Reality: true,
			PublicKey: "LXR-DerL-mmyvEz09Vuy8MWkgYEZqfjAaSUgO2lOeWs", ShortID: "ab", Fingerprint: "chrome"},
	}
	_ = t.store.ReplaceSubNodes(sub, nodes)
	t.reload()
}

// DebugEditFirst opens the form on the first node of the list, by its index.
func (t *Tool) DebugEditFirst(i int) {
	_, nodes := t.lists()
	if i < len(nodes) {
		t.editNode(nodes[i])
	}
}
