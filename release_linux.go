//go:build linux

package main

import (
	"fmt"
	"os/exec"
)

// releaseSystemMemory drops the page cache, which needs root: pkexec asks
// through PolicyKit where the desktop has it.
func releaseSystemMemory() error {
	pk, err := exec.LookPath("pkexec")
	if err != nil {
		return fmt.Errorf("pkexec not found")
	}
	return exec.Command(pk, "sh", "-c", "sync; echo 3 > /proc/sys/vm/drop_caches").Run()
}

func freeAuthorization() {}
