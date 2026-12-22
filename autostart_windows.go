//go:build windows

package main

import (
	"os"

	"golang.org/x/sys/windows/registry"
)

// Windows starts the app at login through its user's Run key.

const autostartKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const autostartValue = "Clm0123"

func autostartAvailable() bool {
	exe, err := os.Executable()
	return err == nil && exe != ""
}

func autostartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, autostartKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(autostartValue)
	return err == nil
}

func setAutostart(on bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, autostartKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err := k.DeleteValue(autostartValue); err != nil && err != registry.ErrNotExist {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue(autostartValue, `"`+exe+`"`)
}
