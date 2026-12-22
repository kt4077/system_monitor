package mdpage

import (
	"fmt"
	"html"
	"strings"
)

// document is the whole page, for saving as a file and opening in a browser:
// the body with the styles it carries, inside a page of the theme's colour.
func document(md string, t theme, title string, pf platform, tp template) string {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"zh\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	fmt.Fprintf(&b, "<title>%s</title>\n", html.EscapeString(title))
	b.WriteString("</head>\n")
	fmt.Fprintf(&b,
		"<body style=\"margin:0;padding:24px;background:%s\">\n<div style=\"max-width:720px;margin:0 auto;background:%s;color:%s;padding:%dpx;border-radius:%dpx;font-family:%s;font-size:%dpx;line-height:%s;-webkit-font-smoothing:antialiased\">\n",
		hex(t.bg), hex(t.bg), hex(t.text), int(int(t.pad)), int(t.radius), cssFont(t), int(t.body), "1.8")
	b.WriteString(renderBody(md, t, pf, tp))
	b.WriteString("\n</div>\n</body>\n</html>\n")
	return b.String()
}

// clipboardHTML is what the platforms get: the styled content alone, since a
// page's <html>, <head> and stylesheet are dropped as it is pasted.
func clipboardHTML(md string, t theme, pf platform, tp template) string {
	return fmt.Sprintf(
		"<div style=\"max-width:720px;margin:0 auto;background:%s;color:%s;padding:%dpx;border-radius:%dpx;font-family:%s;font-size:%dpx;line-height:1.8\">\n%s\n</div>",
		hex(t.bg), hex(t.text), int(t.pad), int(t.radius), cssFont(t), int(t.body), renderBody(md, t, pf, tp))
}

// plainText is the same content as text, for the editors that take no HTML.
func plainText(md string) string {
	lines := strings.Split(md, "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		t := strings.TrimSpace(l)
		switch {
		case t == "":
			out = append(out, "")
		case strings.HasPrefix(t, "```"):
			continue
		case strings.HasPrefix(t, "#"):
			out = append(out, strings.TrimSpace(strings.TrimLeft(t, "#")))
		case strings.HasPrefix(t, "- "), strings.HasPrefix(t, "* "), strings.HasPrefix(t, "+ "):
			out = append(out, "· "+strings.TrimSpace(t[2:]))
		case strings.HasPrefix(t, ">"):
			out = append(out, strings.TrimSpace(strings.TrimPrefix(t, ">")))
		case isRule(t):
			continue
		default:
			out = append(out, t)
		}
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// cssFont is the family the page reads in.
func cssFont(t theme) string {
	if t.serif {
		return "Songti SC, SimSun, Georgia, serif"
	}
	return "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'Microsoft YaHei', sans-serif"
}
