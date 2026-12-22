//go:build windows

package vpn

import (
	"errors"
	"fmt"
	"strconv"

	"golang.org/x/sys/windows/registry"
)

const inetKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

func proxyChanges(http, socks int) ([]proxyChange, error) {
	return []proxyChange{{Key: "ProxyServer", Applied: fmt.Sprintf("s:127.0.0.1:%d", http)}, {Key: "ProxyEnable", Applied: "1"}}, nil
}
func readProxy(key string) (string, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, inetKey, registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	defer k.Close()
	var v string
	switch key {
	case "ProxyServer":
		v, _, err = k.GetStringValue(key)
		v = "s:" + v
	case "ProxyEnable":
		var n uint64
		n, _, err = k.GetIntegerValue(key)
		v = fmt.Sprint(n)
	default:
		return "", errors.New("invalid proxy key")
	}
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	return v, err
}
func writeProxy(key, value string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, inetKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if value == "" {
		return k.DeleteValue(key)
	}
	if key == "ProxyServer" && len(value) >= 2 {
		return k.SetStringValue(key, value[2:])
	}
	n, err := strconv.ParseUint(value, 10, 32)
	if err != nil {
		return err
	}
	return k.SetDWordValue(key, uint32(n))
}
