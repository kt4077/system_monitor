//go:build darwin || linux

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAutostartToggle(t *testing.T) {
	home := t.TempDir()
	oldHome := autostartHome
	autostartHome = home
	defer func() { autostartHome = oldHome }()
	undo := testExeOverride()
	defer undo()

	path := autostartPathOfTest()
	if _, err := os.Stat(path); err == nil {
		t.Fatalf("%s exists before the test", path)
	}
	if autostartEnabled() {
		t.Fatal("autostart reports on before it is set")
	}

	if err := setAutostart(false); err != nil {
		t.Fatalf("turning it off when it is off: %v", err)
	}

	// On macOS the agent is only offered to a bundled app.
	if autostartAvailable() {
		if err := setAutostart(true); err != nil {
			t.Fatalf("turning it on: %v", err)
		}
		if !autostartEnabled() {
			t.Fatal("the agent file was not written")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(data) == 0 {
			t.Fatal("the agent file is empty")
		}
		if err := setAutostart(false); err != nil {
			t.Fatalf("turning it off: %v", err)
		}
		if autostartEnabled() {
			t.Fatal("the agent file stayed")
		}
	}
	_ = filepath.Join(home, "x")
}
