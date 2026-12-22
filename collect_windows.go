//go:build windows

package main

import (
	"fmt"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	psapi    = windows.NewLazySystemDLL("psapi.dll")
	iphlpapi = windows.NewLazySystemDLL("iphlpapi.dll")
	ntdll    = windows.NewLazySystemDLL("ntdll.dll")

	procGetSystemTimes           = kernel32.NewProc("GetSystemTimes")
	procGlobalMemoryStatusEx     = kernel32.NewProc("GlobalMemoryStatusEx")
	procGetTickCount64           = kernel32.NewProc("GetTickCount64")
	procGetSystemPowerStatus     = kernel32.NewProc("GetSystemPowerStatus")
	procGetDriveType             = kernel32.NewProc("GetDriveTypeW")
	procGetProcessMemoryInfo     = psapi.NewProc("GetProcessMemoryInfo")
	procGetIfTable               = iphlpapi.NewProc("GetIfTable")
	procNtQuerySystemInformation = ntdll.NewProc("NtQuerySystemInformation")
)

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

type systemPowerStatus struct {
	ACLineStatus        byte
	BatteryFlag         byte
	BatteryLifePercent  byte
	SystemStatusFlag    byte
	BatteryLifeTime     uint32
	BatteryFullLifeTime uint32
}

type processorPerf struct {
	IdleTime, KernelTime, UserTime, DpcTime, InterruptTime int64
	InterruptCount                                         uint32
}

type processMemoryCounters struct {
	Cb                      uint32
	PageFaultCount          uint32
	PeakWorkingSetSize      uintptr
	WorkingSetSize          uintptr
	QuotaPeakPagedPoolUsage uintptr
	QuotaPagedPoolUsage     uintptr
	PeakNonPagedPoolUsage   uintptr
	NonPagedPoolUsage       uintptr
	PagefileUsage           uintptr
	PeakPagefileUsage       uintptr
}

type mibIfRow struct {
	Name            [256]uint16
	Index           uint32
	Type            uint32
	Mtu             uint32
	Speed           uint32
	PhysAddrLen     uint32
	PhysAddr        [8]byte
	AdminStatus     uint32
	OperStatus      uint32
	LastChange      uint32
	InOctets        uint32
	InUcastPkts     uint32
	InNUcastPkts    uint32
	InDiscards      uint32
	InErrors        uint32
	InUnknownProtos uint32
	OutOctets       uint32
	OutUcastPkts    uint32
	OutNUcastPkts   uint32
	OutDiscards     uint32
	OutErrors       uint32
	OutQLen         uint32
	DescrLen        uint32
	Descr           [256]byte
}

type winCollector struct {
	prevCPU    []cpuTicks
	prevNet    map[string][2]uint64
	prevProcs  map[uint32]procSample
	lastSample time.Time
	dt         float64
	hostName   string
	model      string
	osName     string
	cpuBrand   string
	memTotal   uint64
	cores      int
	gpuName    string
	gpuOnce    sync.Once
	battCache  BatteryStats
	battAt     time.Time
}

func newCollector() *winCollector {
	c := &winCollector{
		prevNet:   map[string][2]uint64{},
		prevProcs: map[uint32]procSample{},
	}
	if n, err := windows.ComputerName(); err == nil {
		c.hostName = n
	}
	c.model = regString(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\BIOS`, "SystemProductName")
	c.cpuBrand = regString(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString")
	product := regString(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, "ProductName")
	display := regString(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, "DisplayVersion")
	build := regString(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, "CurrentBuild")
	c.osName = strings.TrimSpace(product + " " + display + " (build " + build + ")")
	c.cores = runtimeCores()
	var ms memoryStatusEx
	ms.Length = uint32(unsafe.Sizeof(ms))
	if r, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&ms))); r != 0 {
		c.memTotal = ms.TotalPhys
	}
	return c
}

func regString(root registry.Key, path, name string) string {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}
	return v
}

func runtimeCores() int {
	n := runtime.NumCPU()
	buf := make([]byte, n*int(unsafe.Sizeof(processorPerf{})))
	var ret uint32
	if r, _, _ := procNtQuerySystemInformation.Call(8, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&ret))); r == 0 {
		if c := int(ret) / int(unsafe.Sizeof(processorPerf{})); c > 0 {
			return c
		}
	}
	return n
}

func (c *winCollector) Sample(prev *Sample) Sample {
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
	s.GPU = c.gpu()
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

func (c *winCollector) host() HostInfo {
	ms := uint64(0)
	if v, _, _ := procGetTickCount64.Call(); v > 0 {
		ms = uint64(v)
	}
	return HostInfo{
		Name: c.hostName, Model: c.model, OS: c.osName, Arch: runtime.GOARCH,
		CPUBrand: c.cpuBrand, Cores: c.cores, Threads: c.cores,
		MemTotal: c.memTotal, Uptime: time.Duration(ms) * time.Millisecond,
	}
}

func filetimeToU64(ft windows.Filetime) uint64 {
	return uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime)
}

func (c *winCollector) cpu() CPUStats {
	var st CPUStats
	var idle, kernel, user windows.Filetime
	if r, _, _ := procGetSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user))); r == 0 {
		return st
	}
	cur := []cpuTicks{{idle: filetimeToU64(idle), system: filetimeToU64(kernel), user: filetimeToU64(user)}}
	buf := make([]byte, c.cores*int(unsafe.Sizeof(processorPerf{})))
	var ret uint32
	if r, _, _ := procNtQuerySystemInformation.Call(8, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&ret))); r == 0 {
		n := int(ret) / int(unsafe.Sizeof(processorPerf{}))
		per := unsafe.Slice((*processorPerf)(unsafe.Pointer(&buf[0])), n)
		st.PerCore = make([]float64, n)
		for i, p := range per {
			total := p.KernelTime + p.UserTime
			if total > 0 {
				st.PerCore[i] = clamp(float64(total-p.IdleTime)/float64(total)*100, 0, 100)
			}
		}
	}
	if len(c.prevCPU) == 1 {
		idleD := float64(cur[0].idle - c.prevCPU[0].idle)
		kernelD := float64(cur[0].system - c.prevCPU[0].system)
		userD := float64(cur[0].user - c.prevCPU[0].user)
		total := kernelD + userD
		if total > 0 {
			st.Total = clamp((total-idleD)/total*100, 0, 100)
			st.System = clamp(kernelD/total*100, 0, 100)
			st.User = clamp(userD/total*100, 0, 100)
		}
	}
	c.prevCPU = cur
	return st
}

func (c *winCollector) mem() MemStats {
	var ms memoryStatusEx
	ms.Length = uint32(unsafe.Sizeof(ms))
	if r, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&ms))); r == 0 {
		return MemStats{Total: c.memTotal}
	}
	m := MemStats{
		Total: ms.TotalPhys,
		Used:  ms.TotalPhys - ms.AvailPhys,
		Free:  ms.AvailPhys,
	}
	m.App = m.Used
	m.Pressure = float64(ms.MemoryLoad)
	m.PressureLevel = 1
	if m.Pressure > 70 {
		m.PressureLevel = 2
	}
	if m.Pressure > 90 {
		m.PressureLevel = 4
	}
	return m
}

func (c *winCollector) disk() DiskStats {
	var d DiskStats
	mask, _ := windows.GetLogicalDrives()
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		rootp, _ := windows.UTF16PtrFromString(root)
		t, _, _ := procGetDriveType.Call(uintptr(unsafe.Pointer(rootp)))
		if t != 3 {
			continue
		}
		var free, total, freeTotal uint64
		if err := windows.GetDiskFreeSpaceEx(rootp, &free, &total, &freeTotal); err != nil {
			continue
		}
		var label [windows.MAX_PATH + 1]uint16
		var fs [windows.MAX_PATH + 1]uint16
		windows.GetVolumeInformation(rootp, &label[0], uint32(len(label)), nil, nil, nil, &fs[0], uint32(len(fs)))
		name := windows.UTF16ToString(label[:])
		if name == "" {
			name = "Local Disk (" + root[:2] + ")"
		}
		d.Volumes = append(d.Volumes, Disk{
			Name: name, Mount: root, FS: windows.UTF16ToString(fs[:]), Device: root,
			Total: total, Free: freeTotal, Internal: i < 4,
		})
	}
	return d
}

func (c *winCollector) net() NetStats {
	var n NetStats
	var size uint32
	procGetIfTable.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	if size == 0 {
		return n
	}
	buf := make([]byte, size)
	if r, _, _ := procGetIfTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0); r != 0 {
		return n
	}
	rowSize := int(unsafe.Sizeof(mibIfRow{}))
	count := int(size) / rowSize
	rows := unsafe.Slice((*mibIfRow)(unsafe.Pointer(&buf[0])), count)
	counters := map[string][2]uint64{}
	for _, row := range rows {
		name := windows.UTF16ToString(row.Name[:])
		if name == "" || row.OperStatus != 1 {
			continue
		}
		cur := [2]uint64{uint64(row.InOctets), uint64(row.OutOctets)}
		ni := NetInterface{Name: name, MAC: macString(row.PhysAddr[:], int(row.PhysAddrLen)), Up: row.OperStatus == 1}
		if prev, ok := c.prevNet[name]; ok {
			ni.DownBps = float64(uint32(cur[0]-prev[0])) / c.dt
			ni.UpBps = float64(uint32(cur[1]-prev[1])) / c.dt
		}
		ni.Recv, ni.Sent = cur[0], cur[1]
		counters[name] = cur
		if ni.Recv == 0 && ni.Sent == 0 {
			continue
		}
		n.Ifaces = append(n.Ifaces, ni)
		n.DownBps += ni.DownBps
		n.UpBps += ni.UpBps
		n.RecvTotal += ni.Recv
		n.SentTotal += ni.Sent
	}
	c.prevNet = counters
	n.HasIO = n.RecvTotal > 0 || n.SentTotal > 0
	sort.Slice(n.Ifaces, func(i, j int) bool {
		return n.Ifaces[i].DownBps+n.Ifaces[i].UpBps > n.Ifaces[j].DownBps+n.Ifaces[j].UpBps
	})
	return n
}

func macString(b []byte, n int) string {
	if n <= 0 || n > len(b) {
		return ""
	}
	var parts []string
	for _, v := range b[:n] {
		parts = append(parts, fmt.Sprintf("%02x", v))
	}
	return strings.Join(parts, ":")
}

func (c *winCollector) gpu() GPUStats {
	c.gpuOnce.Do(func() {
		path := regString(registry.LOCAL_MACHINE, `HARDWARE\DEVICEMAP\VIDEO\Device\Video0`, "Device")
		if path != "" {
			key := strings.TrimPrefix(path, `\Registry\Machine\`)
			c.gpuName = regString(registry.LOCAL_MACHINE, key, "DriverDesc")
		}
	})
	g := GPUStats{Name: c.gpuName, MemTotal: c.memTotal}
	g.Available = g.Name != ""
	return g
}

func (c *winCollector) battery() BatteryStats {
	var b BatteryStats
	var st systemPowerStatus
	if r, _, _ := procGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&st))); r == 0 {
		return b
	}
	if st.BatteryFlag == 128 {
		return b
	}
	b.Present = true
	b.OnAC = st.ACLineStatus == 1
	b.Charging = st.BatteryFlag&8 != 0
	if st.BatteryLifePercent != 255 {
		b.Percent = float64(st.BatteryLifePercent)
	}
	if st.BatteryLifeTime != 0xffffffff {
		d := time.Duration(st.BatteryLifeTime) * time.Second
		b.TimeLeft = fmt.Sprintf("%dh %02dm", int(d.Hours()), int(d.Minutes())%60)
	}
	b.Health = 100
	return b
}

func (c *winCollector) procs() []Proc {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snap, &entry); err != nil {
		return nil
	}
	now := time.Now()
	next := make(map[uint32]procSample)
	var procs []Proc
	for {
		pid := entry.ProcessID
		if pid != 0 {
			p := Proc{PID: int32(pid), PPID: int32(entry.ParentProcessID), Name: windows.UTF16ToString(entry.ExeFile[:]), Threads: int(entry.Threads)}
			h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_VM_READ, false, pid)
			if err == nil {
				var creation, exit, kernel, user windows.Filetime
				if windows.GetProcessTimes(h, &creation, &exit, &kernel, &user) == nil {
					total := filetimeToU64(kernel) + filetimeToU64(user)
					p.CPUTime = time.Duration(total * 100)
					if prev, ok := c.prevProcs[pid]; ok && now.After(prev.at) {
						d := now.Sub(prev.at).Seconds()
						if total >= prev.cpu && d > 0 {
							p.CPU = float64(total-prev.cpu) / 1e7 / d * 100
						}
					}
					next[pid] = procSample{cpu: total, at: now}
					if ct := filetimeToU64(creation); ct > 116444736000000000 {
						p.Start = time.Unix(0, int64(ct-116444736000000000)*100)
					}
				}
				var pmc processMemoryCounters
				pmc.Cb = uint32(unsafe.Sizeof(pmc))
				if r, _, _ := procGetProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&pmc)), uintptr(pmc.Cb)); r != 0 {
					p.Mem = uint64(pmc.WorkingSetSize)
				}
				var buf [windows.MAX_PATH]uint16
				size := uint32(len(buf))
				if windows.QueryFullProcessImageName(h, 0, &buf[0], &size) == nil {
					p.Path = windows.UTF16ToString(buf[:size])
				}
				windows.CloseHandle(h)
			}
			if p.CPU > 0.05 {
				p.State = "running"
			} else {
				p.State = "sleeping"
			}
			procs = append(procs, p)
		}
		if err := windows.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	c.prevProcs = next
	return procs
}

// ---- Software: the registry's uninstall entries.

type uninstallRoot struct {
	root registry.Key
	path string
}

func listSoftware() ([]Software, error) {
	roots := []uninstallRoot{
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.CURRENT_USER, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
	}
	seen := map[string]bool{}
	var apps []Software
	for _, r := range roots {
		k, err := registry.OpenKey(r.root, r.path, registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		names, err := k.ReadSubKeyNames(-1)
		k.Close()
		if err != nil {
			continue
		}
		for _, name := range names {
			sk, err := registry.OpenKey(r.root, r.path+`\`+name, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			display, _, _ := sk.GetStringValue("DisplayName")
			if display == "" {
				sk.Close()
				continue
			}
			if v, _, err := sk.GetIntegerValue("SystemComponent"); err == nil && v == 1 {
				sk.Close()
				continue
			}
			if v, _, err := sk.GetStringValue("ParentKeyName"); err == nil && v != "" {
				sk.Close()
				continue
			}
			version, _, _ := sk.GetStringValue("DisplayVersion")
			publisher, _, _ := sk.GetStringValue("Publisher")
			location, _, _ := sk.GetStringValue("InstallLocation")
			uninstall, _, _ := sk.GetStringValue("QuietUninstallString")
			if uninstall == "" {
				uninstall, _, _ = sk.GetStringValue("UninstallString")
			}
			size, _, _ := sk.GetIntegerValue("EstimatedSize")
			sk.Close()
			key := strings.ToLower(display + "|" + version)
			if seen[key] {
				continue
			}
			seen[key] = true
			apps = append(apps, Software{
				ID: name, Name: display, Version: version, Publisher: publisher,
				Path: location, Uninstall: uninstall, Source: "registry", Size: size * 1024,
			})
		}
	}
	sort.Slice(apps, func(i, j int) bool { return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name) })
	return apps, nil
}

func uninstallSoftware(s Software) error {
	if s.Uninstall == "" {
		return fmt.Errorf("no uninstall command")
	}
	cmd := exec.Command("cmd", "/c", s.Uninstall)
	cmd.SysProcAttr = &windows.SysProcAttr{HideWindow: false}
	return cmd.Run()
}

// ---- Connections: netstat -ano.

func listConnections() ([]Connection, error) {
	out, err := exec.Command("netstat", "-ano").Output()
	if err != nil {
		return nil, err
	}
	var conns []Connection
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 5 || !strings.EqualFold(f[0], "TCP") || !strings.EqualFold(f[3], "ESTABLISHED") {
			continue
		}
		pid, _ := strconv.ParseInt(f[4], 10, 32)
		conns = append(conns, Connection{
			Proto: "TCP", Local: f[1], Remote: f[2], State: "ESTABLISHED", PID: int32(pid),
		})
	}
	names := processNames()
	for i := range conns {
		conns[i].Process = names[uint32(conns[i].PID)]
	}
	return conns, nil
}

func processNames() map[uint32]string {
	out := map[uint32]string{}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return out
	}
	defer windows.CloseHandle(snap)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if windows.Process32First(snap, &entry) != nil {
		return out
	}
	for {
		out[entry.ProcessID] = windows.UTF16ToString(entry.ExeFile[:])
		if windows.Process32Next(snap, &entry) != nil {
			return out
		}
	}
}

func killProcess(pid int32, force bool) error {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return windows.TerminateProcess(h, 1)
}

func revealPath(path string) error {
	return exec.Command("explorer", "/select,", path).Start()
}
