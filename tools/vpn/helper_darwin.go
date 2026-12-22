//go:build darwin

package vpn

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	helperLabel = "dev.clm0123.vpn"
	helperBin   = "/Library/PrivilegedHelperTools/dev.clm0123.vpn.helper"
	helperPlist = "/Library/LaunchDaemons/dev.clm0123.vpn.plist"
	helperSock  = "/var/run/clm0123-vpn.sock"
)

// helperReply is what the helper answers.
type helperReply struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
	State string `json:"state"`
	Iface string `json:"iface"`
	Lease bool   `json:"lease"`
}

// A persistent socket owns a tunnel. EOF also releases it after a crash.
func (h *helperSession) switchTun(on bool, port int, peer string) error {
	if !on && h.conn == nil {
		return nil
	}
	if on && h.conn != nil {
		return nil
	}
	if on {
		if !helperRunning() {
			if err := installHelper(); err != nil {
				return err
			}
		}
		conn, err := net.DialTimeout("unix", helperSock, 3*time.Second)
		if err != nil {
			return errf("Err Helper Down", err.Error())
		}
		h.conn = conn
	}
	ok := false
	defer func() {
		if !ok || !on {
			_ = h.conn.Close()
			h.conn = nil
		}
	}()
	_ = h.conn.SetDeadline(time.Now().Add(30 * time.Second))
	if err := json.NewEncoder(h.conn).Encode(map[string]any{"cmd": "lease", "on": on, "socks": port, "peer": peer}); err != nil {
		return err
	}
	var rep helperReply
	if err := json.NewDecoder(h.conn).Decode(&rep); err != nil {
		return err
	}
	if !rep.OK {
		return fmt.Errorf("%s", rep.Error)
	}
	_ = h.conn.SetDeadline(time.Time{})
	ok = true
	return nil
}

// helperRunning tells whether the helper answers on its socket.
func helperRunning() bool {
	conn, err := net.DialTimeout("unix", helperSock, 500*time.Millisecond)
	if err != nil {
		return false
	}
	defer conn.Close()
	_, _ = conn.Write([]byte(`{"cmd":"ping"}` + "\n"))
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		return false
	}
	var rep helperReply
	return json.Unmarshal(line, &rep) == nil && rep.OK && rep.Lease
}

// helperSource is the helper binary shipped with the app: beside the
// executable, or among the bundle's resources, where MyGo puts it.
func helperSource() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	dirs := []string{
		filepath.Dir(exe),
		filepath.Join(filepath.Dir(exe), "..", "Resources"),
		filepath.Dir(exe),
	}
	for _, dir := range dirs {
		for _, name := range []string{"vpn-helper", "clm0123-vpn-helper", "vpn-helper.exe"} {
			p := filepath.Join(dir, name)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	return ""
}

// installHelper puts the helper in place as a root daemon, asking for the
// administrator password once.
func installHelper() error {
	src := helperSource()
	if src == "" {
		return errf("Err No Helper")
	}
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>-socket</string><string>%s</string>
		<string>-uid</string><string>%d</string>
	</array>
	<key>RunAtLoad</key><true/>
	<key>KeepAlive</key><true/>
</dict>
</plist>
`, helperLabel, helperBin, helperSock, os.Getuid())

	script := fmt.Sprintf(`set -ex
mkdir -p /Library/PrivilegedHelperTools
cp %q %q
chown root:wheel %q
chmod 755 %q
cat > %q <<'PLIST'
%sPLIST
chown root:wheel %q
chmod 644 %q
launchctl bootout system %q 2>/dev/null || true
launchctl bootstrap system %q
`, src, helperBin, helperBin, helperBin, helperPlist, plist, helperPlist, helperPlist,
		helperPlist, helperPlist)

	// /tmp has no space in its path, which keeps the shell command simple,
	// and root can read it.
	tmp, err := os.CreateTemp("/tmp", "clm0123-helper-*.sh")
	if err != nil {
		return err
	}
	_ = os.Chmod(tmp.Name(), 0o644)
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(script); err != nil {
		tmp.Close()
		return err
	}
	tmp.Close()

	// The path is quoted inside the shell command too: "Application
	// Support" would otherwise split into two arguments.
	cmd := exec.Command("osascript", "-e",
		fmt.Sprintf(`do shell script "/bin/sh '%s' 2>&1" with administrator privileges`, tmp.Name()))
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		switch {
		case strings.Contains(msg, "User canceled") || strings.Contains(msg, "-128"):
			return errf("Err Canceled")
		case strings.Contains(msg, "Permission denied"):
			return errf("Err Denied")
		}
		return errf("Err Install", msg)
	}
	for i := 0; i < 30; i++ {
		if helperRunning() {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return errf("Err Helper Start")
}

// uninstallHelper removes the daemon.
func uninstallHelper() error {
	script := fmt.Sprintf(`launchctl bootout system %q 2>/dev/null || true
rm -f %q %q
`, helperPlist, helperPlist, helperBin)
	return exec.Command("osascript", "-e",
		fmt.Sprintf(`do shell script "/bin/sh -c %q" with administrator privileges`, script)).Run()
}
