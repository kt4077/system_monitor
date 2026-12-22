//go:build !darwin

package main

// openFullDiskAccess has nothing to open where the folders are not guarded
// the way macOS guards them.
func openFullDiskAccess() {}
