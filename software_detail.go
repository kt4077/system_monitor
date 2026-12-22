package main

import (
	"time"
)

// appDetail is what the details sheet shows of an app: what the bundle and
// the system tell, gathered when the sheet opens rather than with the list,
// as most of it costs a command of its own.
type appDetail struct {
	Bundle    string
	Kind      string
	Version   string
	MinOS     string
	Path      string
	Size      uint64
	Installed time.Time
	LastUsed  time.Time
	Mem       uint64
	Procs     int
}

// appDetailState is the sheet of the software page.
type appDetailState struct {
	open    bool
	loading bool
	sw      Software
	detail  appDetail
}

func (a *app) openDetail(sw Software) {
	a.detailSheet = appDetailState{open: true, loading: true, sw: sw}
	go func() {
		d := appDetailFor(sw)
		for _, p := range a.procs {
			if p.Path != "" && sameApp(p.Path, sw.Path) {
				d.Mem += p.Mem
				d.Procs++
			}
		}
		a.win.Update(func() {
			a.detailSheet.loading = false
			a.detailSheet.detail = d
		})
	}()
}

// sameApp tells whether a process runs from the bundle at path.
func sameApp(procPath, bundle string) bool {
	if bundle == "" || procPath == "" {
		return false
	}
	n := len(bundle)
	if len(procPath) < n || procPath[:n] != bundle {
		return false
	}
	return len(procPath) == n || procPath[n] == '/'
}
