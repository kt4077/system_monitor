//go:build darwin

package main

import "os/exec"

// openFullDiskAccess opens the pane where the app is granted access to the
// folders it may not read, such as the Trash.
func openFullDiskAccess() {
	_ = exec.Command("open", "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles").Run()
}
