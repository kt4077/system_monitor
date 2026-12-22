package main

import (
	"encoding/json"
	"net"
	"sync"
	"testing"
	"time"
)

type mockTunnel struct{ stops int }

func (*mockTunnel) on(int, string) error { return nil }
func (*mockTunnel) status() reply        { return reply{OK: true, State: "on"} }
func (m *mockTunnel) off() error         { m.stops++; return nil }

func TestClientExitReleasesTunnel(t *testing.T) {
	client, server := net.Pipe()
	defer server.Close()
	defer client.Close()
	var lease sync.Mutex
	m := new(mockTunnel)
	done := make(chan struct{})
	go func() { serveLease(server, m, &lease); close(done) }()
	if err := json.NewEncoder(client).Encode(request{Cmd: "lease", On: true}); err != nil {
		t.Fatal(err)
	}
	var result reply
	if err := json.NewDecoder(client).Decode(&result); err != nil || !result.OK {
		t.Fatalf("%v %+v", err, result)
	}
	client.Close()
	select {
	case <-done:
	case <-time.After(time.Minute):
		t.Fatal("helper did not release tunnel")
	}
	if m.stops != 1 || !lease.TryLock() {
		t.Fatal("tunnel still held")
	}
	lease.Unlock()
}
