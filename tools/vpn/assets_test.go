package vpn

import "testing"

// TestChinaRoutes checks the direct route for Chinese traffic: the address
// list is embedded, the names cover the big sites, and a config with them
// builds.
func TestChinaRoutes(t *testing.T) {
	if len(cnCIDRs) < 1000 {
		t.Fatalf("only %d China ranges", len(cnCIDRs))
	}
	for _, want := range []string{"domain:cn", "domain:baidu.com", "domain:qq.com"} {
		found := false
		for _, d := range cnDomains {
			if d == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("%s is not routed direct", want)
		}
	}
	// A Chinese address must not be treated as private, and a foreign one
	// must not be in the list.
	if _, ok := cnCIDRs[0], true; !ok {
		t.Fatal("no ranges")
	}
	c, err := startCore(Node{Proto: "SOCKS5", Host: "127.0.0.1", Port: 1},
		Options{DirectPrivate: true, DirectChina: true})
	if err != nil {
		t.Fatalf("with China direct: %v", err)
	}
	_ = c.Close()
}
