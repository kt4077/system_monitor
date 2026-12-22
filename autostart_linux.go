//go:build linux

package main

import (
	"os"
	"path/filepath"
)

// Linux starts the app at login through a .desktop file in the user's
// autostart folder.

// The places the tool works on, which tests point elsewhere.
var autostartHome = ""

func autostartDesktop() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if autostartHome != "" {
		dir = autostartHome
	}
	if dir == "" {
		dir = filepath.Join(homeDir(), ".config")
	}
	return filepath.Join(dir, "autostart", "clm0123.desktop")
}

func autostartAvailable() bool {
	exe, err := os.Executable()
	return err == nil && exe != ""
}

func autostartEnabled() bool {
	_, err := os.Stat(autostartDesktop())
	return err == nil
}

func setAutostart(on bool) error {
	path := autostartDesktop()
	if !on {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	body := `[Desktop Entry]
Type=Application
Name=Clm0123
Comment=System monitor
Exec="` + exe + `"
X-GNOME-Autostart-enabled=true
Terminal=false
`
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(body), 0o644)
}

// autostartPathOfTest is the file the test looks at.
func autostartPathOfTest() string { return autostartDesktop() }
