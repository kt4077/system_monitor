package main

import "testing"

// TestExportFiltersFollowTheName pins the bug where every export was saved
// as .svg: the dialog's filter has to match the format chosen.
func TestExportFiltersFollowTheName(t *testing.T) {
	for _, c := range []struct{ name, ext string }{
		{"架构.svg", "svg"},
		{"架构.png", "png"},
		{"架构.jpg", "jpg"},
		{"架构.html", "html"},
		{"架构.md", "md"},
	} {
		got := exportFilters(c.name)
		if len(got) != 1 || len(got[0].Extensions) != 1 || got[0].Extensions[0] != c.ext {
			t.Fatalf("%s: filters = %+v", c.name, got)
		}
		if got[0].Name != "SVG" && got[0].Name != "PNG" && got[0].Name != "JPG" &&
			got[0].Name != "HTML" && got[0].Name != "MD" {
			t.Fatalf("%s: filter name = %q", c.name, got[0].Name)
		}
	}
	if exportFilters("noext") != nil {
		t.Fatal("a name without an extension takes no filter")
	}
}

// TestWithoutPath checks the recently opened list loses one entry, and only
// that one.
func TestWithoutPath(t *testing.T) {
	list := []string{"/a.md", "/b.md", "/a.md", "/c.md"}
	got := withoutPath(list, "/a.md")
	if len(got) != 2 || got[0] != "/b.md" || got[1] != "/c.md" {
		t.Fatalf("got %v", got)
	}
	if len(withoutPath(list, "/none.md")) != 4 {
		t.Fatal("a path that is not there changed the list")
	}
	if len(withoutPath(nil, "/a.md")) != 0 {
		t.Fatal("an empty list stayed empty only by luck")
	}
}
