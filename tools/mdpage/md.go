package mdpage

import (
	"fmt"
	"html"
	"strings"

	"github.com/egoist/mygo/ui"
)

// renderBody turns Markdown into the HTML a platform keeps. Every element
// carries its styles on itself, and the shape of the markup follows the
// platform: what an editor drops is written another way from the start.
func renderBody(md string, t theme, pf platform, tp template) string {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var b strings.Builder
	i := 0
	opened := false // a section card is open
	firstPara := true
	section := 1
	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		if trimmed == "" {
			i++
			continue
		}
		// A fence keeps its lines as they are.
		if rest, ok := fenceStart(trimmed); ok {
			var code []string
			i++
			for i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```") &&
				!strings.HasPrefix(strings.TrimSpace(lines[i]), "~~~") {
				code = append(code, lines[i])
				i++
			}
			i++
			b.WriteString(preBlock(strings.Join(code, "\n"), rest, t, pf))
			continue
		}
		if level, text, ok := heading(trimmed); ok {
			// A card holds one section: the next heading closes it.
			if tp.sectionCards && level == 2 && opened {
				b.WriteString("</div>")
				opened = false
			}
			if tp.sectionCards && level == 2 {
				b.WriteString(fmt.Sprintf(
					`<div style="background:%s;padding:18px 20px;margin:0 0 18px;%s">`,
					hex(t.quote), cardRadius(pf, t)))
				opened = true
			}
			b.WriteString(headingBlock(level, text, t, pf, tp, section))
			if level == 2 {
				section++
			}
			i++
			continue
		}
		if isRule(trimmed) {
			b.WriteString(fmt.Sprintf(
				`<p style="border-top:1px solid %s;margin:32px 0;font-size:1px;line-height:1px">&nbsp;</p>`,
				hex(t.muted.Alpha(0.28))))
			i++
			continue
		}
		if strings.HasPrefix(trimmed, ">") {
			var quote []string
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">") {
				q := strings.TrimPrefix(strings.TrimSpace(lines[i]), ">")
				quote = append(quote, strings.TrimSpace(q))
				i++
			}
			b.WriteString(quoteBlock(strings.Join(quote, " "), t, pf))
			continue
		}
		if isTable(lines, i) {
			htmlTable, next := tableBlock(lines, i, t, pf)
			b.WriteString(htmlTable)
			i = next
			continue
		}
		if isListLine(trimmed) {
			htmlList, next := listBlock(lines, i, t, pf, 0)
			b.WriteString(htmlList)
			i = next
			continue
		}
		// A paragraph runs to the next blank line or block.
		var para []string
		for i < len(lines) {
			l := strings.TrimSpace(lines[i])
			if l == "" || headingOnly(l) || isRule(l) || strings.HasPrefix(l, ">") ||
				strings.HasPrefix(l, "```") || isListLine(l) || isTable(lines, i) {
				break
			}
			para = append(para, l)
			i++
		}
		text := strings.Join(para, " ")
		if tp.dropCap && firstPara {
			b.WriteString(dropCapPara(text, t, pf, tp))
		} else {
			b.WriteString(fmt.Sprintf(
				`<p style="margin:0 0 %.0fpx;line-height:1.9;letter-spacing:.01em">%s</p>`,
				tp.gap(), inline(text, t, pf)))
		}
		firstPara = false
	}
	if opened {
		b.WriteString("</div>")
	}
	return b.String()
}

// inline reads the marks inside a line: images, links, code, bold, italic and
// strikethrough.
func inline(s string, t theme, pf platform) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if strings.HasPrefix(s[i:], "![") || s[i] == '[' {
			start := i
			if s[i] == '!' {
				i++
			}
			if label, target, next, ok := mdLink(s, i); ok {
				if s[start] == '!' {
					radius := ""
					if pf.radius {
						radius = fmt.Sprintf("border-radius:%dpx;", int(t.radius))
					}
					b.WriteString(fmt.Sprintf(
						`<img src="%s" alt="%s" style="max-width:100%%;%smargin:12px 0;display:block">`,
						escapeAttr(target), escapeAttr(label), radius))
				} else {
					b.WriteString(fmt.Sprintf(
						`<a href="%s" style="color:%s;text-decoration:none;border-bottom:1px solid %s">%s</a>`,
						escapeAttr(target), hex(t.accent), hex(t.accent.Alpha(0.4)), escapeText(label)))
				}
				i = next
				continue
			}
			b.WriteString(escapeText(s[start : i+1]))
			if i < len(s) {
				i++
			}
			continue
		}
		if s[i] == '`' {
			if end := strings.IndexByte(s[i+1:], '`'); end >= 0 {
				round := ""
				if pf.radius {
					round = "border-radius:4px;"
				}
				b.WriteString(fmt.Sprintf(
					`<code style="background:%s;padding:2px 6px;%sfont-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:.9em">%s</code>`,
					hex(t.codeBg), round, escapeText(s[i+1:i+1+end])))
				i += end + 2
				continue
			}
		}
		if strings.HasPrefix(s[i:], "**") {
			if end := strings.Index(s[i+2:], "**"); end >= 0 {
				b.WriteString(`<strong style="font-weight:700;color:` + hex(t.text) + `">` +
					inline(s[i+2:i+2+end], t, pf) + `</strong>`)
				i += end + 4
				continue
			}
		}
		if strings.HasPrefix(s[i:], "~~") {
			if end := strings.Index(s[i+2:], "~~"); end >= 0 {
				b.WriteString(`<span style="text-decoration:line-through;color:` + hex(t.muted) + `">` +
					inline(s[i+2:i+2+end], t, pf) + `</span>`)
				i += end + 4
				continue
			}
		}
		if s[i] == '*' {
			if end := strings.IndexByte(s[i+1:], '*'); end > 0 {
				b.WriteString(`<em style="font-style:italic">` + inline(s[i+1:i+1+end], t, pf) + `</em>`)
				i += end + 2
				continue
			}
		}
		// Plain text, up to the next mark.
		next := len(s)
		for j := i + 1; j < len(s); j++ {
			if strings.ContainsRune("`*[!", rune(s[j])) {
				next = j
				break
			}
		}
		b.WriteString(escapeText(s[i:next]))
		i = next
	}
	return b.String()
}

// mdLink reads "[label](target)" at i.
func mdLink(s string, i int) (label, target string, next int, ok bool) {
	if i >= len(s) || s[i] != '[' {
		return "", "", i, false
	}
	close := strings.IndexByte(s[i:], ']')
	if close < 0 {
		return "", "", i, false
	}
	close += i
	if close+1 >= len(s) || s[close+1] != '(' {
		return "", "", i, false
	}
	end := strings.IndexByte(s[close+1:], ')')
	if end < 0 {
		return "", "", i, false
	}
	end += close + 1
	return s[i+1 : close], strings.TrimSpace(s[close+2 : end]), end + 1, true
}

func heading(line string) (int, string, bool) {
	level := 0
	for level < len(line) && line[level] == '#' {
		level++
	}
	if level == 0 || level > 6 || level >= len(line) || line[level] != ' ' {
		return 0, "", false
	}
	text := strings.TrimSpace(line[level:])
	if i := strings.LastIndex(text, " #"); i >= 0 && strings.Trim(text[i:], " #") == "" {
		text = strings.TrimSpace(text[:i])
	}
	return level, text, true
}

func headingOnly(line string) bool {
	_, _, ok := heading(line)
	return ok
}

// dropCapPara is the opening paragraph with its first letter swollen, as a
// magazine opens a story.
func dropCapPara(text string, t theme, pf platform, tp template) string {
	runes := []rune(text)
	if len(runes) == 0 {
		return ""
	}
	// The first letter stands a day of the rest: two sizes of the paragraph.
	cap := fmt.Sprintf(
		`<span style="float:left;font-size:2.6em;line-height:1;font-weight:700;color:%s;margin:4px 8px 0 0">%s</span>`,
		hex(t.accent), escapeText(string(runes[0])))
	return fmt.Sprintf(
		`<p style="margin:0 0 %.0fpx;line-height:1.9;letter-spacing:.01em">%s%s</p>`,
		tp.gap(), cap, inline(string(runes[1:]), t, pf))
}

// cardRadius rounds a section card where the platform keeps it.
func cardRadius(pf platform, t theme) string {
	if !pf.radius {
		return ""
	}
	return fmt.Sprintf("border-radius:%dpx", int(t.radius))
}

// headingBlock is a heading: a real one where the platform keeps it, a bold
// paragraph where it does not.
func headingBlock(level int, text string, t theme, pf platform, tp template, section int) string {
	body := inline(text, t, pf)
	if !pf.richHeadings {
		size := []float32{1.5, 1.3, 1.15, 1.05, 1, .96}[level-1]
		return fmt.Sprintf(
			`<p style="font-size:%.2fem;font-weight:700;line-height:1.5;color:%s;margin:%dpx 0 12px">%s</p>`,
			size, hex(t.text), []int{8, 28, 24, 20, 16, 14}[level-1], body)
	}
	if level == 1 {
		if tp.titleBlock {
			// A magazine opens with the title centred over a short rule.
			return fmt.Sprintf(
				`<h1 style="font-size:2em;font-weight:700;line-height:1.35;letter-spacing:.02em;`+
					`text-align:center;margin:0 0 10px;color:%s">%s</h1>`+
					`<p style="text-align:center;margin:0 0 30px"><span style="display:inline-block;`+
					`width:56px;height:3px;background:%s"></span></p>`,
				hex(t.text), body, hex(t.accent))
		}
		return fmt.Sprintf(
			`<h1 style="font-size:1.9em;font-weight:700;line-height:1.32;letter-spacing:-.01em;`+
				`margin:0 0 26px;padding:0 0 16px;border-bottom:2px solid %s;color:%s">%s</h1>`,
			hex(t.accent), hex(t.text), body)
	}
	if level == 2 {
		if tp.numberedSections {
			// Its number, as a badge, before the title.
			return fmt.Sprintf(
				`<h2 style="font-size:1.3em;font-weight:700;line-height:1.5;margin:%dpx 0 14px;color:%s">`+
					`<span style="display:inline-block;background:%s;color:%s;font-size:.68em;font-weight:700;`+
					`padding:2px 8px;margin-right:10px;vertical-align:2px%s">%s</span>%s</h2>`,
				int(tp.gap()+16), hex(t.text), hex(t.accent), hex(t.bg), badgeRadius(pf, t),
				fmt.Sprintf("%02d", section), body)
		}
		// A card already holds the room above the heading.
		top := int(tp.gap() + 16)
		if tp.sectionCards {
			top = 0
		}
		// A small square of the accent before it, as a section mark.
		return fmt.Sprintf(
			`<h2 style="font-size:1.4em;font-weight:700;line-height:1.4;margin:%dpx 0 16px;color:%s">`+
				`<span style="display:inline-block;width:6px;height:.85em;background:%s;margin-right:10px;vertical-align:-1px"></span>%s</h2>`,
			top, hex(t.text), hex(t.accent), body)
	}
	size := []float32{0, 0, 1.15, 1.05, 1, .96}[level-1]
	return fmt.Sprintf(
		`<h%d style="font-size:%.2fem;font-weight:700;line-height:1.45;margin:26px 0 12px;color:%s">%s</h%d>`,
		level, size, hex(t.text), body, level)
}

// badgeRadius rounds the number badge where the platform keeps it.
func badgeRadius(pf platform, t theme) string {
	if !pf.radius {
		return ""
	}
	return fmt.Sprintf(";border-radius:%dpx", int(t.radius)/2)
}

func quoteBlock(text string, t theme, pf platform) string {
	bg := ""
	if pf.backgrounds {
		bg = ";background:" + hex(t.quote)
	}
	radius := ""
	if pf.radius {
		radius = fmt.Sprintf(";border-radius:0 %dpx %dpx 0", int(t.radius), int(t.radius))
	}
	return fmt.Sprintf(
		`<blockquote style="margin:24px 0;padding:14px 18px;border-left:4px solid %s;color:%s;`+
			`font-style:italic;line-height:1.85%s%s">%s</blockquote>`,
		hex(t.accent), hex(t.muted), bg, radius, inline(text, t, pf))
}

func preBlock(code, lang string, t theme, pf platform) string {
	label := ""
	if lang != "" {
		label = fmt.Sprintf(
			`<div style="font-size:11px;letter-spacing:.08em;text-transform:uppercase;color:%s;margin-bottom:8px;font-family:ui-monospace,Menlo,monospace">%s</div>`,
			hex(t.muted), escapeText(lang))
	}
	round := ""
	if pf.radius {
		round = fmt.Sprintf("border-radius:%dpx;", int(t.radius))
	}
	return fmt.Sprintf(
		`<div style="background:%s;padding:16px 18px;%smargin:0 0 22px">%s`+
			`<pre style="margin:0;overflow-x:auto;font-size:13px;line-height:1.7"><code style="font-family:ui-monospace,SFMono-Regular,Menlo,monospace;color:%s">%s</code></pre></div>`,
		hex(t.codeBg), round, label, hex(t.text), escapeText(code))
}

// listBlock reads a list and everything nested under it. Where the platform
// keeps the marks of a list, it builds one; where its editor loses them, they
// are written out, with the indent that stands a wrapped line beside its mark.
func listBlock(lines []string, start int, t theme, pf platform, depth int) (string, int) {
	baseIndent := indentOf(lines[start])
	ordered := isOrdered(strings.TrimSpace(lines[start]))
	indent := float32(1.3) + float32(depth)*1.5
	number := 1

	var items []string
	i := start
	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			if i+1 < len(lines) && indentOf(lines[i+1]) > baseIndent &&
				isListLine(strings.TrimSpace(lines[i+1])) {
				i++
				continue
			}
			break
		}
		if indentOf(line) != baseIndent || !isListLine(trimmed) || isOrdered(trimmed) != ordered {
			break
		}
		text := listText(trimmed)
		i++
		sub := ""
		if i < len(lines) && indentOf(lines[i]) > baseIndent {
			sub, i = listBlock(lines, i, t, pf, depth+1)
		}
		items = append(items, t.item(text, ordered, number, indent, sub, pf))
		if ordered {
			number++
		}
	}

	var b strings.Builder
	if pf.nativeLists {
		tag := "ul"
		if ordered {
			tag = "ol"
		}
		fmt.Fprintf(&b, `<%s style="margin:0 0 20px;padding-left:%.1fem;line-height:1.9">`, tag, indent)
		for _, it := range items {
			fmt.Fprintf(&b, `<li style="margin:0 0 8px">%s</li>`, it)
		}
		fmt.Fprintf(&b, `</%s>`, tag)
		return b.String(), i
	}
	for _, it := range items {
		b.WriteString(it)
	}
	return b.String(), i
}

// item is one line of a list, with its mark.
func (t theme) item(text string, ordered bool, number int, indent float32, sub string, pf platform) string {
	body := inline(text, t, pf)
	mark := "•"
	if ordered {
		mark = fmt.Sprintf("%d.", number)
	}
	if pf.nativeLists {
		// The list itself holds the indent.
		return fmt.Sprintf(
			`<span style="color:%s;font-weight:600;margin-right:6px">%s</span>%s%s`,
			hex(t.accent), mark, body, sub)
	}
	// The negative indent pulls the mark into the margin, so a wrapped line
	// lines up under the text and not under the mark.
	return fmt.Sprintf(
		`<p style="margin:0 0 8px;padding-left:%.1fem;text-indent:-%.1fem;line-height:1.9">`+
			`<span style="color:%s;font-weight:600">%s</span>&nbsp;%s</p>%s`,
		indent, indent, hex(t.accent), mark, body, sub)
}

func isTable(lines []string, i int) bool {
	if i+1 >= len(lines) {
		return false
	}
	a, b := strings.TrimSpace(lines[i]), strings.TrimSpace(lines[i+1])
	return strings.HasPrefix(a, "|") && strings.Contains(a, "|") &&
		strings.HasPrefix(b, "|") && strings.Contains(b, "-")
}

// tableBlock reads a table: no lines inside it but the ones under the header,
// whose rule is the accent's.
func tableBlock(lines []string, i int, t theme, pf platform) (string, int) {
	head := cells(lines[i])
	i += 2
	var rows [][]string
	for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
		rows = append(rows, cells(lines[i]))
		i++
	}

	cell := "padding:11px 14px;text-align:left;line-height:1.65"
	if pf.borders {
		// A grid around every cell, in the accent the theme chose: the
		// table reads as part of the page, not as a break in it.
		cell += ";border:1px solid " + hex(t.accent.Alpha(0.32))
	}
	var b strings.Builder
	b.WriteString(`<table style="border-collapse:collapse;width:100%;margin:0 0 24px;font-size:.94em">`)

	headStyle := cell + ";font-weight:700"
	if pf.borders {
		headStyle += ";border-bottom:2px solid " + hex(t.accent)
	}
	if pf.backgrounds {
		headStyle += ";background:" + hex(t.quote)
	}
	b.WriteString("<thead><tr>")
	for _, h := range head {
		fmt.Fprintf(&b, `<th style="%s;color:%s">%s</th>`, headStyle, hex(t.text), inline(h, t, pf))
	}
	b.WriteString("</tr></thead><tbody>")
	for r, row := range rows {
		rowStyle := ""
		if pf.zebra && r%2 == 1 {
			rowStyle = fmt.Sprintf(` style="background:%s"`, hex(t.quote))
		}
		fmt.Fprintf(&b, `<tr%s>`, rowStyle)
		for _, c := range row {
			fmt.Fprintf(&b, `<td style="%s">%s</td>`, cell, inline(c, t, pf))
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</tbody></table>")
	return b.String(), i
}

func cells(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "|")
	line = strings.TrimSuffix(line, "|")
	parts := strings.Split(line, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func fenceStart(trimmed string) (string, bool) {
	if strings.HasPrefix(trimmed, "```") {
		return strings.TrimSpace(trimmed[3:]), true
	}
	if strings.HasPrefix(trimmed, "~~~") {
		return strings.TrimSpace(trimmed[3:]), true
	}
	return "", false
}

func isRule(line string) bool {
	s := strings.ReplaceAll(line, " ", "")
	if len(s) < 3 {
		return false
	}
	return s == strings.Repeat("-", len(s)) || s == strings.Repeat("*", len(s)) ||
		s == strings.Repeat("_", len(s))
}

func isListLine(line string) bool {
	if len(line) < 2 {
		return false
	}
	if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") || strings.HasPrefix(line, "+ ") {
		return true
	}
	j := 0
	for j < len(line) && line[j] >= '0' && line[j] <= '9' {
		j++
	}
	return j > 0 && j+1 < len(line) && (line[j] == '.' || line[j] == ')')
}

func isOrdered(line string) bool {
	return len(line) > 0 && line[0] >= '0' && line[0] <= '9'
}

func listText(line string) string {
	if isOrdered(line) {
		if i := strings.IndexAny(line, ".)"); i >= 0 {
			return strings.TrimSpace(line[i+1:])
		}
	}
	return strings.TrimSpace(line[2:])
}

func indentOf(line string) int {
	n := 0
	for n < len(line) && (line[n] == ' ' || line[n] == '\t') {
		if line[n] == '\t' {
			n += 4
		} else {
			n++
		}
	}
	return n
}

func escapeText(s string) string { return html.EscapeString(s) }

func escapeAttr(s string) string {
	r := strings.NewReplacer(`"`, "&quot;", "&", "&amp;", "<", "&lt;", ">", "&gt;")
	return r.Replace(s)
}

// hex writes a colour as CSS takes it, with its alpha when it has one: a
// border meant to be faint must not come out solid.
func hex(c ui.Color) string {
	if c.A == 0xff {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("rgba(%d,%d,%d,%.2f)", c.R, c.G, c.B, float32(c.A)/255)
}
