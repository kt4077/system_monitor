//go:build windows

package main

import "fmt"

func releaseSystemMemory() error {
	return fmt.Errorf("not supported on Windows")
}

func freeAuthorization() {}
