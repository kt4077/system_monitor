package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"time"
)

type diskNode struct {
	Name     string
	Path     string
	Size     int64
	IsDir    bool
	Files    int
	Dirs     int
	ModTime  time.Time
	Children []*diskNode
}

type diskState struct {
	phase int // 0 landing, 1 scanning, 2 results

	scanID      int
	volumePath  string
	volumeName  string
	total, free int64
	progress    float64
	scanned     int64
	currentPath string

	root, current, selected *diskNode
	path                    []*diskNode
	history, forward        []*diskNode
	visual                  bool
	cancel                  chan struct{}
	err                     string

	tiles []tmTile
}

const maxScanChildren = 2000

func (a *app) scanVolume() (path, name string, total, free int64) {
	if root := os.Getenv("CLM_SCAN_ROOT"); root != "" {
		return root, filepath.Base(root), 0, 0
	}
	if len(a.snap.Disk.Volumes) > 0 {
		v := a.snap.Disk.Volumes[0]
		mount := v.Mount
		if mount == "" {
			mount = "/"
		}
		return mount, v.Name, int64(v.Total), int64(v.Free)
	}
	switch runtime.GOOS {
	case "windows":
		return `C:\`, "Local Disk", 0, 0
	case "linux":
		return "/", "System", 0, 0
	}
	return "/", "Macintosh HD", 0, 0
}

func skipScanPath(p string) bool {
	clean := filepath.Clean(p)
	switch runtime.GOOS {
	case "darwin":
		if filepath.Dir(clean) == "/" && strings.HasPrefix(filepath.Base(clean), ".") {
			return true // /.vol, /.fseventsd and the other hidden roots
		}
		for _, s := range []string{"/System/Volumes", "/Volumes", "/dev"} {
			if clean == s || strings.HasPrefix(clean, s+"/") {
				return true
			}
		}
	case "linux":
		for _, s := range []string{"/proc", "/sys", "/dev", "/run"} {
			if clean == s || strings.HasPrefix(clean, s+"/") {
				return true
			}
		}
	}
	return false
}

// scanDisk walks root and returns its tree, with sizes summed bottom up. It
// stops early and reports false when cancel closes.
func scanDisk(root, name, other string, cancel <-chan struct{}, progress func(string, int64)) (*diskNode, bool) {
	node := &diskNode{Name: name, Path: root, IsDir: true}
	var seen int64
	canceled := false
	// A file with more than one link shows up at every path it has; count
	// its blocks once, as du does.
	linked := make(map[uint64]bool)
	var walk func(n *diskNode, dir string)
	walk = func(n *diskNode, dir string) {
		if os.Getenv("CLM_SCAN_SLOW") == "1" {
			time.Sleep(200 * time.Millisecond)
		}
		if canceled {
			return
		}
		select {
		case <-cancel:
			canceled = true
			return
		default:
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		var otherSize int64
		var otherFiles int
		for i, e := range entries {
			if canceled {
				return
			}
			if i%256 == 0 {
				select {
				case <-cancel:
					canceled = true
					return
				default:
				}
			}
			if e.Type()&fs.ModeSymlink != 0 {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			p := filepath.Join(dir, e.Name())
			if e.IsDir() {
				if skipScanPath(p) {
					continue
				}
				child := &diskNode{Name: e.Name(), Path: p, IsDir: true}
				n.Dirs++
				walk(child, p)
				n.Size += child.Size
				n.Files += child.Files
				n.Dirs += child.Dirs
				if len(n.Children) < maxScanChildren {
					n.Children = append(n.Children, child)
				} else {
					otherSize += child.Size
					otherFiles += child.Files
				}
			} else if info.Mode().IsRegular() {
				size := allocatedSize(info, linked)
				seen += size
				n.Files++
				n.Size += size
				if len(n.Children) < maxScanChildren {
					n.Children = append(n.Children, &diskNode{
						Name: e.Name(), Path: p, Size: size, ModTime: info.ModTime(),
					})
				} else {
					otherSize += size
					otherFiles++
				}
			}
			if i%4096 == 0 {
				progress(dir, seen)
			}
		}
		if otherSize > 0 || otherFiles > 0 {
			n.Children = append(n.Children, &diskNode{Name: other, Path: dir, Size: otherSize, Files: otherFiles})
		}
		sort.Slice(n.Children, func(i, j int) bool { return n.Children[i].Size > n.Children[j].Size })
		progress(dir, seen)
	}
	walk(node, root)
	return node, !canceled
}

func (a *app) startDiskScan() {
	if a.disk.phase == 1 {
		return
	}
	path, name, total, free := a.scanVolume()
	id := a.disk.scanID + 1
	cancel := make(chan struct{})
	a.disk = diskState{
		phase: 1, scanID: id, volumePath: path, volumeName: name,
		total: total, free: free, cancel: cancel, visual: true,
	}
	other := a.T("Other")
	go func() {
		var last time.Time
		root, ok := scanDisk(path, name, other, cancel, func(p string, seen int64) {
			if time.Since(last) < 200*time.Millisecond {
				return
			}
			last = time.Now()
			a.win.Update(func() {
				if a.disk.scanID != id || a.disk.phase != 1 {
					return
				}
				a.disk.currentPath = p
				a.disk.scanned = seen
				if total > 0 {
					a.disk.progress = min(float64(seen)/float64(total), 0.99)
				}
			})
		})
		a.win.Update(func() {
			if a.disk.scanID != id {
				return
			}
			if !ok {
				a.disk.phase = 0
				a.disk.cancel = nil
				return
			}
			a.disk.root = root
			a.disk.current = root
			a.disk.path = []*diskNode{root}
			a.disk.selected = nil
			a.disk.progress = 1
			a.disk.scanned = root.Size
			a.disk.phase = 2
			// A walk of millions of files leaves a heap far larger than the
			// app needs from here on.
			runtime.GC()
			debug.FreeOSMemory()
		})
	}()
}

func (a *app) cancelDiskScan() {
	if a.disk.cancel != nil {
		close(a.disk.cancel)
		a.disk.cancel = nil
	}
	a.disk.phase = 0
	a.disk.scanID++
	a.disk.err = ""
}

func (a *app) diskEnter(n *diskNode) {
	if n == nil || !n.IsDir || a.disk.current == n {
		return
	}
	a.disk.history = append(a.disk.history, a.disk.current)
	a.disk.current = n
	a.disk.path = append(a.disk.path, n)
	a.disk.selected = nil
	a.disk.forward = nil
}

func (a *app) diskSelect(n *diskNode) {
	a.disk.selected = n
}

func (a *app) diskGoBack() {
	if len(a.disk.history) == 0 {
		return
	}
	a.disk.forward = append(a.disk.forward, a.disk.current)
	a.disk.current = a.disk.history[len(a.disk.history)-1]
	a.disk.history = a.disk.history[:len(a.disk.history)-1]
	if len(a.disk.path) > 1 {
		a.disk.path = a.disk.path[:len(a.disk.path)-1]
	}
	a.disk.selected = nil
}

func (a *app) diskGoForward() {
	if len(a.disk.forward) == 0 {
		return
	}
	a.disk.history = append(a.disk.history, a.disk.current)
	a.disk.current = a.disk.forward[len(a.disk.forward)-1]
	a.disk.forward = a.disk.forward[:len(a.disk.forward)-1]
	a.disk.path = append(a.disk.path, a.disk.current)
	a.disk.selected = nil
}

func (a *app) diskJump(i int) {
	if i < 0 || i >= len(a.disk.path) || a.disk.path[i] == a.disk.current {
		return
	}
	a.disk.history = append(a.disk.history, a.disk.current)
	a.disk.current = a.disk.path[i]
	a.disk.path = a.disk.path[:i+1]
	a.disk.selected = nil
	a.disk.forward = nil
}

// displayChildren keeps the largest children for a view, with the rest summed
// into one Other node so a folder of thousands stays quick to draw.
func displayChildren(n *diskNode, max int, other string) []*diskNode {
	if n == nil || len(n.Children) == 0 {
		return nil
	}
	if len(n.Children) <= max {
		return n.Children
	}
	out := append([]*diskNode(nil), n.Children[:max]...)
	var size int64
	for _, c := range n.Children[max:] {
		size += c.Size
	}
	if size > 0 {
		out = append(out, &diskNode{Name: other, Path: n.Path, Size: size})
	}
	return out
}
