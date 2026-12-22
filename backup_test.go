package main

import (
	"archive/zip"
	"bytes"
	"github.com/zalando/go-keyring"
	"io"
	"path/filepath"
	"testing"
)

func TestSSHBackupOmitsSecrets(t *testing.T) {
	keyring.MockInit()
	defer keyring.MockRestore()
	dir := t.TempDir()
	t.Setenv("CLM_DATA_DIR", dir)
	st, err := openSSHStoreAt(filepath.Join(dir, "ssh.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.close()
	id, err := st.saveHost(sshHost{Addr: "saved.example", Port: 22, Password: "new-secret"})
	if err != nil {
		t.Fatal(err)
	}
	ref := st.hosts()[0].Credential
	if _, err = st.db.Exec("UPDATE hosts SET password='legacy-secret'"); err != nil {
		t.Fatal(err)
	}
	st.addHistory(id, "sensitive-input", 1)
	target := filepath.Join(dir, "export.zip")
	if err = st.writeBackup(target); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(target)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	f, err := z.Open("ssh.db")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("saved.example")) {
		t.Fatal("missing host")
	}
	for _, value := range []string{ref, "new-secret", "legacy-secret", "sensitive-input"} {
		if bytes.Contains(data, []byte(value)) {
			t.Fatal("sensitive content in backup")
		}
	}
	if st.hosts()[0].Password != "legacy-secret" {
		t.Fatal("live database changed")
	}
}
