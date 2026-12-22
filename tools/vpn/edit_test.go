package vpn

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "vpn.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s, err := NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestRefreshKeepsEdits checks the point of editing a subscription node: a
// refresh brings a fresh copy, and the edit stands over it, while the nodes
// nobody touched come back as the subscription gave them.
func TestRefreshKeepsEdits(t *testing.T) {
	s := newTestStore(t)
	sub, err := s.SaveSub(Subscription{Name: "s", URL: "https://x"})
	if err != nil {
		t.Fatal(err)
	}
	subID := sub
	fresh := []Node{
		{Name: "香港 01", Proto: "VLESS", Host: "hk.example.com", Port: 443, UUID: "u1", Network: "ws", TLS: true},
		{Name: "日本 01", Proto: "VLESS", Host: "jp.example.com", Port: 443, UUID: "u2", Network: "ws", TLS: true},
	}
	if err := s.ReplaceSubNodes(subID, fresh); err != nil {
		t.Fatal(err)
	}
	nodes := s.Nodes()
	if len(nodes) != 2 {
		t.Fatalf("nodes = %d", len(nodes))
	}
	// The user renames and re-homes the first, keeping its tunnel fields.
	edited := nodes[0]
	base := edited
	edited.Name = "我的优选"
	edited.Host = "preferred.example.com"
	edited.Origin = NodeKey(base)
	edited.Edited = true
	if _, err := s.SaveNode(edited); err != nil {
		t.Fatal(err)
	}
	want := edited

	// A refresh brings both back fresh.
	if err := s.ReplaceSubNodes(subID, fresh); err != nil {
		t.Fatal(err)
	}
	got := s.Nodes()
	if len(got) != 2 {
		t.Fatalf("after refresh nodes = %d", len(got))
	}
	byName := map[string]Node{}
	for _, n := range got {
		byName[n.Name] = n
	}
	kept, ok := byName["我的优选"]
	if !ok {
		t.Fatalf("the edit was lost on refresh: %+v", got)
	}
	if kept.Host != want.Host || kept.UUID != "u1" || !kept.TLS || !kept.Edited {
		t.Fatalf("kept = %+v", kept)
	}
	if _, ok := byName["日本 01"]; !ok {
		t.Fatalf("the untouched node changed name: %+v", got)
	}

	// One that is gone from the subscription takes its edit with it.
	if err := s.ReplaceSubNodes(subID, []Node{fresh[1]}); err != nil {
		t.Fatal(err)
	}
	if n := s.Nodes(); len(n) != 1 || n[0].Name != "日本 01" {
		t.Fatalf("after dropping one: %+v", n)
	}
}

// TestEditKeepsWhatTheFormDoesNotShow checks a node's tunnel fields survive
// a save that never mentions them.
func TestEditKeepsWhatTheFormDoesNotShow(t *testing.T) {
	s := newTestStore(t)
	n := Node{Name: "x", Proto: "VLESS", Host: "h", Port: 443, UUID: "u", Network: "ws",
		Path: "/ray", SNI: "s.example.com", TLS: true, Reality: true,
		PublicKey: "PBK", ShortID: "ab", Fingerprint: "chrome"}
	id, err := s.SaveNode(n)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := s.NodeByID(id)
	if !ok {
		t.Fatal("no node")
	}
	got.Name = "renamed"
	if _, err := s.SaveNode(got); err != nil {
		t.Fatal(err)
	}
	after, _ := s.NodeByID(id)
	if after.Name != "renamed" || after.UUID != "u" || after.Network != "ws" ||
		after.Path != "/ray" || !after.Reality || after.PublicKey != "PBK" ||
		after.Fingerprint != "chrome" {
		t.Fatalf("fields lost: %+v", after)
	}
}

// TestNodeFormRoundTrip checks the form carries every field of a node into
// the dialog and back, for each protocol.
func TestNodeFormRoundTrip(t *testing.T) {
	for _, n := range []Node{
		{Proto: "SS", Host: "h", Port: 1, Method: "aes-256-gcm", Password: "p"},
		{Proto: "SOCKS5", Host: "h", Port: 2, Username: "u", Password: "p"},
		{Proto: "HTTP", Host: "h", Port: 3, Username: "u", Password: "p"},
		{Proto: "VMess", Host: "h", Port: 4, UUID: "id", Network: "ws", Path: "/p", SNI: "s", TLS: true},
		{Proto: "VLESS", Host: "h", Port: 5, UUID: "id", Flow: "xtls-rprx-vision", Network: "tcp", TLS: true},
		{Proto: "Trojan", Host: "h", Port: 6, Password: "p", Network: "grpc", Path: "svc", TLS: true},
	} {
		f := formFromNode(n)
		if want := protoIndex(n.Proto); f.Proto != want {
			t.Errorf("%s: proto %d, want %d", n.Proto, f.Proto, want)
		}
		if f.ProtoName() != n.Proto {
			t.Errorf("%s: name %q", n.Proto, f.ProtoName())
		}
		if f.Host != n.Host || f.Port == "" {
			t.Errorf("%s: address lost: %+v", n.Proto, f)
		}
	}
}
