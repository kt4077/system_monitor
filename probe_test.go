//go:build darwin

package main

import (
	"testing"
	"time"
)

func TestProbe(t *testing.T) {
	c := newCollector()
	var prev Sample
	for i := 0; i < 3; i++ {
		prev = c.Sample(&prev)
		time.Sleep(time.Second)
	}
	s := prev
	t.Logf("host: %+v", s.Host)
	t.Logf("cpu: total=%.1f user=%.1f sys=%.1f perf=%d cores=%v load=%.2f/%.2f/%.2f threads=%d procs=%d",
		s.CPU.Total, s.CPU.User, s.CPU.System, s.CPU.PerfN, s.CPU.PerCore, s.CPU.Load1, s.CPU.Load5, s.CPU.Load15, s.CPU.Threads, s.CPU.Procs)
	t.Logf("mem: total=%.1fG used=%.1fG app=%.1fG wired=%.1fG comp=%.1fG cached=%.1fG free=%.1fG swap=%.1f/%.1fG level=%d",
		gb(s.Mem.Total), gb(s.Mem.Used), gb(s.Mem.App), gb(s.Mem.Wired), gb(s.Mem.Compressed), gb(s.Mem.Cached), gb(s.Mem.Free), gb(s.Mem.SwapUsed), gb(s.Mem.SwapTotal), s.Mem.PressureLevel)
	t.Logf("disk: read=%.1fKB/s write=%.1fKB/s totals=%.1fG/%.1fG hasIO=%v volumes=%+v",
		s.Disk.ReadBps/1024, s.Disk.WriteBps/1024, gb(s.Disk.ReadTotal), gb(s.Disk.WriteTotal), s.Disk.HasIO, s.Disk.Volumes)
	t.Logf("net: down=%.1fKB/s up=%.1fKB/s recv=%.1fG sent=%.1fG ifaces=%+v",
		s.Net.DownBps/1024, s.Net.UpBps/1024, gb(s.Net.RecvTotal), gb(s.Net.SentTotal), s.Net.Ifaces)
	t.Logf("gpu: %+v", s.GPU)
	t.Logf("battery: %+v", s.Battery)
	for i, p := range s.Procs {
		if i >= 8 {
			break
		}
		t.Logf("proc: %+v", p)
	}
	sw, err := listSoftware()
	t.Logf("software: n=%d err=%v first=%+v", len(sw), err, firstN(sw, 3))
	conns, err := listConnections()
	t.Logf("conns: n=%d err=%v first=%+v", len(conns), err, firstNConn(conns, 3))
}

func gb(v uint64) float64 { return float64(v) / (1 << 30) }

func firstN(s []Software, n int) []Software {
	if len(s) < n {
		return s
	}
	return s[:n]
}

func firstNConn(s []Connection, n int) []Connection {
	if len(s) < n {
		return s
	}
	return s[:n]
}
