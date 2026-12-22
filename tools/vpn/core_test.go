package vpn

import (
	"bytes"
	"encoding/json"

	"encoding/binary"
	"github.com/xtls/xray-core/infra/conf/serial"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

// socksServer is a minimal SOCKS5 server, so the test needs nothing outside
// the standard library.
func socksServer(t *testing.T, hits *int32) (string, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				atomic.AddInt32(hits, 1)
				buf := make([]byte, 262)
				if _, err := io.ReadFull(c, buf[:2]); err != nil {
					return
				}
				n := int(buf[1])
				if _, err := io.ReadFull(c, buf[:n]); err != nil {
					return
				}
				_, _ = c.Write([]byte{5, 0})
				if _, err := io.ReadFull(c, buf[:4]); err != nil {
					return
				}
				var host string
				switch buf[3] {
				case 1:
					_, _ = io.ReadFull(c, buf[:4])
					host = net.IP(buf[:4]).String()
				case 3:
					_, _ = io.ReadFull(c, buf[:1])
					l := int(buf[0])
					_, _ = io.ReadFull(c, buf[:l])
					host = string(buf[:l])
				case 4:
					_, _ = io.ReadFull(c, buf[:16])
					host = net.IP(buf[:16]).String()
				}
				_, _ = io.ReadFull(c, buf[:2])
				port := binary.BigEndian.Uint16(buf[:2])
				dst, err := net.Dial("tcp", net.JoinHostPort(host, strconv.Itoa(int(port))))
				if err != nil {
					_, _ = c.Write([]byte{5, 5, 0, 1, 0, 0, 0, 0, 0, 0})
					return
				}
				defer dst.Close()
				_, _ = c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
				go io.Copy(dst, c)
				io.Copy(c, dst)
			}(c)
		}
	}()
	return ln.Addr().String(), func() { ln.Close() }
}

func TestCoreProxiesThroughSocks(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("through the proxy"))
	}))
	defer target.Close()

	var hits int32
	socksAddr, stop := socksServer(t, &hits)
	defer stop()
	host, port, _ := net.SplitHostPort(socksAddr)
	p := 0
	for _, ch := range port {
		p = p*10 + int(ch-'0')
	}

	// private addresses are proxied in this test, so loopback goes through
	// the node as a real target would
	c, err := startCore(Node{Proto: "SOCKS5", Host: host, Port: p}, Options{})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer c.Close()

	proxyURL, _ := url.Parse("http://127.0.0.1:" + itoa(c.HTTPPort))
	client := &http.Client{
		Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)},
		Timeout:   5 * time.Second,
	}
	resp, err := client.Get(target.URL)
	if err != nil {
		t.Fatalf("request through the core: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "through the proxy" {
		t.Fatalf("body = %q", body)
	}
	if delta := c.Stats(); delta.Up <= 0 || delta.Down <= 0 {
		t.Fatalf("missing inbound traffic: %+v", delta)
	}
	t.Logf("socks hits = %d", atomic.LoadInt32(&hits))
	if atomic.LoadInt32(&hits) == 0 {
		t.Fatal("the request never reached the node")
	}
}

// TestConfigCarriesWhatOtherClientsDo pins the parts a plain Xray setup lacks:
// mux over one handshake, sniffing before a resolve, a socket that does not
// wait, and addresses of one family.
func TestConfigCarriesWhatOtherClientsDo(t *testing.T) {
	n := Node{Proto: "VLESS", Host: "a.example.com", Port: 443, UUID: "u",
		Network: "ws", Path: "/ray", TLS: true, SNI: "a.example.com"}
	out, err := outboundFor(n)
	if err != nil {
		t.Fatal(err)
	}
	conf := configFor(n, Options{DirectPrivate: true, DirectChina: true, Mux: true, Sniff: true},
		out, 17890, 17891)

	mux, ok := out["mux"].(map[string]any)
	if !ok || mux["enabled"] != true || mux["concurrency"] != 8 {
		t.Fatalf("no mux on the outbound: %+v", out["mux"])
	}
	st, ok := out["streamSettings"].(map[string]any)
	if !ok {
		t.Fatal("no stream settings")
	}
	so, ok := st["sockopt"].(map[string]any)
	if !ok || so["tcpNoDelay"] != true {
		t.Fatalf("the socket still waits to fill a packet: %+v", st["sockopt"])
	}
	dns, ok := conf["dns"].(map[string]any)
	if !ok || dns["queryStrategy"] != "UseIPv4" {
		t.Fatalf("dns = %+v", conf["dns"])
	}
	in := conf["inbounds"].([]any)[0].(map[string]any)
	if _, ok := in["sniffing"]; !ok {
		t.Fatalf("no sniffing on the http inbound: %+v", in)
	}

	// Both switches off: neither appears.
	plain := configFor(n, Options{DirectPrivate: true, DirectChina: true},
		outboundForPlain(t, n), 17890, 17891)
	out2 := plain["outbounds"].([]any)[0].(map[string]any)
	if _, ok := out2["mux"]; ok {
		t.Fatal("mux stayed on with the switch off")
	}
}

// TestRealityCarriesItsKeys checks a REALITY node renders the handshake the
// server expects, without which the connection never comes up.
func TestRealityCarriesItsKeys(t *testing.T) {
	n := Node{Proto: "VLESS", Host: "r.example.com", Port: 443, UUID: "u",
		Network: "tcp", TLS: true, Reality: true, SNI: "www.apple.com",
		PublicKey: "LXR-DerL-mmyvEz09Vuy8MWkgYEZqfjAaSUgO2lOeWs", ShortID: "ab",
		Fingerprint: "chrome"}
	out, err := outboundFor(n)
	if err != nil {
		t.Fatal(err)
	}
	st := out["streamSettings"].(map[string]any)
	if st["security"] != "reality" {
		t.Fatalf("security = %v", st["security"])
	}
	rs, ok := st["realitySettings"].(map[string]any)
	if !ok {
		t.Fatalf("no reality settings: %+v", st)
	}
	if rs["publicKey"] != "LXR-DerL-mmyvEz09Vuy8MWkgYEZqfjAaSUgO2lOeWs" || rs["shortId"] != "ab" || rs["serverName"] != "www.apple.com" {
		t.Fatalf("reality settings = %+v", rs)
	}
}

func outboundForPlain(t *testing.T, n Node) map[string]any {
	t.Helper()
	out, err := outboundFor(n)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestConfigLoads checks Xray itself takes what we build: a field name it
// does not know fails here, rather than at the moment a user connects.
func TestConfigLoads(t *testing.T) {
	for _, n := range []Node{
		{Proto: "VLESS", Host: "a.example.com", Port: 443, UUID: "u", Network: "ws", Path: "/ray", TLS: true},
		{Proto: "VLESS", Host: "r.example.com", Port: 443, UUID: "u", Reality: true, TLS: true,
			PublicKey: "LXR-DerL-mmyvEz09Vuy8MWkgYEZqfjAaSUgO2lOeWs", ShortID: "ab",
			SNI: "www.apple.com", ALPN: "h2,http/1.1"},
		{Proto: "Trojan", Host: "t.example.com", Port: 443, Password: "p", TLS: true, Network: "grpc"},
	} {
		out, err := outboundFor(n)
		if err != nil {
			t.Fatal(err)
		}
		conf := configFor(n, Options{DirectPrivate: true, DirectChina: true, Mux: true, Sniff: true},
			out, 17890, 17891)
		data, err := json.Marshal(conf)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := serial.LoadJSONConfig(bytes.NewReader(data)); err != nil {
			t.Fatalf("%s %s: Xray refused the config: %v", n.Proto, n.Host, err)
		}
	}
}
