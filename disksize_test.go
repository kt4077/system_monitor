//go:build darwin || linux

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSparseFileCountsAllocated makes sure a file that claims gigabytes but
// holds little is counted by what it holds: Docker.raw reports 460 GB and
// takes a fraction of it.
func TestSparseFileCountsAllocated(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sparse.raw")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	// 1 GB of holes with one byte written.
	if err := f.Truncate(1 << 30); err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte{1}, 0); err != nil {
		t.Fatal(err)
	}
	f.Close()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() < 1<<30 {
		t.Fatalf("the test file is not sparse: %d", info.Size())
	}
	got := allocatedSize(info, map[uint64]bool{})
	if got > 64<<20 {
		t.Fatalf("allocatedSize = %d, want the blocks not the length", got)
	}
}

// TestHardLinkCountsOnce makes sure a file with two links adds up once.
func TestHardLinkCountsOnce(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "a.bin")
	if err := os.WriteFile(first, make([]byte, 1<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	second := filepath.Join(dir, "b.bin")
	if err := os.Link(first, second); err != nil {
		t.Skip("hard links not supported here")
	}
	linked := map[uint64]bool{}
	i1, _ := os.Stat(first)
	i2, _ := os.Stat(second)
	total := allocatedSize(i1, linked) + allocatedSize(i2, linked)
	if total > 2<<20 {
		t.Fatalf("counted twice: %d", total)
	}
}
