package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestEveryWordIsTranslated catches a key used by the app but missing from
// the dictionary: T would then show the key itself, in English, inside a
// Chinese page.
func TestEveryWordIsTranslated(t *testing.T) {
	used := map[string]bool{}
	patterns := []*regexp.Regexp{
		// The app's own words only: tool.T(...) is the tool's dictionary.
		regexp.MustCompile(`(?:^|[^.\w])T\("([^"]+)"\)`),
		regexp.MustCompile(`(?:^|[^.\w])Tf\("([^"]+)"`),
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") || name == "i18n.go" {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, re := range patterns {
			for _, m := range re.FindAllStringSubmatch(string(src), -1) {
				used[m[len(m)-1]] = true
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
