package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanDisk(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.bin"), make([]byte, 100), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "b.bin"), make([]byte, 200), 0o644); err != nil {
		t.Fatal(err)
	}
	root, ok := scanDisk(dir, "root", "Other", make(chan struct{}), func(string, int64) {})
	if !ok {
		t.Fatal("scan was canceled")
	}
	// Sizes are what the files take on disk, not what they claim: a
	// hundred bytes still take a block.
	infoA, err := os.Stat(filepath.Join(dir, "a.bin"))
	if err != nil {
		t.Fatal(err)
	}
	infoB, err := os.Stat(filepath.Join(dir, "sub", "b.bin"))
	if err != nil {
		t.Fatal(err)
	}
	linked := map[uint64]bool{}
	want := allocatedSize(infoA, linked) + allocatedSize(infoB, linked)
	if root.Size != want {
		t.Fatalf("size = %d, want %d", root.Size, want)
	}
	if root.Dirs != 1 || root.Files != 2 {
		t.Fatalf("dirs/files = %d/%d, want 1/2", root.Dirs, root.Files)
	}
	if len(root.Children) != 2 {
		t.Fatalf("children = %d, want 2", len(root.Children))
	}
	// Both files take one block, so their order is a tie: look them up by
	// name.
	byName := map[string]int64{}
	for _, c := range root.Children {
		byName[c.Name] = c.Size
	}
	if byName["sub"] != allocatedSize(infoB, map[uint64]bool{}) {
		t.Fatalf("sub = %d, want %d", byName["sub"], allocatedSize(infoB, map[uint64]bool{}))
	}
	if byName["a.bin"] != allocatedSize(infoA, map[uint64]bool{}) {
		t.Fatalf("a.bin = %d", byName["a.bin"])
	}
}

func TestScanDiskCancel(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.bin"), make([]byte, 10), 0o644)
	ch := make(chan struct{})
	close(ch)
	if _, ok := scanDisk(dir, "root", "Other", ch, func(string, int64) {}); ok {
		t.Fatal("scan reported success after cancel")
	}
}

func TestLayoutTreemap(t *testing.T) {
	nodes := []*diskNode{{Name: "a", Size: 50}, {Name: "b", Size: 30}, {Name: "c", Size: 20}}
	tiles := layoutTreemap(nodes, 100, 100)
	if len(tiles) != 3 {
		t.Fatalf("tiles = %d, want 3", len(tiles))
	}
	var area float32
	for _, tl := range tiles {
		if tl.W <= 0 || tl.H <= 0 || tl.X < 0 || tl.Y < 0 || tl.X+tl.W > 101 || tl.Y+tl.H > 101 {
			t.Fatalf("bad tile %+v", tl)
		}
		area += tl.W * tl.H
	}
	if area < 9990 || area > 10010 {
		t.Fatalf("area = %f, want 10000", area)
	}
}
