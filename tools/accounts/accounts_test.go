package accounts

import (
	"database/sql"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+t.TempDir()+"/acc.db")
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

// TestSealAndOpen checks the cipher: what is written is not the password, and
// only the key opens it.
func TestSealAndOpen(t *testing.T) {
	key := deriveKey("hunter2hunter2", "c2FsdA")
	sealed, err := seal(key, "p@ssw0rd")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sealed, "p@ssw0rd") {
		t.Fatal("the secret is on the disk as it was typed")
	}
	plain, err := open(key, sealed)
	if err != nil || plain != "p@ssw0rd" {
		t.Fatalf("open = %q, %v", plain, err)
	}
	// Another password makes another key, which opens nothing.
	if _, err := open(deriveKey("wrong", "c2FsdA"), sealed); err == nil {
		t.Fatal("a wrong key opened the secret")
	}
	// The same password and salt make the same key: that is what proves it.
	if hashKey(deriveKey("hunter2hunter2", "c2FsdA")) != hashKey(key) {
		t.Fatal("the key is not stable")
	}
}

// TestPasswordGate checks the first run sets a password, the wrong one is
// refused, and locking closes the list again.
func TestPasswordGate(t *testing.T) {
	store := newTestStore(t)
	tool := New(store)

	if tool.HasPassword() {
		t.Fatal("a fresh store claims a password")
	}
	if !tool.Locked() {
		t.Fatal("a fresh tool is unlocked")
	}
	if err := tool.SetPassword("ab"); err == nil {
		t.Fatal("a two-character password was taken")
	}
	if err := tool.SetPassword("correct horse"); err != nil {
		t.Fatal(err)
	}
	if tool.Locked() {
		t.Fatal("setting the password left the tool locked")
	}
	tool.Lock()
	if !tool.Locked() {
		t.Fatal("lock did nothing")
	}
	if err := tool.Unlock("wrong horse"); err == nil {
		t.Fatal("a wrong password unlocked the list")
	}
	if err := tool.Unlock("correct horse"); err != nil {
		t.Fatal(err)
	}
	if tool.Locked() {
		t.Fatal("the right password did not unlock")
	}
}

// TestAccountsRoundTrip checks an account survives the seal: what is stored
// is ciphertext, and what comes back is the password.
func TestAccountsRoundTrip(t *testing.T) {
	store := newTestStore(t)
	tool := New(store)
	if err := tool.SetPassword("correct horse"); err != nil {
		t.Fatal(err)
	}
	id, err := store.SaveCategory(Category{Name: "云厂商"})
	if err != nil {
		t.Fatal(err)
	}
	it := Item{CategoryID: id, Title: "阿里云", User: "root@example.com"}
	if err := tool.save(it, "s3cret-value"); err != nil {
		t.Fatal(err)
	}
	stored := store.Items(id)
	if len(stored) != 1 {
		t.Fatalf("items = %v", stored)
	}
	if strings.Contains(stored[0].Secret, "s3cret-value") {
		t.Fatal("the password is stored as typed")
	}
	plain, ok := tool.secret(stored[0])
	if !ok || plain != "s3cret-value" {
		t.Fatalf("secret = %q, ok %v", plain, ok)
	}
	// Locked: the same row no longer opens.
	tool.Lock()
	if _, ok := tool.secret(stored[0]); ok {
		t.Fatal("a locked tool opened a secret")
	}
}

// TestChangePassword re-seals every secret, so the old password stops working
// and the accounts still open.
func TestChangePassword(t *testing.T) {
	store := newTestStore(t)
	tool := New(store)
	if err := tool.SetPassword("old password"); err != nil {
		t.Fatal(err)
	}
	tool.save(Item{Title: "a"}, "secret-a")
	tool.save(Item{Title: "b"}, "secret-b")

	if err := tool.ChangePassword("wrong", "new password"); err == nil {
		t.Fatal("a wrong old password changed it")
	}
	if err := tool.ChangePassword("old password", "new password"); err != nil {
		t.Fatal(err)
	}
	tool.Lock()
	if err := tool.Unlock("old password"); err == nil {
		t.Fatal("the old password still opens the list")
	}
	if err := tool.Unlock("new password"); err != nil {
		t.Fatal(err)
	}
	for _, it := range store.Items(0) {
		if _, ok := tool.secret(it); !ok {
			t.Fatalf("%q did not survive the change", it.Title)
		}
	}
}

// TestRandomPassword checks the generator's shape.
func TestRandomPassword(t *testing.T) {
	a, b := randomPassword(), randomPassword()
	if len(a) != 20 {
		t.Fatalf("length %d", len(a))
	}
	if a == b {
		t.Fatal("two draws were the same")
	}
}

// TestFormFieldsAreTheTools checks the form writes into the tool's own fields:
// a copy per frame is how a Chinese input method loses what it composes.
func TestFormFieldsAreTheTools(t *testing.T) {
	store := newTestStore(t)
	tool := New(store)
	if err := tool.SetPassword("correct horse"); err != nil {
		t.Fatal(err)
	}
	tool.StartNewForScript()
	tool.SetTitleForScript("阿里云")

	// A build reads the value the field holds; the value must be the tool's,
	// so the next build still sees it.
	if tool.edit.Title != "阿里云" {
		t.Fatalf("title = %q", tool.edit.Title)
	}
	if err := tool.save(tool.edit, "pw"); err != nil {
		t.Fatal(err)
	}
	items := store.Items(0)
	if len(items) != 1 || items[0].Title != "阿里云" {
		t.Fatalf("items = %+v", items)
	}
}
