package vpn

import (
	"encoding/base64"
	"testing"
)

func TestParseV2RayBase64(t *testing.T) {
	raw := `ss://YWVzLTI1Ni1nY206cGFzc3dvcmQ@1.2.3.4:8388#%E9%A6%99%E6%B8%AF%2001
trojan://secret@example.com:443?sni=example.com#%E6%97%A5%E6%9C%AC
vless://0b8f7c1e-1111-2222-3333-444455556666@5.6.7.8:443?encryption=none&security=tls&type=ws&path=%2Fws&sni=a.example#%E7%BE%8E%E5%9B%BD
`
	body := base64.StdEncoding.EncodeToString([]byte(raw))
	nodes, err := ParseSubscription([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 3 {
		t.Fatalf("got %d nodes", len(nodes))
	}
	if nodes[0].Proto != "SS" || nodes[0].Method != "aes-256-gcm" || nodes[0].Password != "password" {
		t.Fatalf("ss = %+v", nodes[0])
	}
	if nodes[0].Name != "香港 01" || nodes[0].Host != "1.2.3.4" || nodes[0].Port != 8388 {
		t.Fatalf("ss name/host = %+v", nodes[0])
	}
	if nodes[1].Proto != "Trojan" || nodes[1].Password != "secret" || !nodes[1].TLS {
		t.Fatalf("trojan = %+v", nodes[1])
	}
	if nodes[2].Proto != "VLESS" || nodes[2].Network != "ws" || nodes[2].Path != "/ws" {
		t.Fatalf("vless = %+v", nodes[2])
	}
}

func TestParseVMess(t *testing.T) {
	js := `{"v":"2","ps":"香港 VMess","add":"hk.example","port":"443","id":"0b8f7c1e-1111-2222-3333-444455556666","aid":"0","scy":"auto","net":"ws","host":"hk.example","path":"/ray","tls":"tls"}`
	link := "vmess://" + base64.StdEncoding.EncodeToString([]byte(js))
	nodes, err := ParseSubscription([]byte(link))
	if err != nil {
		t.Fatal(err)
	}
	n := nodes[0]
	if n.Proto != "VMess" || n.Port != 443 || n.Network != "ws" || !n.TLS || n.Path != "/ray" {
		t.Fatalf("vmess = %+v", n)
	}
}

func TestParseClash(t *testing.T) {
	body := `proxies:
  - name: 香港 01
    type: ss
    server: hk.example
    port: 8388
    cipher: aes-256-gcm
    password: pass
  - name: 日本 01
    type: vmess
    server: jp.example
    port: 443
    uuid: 0b8f7c1e-1111-2222-3333-444455556666
    alterId: 0
    cipher: auto
    network: ws
    ws-opts:
      path: /ws
      headers:
        Host: jp.example
    tls: true
`
	nodes, err := ParseSubscription([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 2 {
		t.Fatalf("got %d", len(nodes))
	}
	if nodes[0].Proto != "SS" || nodes[0].Password != "pass" {
		t.Fatalf("ss = %+v", nodes[0])
	}
	if nodes[1].Proto != "VMess" || nodes[1].Path != "/ws" || !nodes[1].TLS || nodes[1].HostHeader != "jp.example" {
		t.Fatalf("vmess = %+v", nodes[1])
	}
}

func TestParseSSLegacyForm(t *testing.T) {
	// the whole "method:pass@host:port" is base64
	inner := base64.StdEncoding.EncodeToString([]byte("chacha20-ietf-poly1305:pw@9.9.9.9:8443"))
	nodes, err := ParseSubscription([]byte("ss://" + inner + "#Legacy"))
	if err != nil {
		t.Fatal(err)
	}
	if nodes[0].Host != "9.9.9.9" || nodes[0].Port != 8443 || nodes[0].Password != "pw" {
		t.Fatalf("legacy = %+v", nodes[0])
	}
}

func TestParseUserInfo(t *testing.T) {
	used, total, _ := parseUserInfo("upload=100; download=200; total=1000; expire=1800000000")
	if used != 300 || total != 1000 {
		t.Fatalf("used=%d total=%d", used, total)
	}
}

func TestInfoNodesAreDropped(t *testing.T) {
	raw := `ss://YWVzLTI1Ni1nY206cA@1.1.1.1:8388#%E5%89%A9%E4%BD%99%E6%B5%81%E9%87%8F%EF%BC%9A38.57%20GB
ss://YWVzLTI1Ni1nY206cA@2.2.2.2:8388#%E8%B7%9D%E7%A6%BB%E4%B8%8B%E6%AC%A1%E9%87%8D%E7%BD%AE%E5%89%A9%E4%BD%99%EF%BC%9A12%20%E5%A4%A9
ss://YWVzLTI1Ni1nY206cA@3.3.3.3:8388#%E9%A6%99%E6%B8%AF%2001
`
	body := base64.StdEncoding.EncodeToString([]byte(raw))
	nodes, err := ParseSubscription([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 || nodes[0].Name != "香港 01" {
		t.Fatalf("nodes = %+v", nodes)
	}
}
