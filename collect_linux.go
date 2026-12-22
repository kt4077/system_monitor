//go:build linux

package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/unix"
)

const clockTicks = 100.0

type linuxCollector struct {
	prevCPU    []cpuTicks
	prevDiskR  uint64
	prevDiskW  uint64
	prevNet    map[string][2]uint64
	prevProcs  map[int32]procSample
	userNames  map[uint32]string
	lastSample time.Time
	dt         float64
	gpuCache   GPUStats
	gpuAt      time.Time
	battCache  BatteryStats
	battAt     time.Time
	diskRead   float64
	diskWrite  float64
	diskAt     time.Time
	pageSize   uint64
	hostName   string
	osName     string
	model      string
}

func newCollector() *linuxCollector {
	c := &linuxCollector{
		prevNet:   map[string][2]uint64{},
		prevProcs: map[int32]procSample{},
		userNames: map[uint32]string{},
		pageSize:  uint64(os.Getpagesize()),
	}
	c.hostName, _ = os.Hostname()
	c.osName = linuxPrettyName()
	c.model = readTrim("/sys/class/dmi/id/product_name")
	if c.model == "" {
		c.model = "Linux"
	}
	return c
}

func linuxPrettyName() string {
	b, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return "Linux"
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			return strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), `"`)
		}
	}
	return "Linux"
}

func readTrim(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func (c *linuxCollector) Sample(prev *Sample) Sample {
	now := time.Now()
	c.dt = now.Sub(c.lastSample).Seconds()
	if c.dt <= 0 || c.dt > 10 {
		c.dt = 1
	}
	c.lastSample = now
	s := Sample{At: now}
	s.Host = c.host()
	s.CPU = c.cpu()
	s.Mem = c.mem()
	s.Disk = c.disk()
	s.Net = c.net()
	if time.Since(c.gpuAt) >= 2*time.Second {
		c.gpuCache = c.gpu()
		c.gpuAt = time.Now()
	}
	s.GPU = c.gpuCache
	if time.Since(c.battAt) >= 5*time.Second {
		c.battCache = c.battery()
		c.battAt = time.Now()
	}
	s.Battery = c.battCache
	s.Procs = c.procs()
	s.CPU.Procs = len(s.Procs)
	threads := 0
	for _, p := range s.Procs {
		threads += p.Threads
	}
	s.CPU.Threads = threads
	return s
}

func (c *linuxCollector) host() HostInfo {
	h := HostInfo{
		Name:     c.hostName,
		Model:    c.model,
		OS:       c.osName,
		Arch:     runtime.GOARCH,
		CPUBrand: cpuBrand(),
		Cores:    runtimeCores(),
		Threads:  runtimeThreads(),
		MemTotal: memTotal(),
	}
	if u, err := os.ReadFile("/proc/uptime"); err == nil {
		f := strings.Fields(string(u))
		if len(f) > 0 {
			sec, _ := strconv.ParseFloat(f[0], 64)
			h.Uptime = time.Duration(sec * float64(time.Second))
		}
	}
	return h
}

func runtimeCores() int {
	threads := runtimeThreads()
	sib := readTrim("/sys/devices/system/cpu/cpu0/topology/thread_siblings_list")
	if sib != "" {
		n := 1
		if a, b, ok := strings.Cut(sib, "-"); ok {
			lo, _ := strconv.Atoi(strings.TrimSpace(a))
			hi, _ := strconv.Atoi(strings.TrimSpace(b))
			if hi >= lo {
				n = hi - lo + 1
			}
		} else {
			n = len(strings.Split(sib, ","))
		}
		if n > 0 && threads/n > 0 {
			return threads / n
		}
	}
	for _, l := range readLines("/proc/cpuinfo") {
		if strings.HasPrefix(l, "cpu cores") {
			if v, err := strconv.Atoi(strings.TrimSpace(strings.SplitN(l, ":", 2)[1])); err == nil && v > 0 {
				return v
			}
		}
	}
	return threads
}

func runtimeThreads() int {
	n := 0
	for _, l := range readLines("/proc/cpuinfo") {
		if strings.HasPrefix(l, "processor") {
			n++
		}
	}
	if n == 0 {
		n = 1
	}
	return n
}

func cpuBrand() string {
	for _, l := range readLines("/proc/cpuinfo") {
		if strings.HasPrefix(l, "model name") || strings.HasPrefix(l, "Model") {
			return strings.TrimSpace(strings.SplitN(l, ":", 2)[1])
		}
	}
	return "CPU"
}

func memTotal() uint64 {
	for _, l := range readLines("/proc/meminfo") {
		if strings.HasPrefix(l, "MemTotal:") {
			f := strings.Fields(l)
			if len(f) >= 2 {
				kb, _ := strconv.ParseUint(f[1], 10, 64)
				return kb * 1024
			}
		}
	}
	return 0
}

func readLines(path string) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return strings.Split(string(b), "\n")
}

func (c *linuxCollector) cpu() CPUStats {
	var st CPUStats
	lines := readLines("/proc/stat")
	if len(lines) == 0 {
		return st
	}
	cur := make([]cpuTicks, 0, 16)
	for _, l := range lines {
		if !strings.HasPrefix(l, "cpu") || strings.HasPrefix(l, "cpu ") {
			continue
		}
		f := strings.Fields(l)
		if len(f) < 8 {
			continue
		}
		var v [8]uint64
		for i := 0; i < 8; i++ {
			v[i], _ = strconv.ParseUint(f[i+1], 10, 64)
		}
		cur = append(cur, cpuTicks{user: v[0] + v[1], system: v[2] + v[5] + v[6] + v[7], idle: v[3] + v[4], nice: v[1]})
	}
	if len(c.prevCPU) == len(cur) {
		st.PerCore = make([]float64, len(cur))
		var du, ds, di float64
		for i := range cur {
			u := float64(cur[i].user - c.prevCPU[i].user)
			s := float64(cur[i].system - c.prevCPU[i].system)
			id := float64(cur[i].idle - c.prevCPU[i].idle)
			total := u + s + id
			if total > 0 {
				st.PerCore[i] = clamp((u+s)/total*100, 0, 100)
			}
			du += u
			ds += s
			di += id
		}
		if total := du + ds + di; total > 0 {
			st.User = clamp(du/total*100, 0, 100)
			st.System = clamp(ds/total*100, 0, 100)
			st.Total = clamp((du+ds)/total*100, 0, 100)
		}
	}
	c.prevCPU = cur
	if f := strings.Fields(readTrim("/proc/loadavg")); len(f) >= 3 {
		st.Load1, _ = strconv.ParseFloat(f[0], 64)
		st.Load5, _ = strconv.ParseFloat(f[1], 64)
		st.Load15, _ = strconv.ParseFloat(f[2], 64)
	}
	if t := cpuTemp(); t > 0 {
		st.TempC, st.HasTemp = t, true
	}
	return st
}

func cpuTemp() float64 {
	paths, _ := filepath.Glob("/sys/class/thermal/thermal_zone*/temp")
	for _, p := range paths {
		if v, err := strconv.ParseFloat(readTrim(p), 64); err == nil && v > 0 {
			return v / 1000
		}
	}
	paths, _ = filepath.Glob("/sys/class/hwmon/hwmon*/temp1_input")
	for _, p := range paths {
		if v, err := strconv.ParseFloat(readTrim(p), 64); err == nil && v > 0 {
			return v / 1000
		}
	}
	return 0
}

func (c *linuxCollector) mem() MemStats {
	m := MemStats{}
	vals := map[string]uint64{}
	for _, l := range readLines("/proc/meminfo") {
		f := strings.Fields(l)
		if len(f) >= 2 {
			v, _ := strconv.ParseUint(f[1], 10, 64)
			vals[strings.TrimSuffix(f[0], ":")] = v * 1024
		}
	}
	m.Total = vals["MemTotal"]
	free := vals["MemFree"]
	buffers := vals["Buffers"]
	cached := vals["Cached"] + vals["SReclaimable"]
	available := vals["MemAvailable"]
	if available == 0 {
		available = free + buffers + cached
	}
	m.Free = free
	m.Cached = buffers + cached
	m.Used = m.Total - available
	if m.Used > m.Total {
		m.Used = m.Total
	}
	m.App = m.Used - m.Cached
	if m.App > m.Used {
		m.App = 0
	}
	m.SwapTotal = vals["SwapTotal"]
	m.SwapUsed = vals["SwapTotal"] - vals["SwapFree"]
	if p := memPressure(); p > 0 {
		m.Pressure = p
		m.PressureLevel = 2
		if p < 20 {
			m.PressureLevel = 1
		} else if p > 60 {
			m.PressureLevel = 4
		}
	} else {
		m.Pressure = float64(m.Used) / float64(max(m.Total, 1)) * 100
		m.PressureLevel = 1
	}
	if pi, ok := vals["Pageins"]; ok {
		_ = pi
	}
	return m
}

func memPressure() float64 {
	b, err := os.ReadFile("/proc/pressure/memory")
	if err != nil {
		return 0
	}
	for _, f := range strings.Fields(string(b)) {
		if strings.HasPrefix(f, "avg10=") {
			v, _ := strconv.ParseFloat(strings.TrimPrefix(f, "avg10="), 64)
			return v
		}
	}
	return 0
}

func (c *linuxCollector) disk() DiskStats {
	var d DiskStats
	seen := map[string]bool{}
	for _, l := range readLines("/proc/mounts") {
		f := strings.Fields(l)
		if len(f) < 3 {
			continue
		}
		dev, mount, fs := unescapeMount(f[0]), unescapeMount(f[1]), f[2]
		switch fs {
		case "ext4", "ext3", "xfs", "btrfs", "zfs", "vfat", "ntfs", "ntfs3", "exfat", "f2fs":
		default:
			continue
		}
		if seen[dev] || strings.HasPrefix(mount, "/boot") || strings.HasPrefix(mount, "/snap") {
			continue
		}
		seen[dev] = true
		var st unix.Statfs_t
		if err := unix.Statfs(mount, &st); err != nil {
			continue
		}
		total := st.Blocks * uint64(st.Bsize)
		if total == 0 {
			continue
		}
		name := filepath.Base(mount)
		if mount == "/" {
			name = "System"
		}
		d.Volumes = append(d.Volumes, Disk{
			Name: name, Mount: mount, FS: fs, Device: dev,
			Total: total, Free: st.Bavail * uint64(st.Bsize), Internal: mount == "/",
		})
	}
	sort.Slice(d.Volumes, func(i, j int) bool {
		if d.Volumes[i].Internal != d.Volumes[j].Internal {
			return d.Volumes[i].Internal
		}
		return d.Volumes[i].Name < d.Volumes[j].Name
	})
	if elapsed := time.Since(c.diskAt); elapsed >= 2*time.Second {
		read, write := linuxDiskIO()
		if c.prevDiskR > 0 || c.prevDiskW > 0 {
			if read >= c.prevDiskR {
				c.diskRead = float64(read-c.prevDiskR) / elapsed.Seconds()
			}
			if write >= c.prevDiskW {
				c.diskWrite = float64(write-c.prevDiskW) / elapsed.Seconds()
			}
		}
		c.prevDiskR, c.prevDiskW = read, write
		c.diskAt = time.Now()
	}
	d.ReadTotal, d.WriteTotal = c.prevDiskR, c.prevDiskW
	d.ReadBps, d.WriteBps = c.diskRead, c.diskWrite
	d.HasIO = d.ReadTotal > 0 || d.WriteTotal > 0
	return d
}

func unescapeMount(s string) string {
	r := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	return r.Replace(s)
}

func linuxDiskIO() (uint64, uint64) {
	var read, write uint64
	for _, l := range readLines("/proc/diskstats") {
		f := strings.Fields(l)
		if len(f) < 10 {
			continue
		}
		name := f[2]
		if !isWholeDisk(name) {
			continue
		}
		sr, _ := strconv.ParseUint(f[5], 10, 64)
		sw, _ := strconv.ParseUint(f[9], 10, 64)
		read += sr * 512
		write += sw * 512
	}
	return read, write
}

func isWholeDisk(name string) bool {
	if strings.HasPrefix(name, "loop") || strings.HasPrefix(name, "ram") || strings.HasPrefix(name, "dm-") {
		return false
	}
	if strings.HasPrefix(name, "nvme") {
		return strings.Count(name, "p") == 0
	}
	if strings.HasPrefix(name, "mmcblk") {
		return !strings.Contains(name, "p")
	}
	if strings.HasPrefix(name, "sd") || strings.HasPrefix(name, "vd") || strings.HasPrefix(name, "xvd") || strings.HasPrefix(name, "hd") {
		return name[len(name)-1] < '0' || name[len(name)-1] > '9'
	}
	return false
}

func (c *linuxCollector) net() NetStats {
	var n NetStats
	counters := map[string][2]uint64{}
	for _, l := range readLines("/proc/net/dev") {
		idx := strings.Index(l, ":")
		if idx < 0 {
			continue
		}
		name := strings.TrimSpace(l[:idx])
		f := strings.Fields(l[idx+1:])
		if len(f) < 16 {
			continue
		}
		rx, _ := strconv.ParseUint(f[0], 10, 64)
		tx, _ := strconv.ParseUint(f[8], 10, 64)
		counters[name] = [2]uint64{rx, tx}
	}
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		cur, ok := counters[ifc.Name]
		if !ok || (cur[0] == 0 && cur[1] == 0) {
			continue
		}
		ni := NetInterface{Name: ifc.Name, MAC: ifc.HardwareAddr.String(), Up: ifc.Flags&net.FlagUp != 0}
		if prev, ok := c.prevNet[ifc.Name]; ok {
			if cur[0] >= prev[0] {
				ni.DownBps = float64(cur[0]-prev[0]) / c.dt
			}
			if cur[1] >= prev[1] {
				ni.UpBps = float64(cur[1]-prev[1]) / c.dt
			}
		}
		ni.Recv, ni.Sent = cur[0], cur[1]
		if addrs, err := ifc.Addrs(); err == nil {
			for _, a := range addrs {
				ip, _, err := net.ParseCIDR(a.String())
				if err != nil {
					continue
				}
				if v4 := ip.To4(); v4 != nil {
					if ni.IPv4 == "" {
						ni.IPv4 = v4.String()
					}
				} else if ni.IPv6 == "" && !ip.IsLinkLocalUnicast() {
					ni.IPv6 = ip.String()
				}
			}
		}
		n.Ifaces = append(n.Ifaces, ni)
		n.DownBps += ni.DownBps
		n.UpBps += ni.UpBps
		n.RecvTotal += ni.Recv
		n.SentTotal += ni.Sent
	}
	n.HasIO = n.RecvTotal > 0 || n.SentTotal > 0
	c.prevNet = counters
	sort.Slice(n.Ifaces, func(i, j int) bool {
		return n.Ifaces[i].DownBps+n.Ifaces[i].UpBps > n.Ifaces[j].DownBps+n.Ifaces[j].UpBps
	})
	return n
}

func (c *linuxCollector) gpu() GPUStats {
	var g GPUStats
	if path, err := exec.LookPath("nvidia-smi"); err == nil {
		out, err := exec.Command(path, "--query-gpu=name,utilization.gpu,memory.used,memory.total", "--format=csv,noheader,nounits").Output()
		if err == nil {
			f := strings.Split(strings.TrimSpace(strings.Split(string(out), "\n")[0]), ",")
			if len(f) >= 4 {
				g.Name = strings.TrimSpace(f[0])
				g.Util = parseFloat(strings.TrimSpace(f[1]))
				g.MemUsed = parseU64(strings.TrimSpace(f[2])) * 1 << 20
				g.MemTotal = parseU64(strings.TrimSpace(f[3])) * 1 << 20
				g.Available = true
				return g
			}
		}
	}
	paths, _ := filepath.Glob("/sys/class/drm/card[0-9]/device/gpu_busy_percent")
	for _, p := range paths {
		if v, err := strconv.ParseFloat(readTrim(p), 64); err == nil {
			g.Util = v
			g.Available = true
			dir := filepath.Dir(p)
			g.Name = readTrim(filepath.Join(dir, "product_name"))
			if g.Name == "" {
				g.Name = "GPU"
			}
			g.MemUsed = parseU64(readTrim(filepath.Join(dir, "mem_info_vram_used")))
			g.MemTotal = parseU64(readTrim(filepath.Join(dir, "mem_info_vram_total")))
			return g
		}
	}
	return g
}

func (c *linuxCollector) battery() BatteryStats {
	var b BatteryStats
	paths, _ := filepath.Glob("/sys/class/power_supply/BAT*")
	if len(paths) == 0 {
		return b
	}
	dir := paths[0]
	b.Present = true
	b.Percent = parseFloat(readTrim(filepath.Join(dir, "capacity")))
	status := readTrim(filepath.Join(dir, "status"))
	b.Charging = status == "Charging"
	b.OnAC = status == "Full" || status == "Charging" || status == "Not charging"
	b.Cycles = int(parseU64(readTrim(filepath.Join(dir, "cycle_count"))))
	energy := parseU64(readTrim(filepath.Join(dir, "energy_full")))
	design := parseU64(readTrim(filepath.Join(dir, "energy_full_design")))
	volt := parseU64(readTrim(filepath.Join(dir, "voltage_min_design")))
	if volt == 0 {
		volt = parseU64(readTrim(filepath.Join(dir, "voltage_now")))
	}
	if volt > 0 && energy > 0 {
		b.Capacity = energy / volt * 1000
		b.Design = design / volt * 1000
	} else {
		b.Capacity = parseU64(readTrim(filepath.Join(dir, "charge_full"))) / 1000
		b.Design = parseU64(readTrim(filepath.Join(dir, "charge_full_design"))) / 1000
	}
	if b.Design > 0 {
		b.Health = clamp(float64(b.Capacity)/float64(b.Design)*100, 0, 100)
	}
	b.Watts = parseFloat(readTrim(filepath.Join(dir, "power_now"))) / 1e6
	if t := parseFloat(readTrim(filepath.Join(dir, "temp"))); t > 0 {
		b.TempC = t / 10
	}
	return b
}

func (c *linuxCollector) procs() []Proc {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	now := time.Now()
	next := make(map[int32]procSample, len(entries))
	var procs []Proc
	for _, e := range entries {
		pid64, err := strconv.ParseInt(e.Name(), 10, 32)
		if err != nil || pid64 <= 0 {
			continue
		}
		pid := int32(pid64)
		stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if err != nil {
			continue
		}
		p, utime, stime, ok := parseProcStat(pid, string(stat))
		if !ok {
			continue
		}
		if uid, err := procUID(pid); err == nil {
			p.User = c.userName(uid)
		}
		p.Path, _ = os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
		p.Start = bootTime().Add(time.Duration(p.startTicks) * time.Second / clockTicks)
		total := utime + stime
		p.CPUTime = time.Duration(float64(total) / clockTicks * float64(time.Second))
		if prev, ok := c.prevProcs[pid]; ok {
			d := now.Sub(prev.at).Seconds()
			if total >= prev.cpu && d > 0 {
				p.CPU = float64(total-prev.cpu) / clockTicks / d * 100
			}
		}
		next[pid] = procSample{cpu: total, at: now}
		procs = append(procs, p)
	}
	c.prevProcs = next
	return procs
}

func parseProcStat(pid int32, s string) (Proc, uint64, uint64, bool) {
	open := strings.Index(s, "(")
	close := strings.LastIndex(s, ")")
	if open < 0 || close < 0 || close+2 >= len(s) {
		return Proc{}, 0, 0, false
	}
	name := s[open+1 : close]
	f := strings.Fields(s[close+2:])
	if len(f) < 22 {
		return Proc{}, 0, 0, false
	}
	p := Proc{PID: pid, Name: name}
	p.State = f[0]
	p.PPID = int32(parseU64(f[1]))
	p.Threads = int(parseU64(f[17]))
	p.startTicks = parseU64(f[19])
	p.Mem = parseU64(f[21]) * uint64(os.Getpagesize())
	return p, parseU64(f[11]), parseU64(f[12]), true
}

func procUID(pid int32) (uint32, error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0, err
	}
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "Uid:") {
			f := strings.Fields(l)
			if len(f) >= 2 {
				v, err := strconv.ParseUint(f[1], 10, 32)
				return uint32(v), err
			}
		}
	}
	return 0, fmt.Errorf("no uid")
}

var bootOnce sync.Once
var bootAt time.Time

func bootTime() time.Time {
	bootOnce.Do(func() {
		bootAt = time.Now()
		for _, l := range readLines("/proc/stat") {
			if strings.HasPrefix(l, "btime ") {
				if v, err := strconv.ParseInt(strings.TrimSpace(strings.TrimPrefix(l, "btime ")), 10, 64); err == nil {
					bootAt = time.Unix(v, 0)
				}
			}
		}
	})
	return bootAt
}

func (c *linuxCollector) userName(uid uint32) string {
	if n, ok := c.userNames[uid]; ok {
		return n
	}
	name := ""
	for _, l := range readLines("/etc/passwd") {
		f := strings.Split(l, ":")
		if len(f) > 2 {
			if v, _ := strconv.ParseUint(f[2], 10, 32); uint32(v) == uid {
				name = f[0]
				break
			}
		}
	}
	if name == "" {
		name = strconv.Itoa(int(uid))
	}
	c.userNames[uid] = name
	return name
}

// ---- Software: .desktop entries, and the package that owns them.

func listSoftware() ([]Software, error) {
	var apps []Software
	dirs := []string{"/usr/share/applications", "/usr/local/share/applications", filepath.Join(homeDir(), ".local/share/applications")}
	seen := map[string]bool{}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".desktop") {
				continue
			}
			path := filepath.Join(dir, e.Name())
			name, exec, version, iconName, hidden := parseDesktop(path)
			if name == "" || hidden || seen[name] {
				continue
			}
			seen[name] = true
			source := "desktop"
			if !strings.HasPrefix(path, homeDir()) {
				source = "system"
			}
			apps = append(apps, Software{
				ID: e.Name(), Name: name, Version: version, Path: path,
				Uninstall: exec, Source: source, Icon: linuxIcon(iconName),
			})
		}
	}
	if path, err := exec.LookPath("flatpak"); err == nil {
		out, err := exec.Command(path, "list", "--app", "--columns=application,name,version").Output()
		if err == nil {
			for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
				f := strings.Split(l, "\t")
				if len(f) >= 2 {
					apps = append(apps, Software{ID: f[0], Name: f[1], Version: safeIndex(f, 2), Source: "flatpak", Icon: linuxIcon(f[0])})
				}
			}
		}
	}
	sort.Slice(apps, func(i, j int) bool { return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name) })
	return apps, nil
}

func safeIndex(f []string, i int) string {
	if i < len(f) {
		return f[i]
	}
	return ""
}

func parseDesktop(path string) (name, exec, version, icon string, hidden bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	inEntry := false
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") {
			inEntry = l == "[Desktop Entry]"
			continue
		}
		if !inEntry {
			continue
		}
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			continue
		}
		switch k {
		case "Name":
			name = v
		case "Name[zh_CN]":
			if name == "" {
				name = v
			}
		case "Exec":
			exec = v
		case "Version":
			version = v
		case "Icon":
			icon = v
		case "NoDisplay":
			hidden = v == "true"
		case "Type":
			if v != "Application" {
				hidden = true
			}
		}
	}
	return
}

func uninstallSoftware(s Software) error {
	if s.Source == "flatpak" {
		if path, err := exec.LookPath("flatpak"); err == nil {
			return exec.Command(path, "uninstall", "-y", s.ID).Run()
		}
		return fmt.Errorf("flatpak is not installed")
	}
	if strings.HasPrefix(s.Path, homeDir()) {
		return os.Remove(s.Path)
	}
	pkg := ""
	if path, err := exec.LookPath("dpkg-query"); err == nil {
		out, err := exec.Command(path, "-S", s.Path).Output()
		if err == nil {
			pkg = strings.TrimSpace(strings.SplitN(string(out), ":", 2)[0])
		}
		if pkg != "" {
			if pk, err := exec.LookPath("pkexec"); err == nil {
				return exec.Command(pk, "apt-get", "remove", "-y", pkg).Run()
			}
			return fmt.Errorf("run: sudo apt-get remove %s", pkg)
		}
	}
	if path, err := exec.LookPath("rpm"); err == nil {
		out, err := exec.Command(path, "-qf", s.Path).Output()
		if err == nil {
			pkg = strings.TrimSpace(string(out))
			if pk, err := exec.LookPath("pkexec"); err == nil {
				return exec.Command(pk, "dnf", "remove", "-y", pkg).Run()
			}
			return fmt.Errorf("run: sudo dnf remove %s", pkg)
		}
	}
	return fmt.Errorf("no package owns this entry")
}

// ---- Connections from /proc/net/tcp.

func listConnections() ([]Connection, error) {
	inodes := socketInodes()
	var conns []Connection
	for _, file := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		for i, l := range readLines(file) {
			if i == 0 {
				continue
			}
			f := strings.Fields(l)
			if len(f) < 10 {
				continue
			}
			state := f[3]
			if state != "01" {
				continue
			}
			local := parseProcAddr(f[1])
			remote := parseProcAddr(f[2])
			if local == "" || remote == "" {
				continue
			}
			inode, _ := strconv.ParseUint(f[9], 10, 64)
			pid, name := inodes[inode], ""
			if pid != 0 {
				name = readTrim(fmt.Sprintf("/proc/%d/comm", pid))
			}
			conns = append(conns, Connection{Proto: "TCP", Local: local, Remote: remote, State: "ESTABLISHED", PID: int32(pid), Process: name})
		}
	}
	return conns, nil
}

func parseProcAddr(s string) string {
	ipHex, portHex, ok := strings.Cut(s, ":")
	if !ok {
		return ""
	}
	port, _ := strconv.ParseUint(portHex, 16, 16)
	if len(ipHex) == 8 {
		var b [4]byte
		for i := 0; i < 4; i++ {
			v, _ := strconv.ParseUint(ipHex[i*2:i*2+2], 16, 8)
			b[3-i] = byte(v)
		}
		return fmt.Sprintf("%d.%d.%d.%d:%d", b[0], b[1], b[2], b[3], port)
	}
	if len(ipHex) == 32 {
		var b [16]byte
		for i := 0; i < 16; i++ {
			v, _ := strconv.ParseUint(ipHex[i*2:i*2+2], 16, 8)
			b[i] = byte(v)
		}
		return fmt.Sprintf("[%x:%x:%x:%x:%x:%x:%x:%x]:%d", b[0:2], b[2:4], b[4:6], b[6:8], b[8:10], b[10:12], b[12:14], b[14:16], port)
	}
	return ""
}

func socketInodes() map[uint64]int {
	out := map[uint64]int{}
	dirs, _ := os.ReadDir("/proc")
	for _, d := range dirs {
		pid, err := strconv.Atoi(d.Name())
		if err != nil {
			continue
		}
		fdDir := fmt.Sprintf("/proc/%d/fd", pid)
		fds, err := os.ReadDir(fdDir)
		if err != nil {
			continue
		}
		for _, fd := range fds {
			link, err := os.Readlink(filepath.Join(fdDir, fd.Name()))
			if err != nil || !strings.HasPrefix(link, "socket:[") {
				continue
			}
			inode, _ := strconv.ParseUint(strings.TrimSuffix(strings.TrimPrefix(link, "socket:["), "]"), 10, 64)
			if inode != 0 {
				out[inode] = pid
			}
		}
	}
	return out
}

func killProcess(pid int32, force bool) error {
	sig := syscall.SIGTERM
	if force {
		sig = syscall.SIGKILL
	}
	return syscall.Kill(int(pid), sig)
}

func revealPath(path string) error {
	return exec.Command("xdg-open", filepath.Dir(path)).Start()
}

// linuxIcon finds an icon the desktop entry names in the hicolor theme or
// pixmaps, as desktop environments do.
func linuxIcon(name string) ui.ImageSource {
	if name == "" {
		return nil
	}
	if filepath.IsAbs(name) {
		return iconFromFile(name)
	}
	bases := []string{
		filepath.Join(homeDir(), ".local/share/icons"),
		"/usr/share/icons",
		"/usr/local/share/icons",
		"/var/lib/flatpak/exports/share/icons",
		"/var/lib/snapd/desktop/icons",
	}
	sizes := []string{"512x512", "256x256", "128x128", "64x64", "48x48", "32x32", "scalable"}
	for _, base := range bases {
		for _, size := range sizes {
			for _, ext := range []string{"png", "svg"} {
				if src := iconFromFile(filepath.Join(base, "hicolor", size, "apps", name+"."+ext)); src != nil {
					return src
				}
			}
		}
	}
	for _, base := range []string{"/usr/share/pixmaps", "/usr/local/share/pixmaps"} {
		for _, ext := range []string{"png", "svg"} {
			if src := iconFromFile(filepath.Join(base, name+"."+ext)); src != nil {
				return src
			}
		}
	}
	return nil
}
