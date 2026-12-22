package mindmap

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// TestDumpSample prints the tree of a file, for looking at how a piece of
// markdown reads. CLM_MM_DUMP names the file; without it the test skips.
func TestDumpSample(t *testing.T) {
	name := os.Getenv("CLM_MM_DUMP")
	if name == "" {
		t.Skip("set CLM_MM_DUMP")
	}
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	root := parse(string(data))
	var b strings.Builder
	var walk func(n *node, d int)
	walk = func(n *node, d int) {
		fmt.Fprintf(&b, "%s[%s]\n", strings.Repeat("  ", d), n.text)
		for _, c := range n.children {
			walk(c, d+1)
		}
	}
	walk(root, 0)
	t.Log("\n" + b.String())
}
