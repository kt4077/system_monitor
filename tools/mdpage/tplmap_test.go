package mdpage

import "testing"

func TestTemplateIndexOrder(t *testing.T) {
	want := []string{"article", "magazine", "cards", "guide"}
	for i, k := range want {
		if got := templateAt(i).key; got != k {
			t.Fatalf("index %d = %q, want %q", i, got, k)
		}
	}
}
