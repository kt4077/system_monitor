package vpn

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestProxyRestoresOnlyOwnedSettings(t *testing.T) {
	values := map[string]string{"http": "old", "socks": "another"}
	writes := 0
	fail := true
	lease := proxyLease{filepath.Join(t.TempDir(), "proxy.json"), func(key string) (string, error) { return values[key], nil }, func(key, value string) error {
		writes++
		if key == "socks" && fail {
			return errors.New("denied")
		}
		values[key] = value
		return nil
	}}
	tool := &Tool{proxy: lease}
	tool.Close()
	if writes != 0 {
		t.Fatal("idle exit changed proxy")
	}
	changes := []proxyChange{{Key: "http", Applied: "local"}, {Key: "socks", Applied: "local"}}
	if lease.apply(changes) == nil || values["http"] != "old" {
		t.Fatal("partial change not rolled back")
	}
	fail = false
	if err := lease.apply(changes); err != nil {
		t.Fatal(err)
	}
	values["socks"] = "external"
	if err := lease.restore(); err != nil {
		t.Fatal(err)
	}
	if values["http"] != "old" || values["socks"] != "external" {
		t.Fatal(values)
	}
}
func drain(t *testing.T, v *Tool) {
	t.Helper()
	v.mu.Lock()
	tail := v.tail
	v.mu.Unlock()
	select {
	case <-tail:
	case <-time.After(time.Minute):
		t.Fatal("operation never finished")
	}
}
func TestCancelDuringStartup(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	v := &Tool{picked: 1, nodes: []Node{{ID: 1}}, start: func(Node, Options) (*Core, error) { close(started); <-release; return &Core{}, nil }}
	v.Connect()
	select {
	case <-started:
	case <-time.After(time.Minute):
		t.Fatal("startup never ran")
	}
	v.Disconnect()
	close(release)
	drain(t, v)
	if v.connected || v.connecting || v.core != nil {
		t.Fatal("cancelled connection reappeared")
	}
	v.Close()
}
func TestTunUsesRunningNodeAndStopsOnExit(t *testing.T) {
	var calls []bool
	v := &Tool{picked: 1, nodes: []Node{{ID: 1, Host: "active"}, {ID: 2, Host: "next"}}, store: newTestStore(t),
		start: func(Node, Options) (*Core, error) { return &Core{SOCKSPort: 1001}, nil },
		tunnel: func(on bool, port int, host string) error {
			if on && (port != 1001 || host != "active") {
				t.Errorf("wrong target %d %s", port, host)
			}
			calls = append(calls, on)
			return nil
		}}
	v.Connect()
	drain(t, v)
	v.Pick(2)
	v.SetTun(true)
	drain(t, v)
	v.Close()
	v.Close()
	if len(calls) != 2 || !calls[0] || calls[1] || v.tun {
		t.Fatalf("tunnel changes %v", calls)
	}
}
