package vpn

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// TestMigrateOnEmptyDatabase makes sure a database with no tables at all
// ends up with all three: the cleanup of earlier versions used to run before
// the tables existed.
func TestMigrateOnEmptyDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vpn.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	store, err := NewStore(db)
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := store.SaveSub(Subscription{Name: "a", URL: "https://x"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveNode(Node{Name: "n", Proto: "SS", Host: "h", Port: 1}); err != nil {
		t.Fatal(err)
	}
	if len(store.Nodes()) != 1 || len(store.Subs()) != 1 {
		t.Fatalf("nodes=%d subs=%d", len(store.Nodes()), len(store.Subs()))
	}
	if err := store.SetSetting("k", "v"); err != nil {
		t.Fatal(err)
	}
	if got := store.Setting("k", ""); got != "v" {
		t.Fatalf("setting = %q", got)
	}
}
