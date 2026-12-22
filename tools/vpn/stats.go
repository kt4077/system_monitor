package vpn

import "github.com/xtls/xray-core/features/stats"

type Stats struct{ Up, Down int64 }

// Read the embedded engine directly. No API listener or RPC lifecycle.
func (c *Core) Stats() Stats {
	var delta Stats
	if c == nil || c.inst == nil {
		return delta
	}
	m, ok := c.inst.GetFeature(stats.ManagerType()).(stats.Manager)
	if !ok {
		return delta
	}
	for _, tag := range []string{"http-in", "socks-in"} {
		prefix := "inbound>>>" + tag + ">>>traffic>>>"
		if v := m.GetCounter(prefix + "uplink"); v != nil {
			delta.Up += v.Set(0)
		}
		if v := m.GetCounter(prefix + "downlink"); v != nil {
			delta.Down += v.Set(0)
		}
	}
	return delta
}
