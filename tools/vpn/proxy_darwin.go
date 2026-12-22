//go:build darwin

package vpn

import (
	"fmt"
	"os/exec"
	"strings"
)

// serviceName is the network service the default route goes through, which
// is the one the proxy settings belong to.
func serviceName() string {
	dev := defaultInterface()
	if dev == "" {
		return ""
	}
	out, err := exec.Command("networksetup", "-listnetworkserviceorder").Output()
	if err != nil {
		return ""
	}
	lines := strings.Split(string(out), "\n")
	for i, line := range lines {
		if !strings.Contains(line, "Device: "+dev+")") {
			continue
		}
		// The service's name is the line before it: "(1) Wi-Fi".
		for j := i - 1; j >= 0; j-- {
			l := strings.TrimSpace(lines[j])
			if l == "" {
				continue
			}
			if k := strings.Index(l, ") "); k >= 0 {
				return strings.TrimSpace(l[k+2:])
			}
			break
		}
	}
	return ""
}

// defaultInterface is the device of the default route.
func defaultInterface() string {
	out, err := exec.Command("route", "-n", "get", "default").Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "interface:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "interface:"))
		}
	}
	return ""
}

func proxyChanges(http, socks int) ([]proxyChange, error) {
	svc := serviceName()
	if svc == "" {
		return nil, errf("Err No Network Service")
	}
	var changes []proxyChange
	for _, kind := range []string{"webproxy", "securewebproxy", "socksfirewallproxy"} {
		port := http
		if kind == "socksfirewallproxy" {
			port = socks
		}
		changes = append(changes, proxyChange{Key: kind + " " + svc, Applied: fmt.Sprintf("on\n127.0.0.1\n%d", port)})
	}
	return changes, nil
}
func readProxy(key string) (string, error) {
	kind, svc, _ := strings.Cut(key, " ")
	out, err := proxyCommand("networksetup", "-get"+kind, svc)
	if err != nil {
		return "", err
	}
	fields := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		k, v, _ := strings.Cut(line, ":")
		fields[k] = strings.TrimSpace(v)
	}
	if fields["Authenticated Proxy Enabled"] == "1" || fields["Enabled"] == "" || fields["Port"] == "" {
		return "", fmt.Errorf("cannot back up %s", key)
	}
	state := "off"
	if fields["Enabled"] == "Yes" {
		state = "on"
	}
	return state + "\n" + fields["Server"] + "\n" + fields["Port"], nil
}
func writeProxy(key, value string) error {
	kind, svc, _ := strings.Cut(key, " ")
	parts := strings.Split(value, "\n")
	if len(parts) != 3 {
		return fmt.Errorf("invalid proxy record")
	}
	if parts[1] != "" {
		if _, err := proxyCommand("networksetup", "-set"+kind, svc, parts[1], parts[2]); err != nil {
			return err
		}
	}
	if parts[0] == "off" {
		_, err := proxyCommand("networksetup", "-set"+kind+"state", svc, "off")
		return err
	}
	return nil
}
