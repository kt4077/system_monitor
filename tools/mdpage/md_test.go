package mdpage

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

const sample = `# 标题

一段**加粗**、*斜体*、` + "`code`" + ` 和 [链接](https://example.com)。

> 引用一行

- 一
- 二
  - 二点一

1. 甲
2. 乙

| 名称 | 值 |
|---|---|
| a | 1 |

` + "```go" + `
func main() {}
` + "```" + `
`

// TestRenderKeepsStyles checks the paste: every element carries its own
// styles, since the platforms drop a stylesheet.
func TestRenderKeepsStyles(t *testing.T) {
	th := themes()[0]
	out := renderBody(sample, th, platforms()[0], templates()[0])

	for _, want := range []string{
		"<h1", "border-bottom:2px solid #1f6feb",
		"<strong", "<em", "<code", "<a href=\"https://example.com\"",
		"<blockquote", "<ul", "<ol", "<table", "<th", "<td", "<pre",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	// No class and no stylesheet: only inline styles survive a paste.
	if strings.Contains(out, "class=") || strings.Contains(out, "<style") {
		t.Errorf("the markup leans on a stylesheet:\n%s", out)
	}
	// Nested list sits inside its item.
	if !strings.Contains(out, "<ul style=\"margin:0 0 20px;padding-left:1.3em") ||
		!strings.Contains(out, "padding-left:2.8em") {
		t.Errorf("the nested list lost its indent:\n%s", out)
	}
	// A written-out mark indents; a native list does not indent twice.
	wechat := renderBody(sample, themes()[0], platforms()[1], templates()[0])
	if !strings.Contains(wechat, "text-indent:-1.3em") {
		t.Errorf("the mark of a written-out list lost its indent:\n%s", wechat)
	}
	if strings.Contains(wechat, "<ul") || strings.Contains(wechat, "<ol") {
		t.Errorf("a platform that loses list marks still got a list:\n%s", wechat)
	}
	toutiao := renderBody(sample, themes()[0], platformAt(3), templates()[0])
	if strings.Contains(toutiao, "<h1") || strings.Contains(toutiao, "<h2") {
		t.Errorf("头条号 drops headings, yet they are there:\n%s", toutiao)
	}
	if strings.Contains(toutiao, "border-radius") {
		t.Errorf("头条号 drops radius, yet it is there:\n%s", toutiao)
	}
}

// TestRenderEscapes checks that text is escaped and marks still work.
func TestRenderEscapes(t *testing.T) {
	out := renderBody("a < b & c \"quoted\" **粗**\n", themes()[0], platforms()[0], templates()[0])
	if !strings.Contains(out, "a &lt; b &amp; c") {
		t.Fatalf("text not escaped:\n%s", out)
	}
	if strings.Contains(out, "<b") {
		t.Fatalf("a stray tag:\n%s", out)
	}
}

// TestClipboardHTMLHasNoPage checks what the platforms get: content only.
func TestClipboardHTMLHasNoPage(t *testing.T) {
	out := clipboardHTML("# 标题", themes()[0], platforms()[0], templates()[0])
	if strings.Contains(out, "<html") || strings.Contains(out, "<body") {
		t.Fatalf("a whole page went to the clipboard:\n%s", out)
	}
	if !strings.Contains(out, "background:#ffffff") {
		t.Fatalf("no theme in the box:\n%s", out)
	}
	doc := document("# 标题", themes()[5], "t", platforms()[0], templates()[0])
	if !strings.Contains(doc, "<!DOCTYPE html>") || !strings.Contains(doc, "#15171a") {
		t.Fatalf("the saved page is not a page of its theme:\n%s", doc)
	}
}

// TestPlainText checks the text flavour, for the editors that take no HTML.
func TestPlainText(t *testing.T) {
	got := plainText("# 标题\n\n- 一\n> 引\n")
	want := "标题\n\n· 一\n引"
	if got != want {
		t.Fatalf("plain = %q, want %q", got, want)
	}
}

// TestThemesHaveNames checks every look is translated and dark enough.
func TestThemesHaveNames(t *testing.T) {
	for _, th := range themes() {
		if _, ok := texts[th.name]; !ok {
			t.Errorf("missing translation for %q", th.name)
		}
		if c := contrast(th.text, th.bg); c < 7 {
			t.Errorf("%s: contrast %.1f is below 7", th.key, c)
		}
	}
}

// contrast is WCAG's ratio of two colours.
func contrast(a, b ui.Color) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func luminance(c ui.Color) float64 {
	ch := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(c.R) + 0.7152*ch(c.G) + 0.0722*ch(c.B)
}

// TestTemplatesShapeThePage checks what each shape changes, so that the menu
// does something rather than relabelling the same page.
func TestTemplatesShapeThePage(t *testing.T) {
	src := "# 标题\n\n开头一段文字。\n\n## 第一节\n\n- 一\n\n## 第二节\n\n- 二\n"
	th, pf := themes()[0], platformAt(0)

	article := renderBody(src, th, pf, templateAt(0))
	if strings.Contains(article, "float:left") || strings.Contains(article, "<div style=\"background") {
		t.Errorf("the plain page took a shape of its own:\n%s", article)
	}

	magazine := renderBody(src, th, pf, templateAt(1))
	if !strings.Contains(magazine, "float:left") {
		t.Errorf("the magazine did not swell the first letter:\n%s", magazine)
	}
	if !strings.Contains(magazine, "text-align:center") {
		t.Errorf("the magazine did not centre the title:\n%s", magazine)
	}

	cards := renderBody(src, th, pf, templateAt(2))
	if n := strings.Count(cards, "<div style=\"background"); n != 2 {
		t.Errorf("the cards page has %d section cards, want 2:\n%s", n, cards)
	}
	if !strings.HasSuffix(strings.TrimSpace(cards), "</div>") {
		t.Errorf("a section card was left open:\n%s", cards)
	}

	guide := renderBody(src, th, pf, templateAt(3))
	if !strings.Contains(guide, ">01<") || !strings.Contains(guide, ">02<") {
		t.Errorf("the guide did not number its sections:\n%s", guide)
	}
	// A tight page closes the gaps: 14 points, not 20.
	if !strings.Contains(guide, "margin:0 0 14px") {
		t.Errorf("the guide kept the roomy gaps:\n%s", guide)
	}
}

// TestTemplateNames are words of the page, so each one is translated.
func TestTemplateNames(t *testing.T) {
	for _, tp := range templates() {
		if _, ok := texts[tp.name]; !ok {
			t.Errorf("missing translation for %q", tp.name)
		}
	}
	for _, pf := range platforms() {
		if _, ok := texts[pf.name]; !ok {
			t.Errorf("missing translation for %q", pf.name)
		}
	}
}

// TestTableBordersTakeTheAccent checks that a table's grid is the theme's
// accent, and that a platform which drops borders gets none.
func TestTableBordersTakeTheAccent(t *testing.T) {
	src := "| a | b |\n|---|---|\n| 1 | 2 |\n"
	for _, th := range themes() {
		out := renderBody(src, th, platformAt(0), templateAt(0))
		want := "border:1px solid " + hex(th.accent.Alpha(0.32))
		if !strings.Contains(out, want) {
			t.Errorf("%s: the cells have no accent grid:\n%s", th.key, out)
		}
	}
	toutiao := renderBody(src, themes()[0], platformAt(3), templateAt(0))
	if strings.Contains(toutiao, "border:1px solid") {
		t.Errorf("头条号 drops borders, yet they are there:\n%s", toutiao)
	}
}
