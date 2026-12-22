package vpn

import "testing"

// TestConfigBuilds makes sure every protocol turns into a config the
// engine accepts: Xray drops fields between versions and says so only at
// parse time.
func TestConfigBuilds(t *testing.T) {
	cases := []Node{
		{Proto: "SS", Host: "1.2.3.4", Port: 8388, Method: "aes-256-gcm", Password: "p"},
		{Proto: "VMess", Host: "1.2.3.4", Port: 443, UUID: "0b8f7c1e-1111-2222-3333-444455556666", Security: "auto", Network: "ws", Path: "/x", TLS: true},
		{Proto: "VLESS", Host: "1.2.3.4", Port: 443, UUID: "0b8f7c1e-1111-2222-3333-444455556666", Network: "tcp", TLS: true},
		{Proto: "Trojan", Host: "1.2.3.4", Port: 443, Password: "p", TLS: true},
		{Proto: "SOCKS5", Host: "1.2.3.4", Port: 1080},
	}
	for _, n := range cases {
		c, err := StartCore(n)
		if err != nil {
			t.Fatalf("%s: %v", n.Proto, err)
		}
		_ = c.Close()
	}
}
