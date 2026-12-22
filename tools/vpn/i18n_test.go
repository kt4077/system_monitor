package vpn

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
		regexp.MustCompile(`e\.T\("([^"]+)"\)`),
		regexp.MustCompile(`t\.logtr\("([^"]+)"\)`),
		regexp.MustCompile(`\bt\.tr\("([^"]+)"\)`),
		regexp.MustCompile(`\blogtr\("([^"]+)"`),
		regexp.MustCompile(`\btr\("([^"]+)"\)`),
		regexp.MustCompile(`\berrf\("([^"]+)"`),
		regexp.MustCompile(`\btrs\("([^"]+)"`),
	}
	for _, name := range []string{"page.go", "vpn.go", "sub.go", "core.go", "helper_darwin.go", "proxy_darwin.go"} {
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
