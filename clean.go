package main

import (
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/egoist/mygo/ui"
)

type cleanItem struct {
	Key string
	// Err is why the item could not be read, when it could not: a folder
	// behind a permission looks empty otherwise.
	Err      string
	Name     string
	Desc     string
	Paths    []string
	Contents bool
	Targets  []string
	Size     int64
	Scanned  bool
	Selected bool
	Caution  bool
	Open     bool
}

type cleanCategory struct {
	Key   string
	Name  string
	Kind  string
	Items []*cleanItem
	Open  bool
}

type cleanState struct {
	phase       int // 0 idle, 1 scanning, 2 results, 3 cleaning
	scanID      int
	progress    float64
	currentPath string
	categories  []*cleanCategory
	cancel      chan struct{}
	partial     int64
	confirm     bool
	cleaned     int64
	notice      string
}

func cleanTotals(cats []*cleanCategory) (total, selected int64) {
	for _, cat := range cats {
		for _, it := range cat.Items {
			total += it.Size
			if it.Selected {
				selected += it.Size
			}
		}
	}
	return
}

func cleanCategoryTotals(cat *cleanCategory) (total, selected int64) {
	for _, it := range cat.Items {
		total += it.Size
		if it.Selected {
			selected += it.Size
		}
	}
	return
}

func cleanItemCount(cats []*cleanCategory) int {
	n := 0
	for _, cat := range cats {
		n += len(cat.Items)
	}
	return n
}

func (a *app) startCleanScan() {
	if a.clean.phase == 1 || a.clean.phase == 3 {
		return
	}
	cats := cleanCatalog()
	if os.Getenv("CLM_CLEAN_TEST") == "1" {
		cats = testCleanCatalog()
	}
	id := a.clean.scanID + 1
	cancel := make(chan struct{})
	notice, cleaned := a.clean.notice, a.clean.cleaned
	a.clean = cleanState{
		phase: 1, scanID: id, categories: cats, cancel: cancel,
		notice: notice, cleaned: cleaned,
	}
	total := cleanItemCount(cats)
	if total == 0 {
		a.clean.phase = 2
		return
	}
	go func() {
		done := 0
		var last time.Time
		for _, cat := range cats {
			for _, it := range cat.Items {
				if os.Getenv("CLM_CLEAN_SLOW") == "1" {
					time.Sleep(300 * time.Millisecond)
				}
				select {
				case <-cancel:
					a.win.Update(func() {
						if a.clean.scanID == id {
							a.clean.phase = 0
							a.clean.categories = nil
							a.clean.cancel = nil
						}
					})
					return
				default:
				}
				size, sizeErr := cleanItemSizeErr(it, cancel, func(p string, seen int64) {
					if time.Since(last) < 200*time.Millisecond {
						return
					}
					last = time.Now()
					a.win.Update(func() {
						if a.clean.scanID == id {
							a.clean.currentPath = p
							a.clean.partial = seen
						}
					})
				})
				if os.Getenv("CLM_CLEAN_DIAG") == "1" {
					for _, root := range it.Paths {
						ents, derr := os.ReadDir(root)
						log.Printf("  dir %-60s entries=%d err=%v", root, len(ents), derr)
					}
					log.Printf("clean %-12s %8d bytes  %v", it.Key, size, sizeErr)
				}
				done++
				a.win.Update(func() {
					if a.clean.scanID != id {
						return
					}
					it.Size = size
					it.Err = ""
					if sizeErr != nil {
						it.Err = sizeErr.Error()
					}
					it.Scanned = true
					a.clean.partial = 0
					a.clean.progress = float64(done) / float64(total)
				})
			}
		}
		a.win.Update(func() {
			if a.clean.scanID != id {
				return
			}
			a.clean.phase = 2
			a.clean.progress = 1
			a.clean.currentPath = ""
			runtime.GC()
			debug.FreeOSMemory()
		})
	}()
}

func (a *app) cancelCleanScan() {
	if a.clean.cancel != nil {
		close(a.clean.cancel)
		a.clean.cancel = nil
	}
	a.clean.phase = 0
	a.clean.scanID++
	a.clean.categories = nil
}

// cleanItemSizeErr is cleanItemSize, and the first folder it could not
// read: a directory behind a permission otherwise looks empty, and the page
// would say there is nothing to clean.
func cleanItemSizeErr(it *cleanItem, cancel <-chan struct{}, progress func(string, int64)) (int64, error) {
	var first error
	// Opening a directory is the one cheap test of read permission: stat
	// succeeds on ~/.Trash for an app the system does not trust with it.
	for _, root := range it.Paths {
		if root == "" {
			continue
		}
		if info, err := os.Stat(root); err == nil && info.IsDir() {
			f, err := os.Open(root)
			if err != nil {
				if first == nil {
					first = err
				}
			} else {
				_ = f.Close()
			}
		}
	}
	return cleanItemSize(it, cancel, progress), first
}

func cleanItemSize(it *cleanItem, cancel <-chan struct{}, progress func(string, int64)) int64 {
	var total int64
	for _, p := range it.Targets {
		if p == "" {
			continue
		}
		if info, err := os.Stat(p); err == nil {
			total += info.Size()
			progress(p, total)
		}
	}
	for _, root := range it.Paths {
		if root == "" {
			continue
		}
		info, err := os.Stat(root)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			total += info.Size()
			continue
		}
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			select {
			case <-cancel:
				return fs.SkipAll
			default:
			}
			if err != nil {
				return nil
			}
			if d.Type()&fs.ModeSymlink != 0 {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				progress(p, total)
				return nil
			}
			if info, err := d.Info(); err == nil && info.Mode().IsRegular() {
				total += info.Size()
				progress(p, total)
			}
			return nil
		})
	}
	return total
}

func cleanDelete(it *cleanItem) error {
	var first error
	for _, p := range it.Targets {
		if p == "" {
			continue
		}
		if err := os.RemoveAll(p); err != nil && first == nil {
			first = err
		}
	}
	for _, root := range it.Paths {
		if root == "" {
			continue
		}
		info, err := os.Stat(root)
		if err != nil {
			if !os.IsNotExist(err) && first == nil {
				first = err
			}
			continue
		}
		if !info.IsDir() {
			if err := os.Remove(root); err != nil && first == nil {
				first = err
			}
			continue
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		for _, e := range entries {
			if err := os.RemoveAll(filepath.Join(root, e.Name())); err != nil && first == nil {
				first = err
			}
		}
	}
	return first
}

func (a *app) startClean() {
	if a.clean.phase != 2 {
		return
	}
	total, selected := cleanTotals(a.clean.categories)
	_ = total
	if selected == 0 {
		return
	}
	id := a.clean.scanID
	cats := a.clean.categories
	a.clean.phase = 3
	go func() {
		failed := 0
		for _, cat := range cats {
			for _, it := range cat.Items {
				if !it.Selected || it.Size == 0 {
					continue
				}
				if err := cleanDelete(it); err != nil {
					failed++
				}
			}
		}
		a.win.Update(func() {
			if a.clean.scanID != id {
				return
			}
			a.clean.cleaned = selected
			if failed > 0 {
				a.clean.notice = fmt.Sprintf(a.T("Cleanup Failed"), failed)
			} else {
				a.clean.notice = fmt.Sprintf(a.T("Cleaned"), bytesText(uint64(selected)))
			}
			a.clean.phase = 2
			a.startCleanScan()
		})
	}()
}

func (a *app) cleanPage(c *ui.Context) {
	if a.clean.phase == 0 && a.clean.categories == nil {
		a.cleanLanding(c)
		return
	}
	p := a.pal
	total, selected := cleanTotals(a.clean.categories)
	found := total + a.clean.partial
	ui.Column(c).Fill().Padding(12, 16, 12).Gap(10).Children(func() {
		ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
			a.iconTile(c, iconTrash, p.green, 56)
			ui.Column(c).Gap(5).Grow(1).MinWidth(0).Children(func() {
				title := fmt.Sprintf(a.T("Found Cleanable"), bytesText(uint64(found)))
				if a.clean.phase == 3 {
					title = a.T("Cleaning")
				}
				size := float32(22)
				if a.compact {
					size = 18
				}
				ui.Text(c, title).FontSize(size).Bold().TextColor(p.text).SingleLine()
				switch a.clean.phase {
				case 1:
					a.bar(c, a.clean.progress, p.green).Width(360)
					path := a.clean.currentPath
					if path == "" {
						path = "…"
					}
					ui.Text(c, path).FontSize(9.5).TextColor(p.muted).SingleLine()
				case 3:
					ui.Progress(c, -1).Width(360).TextColor(p.green)
				default:
					ui.Text(c, fmt.Sprintf(a.T("Total Selected"), bytesText(uint64(found)), bytesText(uint64(selected)))).
						FontSize(11).TextColor(p.muted)
				}
				if a.clean.notice != "" {
					ui.Text(c, a.clean.notice).FontSize(9.5).TextColor(p.green).SingleLine()
				}
			})
			ui.Spacer(c)
			if a.clean.phase == 1 {
				if ui.Button(c, a.T("Cancel")).Clicked() {
					a.cancelCleanScan()
				}
			} else {
				if ui.Button(c, a.T("Rescan")).Clicked() {
					a.startCleanScan()
				}
			}
			if ui.Button(c, a.T("Back to Toolbox")).Clicked() {
				a.tool = ""
				a.win.Invalidate()
			}
			clean := ui.PrimaryButton(c, a.T("Clean Selected")).Disabled(a.clean.phase != 2 || selected == 0)
			if clean.Clicked() {
				a.clean.confirm = true
			}
		})
		if a.cleanNeedsPermission() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(8, 10).Radius(8).
				Background(p.amber.Alpha(0.12)).Children(func() {
				ui.Text(c, a.T("Permission Banner")).FontSize(10.5).TextColor(p.amber).
					Grow(1).MinWidth(0).MaxLines(2)
				if ui.Button(c, a.T("Open Settings")).Clicked() {
					openFullDiskAccess()
				}
			})
		}
		ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).Gap(10).Children(func() {
				for _, cat := range a.clean.categories {
					a.cleanSection(c, cat)
				}
			})
		})
		if a.clean.confirm {
			msg := fmt.Sprintf(a.T("Cleanup Message"), bytesText(uint64(selected)))
			switch ui.AlertDialog(c, &a.clean.confirm, a.T("Confirm Cleanup"), msg, a.T("Cancel"), a.T("Clean Selected")) {
			case 1:
				a.startClean()
			}
		}
	})
}

func (a *app) cleanLanding(c *ui.Context) {
	a.toolLanding(c, a.T("Disk Cleanup"), a.T("Cleanup Subtitle"), a.T("Start Scan"), a.T("Landing Clean Note"),
		iconTrash, a.pal.green, a.startCleanScan,
		[]string{a.T("Landing Clean Feature 1"), a.T("Landing Clean Feature 2"), a.T("Landing Clean Feature 3")},
		[]string{a.T("Caches"), a.T("Logs"), a.T("Trash")})
}

func (a *app) cleanSection(c *ui.Context, cat *cleanCategory) {
	p := a.pal
	total, selected := cleanCategoryTotals(cat)
	ui.Column(c).Radius(10).Background(p.card).Children(func() {
		head := ui.ButtonBase(c).Height(44).Padding(0, 10).Gap(8).AlignItems(ui.Center).
			Justify(ui.Start).Cursor(ui.CursorPointer)
		head.Children(func() {
			color := p.amber
			ic := iconTrash
			if cat.Kind == "app" {
				color = p.teal
				ic = iconSoftware
			}
			a.iconTile(c, ic, color, 24)
			ui.Text(c, a.T(cat.Name)).FontSize(12.5).Bold().TextColor(p.text).SingleLine()
			ui.Text(c, fmt.Sprintf(a.T("Total Selected"), bytesText(uint64(total)), bytesText(uint64(selected)))).
				FontSize(10.5).TextColor(p.muted)
			ui.Spacer(c)
			if cat.Open {
				ui.Icon(c, iconChevronDown).FontSize(11).TextColor(p.muted)
			} else {
				ui.Icon(c, iconForward).FontSize(11).TextColor(p.muted)
			}
		})
		if head.Clicked() {
			cat.Open = !cat.Open
		}
		if cat.Open {
			for _, it := range cat.Items {
				a.cleanRow(c, it)
			}
		}
	})
}

func (a *app) cleanRow(c *ui.Context, it *cleanItem) {
	p := a.pal
	ui.Column(c).Children(func() {
		ui.Row(c).Height(52).Padding(0, 10).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(24, 24).Center().Children(func() {
				ui.Checkbox(c, &it.Selected, "").Label(a.T(it.Name)).Disabled(a.clean.phase == 1 || a.clean.phase == 3)
			})
			ui.Column(c).Gap(5).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, a.T(it.Name)).FontSize(12.5).TextColor(p.text).SingleLine()
				ui.Text(c, a.T(it.Desc)).FontSize(11).TextColor(p.muted).SingleLine()
			})
			status, color := a.cleanStatus(it)
			ui.Text(c, status).FontSize(10.5).TextColor(color).SingleLine()
			size := "—"
			if it.Size > 0 {
				size = a.T("Total") + " " + bytesText(uint64(it.Size))
			}
			ui.Text(c, size).FontSize(10.5).TextColor(p.muted).SingleLine()
			if len(it.Paths) > 1 || len(it.Targets) > 0 {
				btn := ui.ButtonBase(c).Size(20, 20).Center().Cursor(ui.CursorPointer)
				btn.Children(func() {
					if it.Open {
						ui.Icon(c, iconChevronDown).FontSize(9).TextColor(p.muted)
					} else {
						ui.Icon(c, iconForward).FontSize(9).TextColor(p.muted)
					}
				})
				if btn.Clicked() {
					it.Open = !it.Open
				}
			}
		})
		if it.Open {
			all := append(append([]string{}, it.Paths...), it.Targets...)
			if len(all) > 0 {
				ui.Row(c).Gap(16).Wrap().Padding(0, 12, 8, 42).Children(func() {
					for _, path := range all {
						ui.Text(c, path).FontSize(9.5).TextColor(p.muted).SingleLine().MaxWidth(360).TruncateMiddle()
					}
				})
			}
		}
	})
}

func (a *app) cleanStatus(it *cleanItem) (string, ui.Color) {
	p := a.pal
	if !it.Scanned && a.clean.phase == 1 {
		return a.T("Scanning Item"), p.muted
	}
	if it.Size == 0 {
		if it.Err != "" {
			return a.T("Needs Permission"), p.amber
		}
		return a.T("Very Clean"), p.green
	}
	if it.Caution {
		return a.T("Caution"), p.amber
	}
	return a.T("Suggested"), p.red
}

// cleanNeedsPermission tells whether some folder could not be read, so the
// page can offer to fix it rather than claim there is nothing there.
func (a *app) cleanNeedsPermission() bool {
	for _, cat := range a.clean.categories {
		for _, it := range cat.Items {
			if it.Err != "" {
				return true
			}
		}
	}
	return false
}

func testCleanCatalog() []*cleanCategory {
	base := "/tmp/clm-clean"
	return []*cleanCategory{
		{Key: "system", Name: "System junk", Kind: "system", Open: true, Items: []*cleanItem{
			{Key: "syscache", Name: "System caches", Desc: "System caches desc", Paths: []string{filepath.Join(base, "cache"), filepath.Join(base, "cache2")}, Contents: true, Selected: true, Open: true},
			{Key: "logs", Name: "System logs", Desc: "System logs desc", Paths: []string{filepath.Join(base, "logs"), filepath.Join(base, "logs2")}, Contents: true, Selected: true, Open: true},
			{Key: "trash", Name: "Trash", Desc: "Trash desc", Paths: []string{filepath.Join(base, "trash")}, Contents: true, Caution: true},
		}},
		{Key: "apps", Name: "Application junk", Kind: "app", Open: true, Items: []*cleanItem{
			{Key: "vscode", Name: "Visual Studio Code", Desc: "VS Code desc", Paths: []string{filepath.Join(base, "code")}, Contents: true, Selected: true},
		}},
	}
}
