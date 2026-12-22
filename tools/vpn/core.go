package vpn

import (
	"bytes"
	"encoding/json"
	"net"
	"strconv"
	"strings"

	"github.com/xtls/xray-core/core"
	"github.com/xtls/xray-core/infra/conf/serial"
	_ "github.com/xtls/xray-core/main/distro/all"
)

// Core is a running Xray instance: a local HTTP and SOCKS inbound that lead
// to one node.
type Core struct {
	inst      *core.Instance
	HTTPPort  int
	SOCKSPort int
}

// Options says how the engine routes: whether private addresses and
// mainland China go direct, or everything through the node.
type Options struct {
	DirectPrivate bool
	DirectChina   bool
	// Mux carries many connections over one, as the mainstream clients do:
	// without it every request pays for a handshake of its own.
	Mux bool
	// Sniff reads the host name from the first bytes of a connection, so
	// routing never has to resolve a name first.
	Sniff bool
}

// StartCore brings Xray up for a node, on the first free ports it finds.
func StartCore(n Node) (*Core, error) {
	return startCore(n, Options{DirectPrivate: true, DirectChina: true, Mux: true, Sniff: true})
}

// startCore is StartCore with a say on the routing.
func startCore(n Node, opts Options) (*Core, error) {
	httpPort, err := freePort(17890)
	if err != nil {
		return nil, err
	}
	socksPort, err := freePort(httpPort + 1)
	if err != nil {
		return nil, err
	}
	out, err := outboundFor(n)
	if err != nil {
		return nil, err
	}
	conf := configFor(n, opts, out, httpPort, socksPort)
	data, err := json.Marshal(conf)
	if err != nil {
		return nil, err
	}
	cfg, err := serial.LoadJSONConfig(bytes.NewReader(data))
	if err != nil {
		return nil, errf("Err Bad Config", err.Error())
	}
	inst, err := core.New(cfg)
	if err != nil {
		return nil, err
	}
	if err := inst.Start(); err != nil {
		_ = inst.Close()
		return nil, errf("Err Core Start", err.Error())
	}
	return &Core{inst: inst, HTTPPort: httpPort, SOCKSPort: socksPort}, nil
}

// configFor is the Xray configuration for a node: the inbounds on loopback,
// the outbound to the node, and the rules between them.
func configFor(n Node, opts Options, out map[string]any, httpPort, socksPort int) map[string]any {
	var rules []any
	if opts.DirectPrivate {
		// The private ranges go direct by hand: geoip.dat is a data file
		// the app would have to ship.
		rules = append(rules, map[string]any{"type": "field", "outboundTag": "direct", "ip": []string{
			"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16",
			"127.0.0.0/8", "169.254.0.0/16", "::1/128", "fc00::/7", "fe80::/10",
		}})
	}
	if opts.DirectChina {
		rules = append(rules,
			map[string]any{"type": "field", "outboundTag": "direct", "domain": cnDomains},
			map[string]any{"type": "field", "outboundTag": "direct", "ip": cnCIDRs},
		)
	}

	// Sniffing reads the name off the connection itself: a rule that matches
	// it saves the round trip of resolving it first, which is most of the
	// wait on a page's first request.
	sniff := func() map[string]any {
		if !opts.Sniff {
			return nil
		}
		return map[string]any{
			"enabled":      true,
			"destOverride": []string{"http", "tls", "quic"},
			"routeOnly":    false,
		}
	}
	httpIn := map[string]any{"tag": "http-in", "listen": "127.0.0.1", "port": httpPort, "protocol": "http"}
	socksIn := map[string]any{"tag": "socks-in", "listen": "127.0.0.1", "port": socksPort,
		"protocol": "socks", "settings": map[string]any{"udp": true}}
	if sn := sniff(); sn != nil {
		httpIn["sniffing"] = sn
		socksIn["sniffing"] = sn
	}

	// Many connections over one: a browser opens six at a time, and each
	// would pay for a TLS and websocket handshake of its own.
	if opts.Mux && muxable(n.Proto) {
		out["mux"] = map[string]any{
			"enabled": true, "concurrency": 8,
			"xudpConcurrency": 8, "xudpProxyUDP443": "reject",
		}
	}

	return map[string]any{
		"log":   map[string]any{"loglevel": "warning"},
		"stats": map[string]any{},
		"policy": map[string]any{"system": map[string]any{
			"statsInboundUplink": true, "statsInboundDownlink": true,
		}},
		// The system's own resolver, asked for addresses of one family only:
		// an IPv6 address on a link that cannot carry it is a connect that
		// waits for its timeout before trying again.
		"dns": map[string]any{
			"servers":       []any{map[string]any{"address": "localhost"}},
			"queryStrategy": "UseIPv4",
		},
		"inbounds": []any{httpIn, socksIn},
		"outbounds": []any{
			out,
			map[string]any{"tag": "direct", "protocol": "freedom"},
			map[string]any{"tag": "block", "protocol": "blackhole"},
		},
		// IPIfNonMatch resolves a name when no rule matched it, so the
		// China ranges still catch sites whose names are not on the list.
		"routing": map[string]any{"domainStrategy": "IPIfNonMatch", "rules": rules},
	}
}

// muxable says whether an outbound may carry several connections over one.
func muxable(proto string) bool {
	switch proto {
	case "VMess", "VLESS", "Trojan", "SS":
		return true
	}
	return false
}

// Close stops the instance.
func (c *Core) Close() error {
	if c == nil || c.inst == nil {
		return nil
	}
	return c.inst.Close()
}

// itoa is strconv.Itoa without the import in every file that formats a port.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		return "-" + string(b)
	}
	return string(b)
}

// freePort finds a port nothing listens on, from start upward.
func freePort(start int) (int, error) {
	for p := start; p < start+50; p++ {
		ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(p))
		if err != nil {
			continue
		}
		_ = ln.Close()
		return p, nil
	}
	return 0, errf("Err No Port")
}

// outboundFor turns a node into the Xray outbound that reaches it.
func outboundFor(n Node) (map[string]any, error) {
	if n.Host == "" || n.Port == 0 {
		return nil, errf("Err No Address")
	}
	stream := streamSettings(n)
	switch n.Proto {
	case "SS":
		if n.Method == "" {
			return nil, errf("Err No Method")
		}
		return map[string]any{
			"tag": "proxy", "protocol": "shadowsocks",
			"settings": map[string]any{"servers": []any{map[string]any{
				"address": n.Host, "port": n.Port,
				"method": n.Method, "password": n.Password,
			}}},
		}, nil
	case "VMess":
		return map[string]any{
			"tag": "proxy", "protocol": "vmess",
			"settings": map[string]any{"vnext": []any{map[string]any{
				"address": n.Host, "port": n.Port,
				"users": []any{map[string]any{
					"id": n.UUID, "alterId": n.AlterID,
					"security": firstNonEmpty(n.Security, "auto"),
				}},
			}}},
			"streamSettings": stream,
		}, nil
	case "VLESS":
		return map[string]any{
			"tag": "proxy", "protocol": "vless",
			"settings": map[string]any{"vnext": []any{map[string]any{
				"address": n.Host, "port": n.Port,
				"users": []any{map[string]any{
					"id": n.UUID, "encryption": "none", "flow": n.Flow,
				}},
			}}},
			"streamSettings": stream,
		}, nil
	case "Trojan":
		return map[string]any{
			"tag": "proxy", "protocol": "trojan",
			"settings": map[string]any{"servers": []any{map[string]any{
				"address": n.Host, "port": n.Port, "password": n.Password,
			}}},
			"streamSettings": stream,
		}, nil
	case "SOCKS5":
		server := map[string]any{"address": n.Host, "port": n.Port}
		if n.Username != "" {
			server["users"] = []any{map[string]any{"user": n.Username, "pass": n.Password}}
		}
		return map[string]any{"tag": "proxy", "protocol": "socks",
			"settings": map[string]any{"servers": []any{server}}}, nil
	case "HTTP":
		server := map[string]any{"address": n.Host, "port": n.Port}
		if n.Username != "" {
			server["users"] = []any{map[string]any{"user": n.Username, "pass": n.Password}}
		}
		return map[string]any{"tag": "proxy", "protocol": "http",
			"settings": map[string]any{"servers": []any{server}}}, nil
	}
	return nil, errf("Err Unsupported Proto", n.Proto)
}

// streamSettings is the transport of a node: ws, grpc or plain tcp, with or
// without TLS.
func streamSettings(n Node) map[string]any {
	network := firstNonEmpty(n.Network, "tcp")
	st := map[string]any{"network": network}
	alpn := []string{}
	if n.ALPN != "" {
		for _, v := range strings.Split(n.ALPN, ",") {
			if v = strings.TrimSpace(v); v != "" {
				alpn = append(alpn, v)
			}
		}
	}
	switch {
	case n.Reality:
		// A REALITY server answers only its own handshake: the keys are what
		// a client that ignores them never gets through.
		st["security"] = "reality"
		rs := map[string]any{
			"serverName":  firstNonEmpty(n.SNI, n.HostHeader, n.Host),
			"fingerprint": firstNonEmpty(n.Fingerprint, "chrome"),
			"publicKey":   n.PublicKey,
			"shortId":     n.ShortID,
			"spiderX":     "/",
		}
		if len(alpn) > 0 {
			rs["alpn"] = alpn
		}
		st["realitySettings"] = rs
	case n.TLS:
		st["security"] = "tls"
		// allowInsecure was removed from Xray: a node with a self-signed
		// certificate has to be pinned instead.
		tls := map[string]any{"serverName": firstNonEmpty(n.SNI, n.Host)}
		if n.Fingerprint != "" {
			tls["fingerprint"] = n.Fingerprint
		}
		if len(alpn) > 0 {
			tls["alpn"] = alpn
		}
		st["tlsSettings"] = tls
	}
	switch network {
	case "ws":
		ws := map[string]any{"path": firstNonEmpty(n.Path, "/")}
		if n.HostHeader != "" {
			ws["headers"] = map[string]any{"Host": n.HostHeader}
		}
		st["wsSettings"] = ws
	case "httpupgrade":
		hu := map[string]any{"path": firstNonEmpty(n.Path, "/")}
		if n.HostHeader != "" {
			hu["host"] = n.HostHeader
		}
		st["httpupgradeSettings"] = hu
	case "h2":
		h2 := map[string]any{"path": firstNonEmpty(n.Path, "/")}
		if n.HostHeader != "" {
			h2["host"] = []string{n.HostHeader}
		}
		st["httpSettings"] = h2
	case "grpc":
		st["grpcSettings"] = map[string]any{"serviceName": n.Path}
	}
	// Nagle waits to fill a packet, which on a proxied stream is time spent
	// before a byte moves; a kept-alive socket saves the handshake of a
	// connection the platform drops quietly.
	st["sockopt"] = map[string]any{
		"tcpNoDelay":    true,
		"tcpFastOpen":   true,
		"keepAliveIdle": 45,
	}
	return st
}
