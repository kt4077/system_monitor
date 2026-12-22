package mindmap

import (
	"os"
	"regexp"
	"testing"
)

// TestEveryWordIsTranslated catches a key used by the page but missing from
// the dictionary: T would then show the key itself, in English, inside a
// Chinese page.
func TestEveryWordIsTranslated(t *testing.T) {
	used := map[string]bool{}
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`\bT\("([^"]+)"\)`),
		regexp.MustCompile(`\bTf\("([^"]+)"`),
	}
	for _, name := range []string{"page.go", "mindmap.go", "svg.go"} {
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, re := range patterns {
			for _, m := range re.FindAllStringSubmatch(string(src), -1) {
				used[m[1]] = true
			}
		}
	}
	for key := range used {
		if _, ok := texts[key]; !ok {
			t.Errorf("missing translation for %q", key)
		}
	}
	for key, pair := range texts {
		if pair[0] == "" || pair[1] == "" {
			t.Errorf("%q has an empty translation", key)
		}
	}
}

// TestPaletteNamesAreTranslated covers the names a menu shows: they are read
// from the palette's own key, which the page's scan cannot see.
func TestPaletteNamesAreTranslated(t *testing.T) {
	for _, pal := range palettes(Theme{}) {
		if _, ok := texts[pal.name]; !ok {
			t.Errorf("missing translation for %q", pal.name)
		}
		if len(pal.hues) == 0 {
			t.Errorf("%s has no colours", pal.key)
		}
	}
}
