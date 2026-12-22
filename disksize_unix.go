//go:build darwin || linux

package main

import (
	"os"
	"syscall"
)

// allocatedSize is the space a file takes on disk, not the size it claims:
// a sparse file such as Docker.raw can report hundreds of gigabytes while
// holding a few. Files with several links count once.
func allocatedSize(info os.FileInfo, linked map[uint64]bool) int64 {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return info.Size()
	}
	if st.Nlink > 1 {
		key := uint64(st.Ino)
		if linked[key] {
			return 0
		}
		linked[key] = true
	}
	if st.Blocks > 0 {
		return int64(st.Blocks) * 512
	}
	return info.Size()
}
