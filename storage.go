package main

import (
	"database/sql"
	"log"
	"os"
	"path/filepath"
	"sync"

	_ "modernc.org/sqlite"

	"system_monitor/tools/accounts"
	"system_monitor/tools/vpn"
)

// appStore is shared by the tools, independent of the active SSH tab.
type appStore struct {
	mu sync.Mutex
	db *sql.DB
}

// sshDBPath is where the tool keeps its database.
func sshDBPath() string {
	return filepath.Join(filepath.Dir(settingsPath()), "ssh.db")
}

// openSSHStoreAt opens a database at path, creating the schema the first
// time.
func openSSHStoreAt(path string) (*appStore, error) {
	st, err := openDatabase(path)
	if err != nil {
		return nil, err
	}
	if err = initSSH(st.db); err == nil {
		err = st.initLoadTest()
	}
	if err != nil {
		st.close()
		return nil, err
	}
	return st, nil
}
func openDatabase(path string) (*appStore, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	// A busy timeout keeps a second process from failing at once.
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=secure_delete(ON)")
	if err != nil {
		return nil, err
	}
	if err = db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := os.Chmod(path, 0600); err != nil {
		db.Close()
		return nil, err
	}
	return &appStore{db: db}, nil
}
func (s *appStore) close() {
	if s != nil && s.db != nil {
		_ = s.db.Close()
	}
}

func (a *app) openTools() {
	a.ssh = newSSHTool()
	a.lt = newLTTool()
	a.vpn = nil
	a.acc = nil
	win := a.win
	wake := func() {
		if win != nil {
			win.Invalidate()
		}
	}
	a.ssh.setNotify(wake)
	a.lt.setNotify(wake)
	st, err := openDatabase(sshDBPath())
	a.store = st
	if err != nil {
		a.ssh.setStatus(T("SSH DB Failed")+err.Error(), true)
		return
	}
	if err = initSSH(st.db); err != nil {
		a.ssh.setStatus(T("SSH DB Failed")+err.Error(), true)
	} else {
		a.ssh.store = st
		a.ssh.reload()
	}
	if err = st.initLoadTest(); err != nil {
		log.Printf("load test: %v", err)
	}
	if acc, err := accounts.NewStore(st.db); err == nil {
		a.acc = accounts.New(acc)
	} else {
		log.Printf("accounts: %v", err)
	}
	if a.vpn, err = vpn.New(st.db, dataDir(), wake); err != nil {
		log.Printf("vpn: %v", err)
	}
}
