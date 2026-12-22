//go:build windows

package main

import "os"

// allocatedSize is the size of a file. Windows reports no block count here,
// and sparse files are rare enough not to matter.
func allocatedSize(info os.FileInfo, linked map[uint64]bool) int64 {
	return info.Size()
}
