package accounts

import (
	"errors"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// Theme is the app's palette.
type Theme struct {
	Dark   bool
	Bg     ui.Color
	Card   ui.Color
	Hover  ui.Color
	Border ui.Color
	Text   ui.Color
	Muted  ui.Color
	Accent ui.Color
	Green  ui.Color
	Amber  ui.Color
	Red    ui.Color
}

// Env is what the app gives the tool.
type Env struct {
	Lang   string
	Theme  Theme
	Copy   func(text string) error
	Notify func()
}

// Tool keeps accounts behind a password: the list opens once it is given,
// and the secrets are sealed with the key it derives.
type Tool struct {
	mu    sync.Mutex
	store *Store
	key   []byte // nil while locked
	env   Env

	unlockedOnce bool

	// the lock screen
	pw, pw2, lockErr string
	// showPass keeps the eye pressed: the password fields show what they hold
	showPass bool

	// the list
	cat      int64 // 0 is all
	query    string
	sel      int64 // the account open for editing, 0 for none
	edit     Item
	plain    string
	creating bool
	notice   string
	failed   bool

	// the group being renamed, if any
	renaming   int64
	renameText string
	adding     bool
	addText    string
}

// New is a tool on a store, locked.
func New(store *Store) *Tool { return &Tool{store: store} }

// HasPassword says whether a password was set: the first entry sets one.
func (t *Tool) HasPassword() bool {
	return t.store != nil && t.store.Meta("pwhash") != ""
}

// Locked says whether the accounts are out of reach.
func (t *Tool) Locked() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.key == nil
}

// SetPassword sets the password the first time, and unlocks.
func (t *Tool) SetPassword(pw string) error {
	if t.HasPassword() {
		return errors.New(T("Err Already Set"))
	}
	if len([]rune(pw)) < 4 {
		return errors.New(T("Err Short Pass"))
	}
	salt, err := newSalt()
	if err != nil {
		return err
	}
	key := deriveKey(pw, salt)
	if err := t.store.SetMeta("salt", salt); err != nil {
		return err
	}
	if err := t.store.SetMeta("pwhash", hashKey(key)); err != nil {
		return err
	}
	t.mu.Lock()
	t.key = key
	t.pw, t.pw2, t.lockErr = "", "", ""
	t.mu.Unlock()
	t.wake()
	return nil
}

// Unlock opens the accounts with the password.
func (t *Tool) Unlock(pw string) error {
	salt := t.store.Meta("salt")
	want := t.store.Meta("pwhash")
	if salt == "" || want == "" {
		return errors.New(T("Err No Password"))
	}
	key := deriveKey(pw, salt)
	if !sameHash(hashKey(key), want) {
		return errors.New(T("Err Wrong Pass"))
	}
	t.mu.Lock()
	t.key = key
	t.pw, t.lockErr = "", ""
	t.unlockedOnce = true
	t.mu.Unlock()
	t.wake()
	return nil
}

// ChangePassword re-seals every secret under a new password.
func (t *Tool) ChangePassword(old, next string) error {
	if len([]rune(next)) < 4 {
		return errors.New(T("Err Short Pass"))
	}
	t.mu.Lock()
	key := t.key
	t.mu.Unlock()
	if key == nil {
		return errors.New(T("Err Locked"))
	}
	salt := t.store.Meta("salt")
	if !sameHash(hashKey(deriveKey(old, salt)), t.store.Meta("pwhash")) {
		return errors.New(T("Err Wrong Pass"))
	}
	// Every secret is opened with the old key and sealed with the new.
	newSaltValue, err := newSalt()
	if err != nil {
		return err
	}
	next2 := deriveKey(next, newSaltValue)
	for _, it := range t.store.Items(0) {
		plain, err := open(key, it.Secret)
		if err != nil {
			continue
		}
		sealed, err := seal(next2, plain)
		if err != nil {
			return err
		}
		it.Secret = sealed
		if _, err := t.store.SaveItem(it); err != nil {
			return err
		}
	}
	if err := t.store.SetMeta("salt", newSaltValue); err != nil {
		return err
	}
	if err := t.store.SetMeta("pwhash", hashKey(next2)); err != nil {
		return err
	}
	t.mu.Lock()
	t.key = next2
	t.mu.Unlock()
	t.wake()
	return nil
}

// Lock closes the accounts again.
func (t *Tool) Lock() {
	t.mu.Lock()
	t.key = nil
	t.sel, t.edit, t.creating, t.notice = 0, Item{}, false, ""
	t.mu.Unlock()
	t.wake()
}

func (t *Tool) wake() {
	if t.env.Notify != nil {
		t.env.Notify()
	}
}

// secret decrypts one account's password with the key in hand.
func (t *Tool) secret(it Item) (string, bool) {
	t.mu.Lock()
	key := t.key
	t.mu.Unlock()
	if key == nil || it.Secret == "" {
		return "", false
	}
	plain, err := open(key, it.Secret)
	if err != nil {
		return "", false
	}
	return plain, true
}

// save seals the form's password and writes the account.
func (t *Tool) save(it Item, plain string) error {
	t.mu.Lock()
	key := t.key
	t.mu.Unlock()
	if key == nil {
		return errors.New(T("Err Locked"))
	}
	if strings.TrimSpace(it.Title) == "" {
		return errors.New(T("Err No Title"))
	}
	if plain != "" {
		sealed, err := seal(key, plain)
		if err != nil {
			return err
		}
		it.Secret = sealed
	}
	if _, err := t.store.SaveItem(it); err != nil {
		return err
	}
	// Back to the list: a saved account is done, not still being written.
	t.mu.Lock()
	t.sel, t.creating, t.plain = 0, false, ""
	t.mu.Unlock()
	t.wake()
	return nil
}

func (t *Tool) setNotice(msg string, failed bool) {
	t.mu.Lock()
	t.notice, t.failed = msg, failed
	t.mu.Unlock()
	t.wake()
}

func (t *Tool) noticeText() (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.notice, t.failed
}

// groups and items are the store's, with the tool's view on them.
func (t *Tool) groups() []Category { return t.store.Categories() }

func (t *Tool) items() []Item {
	t.mu.Lock()
	cat, q := t.cat, t.query
	t.mu.Unlock()
	all := t.store.Items(cat)
	if q == "" {
		return all
	}
	q = strings.ToLower(q)
	out := all[:0]
	for _, it := range all {
		if strings.Contains(strings.ToLower(it.Title), q) ||
			strings.Contains(strings.ToLower(it.User), q) ||
			strings.Contains(strings.ToLower(it.Note), q) ||
			strings.Contains(strings.ToLower(it.URL), q) {
			out = append(out, it)
		}
	}
	return out
}

// Add writes an account under a group, sealing its password: the path the
// page takes, for tests and scripts.
func (t *Tool) Add(group, title, user, plain, url, note string) error {
	var catID int64
	if group != "" {
		for _, c := range t.store.Categories() {
			if c.Name == group {
				catID = c.ID
				break
			}
		}
		if catID == 0 {
			id, err := t.store.SaveCategory(Category{Name: group})
			if err != nil {
				return err
			}
			catID = id
		}
	}
	return t.save(Item{CategoryID: catID, Title: title, User: user, URL: url, Note: note}, plain)
}

// StartNewForScript opens an empty form, as the button does: for tests.
func (t *Tool) StartNewForScript() {
	t.mu.Lock()
	t.creating, t.sel = true, 0
	t.edit = Item{CategoryID: t.cat}
	t.plain = ""
	t.mu.Unlock()
	t.wake()
}

// SetTitleForScript writes a title into that form, as typing does.
func (t *Tool) SetTitleForScript(s string) {
	t.mu.Lock()
	t.edit.Title = s
	t.mu.Unlock()
	t.wake()
}

// ShowPassForScript presses the eye, as a click does: for tests.
func (t *Tool) ShowPassForScript(on bool) {
	t.mu.Lock()
	t.showPass = on
	t.mu.Unlock()
	t.wake()
}
