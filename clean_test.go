package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCleanItemSizeAndDelete(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "cache")
	os.MkdirAll(filepath.Join(root, "sub"), 0o755)
	os.WriteFile(filepath.Join(root, "a.bin"), make([]byte, 100), 0o644)
	os.WriteFile(filepath.Join(root, "sub", "b.bin"), make([]byte, 200), 0o644)
	it := &cleanItem{Paths: []string{root}, Contents: true}
	if size := cleanItemSize(it, make(chan struct{}), func(string, int64) {}); size != 300 {
		t.Fatalf("size = %d, want 300", size)
	}
	if err := cleanDelete(it); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal("root should remain:", err)
	}
	if len(entries) != 0 {
		t.Fatalf("contents left: %d", len(entries))
	}
}

func TestCleanTotals(t *testing.T) {
	cats := []*cleanCategory{{Items: []*cleanItem{
		{Size: 100, Selected: true},
		{Size: 50},
	}}}
	total, selected := cleanTotals(cats)
	if total != 150 || selected != 100 {
		t.Fatalf("total/selected = %d/%d", total, selected)
	}
}
