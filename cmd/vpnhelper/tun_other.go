//go:build !darwin

package main

import (
	"fmt"
	"net"
	"os/exec"
)

// The tunnel is only wired up on macOS for now: the other platforms need
// their own device and routing code.

func execCommand(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	return string(out), err
}

func peerUID(conn net.Conn) (int, bool) { return 0, false }

func (t *tunnel) on(socksPort int, peer string) error {
	return fmt.Errorf("这个平台还不支持 TUN")
}

func (t *tunnel) off() error { return nil }
