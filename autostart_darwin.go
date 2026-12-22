//go:build darwin

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// The app starts at login through a LaunchAgent of the user's own: the
// bundle's executable, run at load. A build run from source has no bundle,
// and the agent is not offered for it.

// autostartLabel is the agent's name, the app's identifier.
const autostartLabel = "dev.clm0123.monitor"

// The places the tool works on, which tests point elsewhere.
var (
	autostartHome = ""
	autostartExe  = ""
)

func autostartDir() string {
	if autostartHome != "" {
		return autostartHome
	}
	return homeDir()
}

func autostartPlist() string {
	return filepath.Join(autostartDir(), "Library", "LaunchAgents", autostartLabel+".plist")
}

// autostartPath is the executable a login starts.
func autostartPath() string {
	if autostartExe != "" {
		return autostartExe
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	// Inside a bundle, the executable itself is what the agent runs.
	return exe
}

func autostartAvailable() bool {
	p := autostartPath()
	return p != "" && strings.Contains(p, ".app/Contents/MacOS/")
}

func autostartEnabled() bool {
	_, err := os.Stat(autostartPlist())
	return err == nil
}

func setAutostart(on bool) error {
	if !on {
		path := autostartPlist()
		_ = exec.Command("/bin/launchctl", "bootout", "gui/"+fmt.Sprint(os.Getuid()), path).Run()
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if !autostartAvailable() {
		return fmt.Errorf("%s", T("Autostart Needs App"))
	}
	exe := autostartPath()
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>` + autostartLabel + `</string>
	<key>ProgramArguments</key>
	<array><string>` + exe + `</string></array>
	<key>RunAtLoad</key><true/>
	<key>ProcessType</key><string>Interactive</string>
</dict>
</plist>
`
	path := autostartPlist()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(plist), 0o644); err != nil {
		return err
	}
	// The file is what counts at the next login; loading it now is a best
	// effort, as a sandbox may refuse.
	_ = exec.Command("/bin/launchctl", "bootout", "gui/"+fmt.Sprint(os.Getuid()), path).Run()
	_ = exec.Command("/bin/launchctl", "bootstrap", "gui/"+fmt.Sprint(os.Getuid()), path).Run()
	return nil
}

// autostartPathOfTest is the file the test looks at.
func autostartPathOfTest() string { return autostartPlist() }
