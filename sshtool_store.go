package main

import (
	"crypto/rand"
	"database/sql"
	"fmt"
	"sort"

	"github.com/zalando/go-keyring"
)

// sshGroup is a folder of connections in the list.
type sshGroup struct {
	ID   int64
	Name string
	Sort int
}

// sshHost is one saved connection.
type sshHost struct {
	ID         int64
	GroupID    int64 // 0 for the connections outside any group
	Name       string
	Addr       string
	Port       int
	User       string
	Auth       int // 0 password, 1 private key, 2 SSH agent
	Password   string
	Credential string
	KeyPath    string
	Sort       int
}

func initSSH(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS groups (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			sort INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS hosts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			group_id INTEGER NOT NULL DEFAULT 0,
			name TEXT NOT NULL,
			addr TEXT NOT NULL,
			port INTEGER NOT NULL DEFAULT 22,
			user TEXT NOT NULL DEFAULT '',
			auth INTEGER NOT NULL DEFAULT 0,
			password TEXT NOT NULL DEFAULT '',
			key_path TEXT NOT NULL DEFAULT '',
			sort INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS history (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			host_id INTEGER NOT NULL,
			cmd TEXT NOT NULL,
			at INTEGER NOT NULL
		)`,
	}
	for _, q := range stmts {
		if _, err := db.Exec(q); err != nil {
			return err
		}
	}
	if _, err := db.Exec("CREATE TABLE IF NOT EXISTS ssh_credentials (host_id INTEGER PRIMARY KEY, ref TEXT NOT NULL)"); err != nil {
		return err
	}
	return nil
}

func (s *appStore) groups() []sshGroup {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT id, name, sort FROM groups ORDER BY sort, id`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []sshGroup
	for rows.Next() {
		var g sshGroup
		if err := rows.Scan(&g.ID, &g.Name, &g.Sort); err == nil {
			out = append(out, g)
		}
	}
	return out
}

func (s *appStore) hosts() []sshHost {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT id, group_id, name, addr, port, user, auth, password, key_path, sort, COALESCE((SELECT ref FROM ssh_credentials WHERE host_id=hosts.id),'')
		FROM hosts ORDER BY sort, id`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []sshHost
	for rows.Next() {
		var h sshHost
		if err := rows.Scan(&h.ID, &h.GroupID, &h.Name, &h.Addr, &h.Port, &h.User,
			&h.Auth, &h.Password, &h.KeyPath, &h.Sort, &h.Credential); err == nil {
			out = append(out, h)
		}
	}
	return out
}

func (s *appStore) addGroup(name string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var next int
	_ = s.db.QueryRow(`SELECT COALESCE(MAX(sort), 0) + 1 FROM groups`).Scan(&next)
	res, err := s.db.Exec(`INSERT INTO groups (name, sort) VALUES (?, ?)`, name, next)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *appStore) renameGroup(id int64, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE groups SET name = ? WHERE id = ?`, name, id)
	return err
}

// deleteGroup removes a group, its connections going back to no group.
func (s *appStore) deleteGroup(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.db.Exec(`UPDATE hosts SET group_id = 0 WHERE group_id = ?`, id); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM groups WHERE id = ?`, id)
	return err
}

const sshService = "Clm0123 SSH"

func (h sshHost) account() string {
	return fmt.Sprintf("%q:%d:%q:%d:%s", h.Addr, h.Port, h.User, h.Auth, h.Credential)
}
func (h sshHost) secret() (string, error) {
	if h.Password != "" || h.Credential == "" {
		return h.Password, nil
	}
	return keyring.Get(sshService, h.account())
}

func (s *appStore) previous(id int64) sshHost {
	var h sshHost
	_ = s.db.QueryRow("SELECT addr,port,user,auth,ref FROM hosts JOIN ssh_credentials ON host_id=id WHERE id=?", id).Scan(&h.Addr, &h.Port, &h.User, &h.Auth, &h.Credential)
	return h
}

func (s *appStore) saveHost(h sshHost) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.previous(h.ID)
	h.Credential = old.Credential
	if h.account() != old.account() {
		h.Credential = ""
	}
	if h.Password != "" {
		h.Credential = rand.Text()
		if err := keyring.Set(sshService, h.account(), h.Password); err != nil {
			return 0, err
		}
	}
	saved := false
	defer func() {
		if !saved && h.Password != "" {
			_ = keyring.Delete(sshService, h.account())
		}
	}()
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if h.ID == 0 {
		res, err := tx.Exec("INSERT INTO hosts(group_id,name,addr,port,user,auth,key_path,sort) VALUES(?,?,?,?,?,?,?,(SELECT COALESCE(MAX(sort),0)+1 FROM hosts))", h.GroupID, h.Name, h.Addr, h.Port, h.User, h.Auth, h.KeyPath)
		if err != nil {
			return 0, err
		}
		h.ID, err = res.LastInsertId()
		if err != nil {
			return 0, err
		}
	} else {
		if _, err = tx.Exec("UPDATE hosts SET group_id=?, name=?, addr=?, port=?, user=?, auth=?, password='', key_path=? WHERE id=?", h.GroupID, h.Name, h.Addr, h.Port, h.User, h.Auth, h.KeyPath, h.ID); err != nil {
			return 0, err
		}
	}
	if _, err = tx.Exec("INSERT OR REPLACE INTO ssh_credentials(host_id,ref) VALUES(?,?)", h.ID, h.Credential); err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	saved = true
	if old.Credential != "" && old.Credential != h.Credential {
		_ = keyring.Delete(sshService, old.account())
	}
	return h.ID, nil
}

func (s *appStore) deleteHost(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.previous(id)
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{"DELETE FROM history WHERE host_id=?", "DELETE FROM ssh_credentials WHERE host_id=?", "DELETE FROM hosts WHERE id=?"} {
		if _, err := tx.Exec(q, id); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err == nil && old.Credential != "" {
		_ = keyring.Delete(sshService, old.account())
	}
	return err
}

// moveHost puts a connection in another group, or outside all of them.
func (s *appStore) moveHost(id, group int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE hosts SET group_id = ? WHERE id = ?`, group, id)
	return err
}

func (s *appStore) addHistory(hostID int64, cmd string, at int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = s.db.Exec(`INSERT INTO history (host_id, cmd, at) VALUES (?, ?, ?)`, hostID, cmd, at)
}

// history lists the last commands sent to a host, newest first.
func (s *appStore) history(hostID int64, limit int) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT cmd FROM history WHERE host_id = ? ORDER BY id DESC LIMIT ?`, hostID, limit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err == nil {
			out = append(out, c)
		}
	}
	return out
}

// Migrate a legacy password only after it was accepted. Do not rewrite a
// connection edited or deleted while the handshake was in progress.
func (s *appStore) migratePassword(h sshHost) error {
	if h.ID == 0 || h.Password == "" || h.Auth != 0 {
		return nil
	}
	h.Credential = rand.Text()
	if err := keyring.Set(sshService, h.account(), h.Password); err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = keyring.Delete(sshService, h.account())
		}
	}()
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec("UPDATE hosts SET password='' WHERE id=? AND user=? AND addr=? AND port=? AND auth=0 AND password=?", h.ID, h.User, h.Addr, h.Port, h.Password)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return err
	}
	if _, err := tx.Exec("INSERT OR REPLACE INTO ssh_credentials(host_id,ref) VALUES(?,?)", h.ID, h.Credential); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	committed = true
	return nil
}

// groupTree is the list as it shows: each group with its connections, and
// the ones outside a group last.
type groupTree struct {
	groups []sshGroup
	hosts  map[int64][]sshHost
	loose  []sshHost
}

func (s *appStore) tree() groupTree {
	t := groupTree{groups: s.groups(), hosts: map[int64][]sshHost{}}
	for _, h := range s.hosts() {
		if h.GroupID == 0 {
			t.loose = append(t.loose, h)
			continue
		}
		t.hosts[h.GroupID] = append(t.hosts[h.GroupID], h)
	}
	sort.SliceStable(t.loose, func(i, j int) bool { return t.loose[i].Sort < t.loose[j].Sort })
	return t
}

// hostByID finds a connection, for the panels that hold one.
func (t groupTree) hostByID(id int64) (sshHost, bool) {
	for _, h := range t.loose {
		if h.ID == id {
			return h, true
		}
	}
	for _, g := range t.groups {
		for _, h := range t.hosts[g.ID] {
			if h.ID == id {
				return h, true
			}
		}
	}
	return sshHost{}, false
}

func (h sshHost) String() string {
	return fmt.Sprintf("%s@%s:%d", h.User, h.Addr, h.Port)
}

// display is the connection's name, or its address when it has none.
func (h sshHost) display() string {
	if h.Name != "" {
		return h.Name
	}
	return h.Addr
}
