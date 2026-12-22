package main

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// waitFor polls cond for a second, as the sockets work in goroutines.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func hasEntry(tool *netTool, kind int, text string) bool {
	for _, e := range tool.snapshot() {
		if e.kind == kind && strings.Contains(e.text, text) {
			return true
		}
	}
	return false
}

func splitAddr(t *testing.T, addr net.Addr) (string, string) {
	t.Helper()
	host, port, err := net.SplitHostPort(addr.String())
	if err != nil {
		t.Fatal(err)
	}
	return host, port
}

func TestNetToolTCP(t *testing.T) {
	tool := newNetTool()
	tool.server.port = "0"
	tool.startServer()
	defer tool.stopServer()
	if tool.server.ln == nil {
		t.Fatalf("server did not listen: %s", tool.server.err)
	}
	host, port := splitAddr(t, tool.server.ln.Addr())
	if host == "::" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	tool.client.host, tool.client.port = host, port
	tool.connectClient()
	waitFor(t, "client connected", func() bool { return tool.client.on })
	waitFor(t, "server saw the client", func() bool { return tool.server.peers == 1 })

	tool.client.msg = "ping"
	tool.sendClient()
	waitFor(t, "server got ping", func() bool { return hasEntry(&tool, netRecv, "ping") })

	tool.server.msg = "pong"
	tool.sendServer()
	waitFor(t, "client got pong", func() bool { return hasEntry(&tool, netRecv, "pong") })

	tool.disconnectClient()
	waitFor(t, "client closed", func() bool { return !tool.client.on })
}

func TestNetToolUDP(t *testing.T) {
	tool := newNetTool()
	tool.server.proto = 1
	tool.server.port = "0"
	tool.startServer()
	defer tool.stopServer()
	if tool.server.pc == nil {
		t.Fatalf("server did not listen: %s", tool.server.err)
	}
	host, port := splitAddr(t, tool.server.pc.LocalAddr())
	if host == "::" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	tool.client.proto = 1
	tool.client.host, tool.client.port = host, port
	tool.connectClient()
	waitFor(t, "client dialed", func() bool { return tool.client.on })

	tool.client.msg = "hello udp"
	tool.sendClient()
	waitFor(t, "server got the datagram", func() bool { return hasEntry(&tool, netRecv, "hello udp") })
	waitFor(t, "server knows the peer", func() bool { return tool.server.peers == 1 })

	tool.server.msg = "pong udp"
	tool.sendServer()
	waitFor(t, "client got the reply", func() bool { return hasEntry(&tool, netRecv, "pong udp") })
}

func TestNetToolLogCap(t *testing.T) {
	tool := newNetTool()
	for i := 0; i < netLogCap+50; i++ {
		tool.log(netInfo, "test", "line")
	}
	if got := len(tool.snapshot()); got != netLogCap {
		t.Fatalf("log holds %d entries, want %d", got, netLogCap)
	}
}

func TestNetToolHTTP(t *testing.T) {
	tool := newNetTool()
	tool.server.proto = protoHTTP
	tool.server.port = "0"
	tool.server.msg = "hello http"
	tool.startServer()
	defer tool.stopServer()
	if tool.server.ln == nil {
		t.Fatalf("server did not listen: %s", tool.server.err)
	}
	host, port := splitAddr(t, tool.server.ln.Addr())
	if host == "::" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	// the server answers with the text the panel holds
	tool.server.setResponse("hello http")
	tool.client.proto = protoHTTP
	tool.client.host, tool.client.port, tool.client.path = host, port, "/ping"
	tool.sendHTTP()
	waitFor(t, "server logged the request", func() bool { return hasEntry(&tool, netRecv, "GET /ping") })
	waitFor(t, "client logged the answer", func() bool { return hasEntry(&tool, netRecv, "200 OK") && hasEntry(&tool, netRecv, "hello http") })

	// a POST carries its body
	tool.client.method = 1
	tool.client.msg = "payload=42"
	tool.sendHTTP()
	waitFor(t, "server logged the POST", func() bool { return hasEntry(&tool, netRecv, "POST /ping  payload=42") })
}

func TestNetToolWebSocket(t *testing.T) {
	tool := newNetTool()
	tool.server.proto = protoWS
	tool.server.port = "0"
	tool.startServer()
	defer tool.stopServer()
	if tool.server.ln == nil {
		t.Fatalf("server did not listen: %s", tool.server.err)
	}
	host, port := splitAddr(t, tool.server.ln.Addr())
	if host == "::" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	tool.client.proto = protoWS
	tool.client.host, tool.client.port, tool.client.path = host, port, "/ws"
	tool.connectClient()
	waitFor(t, "client upgraded", func() bool { return tool.client.on })
	waitFor(t, "server saw the socket", func() bool { return tool.server.peers == 1 })

	tool.client.msg = "ping ws"
	tool.sendClient()
	waitFor(t, "server read the frame", func() bool { return hasEntry(&tool, netRecv, "ping ws") })

	tool.server.msg = "pong ws"
	tool.sendServer()
	waitFor(t, "client read the frame", func() bool { return hasEntry(&tool, netRecv, "pong ws") })

	tool.disconnectClient()
	waitFor(t, "client closed", func() bool { return !tool.client.on })
}

func TestWSFrameRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	for _, masked := range []bool{true, false} {
		buf.Reset()
		if err := wsWrite(&buf, wsText, []byte("hello 世界"), masked); err != nil {
			t.Fatal(err)
		}
		op, payload, err := wsRead(bufio.NewReader(&buf), io.Discard, !masked)
		if err != nil {
			t.Fatal(err)
		}
		if op != wsText || string(payload) != "hello 世界" {
			t.Fatalf("masked=%v: got op %d payload %q", masked, op, payload)
		}
	}
}
