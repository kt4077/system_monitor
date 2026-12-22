package main

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
)

// backupName is what a backup is called: the date, and what is inside.
func backupName() string {
	return fmt.Sprintf("Clm0123-%s.zip", time.Now().Format("20060102-1504"))
}

// exportData writes everything the app keeps into one file: the database it
// houses every tool in, and the settings beside it. A copy from VACUUM is a
// whole file, with the current write-ahead log already in it, which a plain
// copy of a live database is not.
func (a *app) exportData() {
	if a.store == nil {
		a.setBackupNote(a.T("Backup Failed")+": no database", true)
		return
	}
	target, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      a.win,
		Title:       a.T("Export Data"),
		ButtonLabel: a.T("Save"),
		DefaultPath: filepath.Join(homeDir(), backupName()),
		Filters:     []mygo.FileFilter{{Name: "ZIP", Extensions: []string{"zip"}}},
	})
	if err != nil || target == "" {
		return
	}
	store := a.store
	go func() {
		if err := store.writeBackup(target); err != nil {
			a.setBackupNote(a.T("Backup Failed")+": "+err.Error(), true)
			return
		}
		a.setBackupNote(fmt.Sprintf(a.T("Backup Wrote"), filepath.Base(target)), false)
	}()
}

// writeBackup snapshots the database and zips it with the settings.
func (store *appStore) writeBackup(target string) error {
	dir, err := os.MkdirTemp("", "clm-backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	snapshot := filepath.Join(dir, "ssh.db")
	// VACUUM INTO writes a clean copy, and does not touch the live file.
	if _, err := store.db.Exec(`VACUUM INTO ?`, snapshot); err != nil {
		return err
	}
	copyDB, err := sql.Open("sqlite", snapshot)
	if err != nil {
		return err
	}
	_, err = copyDB.Exec("PRAGMA secure_delete=ON; UPDATE hosts SET password=''; DELETE FROM history; DELETE FROM ssh_credentials; VACUUM")
	closeErr := copyDB.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	files := map[string]string{"ssh.db": snapshot}
	if b, err := os.ReadFile(settingsPath()); err == nil {
		settingsCopy := filepath.Join(dir, "settings.json")
		if err := os.WriteFile(settingsCopy, b, 0o600); err != nil {
			return err
		}
		files["settings.json"] = settingsCopy
	}
	manifest := fmt.Sprintf(`{"app":"Clm0123","version":1,"at":%q}`,
		time.Now().Format(time.RFC3339))
	files["manifest.json"] = ""
	_ = manifest

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, path := range files {
		if path == "" {
			w, err := zw.Create(name)
			if err != nil {
				return err
			}
			_, _ = w.Write([]byte(manifest))
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return os.WriteFile(target, buf.Bytes(), 0o600)
}

// importData reads a backup over the running data: it asks first, since what
// is replaced is everything.
func (a *app) importData() {
	if a.win == nil {
		return
	}
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:        a.win,
		Type:          mygo.MessageWarning,
		Title:         a.T("Import Data"),
		Message:       a.T("Import Warn"),
		Detail:        a.T("Import Detail"),
		Buttons:       []string{a.T("Replace All"), a.T("Cancel")},
		DefaultButton: 1,
		CancelButton:  1,
	})
	if err != nil || res.Button != 0 {
		return
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:  a.win,
		Title:   a.T("Import Data"),
		Filters: []mygo.FileFilter{{Name: "ZIP", Extensions: []string{"zip"}}},
	})
	if err != nil || len(paths) == 0 {
		return
	}
	go func() {
		if err := a.readBackup(paths[0]); err != nil {
			a.setBackupNote(a.T("Import Failed")+": "+err.Error(), true)
			return
		}
		a.setBackupNote(a.T("Import Done"), false)
	}()
}

// readBackup checks a backup before it replaces anything, then swaps the
// files under the closed database and opens it again.
func (a *app) readBackup(zipPath string) error {
	dir, err := os.MkdirTemp(dataDir(), "clm-import-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()

	var dbFile string
	var settings []byte
	for _, f := range zr.File {
		target := filepath.Join(dir, filepath.Base(f.Name))
		rc, err := f.Open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return err
		}
		switch filepath.Base(f.Name) {
		case "ssh.db":
			if err := os.WriteFile(target, data, 0o600); err != nil {
				return err
			}
			dbFile = target
		case "settings.json":
			settings = data
		}
	}
	if dbFile == "" {
		return fmt.Errorf("%s", a.T("Import No DB"))
	}
	// A file that does not open, or has no hosts table, is not this app's.
	test, err := sql.Open("sqlite", dbFile)
	if err != nil {
		return err
	}
	var n int
	err = test.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name IN ('hosts','vpn_node','acc_item')`).Scan(&n)
	test.Close()
	if err != nil || n == 0 {
		return fmt.Errorf("%s", a.T("Import Bad DB"))
	}
	if len(settings) > 0 && !json.Valid(settings) {
		return fmt.Errorf("%s", a.T("Import Bad Settings"))
	}

	// Switch the UI and all database users together on the UI thread.
	done := make(chan error, 1)
	a.win.Update(func() { done <- a.replaceData(dbFile, settings) })
	return <-done
}

func (a *app) replaceData(dbFile string, settings []byte) error {
	dbPath := sshDBPath()
	stamp := time.Now().Format("20060102-150405.000000000")
	if len(settings) > 0 {
		if err := a.keepCopy(settingsPath(), settingsPath()+".before-"+stamp); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if a.vpn != nil {
		a.vpn.Close()
	}
	a.closeSSH()
	if a.lt != nil {
		a.lt.stopRun()
	}
	if a.acc != nil {
		a.acc.Lock()
	}
	if a.store != nil {
		a.store.close()
	}
	defer a.openTools()
	previous := dbPath + ".before-" + stamp
	if err := os.Rename(dbPath, previous); err != nil {
		return err
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.Rename(dbPath+suffix, previous+suffix); err != nil && !os.IsNotExist(err) {
			_ = os.Rename(previous, dbPath)
			_ = os.Rename(previous+"-wal", dbPath+"-wal")
			return err
		}
	}
	if err := os.Rename(dbFile, dbPath); err != nil {
		for _, suffix := range []string{"", "-wal", "-shm"} {
			_ = os.Rename(previous+suffix, dbPath+suffix)
		}
		return err
	}
	if len(settings) > 0 {
		if err := os.WriteFile(settingsPath(), settings, 0600); err != nil {
			return err
		}
	}
	a.settings = loadSettings()
	appLang.Store(a.settings.Language)
	return nil
}

// keepCopy keeps a file beside itself, so a bad import leaves the old one.
func (a *app) keepCopy(from, to string) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, data, 0o600)
}

// setBackupNote shows the result on the settings page.
func (a *app) setBackupNote(msg string, failed bool) {
	a.backupMu.Lock()
	a.backupNote, a.backupFailed = msg, failed
	a.backupMu.Unlock()
	if a.win != nil {
		a.win.Invalidate()
	}
}

// backupStatus is the note the settings page shows.
func (a *app) backupStatus() (string, bool) {
	a.backupMu.Lock()
	defer a.backupMu.Unlock()
	return a.backupNote, a.backupFailed
}
