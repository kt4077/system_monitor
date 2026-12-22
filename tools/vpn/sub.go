package vpn

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// FetchSub downloads a subscription and reads the nodes and the traffic it
// reports.
func FetchSub(rawURL string) ([]Node, Subscription, error) {
	var meta Subscription
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme == "" {
		return nil, meta, errf("Err Bad URL")
	}
	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, meta, err
	}
	// The user agent most providers expect.
	req.Header.Set("User-Agent", "v2rayN/6.42")
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, meta, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, meta, errf("Err Sub Status", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, meta, err
	}
	if info := resp.Header.Get("subscription-userinfo"); info != "" {
		meta.Used, meta.Total, meta.Expire = parseUserInfo(info)
	}
	nodes, err := ParseSubscription(body)
	return nodes, meta, err
}

// parseUserInfo reads upload=1; download=2; total=3; expire=4.
func parseUserInfo(s string) (used, total int64, expire time.Time) {
	for _, part := range strings.Split(s, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil {
			continue
		}
		switch strings.TrimSpace(k) {
		case "upload", "download":
			used += n
		case "total":
			total = n
		case "expire":
			if n > 0 {
				expire = time.Unix(n, 0)
			}
		}
	}
	return used, total, expire
}

// ParseSubscription reads what a provider hands out: a base64 list of URIs,
// a Clash YAML, or sing-box JSON.
func ParseSubscription(body []byte) ([]Node, error) {
	text := strings.TrimSpace(string(body))
	if text == "" {
		return nil, errf("Err Sub Empty")
	}
	// Clash and sing-box hand out structured files.
	if strings.Contains(text, "proxies:") {
		return parseClash([]byte(text))
	}
	if strings.HasPrefix(text, "{") {
		if nodes, err := parseSingBox([]byte(text)); err == nil && len(nodes) > 0 {
			return nodes, nil
		}
	}
	// Everything else is a list of URIs, usually base64.
	if decoded, ok := decodeBase64(text); ok && looksLikeURIList(decoded) {
		text = decoded
	}
	return parseURIList(text)
}

func looksLikeURIList(s string) bool {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		return strings.Contains(line, "://")
	}
	return false
}

// decodeBase64 tries the alphabets providers use, padded or not.
func decodeBase64(s string) (string, bool) {
	s = strings.ReplaceAll(s, "\n", "")
	s = strings.ReplaceAll(s, "\r", "")
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding, base64.RawStdEncoding,
		base64.URLEncoding, base64.RawURLEncoding,
	} {
		if out, err := enc.DecodeString(s); err == nil {
			return string(out), true
		}
	}
	return "", false
}

func parseURIList(text string) ([]Node, error) {
	var out []Node
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if n, ok := parseURI(line); ok && !isInfoNode(n.Name) {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		return nil, errf("Err No Nodes")
	}
	return out, nil
}

// parseURI reads one of the share links.
func parseURI(raw string) (Node, bool) {
	scheme, rest, ok := strings.Cut(raw, "://")
	if !ok {
		return Node{}, false
	}
	switch strings.ToLower(scheme) {
	case "ss":
		return parseSS(rest)
	case "vmess":
		return parseVMess(rest)
	case "vless":
		return parseVLESS(rest)
	case "trojan":
		return parseTrojan(rest)
	case "socks", "socks5":
		return parseSocks(rest)
	case "http", "https":
		return parseHTTPLink(rest)
	}
	return Node{}, false
}

// splitName cuts the #name of a share link.
func splitName(s string) (string, string) {
	if i := strings.IndexByte(s, '#'); i >= 0 {
		name, _ := url.QueryUnescape(s[i+1:])
		return s[:i], strings.TrimSpace(name)
	}
	return s, ""
}

func hostPort(s string) (string, int, bool) {
	host, portStr, err := net.SplitHostPort(s)
	if err != nil {
		return "", 0, false
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return "", 0, false
	}
	return strings.Trim(host, "[]"), port, true
}

// parseSS reads ss:// links, in both the old base64 form and the new one.
func parseSS(rest string) (Node, bool) {
	body, name := splitName(rest)
	body, query := cutQuery(body)

	var method, password, addr string
	if at := strings.LastIndexByte(body, '@'); at >= 0 {
		// base64(method:password)@host:port
		cred, ok := decodeBase64(body[:at])
		if !ok {
			return Node{}, false
		}
		method, password, _ = strings.Cut(cred, ":")
		addr = body[at+1:]
	} else {
		// base64(method:password@host:port)
		decoded, ok := decodeBase64(body)
		if !ok {
			return Node{}, false
		}
		decoded, _ = cutQuery(decoded)
		at := strings.LastIndexByte(decoded, '@')
		if at < 0 {
			return Node{}, false
		}
		method, password, _ = strings.Cut(decoded[:at], ":")
		addr = decoded[at+1:]
	}
	host, port, ok := hostPort(addr)
	if !ok {
		return Node{}, false
	}
	n := Node{Name: name, Proto: "SS", Host: host, Port: port,
		Method: strings.TrimSpace(method), Password: password, Network: "tcp", Latency: -1}
	applyTransport(&n, query)
	return n, true
}

// parseVMess reads vmess://base64(json).
func parseVMess(rest string) (Node, bool) {
	rest, name := splitName(rest)
	decoded, ok := decodeBase64(rest)
	if !ok {
		return Node{}, false
	}
	var v struct {
		V    any    `json:"v"`
		PS   string `json:"ps"`
		Add  string `json:"add"`
		Port any    `json:"port"`
		ID   string `json:"id"`
		Aid  any    `json:"aid"`
		Scy  string `json:"scy"`
		Net  string `json:"net"`
		Type string `json:"type"`
		Host string `json:"host"`
		Path string `json:"path"`
		TLS  string `json:"tls"`
		SNI  string `json:"sni"`
	}
	if err := json.Unmarshal([]byte(decoded), &v); err != nil {
		return Node{}, false
	}
	port := anyInt(v.Port)
	if v.Add == "" || port == 0 {
		return Node{}, false
	}
	n := Node{
		Name: firstNonEmpty(name, v.PS), Proto: "VMess",
		Host: v.Add, Port: port, UUID: v.ID, AlterID: anyInt(v.Aid),
		Security: firstNonEmpty(v.Scy, "auto"),
		Network:  firstNonEmpty(v.Net, "tcp"), Path: v.Path, HostHeader: v.Host,
		SNI: v.SNI, TLS: strings.EqualFold(v.TLS, "tls"), Latency: -1,
	}
	return n, true
}

// parseVLESS reads vless://uuid@host:port?...#name.
func parseVLESS(rest string) (Node, bool) {
	body, name := splitName(rest)
	body, query := cutQuery(body)
	at := strings.LastIndexByte(body, '@')
	if at < 0 {
		return Node{}, false
	}
	uuid := body[:at]
	host, port, ok := hostPort(body[at+1:])
	if !ok {
		return Node{}, false
	}
	q := parseQuery(query)
	n := Node{Name: name, Proto: "VLESS", Host: host, Port: port, UUID: uuid,
		Flow: q.Get("flow"), Network: firstNonEmpty(q.Get("type"), "tcp"),
		Path: q.Get("path"), HostHeader: q.Get("host"), SNI: q.Get("sni"),
		TLS: q.Get("security") == "tls" || q.Get("security") == "reality", Latency: -1}
	n = withAlpn(withReality(n, q), q)
	return n, true
}

// withReality reads what a REALITY link carries beyond TLS: the keys a client
// needs to meet the server's own handshake.
func withReality(n Node, q url.Values) Node {
	if q.Get("security") != "reality" {
		return n
	}
	n.Reality = true
	n.PublicKey, n.ShortID = q.Get("pbk"), q.Get("sid")
	n.Fingerprint = firstNonEmpty(q.Get("fp"), "chrome")
	return n
}

// withAlpn reads the ALPN a link asks for, if it names any.
func withAlpn(n Node, q url.Values) Node {
	if v := q.Get("alpn"); v != "" {
		n.ALPN = v
	}
	return n
}

// parseTrojan reads trojan://password@host:port?...#name.
func parseTrojan(rest string) (Node, bool) {
	body, name := splitName(rest)
	body, query := cutQuery(body)
	at := strings.LastIndexByte(body, '@')
	if at < 0 {
		return Node{}, false
	}
	pass, err := url.QueryUnescape(body[:at])
	if err != nil {
		pass = body[:at]
	}
	host, port, ok := hostPort(body[at+1:])
	if !ok {
		return Node{}, false
	}
	q := parseQuery(query)
	n := Node{Name: name, Proto: "Trojan", Host: host, Port: port, Password: pass,
		Network: firstNonEmpty(q.Get("type"), "tcp"), Path: q.Get("path"),
		HostHeader: q.Get("host"), SNI: q.Get("sni"), TLS: true, Latency: -1}
	return n, true
}

// parseSocks reads socks://base64(user:pass)@host:port.
func parseSocks(rest string) (Node, bool) {
	body, name := splitName(rest)
	body, _ = cutQuery(body)
	var user, pass string
	if at := strings.LastIndexByte(body, '@'); at >= 0 {
		if cred, ok := decodeBase64(body[:at]); ok {
			user, pass, _ = strings.Cut(cred, ":")
		}
		body = body[at+1:]
	}
	host, port, ok := hostPort(body)
	if !ok {
		return Node{}, false
	}
	return Node{Name: name, Proto: "SOCKS5", Host: host, Port: port,
		Username: user, Password: pass, Network: "tcp", Latency: -1}, true
}

// parseHTTPLink reads http://user:pass@host:port.
func parseHTTPLink(rest string) (Node, bool) {
	body, name := splitName(rest)
	body, _ = cutQuery(body)
	body = strings.TrimPrefix(body, "//")
	var user, pass string
	if at := strings.LastIndexByte(body, '@'); at >= 0 {
		cred := body[:at]
		if u, p, ok := strings.Cut(cred, ":"); ok {
			user, pass = u, p
		} else {
			user = cred
		}
		body = body[at+1:]
	}
	host, port, ok := hostPort(body)
	if !ok {
		return Node{}, false
	}
	return Node{Name: name, Proto: "HTTP", Host: host, Port: port,
		Username: user, Password: pass, Network: "tcp", Latency: -1}, true
}

// applyTransport reads the transport of a share link's query.
func applyTransport(n *Node, query string) {
	q := parseQuery(query)
	if q.Get("type") != "" {
		n.Network = q.Get("type")
	}
	if p := q.Get("path"); p != "" {
		n.Path = p
	}
	if h := q.Get("host"); h != "" {
		n.HostHeader = h
	}
	if s := q.Get("sni"); s != "" {
		n.SNI = s
	}
	if q.Get("security") == "tls" {
		n.TLS = true
	}
}

func cutQuery(s string) (string, string) {
	if i := strings.IndexByte(s, '?'); i >= 0 {
		return s[:i], s[i+1:]
	}
	return s, ""
}

func parseQuery(s string) url.Values {
	v, err := url.ParseQuery(s)
	if err != nil {
		return url.Values{}
	}
	return v
}

func anyInt(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(x))
		return n
	case int:
		return x
	}
	return 0
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// ---- Clash

type clashDoc struct {
	Proxies []map[string]any `yaml:"proxies"`
}

// parseClash reads the proxies of a Clash YAML.
func parseClash(body []byte) ([]Node, error) {
	var doc clashDoc
	if err := yaml.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	var out []Node
	for _, p := range doc.Proxies {
		n, ok := clashNode(p)
		if ok && !isInfoNode(n.Name) {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		return nil, errf("Err No Nodes")
	}
	return out, nil
}

func clashNode(p map[string]any) (Node, bool) {
	str := func(k string) string {
		if v, ok := p[k]; ok {
			if s, ok := v.(string); ok {
				return s
			}
		}
		return ""
	}
	num := func(k string) int { return anyInt(p[k]) }

	n := Node{
		Name: str("name"), Host: str("server"), Port: num("port"),
		Password: str("password"), Username: str("username"),
		UUID: str("uuid"), AlterID: num("alterId"), Security: str("cipher"),
		Network: firstNonEmpty(str("network"), "tcp"), Path: str("ws-path"),
		HostHeader: firstNonEmpty(str("ws-headers.host"), str("host")),
		SNI:        firstNonEmpty(str("servername"), str("sni")), Latency: -1,
		Fingerprint: str("client-fingerprint"),
	}
	if v, ok := p["reality-opts"].(map[string]any); ok {
		n.Reality = true
		if pk, ok := v["public-key"].(string); ok {
			n.PublicKey = pk
		}
		if sid, ok := v["short-id"].(string); ok {
			n.ShortID = sid
		}
	}
	if list, ok := p["alpn"].([]any); ok {
		parts := make([]string, 0, len(list))
		for _, v := range list {
			if s, ok := v.(string); ok {
				parts = append(parts, s)
			}
		}
		n.ALPN = strings.Join(parts, ",")
	}
	switch strings.ToLower(str("type")) {
	case "ss":
		n.Proto = "SS"
		n.Method = firstNonEmpty(str("cipher"), "aes-256-gcm")
	case "vmess":
		n.Proto = "VMess"
		if n.Security == "" {
			n.Security = "auto"
		}
	case "vless":
		n.Proto = "VLESS"
		n.Flow = str("flow")
		n.TLS = n.TLS || n.Reality
	case "trojan":
		n.Proto = "Trojan"
		n.TLS = true
	case "socks5":
		n.Proto = "SOCKS5"
	case "http":
		n.Proto = "HTTP"
	default:
		return Node{}, false
	}
	if ws, ok := p["ws-opts"].(map[string]any); ok {
		if path, ok := ws["path"].(string); ok {
			n.Path = path
		}
		if headers, ok := ws["headers"].(map[string]any); ok {
			if h, ok := headers["Host"].(string); ok {
				n.HostHeader = h
			}
		}
	}
	if tls, ok := p["tls"].(bool); ok && tls {
		n.TLS = true
	}
	if n.Host == "" || n.Port == 0 {
		return Node{}, false
	}
	return n, true
}

// ---- sing-box

type singDoc struct {
	Outbounds []map[string]any `json:"outbounds"`
}

// parseSingBox reads the outbounds of a sing-box config.
func parseSingBox(body []byte) ([]Node, error) {
	var doc singDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	var out []Node
	for _, o := range doc.Outbounds {
		if n, ok := singNode(o); ok {
			out = append(out, n)
		}
	}
	return out, nil
}

func singNode(o map[string]any) (Node, bool) {
	str := func(k string) string {
		if s, ok := o[k].(string); ok {
			return s
		}
		return ""
	}
	proto := strings.ToLower(str("type"))
	var n Node
	n.Name = str("tag")
	n.Latency = -1
	n.Network = "tcp"

	server := func() (string, int) {
		if servers, ok := o["server"].(string); ok {
			return servers, anyInt(o["server_port"])
		}
		if servers, ok := o["servers"].([]any); ok && len(servers) > 0 {
			if m, ok := servers[0].(map[string]any); ok {
				return firstNonEmpty(anyStr(m["address"]), anyStr(m["server"])), anyInt(m["port"])
			}
		}
		return "", 0
	}

	switch proto {
	case "shadowsocks":
		n.Proto = "SS"
		n.Host, n.Port = server()
		if servers, ok := o["servers"].([]any); ok && len(servers) > 0 {
			if m, ok := servers[0].(map[string]any); ok {
				n.Method = anyStr(m["method"])
				n.Password = anyStr(m["password"])
			}
		}
	case "vmess":
		n.Proto = "VMess"
		n.Host, n.Port = server()
		if users, ok := o["users"].([]any); ok && len(users) > 0 {
			if m, ok := users[0].(map[string]any); ok {
				n.UUID = anyStr(m["uuid"])
				n.AlterID = anyInt(m["alter_id"])
				n.Security = firstNonEmpty(anyStr(m["security"]), "auto")
			}
		}
	case "vless":
		n.Proto = "VLESS"
		n.Host, n.Port = server()
		if users, ok := o["users"].([]any); ok && len(users) > 0 {
			if m, ok := users[0].(map[string]any); ok {
				n.UUID = anyStr(m["uuid"])
				n.Flow = anyStr(m["flow"])
			}
		}
	case "trojan":
		n.Proto = "Trojan"
		n.Host, n.Port = server()
		n.Password = str("password")
		n.TLS = true
	case "socks":
		n.Proto = "SOCKS5"
		n.Host, n.Port = server()
	case "http":
		n.Proto = "HTTP"
		n.Host, n.Port = server()
	default:
		return Node{}, false
	}
	if n.Host == "" || n.Port == 0 {
		return Node{}, false
	}
	return n, true
}

func anyStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// isInfoNode tells the entries providers add to a subscription to report
// traffic and expiry: they are not servers.
func isInfoNode(name string) bool {
	for _, marker := range []string{
		"剩余流量", "距离下次", "下次重置", "套餐到期", "到期时间", "过期时间",
		"流量重置", "官网", "订阅地址", "客服", "请勿", "流量：", "剩余：",
	} {
		if strings.Contains(name, marker) {
			return true
		}
	}
	return false
}
