package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Sample is everything the app knows about the machine at one moment.
type Sample struct {
	At      time.Time
	Host    HostInfo
	CPU     CPUStats
	Mem     MemStats
	Disk    DiskStats
	Net     NetStats
	GPU     GPUStats
	Battery BatteryStats
	Procs   []Proc
}

type HostInfo struct {
	Name     string
	Model    string
	OS       string
	Arch     string
	CPUBrand string
	Cores    int
	Threads  int
	MemTotal uint64
	Uptime   time.Duration
}

type CPUStats struct {
	Total   float64
	User    float64
	System  float64
	PerCore []float64
	PerfN   int // performance cores, 0 when the platform does not split them
	Load1   float64
	Load5   float64
	Load15  float64
	Procs   int
	Threads int
	TempC   float64
	HasTemp bool
}

type MemStats struct {
	Total         uint64
	Used          uint64
	App           uint64
	Wired         uint64
	Compressed    uint64
	Cached        uint64
	Free          uint64
	SwapUsed      uint64
	SwapTotal     uint64
	Pressure      float64
	PressureLevel int // 1 normal, 2 warning, 4 critical
	PageInRate    float64
}

type Disk struct {
	Name     string
	Mount    string
	FS       string
	Device   string
	Total    uint64
	Free     uint64
	Internal bool
}

type DiskStats struct {
	Volumes    []Disk
	ReadBps    float64
	WriteBps   float64
	ReadTotal  uint64
	WriteTotal uint64
	HasIO      bool
}

type NetInterface struct {
	Name    string
	IPv4    string
	IPv6    string
	MAC     string
	UpBps   float64
	DownBps float64
	Sent    uint64
	Recv    uint64
	Up      bool
}

type NetStats struct {
	Ifaces    []NetInterface
	DownBps   float64
	UpBps     float64
	RecvTotal uint64
	SentTotal uint64
	PeakBps   float64
	HasIO     bool
}

type GPUStats struct {
	Name      string
	Util      float64
	Renderer  float64
	Tiler     float64
	MemUsed   uint64
	MemTotal  uint64
	Available bool
	Cores     int
}

type BatteryStats struct {
	Present  bool
	OnAC     bool
	Charging bool
	Percent  float64
	Cycles   int
	Health   float64
	Capacity uint64
	Design   uint64
	Watts    float64
	TimeLeft string
	TempC    float64
}

type Proc struct {
	PID     int32
	PPID    int32
	Name    string
	User    string
	State   string
	Path    string
	CPU     float64
	Mem     uint64
	Threads int
	CPUTime time.Duration
	Start   time.Time

	startTicks uint64 // Linux: start time in clock ticks since boot
}

type Software struct {
	ID        string
	Name      string
	Version   string
	Publisher string
	Path      string
	Uninstall string
	Source    string
	Size      uint64
	Icon      ui.ImageSource
}

type Connection struct {
	Proto   string
	Local   string
	Remote  string
	State   string
	PID     int32
	Process string
}

// Settings are the choices the app keeps between launches.
type Settings struct {
	Theme          string   `json:"theme"`          // light, dark or system
	Language       string   `json:"language"`       // zh or en
	Interval       int      `json:"interval"`       // seconds between samples
	TrayMetrics    []string `json:"trayMetrics"`    // cpu, memory, network, disk, gpu, battery
	MindmapRecent  []string `json:"mindmapRecent"`  // the markdown files opened last
	MindmapPalette int      `json:"mindmapPalette"` // the colours the map is drawn in
	MindmapFormat  int      `json:"mindmapFormat"`  // the format the map is exported in
	MindmapLink    int      `json:"mindmapLink"`    // the shape of its connectors
}
