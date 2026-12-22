//go:build !darwin

package main

import (
	"os"
	"path/filepath"
	"time"
)

// appDetailFor reads what the platform tells of an app's bundle.
func appDetailFor(sw Software) appDetail {
	d := appDetail{Bundle: sw.ID, Version: sw.Version, Path: sw.Path, Size: sw.Size}
	if st, err := os.Stat(sw.Path); err == nil {
		d.Installed = st.ModTime()
	}
	if d.Size == 0 {
		d.Size = dirSize(sw.Path)
	}
	return d
}

// dirSize sums the files of a directory tree, which on these systems is the
// bundle's own room.
func dirSize(root string) uint64 {
	var total uint64
	_ = filepath.Walk(root, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() {
			total += uint64(info.Size())
		}
		return nil
	})
	return total
}

var _ = time.Time{}
