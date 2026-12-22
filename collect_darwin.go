//go:build darwin

package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

// ---- Mach and libproc, through purego: no cgo, no subprocesses for the hot path.

const (
	hostVMInfo64     = 4
	hostCPUInfo      = 3
	processorCPUInfo = 2
	cpuLoadInfoCount = 4
	procAllPids      = 1
	procPIDTBSDInfo  = 3
	procPIDTaskInfo  = 4
	procPIDPath      = 2
)

type vmStatistics64 struct {
	FreeCount, ActiveCount, InactiveCount, WireCount                                          uint32
	ZeroFillCount, Reactivations, Pageins, Pageouts, Faults, CowFaults, Lookups, Hits, Purges uint64
	PurgeableCount, SpeculativeCount                                                          uint32
	Decompressions, Compressions, Swapins, Swapouts                                           uint64
	CompressorPageCount, ThrottledCount, ExternalPageCount, InternalPageCount                 uint32
	TotalUncompressedPagesInCompressor                                                        uint64
}

type machTimebaseInfo struct{ Numer, Denom uint32 }

type procTaskInfo struct {
	VirtualSize, ResidentSize          uint64
	TotalUser, TotalSystem             uint64
	ThreadsUser, ThreadsSystem         uint64
	Policy, Faults, Pageins, CowFaults int32
	MessagesSent, MessagesReceived     int32
	SyscallsMach, SyscallsUnix, Csw    int32
	Threadnum, Numrunning, Priority    int32
}

type procBSDInfo struct {
	Flags, Status, XStatus uint32
	PID, PPID              uint32
	UID, GID, RUID, RGID   uint32
	SVUID, SVGID, Rfu1     uint32
	Comm                   [16]byte
	Name                   [32]byte
	NFiles, PGID, PJobc    uint32
	ETdev, ETpgid          uint32
	Nice                   int32
	StartSec, StartUsec    uint64
}

var (
	machOnce     sync.Once
	machErr      error
	machHost     func() uint32
	machPageSize func(uint32, *uintptr) int32
	hostStats64  func(uint32, int32, unsafe.Pointer, *uint32) int32
	hostProcInfo func(uint32, int32, *uint32, *unsafe.Pointer, *uint32) int32
	vmDealloc    func(uint32, uintptr, uintptr) int32
	machTimebase func(*machTimebaseInfo) int32
	machTaskSelf func() uint32
	machTaskPort uint32
	timeScale    float64

	procListPids func(uint32, uint32, unsafe.Pointer, int32) int32
	procPidinfo  func(int32, int32, uint64, unsafe.Pointer, int32) int32
	procPidpath  func(int32, unsafe.Pointer, uint32) int32
	procName     func(int32, unsafe.Pointer, uint32) int32
)

func loadMach() {
	machOnce.Do(func() {
		lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY)
		if err != nil {
			machErr = err
			return
		}
		purego.RegisterLibFunc(&machHost, lib, "mach_host_self")
		purego.RegisterLibFunc(&machPageSize, lib, "host_page_size")
		purego.RegisterLibFunc(&hostStats64, lib, "host_statistics64")
		purego.RegisterLibFunc(&hostProcInfo, lib, "host_processor_info")
		purego.RegisterLibFunc(&vmDealloc, lib, "vm_deallocate")
		purego.RegisterLibFunc(&machTimebase, lib, "mach_timebase_info")
		purego.RegisterLibFunc(&machTaskSelf, lib, "mach_task_self")
		purego.RegisterLibFunc(&procListPids, lib, "proc_listpids")
		purego.RegisterLibFunc(&procPidinfo, lib, "proc_pidinfo")
		purego.RegisterLibFunc(&procPidpath, lib, "proc_pidpath")
		purego.RegisterLibFunc(&procName, lib, "proc_name")
		if machTaskSelf != nil {
			machTaskPort = machTaskSelf()
		}
		var tb machTimebaseInfo
		if machTimebase != nil && machTimebase(&tb) == 0 && tb.Denom != 0 {
			timeScale = float64(tb.Numer) / float64(tb.Denom)
		}
		if timeScale == 0 {
			timeScale = 1
		}
	})
}

type darwinCollector struct {
	prevCPU     []cpuTicks
	prevDiskR   uint64
	prevDiskW   uint64
	prevNet     map[string][2]uint64
	prevProcs   map[int32]procSample
	prevPageIn  uint64
	prevPageOut uint64
	pageSize    uintptr
	hostName    string
	model       string
	volName     string
	userNames   map[uint32]string
	lastSample  time.Time
	dt          float64
	hostInfo    HostInfo
	hostReady   bool
	netElapsed  float64
	netCache    NetStats
	netReady    bool
	netAt       time.Time
	diskCache   DiskStats
	diskReady   bool
	diskFullAt  time.Time
	procNames   map[int32]procID

	// The slow sources, refreshed less often than the sample.
	gpuCache  GPUStats
	gpuAt     time.Time
	battCache BatteryStats
	battAt    time.Time
	diskRead  float64
	diskWrite float64
	diskAt    time.Time
}

func newCollector() *darwinCollector {
	loadMach()
	c := &darwinCollector{
		prevNet:   map[string][2]uint64{},
		prevProcs: map[int32]procSample{},
		userNames: map[uint32]string{},
	}
	if machErr == nil && machHost != nil {
		var ps uintptr
		if machPageSize(machHost(), &ps) == 0 {
			c.pageSize = ps
		}
	}
	if c.pageSize == 0 {
		c.pageSize = 4096
	}
	c.hostName, _ = os.Hostname()
	c.model = sysctlString("hw.model")
	if v := volumeName(); v != "" {
		c.volName = v
	}
	return c
}

func sysctlString(name string) string {
	s, err := unix.Sysctl(name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(s)
}

func sysctlU64(name string) uint64 {
	v, err := unix.SysctlUint64(name)
	if err != nil {
		return 0
	}
	return v
}

func sysctlU32(name string) uint32 {
	v, err := unix.SysctlUint32(name)
	if err != nil {
		return 0
	}
	return v
}

func loadAvg() (float64, float64, float64) {
	raw, err := unix.SysctlRaw("vm.loadavg")
	if err != nil || len(raw) < 20 {
		return 0, 0, 0
	}
	fscale := float64(*(*uint32)(unsafe.Pointer(&raw[16])))
	if fscale == 0 {
		fscale = 2048
	}
	a := float64(*(*uint32)(unsafe.Pointer(&raw[0]))) / fscale
	b := float64(*(*uint32)(unsafe.Pointer(&raw[4]))) / fscale
	d := float64(*(*uint32)(unsafe.Pointer(&raw[8]))) / fscale
	return a, b, d
}

func volumeName() string {
	out, err := exec.Command("/usr/sbin/diskutil", "info", "/").Output()
	if err != nil {
		return ""
	}
	re := regexp.MustCompile(`(?m)^\s*Volume Name:\s*(.+)$`)
	if m := re.FindSubmatch(out); m != nil {
		return strings.TrimSpace(string(m[1]))
	}
	return ""
}

func (c *darwinCollector) Sample(prev *Sample) Sample {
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
	if time.Since(c.diskFullAt) >= 5*time.Second {
		c.diskCache = c.disk()
		c.diskFullAt = time.Now()
	}
	s.Disk = c.diskCache
	if time.Since(c.netAt) >= 2*time.Second {
		c.netElapsed = time.Since(c.netAt).Seconds()
		if c.netElapsed <= 0 || c.netElapsed > 10 {
			c.netElapsed = 2
		}
		c.netCache = c.net()
		c.netAt = time.Now()
	}
	s.Net = c.netCache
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

// host returns the machine's details: everything but the uptime is read
// once, as sysctls cost more than the rest of a sample together.
func (c *darwinCollector) host() HostInfo {
	if !c.hostReady {
		h := HostInfo{
			Name:     c.hostName,
			Model:    c.model,
			OS:       "macOS " + sysctlString("kern.osproductversion"),
			Arch:     runtime.GOARCH,
			CPUBrand: sysctlString("machdep.cpu.brand_string"),
			Cores:    int(sysctlU32("hw.physicalcpu")),
			Threads:  int(sysctlU32("hw.logicalcpu")),
			MemTotal: sysctlU64("hw.memsize"),
		}
		if h.CPUBrand == "" {
			h.CPUBrand = c.model
		}
		c.hostInfo = h
		c.hostReady = true
	}
	h := c.hostInfo
	if boot, _ := unix.SysctlTimeval("kern.boottime"); boot != nil {
		h.Uptime = time.Since(time.Unix(boot.Sec, int64(boot.Usec)*1000))
	}
	return h
}

func (c *darwinCollector) cpu() CPUStats {
	st := CPUStats{PerfN: int(sysctlU32("hw.perflevel0.logicalcpu"))}
	st.Load1, st.Load5, st.Load15 = loadAvg()
	if machErr != nil {
		return st
	}
	var count uint32
	var info unsafe.Pointer
	var infoCount uint32
	if hostProcInfo(machHost(), processorCPUInfo, &count, &info, &infoCount) != 0 || info == nil {
		return st
	}
	defer func() {
		if vmDealloc != nil && machTaskPort != 0 && info != nil {
			vmDealloc(machTaskPort, uintptr(info), uintptr(infoCount)*4)
		}
	}()
	raw := unsafe.Slice((*uint32)(info), int(infoCount))
	n := int(count)
	if n == 0 || len(raw) < n*cpuLoadInfoCount {
		return st
	}
	cur := make([]cpuTicks, n)
	for i := 0; i < n; i++ {
		b := raw[i*cpuLoadInfoCount:]
		cur[i] = cpuTicks{user: uint64(b[0]), system: uint64(b[1]), idle: uint64(b[2]), nice: uint64(b[3])}
	}
	if len(c.prevCPU) == n {
		var du, ds, di, dn float64
		st.PerCore = make([]float64, n)
		for i := 0; i < n; i++ {
			u := float64(cur[i].user - c.prevCPU[i].user)
			s := float64(cur[i].system - c.prevCPU[i].system)
			id := float64(cur[i].idle - c.prevCPU[i].idle)
			ni := float64(cur[i].nice - c.prevCPU[i].nice)
			total := u + s + id + ni
			if total > 0 {
				st.PerCore[i] = clamp((u+s+ni)/total*100, 0, 100)
			}
			du += u
			ds += s
			di += id
			dn += ni
		}
		if total := du + ds + di + dn; total > 0 {
			st.User = clamp(du/total*100, 0, 100)
			st.System = clamp(ds/total*100, 0, 100)
			st.Total = clamp((du+ds+dn)/total*100, 0, 100)
		}
	}
	c.prevCPU = cur
	if st.Total == 0 && len(c.prevCPU) > 0 {
		st.Total = 0
	}
	return st
}

func (c *darwinCollector) mem() MemStats {
	m := MemStats{Total: sysctlU64("hw.memsize")}
	if machErr != nil || hostStats64 == nil {
		return m
	}
	var st vmStatistics64
	count := uint32(unsafe.Sizeof(st) / 4)
	if hostStats64(machHost(), hostVMInfo64, unsafe.Pointer(&st), &count) != 0 {
		return m
	}
	page := uint64(c.pageSize)
	m.Wired = uint64(st.WireCount) * page
	m.Compressed = uint64(st.CompressorPageCount) * page
	m.Cached = (uint64(st.InactiveCount) + uint64(st.SpeculativeCount)) * page
	m.Free = uint64(st.FreeCount) * page
	internal := uint64(st.InternalPageCount) * page
	if internal > m.Compressed {
		m.App = internal - m.Compressed
	}
	m.Used = m.App + m.Wired + m.Compressed
	if m.Used > m.Total {
		m.Used = m.Total
	}
	m.Pressure = clamp(float64(m.Used)/float64(max(m.Total, 1))*100, 0, 100)
	m.PressureLevel = int(sysctlU32("kern.memorystatus_vm_pressure_level"))
	if m.PressureLevel == 0 {
		m.PressureLevel = 1
	}
	if swap := sysctlString("vm.swapusage"); swap != "" {
		m.SwapTotal = parseSwapField(swap, "total")
		m.SwapUsed = parseSwapField(swap, "used")
	}
	pi := uint64(st.Pageins)
	po := uint64(st.Pageouts)
	if c.prevPageIn > 0 {
		m.PageInRate = float64(pi-c.prevPageIn) / c.dt
	}
	_ = po
	c.prevPageIn = pi
	c.prevPageOut = po
	return m
}

var swapRe = regexp.MustCompile(`(\w+)\s*=\s*([\d.]+)([KMG])`)

func parseSwapField(s, key string) uint64 {
	for _, m := range swapRe.FindAllStringSubmatch(s, -1) {
		if m[1] != key {
			continue
		}
		v, _ := strconv.ParseFloat(m[2], 64)
		switch m[3] {
		case "K":
			v *= 1 << 10
		case "M":
			v *= 1 << 20
		case "G":
			v *= 1 << 30
		}
		return uint64(v)
	}
	return 0
}

func (c *darwinCollector) disk() DiskStats {
	var d DiskStats
	n, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err == nil && n > 0 {
		buf := make([]unix.Statfs_t, n)
		n, err = unix.Getfsstat(buf, unix.MNT_NOWAIT)
		if err == nil {
			seen := map[string]bool{}
			for i := 0; i < n; i++ {
				st := &buf[i]
				mount := cstr(st.Mntonname[:])
				fs := cstr(st.Fstypename[:])
				dev := cstr(st.Mntfromname[:])
				if fs == "devfs" || fs == "autofs" || st.Flags&unix.MNT_LOCAL == 0 {
					continue
				}
				if mount != "/" && !strings.HasPrefix(mount, "/Volumes/") {
					continue
				}
				if seen[dev] {
					continue
				}
				seen[dev] = true
				total := st.Blocks * uint64(st.Bsize)
				if total == 0 {
					continue
				}
				name := filepath.Base(mount)
				if mount == "/" {
					name = c.volName
					if name == "" {
						name = "Macintosh HD"
					}
				}
				d.Volumes = append(d.Volumes, Disk{
					Name: name, Mount: mount, FS: fs, Device: dev,
					Total: total, Free: st.Bavail * uint64(st.Bsize),
					Internal: mount == "/",
				})
			}
		}
	}
	sort.Slice(d.Volumes, func(i, j int) bool {
		if d.Volumes[i].Internal != d.Volumes[j].Internal {
			return d.Volumes[i].Internal
		}
		return d.Volumes[i].Name < d.Volumes[j].Name
	})
	if elapsed := time.Since(c.diskAt); elapsed >= 2*time.Second {
		read, write := c.diskIO()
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

var (
	diskReadRe  = regexp.MustCompile(`"Bytes \(Read\)"=(\d+)`)
	diskWriteRe = regexp.MustCompile(`"Bytes \(Write\)"=(\d+)`)
)

func (c *darwinCollector) diskIO() (uint64, uint64) {
	out, err := exec.Command("/usr/sbin/ioreg", "-r", "-c", "IOBlockStorageDriver", "-k", "Statistics").Output()
	if err != nil {
		return 0, 0
	}
	var read, write uint64
	for _, m := range diskReadRe.FindAllSubmatch(out, -1) {
		v, _ := strconv.ParseUint(string(m[1]), 10, 64)
		read += v
	}
	for _, m := range diskWriteRe.FindAllSubmatch(out, -1) {
		v, _ := strconv.ParseUint(string(m[1]), 10, 64)
		write += v
	}
	return read, write
}

func (c *darwinCollector) net() NetStats {
	var n NetStats
	counters := map[string][2]uint64{}
	out, err := exec.Command("/usr/sbin/netstat", "-ibn").Output()
	if err == nil {
		sc := bufio.NewScanner(strings.NewReader(string(out)))
		first := true
		for sc.Scan() {
			if first {
				first = false
				continue
			}
			f := strings.Fields(sc.Text())
			if len(f) < 10 || !strings.HasPrefix(f[2], "<Link#") {
				continue
			}
			name := strings.TrimSuffix(f[0], "*")
			ib, _ := strconv.ParseUint(f[6], 10, 64)
			ob, _ := strconv.ParseUint(f[9], 10, 64)
			counters[name] = [2]uint64{ib, ob}
		}
	}
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		name := ifc.Name
		if skipIface(name) {
			continue
		}
		cur, ok := counters[name]
		if !ok {
			continue
		}
		ni := NetInterface{Name: name, MAC: ifc.HardwareAddr.String(), Up: ifc.Flags&net.FlagUp != 0}
		if prev, ok := c.prevNet[name]; ok {
			if cur[0] >= prev[0] {
				ni.DownBps = float64(cur[0] - prev[0])
			}
			if cur[1] >= prev[1] {
				ni.UpBps = float64(cur[1] - prev[1])
			}
		}
		ni.Recv, ni.Sent = cur[0], cur[1]
		if cur[0] == 0 && cur[1] == 0 {
			continue
		}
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
	if c.prevNet != nil {
		el := c.netElapsed
		if el <= 0 {
			el = c.dt
		}
		n.DownBps /= el
		n.UpBps /= el
		for i := range n.Ifaces {
			n.Ifaces[i].DownBps /= el
			n.Ifaces[i].UpBps /= el
		}
	}
	n.HasIO = n.RecvTotal > 0 || n.SentTotal > 0
	c.prevNet = counters
	sort.Slice(n.Ifaces, func(i, j int) bool {
		return n.Ifaces[i].DownBps+n.Ifaces[i].UpBps > n.Ifaces[j].DownBps+n.Ifaces[j].UpBps
	})
	return n
}

func skipIface(name string) bool {
	for _, p := range []string{"lo", "gif", "stf", "awdl", "llw", "utun", "bridge", "anpi", "ap", "vmenet"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

var (
	gpuUtilRe  = regexp.MustCompile(`"Device Utilization %"=(\d+)`)
	gpuRendRe  = regexp.MustCompile(`"Renderer Utilization %"=(\d+)`)
	gpuTilerRe = regexp.MustCompile(`"Tiler Utilization %"=(\d+)`)
	gpuMemRe   = regexp.MustCompile(`"In use system memory"=(\d+)`)
	gpuModelRe = regexp.MustCompile(`"model" = "([^"]+)"`)
	gpuCoresRe = regexp.MustCompile(`"gpu-core-count"\s*=\s*(\d+)`)
)

func (c *darwinCollector) gpu() GPUStats {
	var g GPUStats
	out, err := exec.Command("/usr/sbin/ioreg", "-r", "-d", "1", "-c", "IOAccelerator").Output()
	if err != nil {
		return g
	}
	txt := string(out)
	g.Name = firstMatch(gpuModelRe, txt)
	g.Util = parseFloat(firstMatch(gpuUtilRe, txt))
	g.Renderer = parseFloat(firstMatch(gpuRendRe, txt))
	g.Tiler = parseFloat(firstMatch(gpuTilerRe, txt))
	g.MemUsed = parseU64(firstMatch(gpuMemRe, txt))
	g.Cores = int(parseU64(firstMatch(gpuCoresRe, txt)))
	g.MemTotal = sysctlU64("hw.memsize")
	g.Available = g.Name != ""
	return g
}

func firstMatch(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

func (c *darwinCollector) battery() BatteryStats {
	var b BatteryStats
	out, err := exec.Command("/usr/bin/pmset", "-g", "batt").Output()
	if err != nil {
		return b
	}
	txt := string(out)
	b.Present = strings.Contains(txt, "InternalBattery")
	if !b.Present {
		return b
	}
	b.OnAC = strings.Contains(txt, "AC Power")
	b.Charging = strings.Contains(txt, "charging") && !strings.Contains(txt, "not charging")
	if m := regexp.MustCompile(`(\d+)%`).FindStringSubmatch(txt); m != nil {
		b.Percent = parseFloat(m[1])
	}
	if m := regexp.MustCompile(`(\d+:\d+) remaining`).FindStringSubmatch(txt); m != nil {
		b.TimeLeft = m[1]
	}
	io, err := exec.Command("/usr/sbin/ioreg", "-rn", "AppleSmartBattery").Output()
	if err == nil {
		s := string(io)
		b.Cycles = int(parseU64(firstMatch(regexp.MustCompile(`"CycleCount" = (\d+)`), s)))
		design := parseU64(firstMatch(regexp.MustCompile(`"DesignCapacity" = (\d+)`), s))
		raw := parseU64(firstMatch(regexp.MustCompile(`"AppleRawMaxCapacity" = (\d+)`), s))
		b.Design = design
		b.Capacity = raw
		if design > 0 && raw > 0 {
			b.Health = clamp(float64(raw)/float64(design)*100, 0, 100)
		}
		if t := parseFloat(firstMatch(regexp.MustCompile(`"Temperature" = (\d+)`), s)); t > 0 {
			b.TempC = t/10 - 273.15
		}
		b.Watts = parseFloat(firstMatch(regexp.MustCompile(`"Watts"=(\d+)`), s))
	}
	if b.Health == 0 && b.Capacity == 0 {
		b.Health = 100
	}
	return b
}

func (c *darwinCollector) procs() []Proc {
	if machErr != nil || procListPids == nil {
		return nil
	}
	need := procListPids(procAllPids, 0, nil, 0)
	if need <= 0 {
		return nil
	}
	buf := make([]int32, int(need)/4+16)
	got := procListPids(procAllPids, 0, unsafe.Pointer(&buf[0]), int32(len(buf)*4))
	if got <= 0 {
		return nil
	}
	n := int(got) / 4
	now := time.Now()
	next := make(map[int32]procSample, n)
	procs := make([]Proc, 0, n)
	var nameBuf [256]byte
	var pathBuf [4096]byte
	for i := 0; i < n; i++ {
		pid := buf[i]
		if pid <= 0 {
			continue
		}
		var ti procTaskInfo
		okTask := procPidinfo(pid, procPIDTaskInfo, 0, unsafe.Pointer(&ti), int32(unsafe.Sizeof(ti))) > 0
		var bi procBSDInfo
		okBSD := procPidinfo(pid, procPIDTBSDInfo, 0, unsafe.Pointer(&bi), int32(unsafe.Sizeof(bi))) > 0
		id, seen := c.procNames[pid]
		if !seen {
			if l := procName(pid, unsafe.Pointer(&nameBuf[0]), uint32(len(nameBuf))); l > 0 {
				id.name = string(nameBuf[:l])
			}
			if l := procPidpath(pid, unsafe.Pointer(&pathBuf[0]), uint32(len(pathBuf))); l > 0 {
				id.path = string(pathBuf[:l])
			}
			if c.procNames == nil {
				c.procNames = make(map[int32]procID, n)
			}
			c.procNames[pid] = id
		}
		name, path := id.name, id.path
		if name == "" {
			name = filepath.Base(path)
		}
		if name == "" && okBSD {
			name = cstr(bi.Name[:])
		}
		if name == "" {
			name = fmt.Sprintf("pid %d", pid)
		}
		p := Proc{PID: pid, Name: name, Path: path}
		if okBSD {
			p.PPID = int32(bi.PPID)
			p.User = c.userName(bi.UID)
			p.State = stateName(bi.Status)
			p.Start = time.Unix(int64(bi.StartSec), int64(bi.StartUsec)*1000)
		}
		if okTask {
			p.Mem = ti.ResidentSize
			p.Threads = int(ti.Threadnum)
			total := ti.TotalUser + ti.TotalSystem
			p.CPUTime = time.Duration(float64(total) * timeScale)
			if prev, ok := c.prevProcs[pid]; ok && now.After(prev.at) {
				d := now.Sub(prev.at).Seconds()
				if total >= prev.cpu && d > 0 {
					p.CPU = float64(total-prev.cpu) * timeScale / 1e9 / d * 100
				}
			}
			next[pid] = procSample{cpu: total, at: now}
		}
		procs = append(procs, p)
	}
	c.prevProcs = next
	if len(c.procNames) > len(next)*2 {
		// Processes come and go: forget the ones gone from the list.
		live := make(map[int32]procID, len(next))
		for pid := range next {
			if id, ok := c.procNames[pid]; ok {
				live[pid] = id
			}
		}
		c.procNames = live
	}
	return procs
}

func stateName(status uint32) string {
	switch status {
	case 1:
		return "idle"
	case 2:
		return "running"
	case 3:
		return "sleeping"
	case 4:
		return "stopped"
	case 5:
		return "zombie"
	}
	return "sleeping"
}

func (c *darwinCollector) userName(uid uint32) string {
	if n, ok := c.userNames[uid]; ok {
		return n
	}
	name := ""
	if out, err := exec.Command("/usr/bin/id", "-nu", strconv.Itoa(int(uid))).Output(); err == nil {
		name = strings.TrimSpace(string(out))
	}
	if name == "" {
		name = strconv.Itoa(int(uid))
	}
	c.userNames[uid] = name
	return name
}

func cstr(b []byte) string {
	for i, v := range b {
		if v == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

// ---- Software: the .app bundles the user can remove.

func listSoftware() ([]Software, error) {
	dirs := []string{"/Applications", "/System/Applications", filepath.Join(homeDir(), "Applications")}
	type item struct {
		path, name, source string
	}
	var items []item
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || !strings.HasSuffix(e.Name(), ".app") {
				continue
			}
			source := "app"
			if strings.HasPrefix(dir, "/System/") {
				source = "system"
			}
			items = append(items, item{filepath.Join(dir, e.Name()), strings.TrimSuffix(e.Name(), ".app"), source})
		}
	}
	apps := make([]Software, len(items))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i := range items {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			it := items[i]
			name, version, bundle, size, icon := readAppInfo(it.path, it.source == "system")
			if name == "" {
				name = it.name
			}
			apps[i] = Software{
				ID: bundle, Name: name, Version: version, Path: it.path,
				Source: it.source, Size: size, Icon: iconSource(icon),
			}
		}(i)
	}
	wg.Wait()
	sort.Slice(apps, func(i, j int) bool { return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name) })
	// The decoded icons are gone: hand the pages back rather than keep a
	// heap twice the list's size for the life of the app.
	debug.FreeOSMemory()
	return apps, nil
}

func readAppInfo(path string, system bool) (name, version, bundle string, size uint64, icon image.Image) {
	plist := filepath.Join(path, "Contents", "Info.plist")
	iconName := ""
	out, err := exec.Command("/usr/bin/plutil", "-convert", "json", "-o", "-", plist).Output()
	if err == nil {
		name = jsonString(out, "CFBundleDisplayName")
		if name == "" {
			name = jsonString(out, "CFBundleName")
		}
		version = jsonString(out, "CFBundleShortVersionString")
		if version == "" {
			version = jsonString(out, "CFBundleVersion")
		}
		bundle = jsonString(out, "CFBundleIdentifier")
		iconName = jsonString(out, "CFBundleIconFile")
	}
	icon = loadICNS(findICNS(path, iconName))
	if isBlankIcon(icon) {
		icon = nil
	}
	if system {
		return
	}
	if du, err := exec.Command("/usr/bin/du", "-sk", path).Output(); err == nil {
		f := strings.Fields(string(du))
		if len(f) > 0 {
			kb, _ := strconv.ParseUint(f[0], 10, 64)
			size = kb * 1024
		}
	}
	return
}

// findICNS names the bundle's icon file, preferring the one Info.plist names
// and then AppIcon.icns or icon.icns.
func findICNS(app, name string) string {
	res := filepath.Join(app, "Contents", "Resources")
	if name != "" {
		if !strings.HasSuffix(strings.ToLower(name), ".icns") {
			name += ".icns"
		}
		p := filepath.Join(res, name)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	entries, err := os.ReadDir(res)
	if err != nil {
		return ""
	}
	fallback := ""
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".icns") {
			continue
		}
		p := filepath.Join(res, e.Name())
		if strings.EqualFold(e.Name(), "AppIcon.icns") || strings.EqualFold(e.Name(), "icon.icns") {
			return p
		}
		if fallback == "" {
			fallback = p
		}
	}
	return fallback
}

// loadICNS decodes the largest PNG in an .icns file; older icons that hold
// only raw or JPEG 2000 bitmaps go through sips.
func loadICNS(path string) image.Image {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	if p := icnsPNG(data); p != nil {
		if img, err := png.Decode(bytes.NewReader(p)); err == nil {
			return img
		}
	}
	tmp := filepath.Join(os.TempDir(), fmt.Sprintf("clm-icns-%d.png", time.Now().UnixNano()))
	defer os.Remove(tmp)
	if exec.Command("/usr/bin/sips", "-s", "format", "png", "-Z", "64", path, "--out", tmp).Run() == nil {
		if f, err := os.Open(tmp); err == nil {
			img, err := png.Decode(f)
			f.Close()
			if err == nil {
				return img
			}
		}
	}
	return nil
}

// icnsPNG returns the PNG payload of an .icns container closest to 128
// pixels: the icons show at 20 points, so decoding the 1024 one would cost
// 64 times the memory for nothing.
func icnsPNG(data []byte) []byte {
	if len(data) < 8 || string(data[:4]) != "icns" {
		return nil
	}
	total := int(binary.BigEndian.Uint32(data[4:8]))
	if total > len(data) {
		total = len(data)
	}
	var best []byte
	bestScore := 1 << 30
	off := 8
	for off+8 <= total {
		size := int(binary.BigEndian.Uint32(data[off+4 : off+8]))
		if size < 8 || off+size > total {
			break
		}
		payload := data[off+8 : off+size]
		if len(payload) > 8 && bytes.HasPrefix(payload, []byte("\x89PNG\r\n\x1a\n")) {
			w, h := pngSize(payload)
			side := max(w, h)
			if side == 0 {
				off += size
				continue
			}
			score := side - 128
			if score < 0 {
				score = -score * 2 // prefer larger over smaller, not by much
			}
			if best == nil || score < bestScore {
				best, bestScore = payload, score
			}
		}
		off += size
	}
	return best
}

// pngSize reads a PNG's width and height from its header.
func pngSize(p []byte) (int, int) {
	if len(p) < 24 || string(p[12:16]) != "IHDR" {
		return 0, 0
	}
	return int(binary.BigEndian.Uint32(p[16:20])), int(binary.BigEndian.Uint32(p[20:24]))
}

func jsonString(data []byte, key string) string {
	re := regexp.MustCompile(`"` + regexp.QuoteMeta(key) + `"\s*:\s*"([^"]*)"`)
	if m := re.FindSubmatch(data); m != nil {
		return string(m[1])
	}
	return ""
}

func uninstallSoftware(s Software) error {
	if !strings.HasSuffix(s.Path, ".app") {
		return fmt.Errorf("not an app bundle")
	}
	if strings.HasPrefix(s.Path, "/System/") {
		return fmt.Errorf("system apps cannot be removed")
	}
	trash := filepath.Join(homeDir(), ".Trash")
	dst := filepath.Join(trash, filepath.Base(s.Path))
	if _, err := os.Stat(dst); err == nil {
		base := strings.TrimSuffix(filepath.Base(s.Path), ".app")
		dst = filepath.Join(trash, fmt.Sprintf("%s %d.app", base, time.Now().Unix()))
	}
	return os.Rename(s.Path, dst)
}

// ---- Connections: lsof, parsed by field.

func listConnections() ([]Connection, error) {
	out, err := exec.Command("/usr/sbin/lsof", "-nP", "-iTCP", "-sTCP:ESTABLISHED", "-F", "pcnT").Output()
	if err != nil {
		return nil, err
	}
	var conns []Connection
	var pid int32
	var command string
	for _, line := range strings.Split(string(out), "\n") {
		if len(line) < 2 {
			continue
		}
		switch line[0] {
		case 'p':
			v, _ := strconv.ParseInt(line[1:], 10, 32)
			pid = int32(v)
			command = ""
		case 'c':
			command = line[1:]
		case 'n':
			name := line[1:]
			local, remote, ok := strings.Cut(name, "->")
			if !ok {
				continue
			}
			conns = append(conns, Connection{
				Proto: "TCP", Local: local, Remote: remote,
				State: "ESTABLISHED", PID: pid, Process: command,
			})
		}
	}
	return conns, nil
}

func killProcess(pid int32, force bool) error {
	sig := syscall.SIGTERM
	if force {
		sig = syscall.SIGKILL
	}
	return syscall.Kill(int(pid), sig)
}

func revealPath(path string) error {
	return exec.Command("/usr/bin/open", "-R", path).Start()
}

// Profiling counters, printed by the CLM_SELF hook.
var (
	profHost, profCPU, profMem, profDisk, profNet, profProcs timingSum
)

type timingSum struct{ n int64; d time.Duration }

func (t *timingSum) Add(d time.Duration) { t.n++; t.d += d }
func (t *timingSum) String() string {
	if t.n == 0 {
		return "0"
	}
	return fmt.Sprintf("%.2fms/n=%d", float64(t.d.Microseconds())/1000/float64(t.n), t.n)
}

// procID is a process's name and path, which stay as they are for as long
// as the pid lives: reading them again every sample costs more than the
// rest of the scan.
type procID struct {
	name, path string
}

// appDetailFor reads what the details sheet shows of an app: its plist, the
// bundle's dates, and how much room it takes.
func appDetailFor(sw Software) appDetail {
	d := appDetail{Bundle: sw.ID, Version: sw.Version, Path: sw.Path, Size: sw.Size}
	plist := filepath.Join(sw.Path, "Contents", "Info.plist")
	if out, err := exec.Command("/usr/bin/plutil", "-convert", "json", "-o", "-", plist).Output(); err == nil {
		d.MinOS = jsonString(out, "LSMinimumSystemVersion")
		if kind := jsonString(out, "LSApplicationCategoryType"); kind != "" {
			d.Kind = categoryName(kind)
		}
	}
	if d.Size == 0 {
		if out, err := exec.Command("/usr/bin/du", "-sk", sw.Path).Output(); err == nil {
			f := strings.Fields(string(out))
			if len(f) > 0 {
				if kb, err := strconv.ParseUint(f[0], 10, 64); err == nil {
					d.Size = kb * 1024
				}
			}
		}
	}
	// The bundle's creation date is when it was installed; some volumes
	// record none and answer 1980, where its last update says more.
	var st unix.Stat_t
	if err := unix.Stat(sw.Path, &st); err == nil {
		d.Installed = time.Unix(st.Btim.Sec, 0)
		if d.Installed.Year() <= 2001 {
			d.Installed = time.Unix(st.Mtim.Sec, 0)
		}
	}
	if out, err := exec.Command("/usr/bin/mdls", "-raw", "-name", "kMDItemLastUsedDate", sw.Path).Output(); err == nil {
		if v := strings.TrimSpace(string(out)); v != "" && v != "(null)" {
			if t, err := time.Parse("2006-01-02 15:04:05 -0700", v); err == nil {
				d.LastUsed = t
			}
		}
	}
	return d
}

// categoryName turns a plist category into what the sheet shows.
func categoryName(cat string) string {
	if i := strings.LastIndexByte(cat, '.'); i >= 0 {
		cat = cat[i+1:]
	}
	switch cat {
	case "public.app-category.developer-tools":
		return "Developer Tools"
	case "public.app-category.productivity":
		return "Productivity"
	case "public.app-category.utilities":
		return "Utilities"
	}
	return ""
}
