//go:build linux

package vpn

import (
	"fmt"
	"strings"
)

func proxyChanges(http, socks int) ([]proxyChange, error) {
	var out []proxyChange
	for _, scheme := range []string{"http", "https", "socks"} {
		port := http
		if scheme == "socks" {
			port = socks
		}
		out = append(out, proxyChange{Key: scheme + ".host", Applied: "'127.0.0.1'"}, proxyChange{Key: scheme + ".port", Applied: fmt.Sprint(port)})
	}
	return append(out, proxyChange{Key: "mode", Applied: "'manual'"}), nil
}
func setting(key string) (string, string) {
	schema := "org.gnome.system.proxy"
	if scheme, k, ok := strings.Cut(key, "."); ok {
		return schema + "." + scheme, k
	}
	return schema, key
}
func readProxy(key string) (string, error) {
	s, k := setting(key)
	return proxyCommand("gsettings", "get", s, k)
}
func writeProxy(key, value string) error {
	s, k := setting(key)
	_, err := proxyCommand("gsettings", "set", s, k, value)
	return err
}
