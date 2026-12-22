package mindmap

import (
	"strings"
	"unicode"
)

// node is one node of the map: a heading, a list item, or a paragraph that
// hangs under them. The tree comes from the markdown and nothing else, so a
// file read again gives the same map.
type node struct {
	text      string
	children  []*node
	parent    *node
	collapsed bool

	// Filled by layout, in points, before the scroll offset.
	x, y, w, h float32
	subH       float32
	lines      []string // the text, broken to fit the node's width
}

// visibleChildren are the ones that show: none when the node is folded.
func (n *node) visibleChildren() []*node {
	if n.collapsed {
		return nil
	}
	return n.children
}

// foldCount is how many nodes a fold would hide.
func (n *node) foldCount() int {
	total := 0
	for _, c := range n.children {
		total += 1 + c.foldCount()
	}
	return total
}

// parse reads a markdown document as a tree: headings nest by level, list
// items nest by indentation under the item before them, and the lines of a
// paragraph hang under the deepest node so far. Code, tables, rules and
// frontmatter carry nothing a map wants.
func parse(md string) *node {
	root := &node{text: ""}
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")

	// Frontmatter: the first line is ---, and another closes it.
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		for i := 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "---" {
				lines = lines[i+1:]
				break
			}
		}
	}

	type rung struct {
		level int
		node  *node
	}
	var headings []rung
	var listIndent []int
	var listNode []*node
	fence := ""
	quote := -1 // the index of the node a blockquote runs into

	for _, raw := range lines {
		line := strings.TrimRight(raw, " \t")
		trimmed := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fence = trimmed[:3]
			continue
		}
		if trimmed == "" || trimmed == "---" || trimmed == "***" || trimmed == "___" {
			quote = -1
			continue
		}
		// Tables and HTML blocks are noise in a map.
		if strings.HasPrefix(trimmed, "|") || strings.HasPrefix(trimmed, "<!--") {
			continue
		}

		// A blockquote is one node, its lines joined: "> a" then "> b".
		if rest, ok := strings.CutPrefix(trimmed, ">"); ok {
			text := cleanInline(strings.TrimSpace(rest))
			if text == "" {
				continue
			}
			if quote >= 0 && quote < len(listNode) && listIndent[len(listIndent)-1] == -1 {
				listNode[quote].text += " " + text
				continue
			}
			parent := root
			if len(headings) > 0 {
				parent = headings[len(headings)-1].node
			}
			if len(listNode) > 0 {
				parent = listNode[len(listNode)-1]
			}
			n := &node{text: text}
			attach(parent, n)
			listIndent = append(listIndent, -1)
			listNode = append(listNode, n)
			quote = len(listNode) - 1
			continue
		}
		quote = -1

		if level, text, ok := headingLine(trimmed); ok {
			for len(headings) > 0 && headings[len(headings)-1].level >= level {
				headings = headings[:len(headings)-1]
			}
			parent := root
			if len(headings) > 0 {
				parent = headings[len(headings)-1].node
			}
			n := &node{text: text}
			attach(parent, n)
			headings = append(headings, rung{level, n})
			listIndent, listNode = nil, nil
			continue
		}

		if indent, text, ok := listLine(line); ok {
			dropQuotes(&listIndent, &listNode)
			for len(listIndent) > 0 && listIndent[len(listIndent)-1] >= indent {
				listIndent = listIndent[:len(listIndent)-1]
				listNode = listNode[:len(listNode)-1]
			}
			parent := root
			if len(headings) > 0 {
				parent = headings[len(headings)-1].node
			}
			if len(listNode) > 0 {
				parent = listNode[len(listNode)-1]
			}
			n := &node{text: text}
			attach(parent, n)
			listIndent = append(listIndent, indent)
			listNode = append(listNode, n)
			continue
		}

		// A paragraph line belongs to the deepest node, as its own child so
		// that folding that node hides it too. Unindented text after a list
		// is not part of its last item: the list ends there.
		dropQuotes(&listIndent, &listNode)
		if len(line) > 0 && line[0] != ' ' && line[0] != '\t' {
			listIndent, listNode = nil, nil
		}
		parent := root
		if len(headings) > 0 {
			parent = headings[len(headings)-1].node
		}
		if len(listNode) > 0 {
			parent = listNode[len(listNode)-1]
		}
		attach(parent, &node{text: cleanInline(trimmed)})
	}

	// A document with one top heading reads better as that heading: it is
	// the title, and an empty root above it would draw a node with nothing
	// in it.
	if len(root.children) == 1 {
		only := root.children[0]
		only.parent = nil
		return only
	}
	return root
}

// dropQuotes takes the blockquote nodes off the stack: the lines after a
// quote are not inside it.
func dropQuotes(indents *[]int, nodes *[]*node) {
	for len(*indents) > 0 && (*indents)[len(*indents)-1] == -1 {
		*indents = (*indents)[:len(*indents)-1]
		*nodes = (*nodes)[:len(*nodes)-1]
	}
}

func attach(parent, n *node) {
	n.parent = parent
	parent.children = append(parent.children, n)
}

// headingLine reads "# Title" into its level and text.
func headingLine(line string) (int, string, bool) {
	level := 0
	for level < len(line) && line[level] == '#' {
		level++
	}
	if level == 0 || level > 6 {
		return 0, "", false
	}
	rest := strings.TrimSpace(line[level:])
	// "## Title ##" closes with hashes that are not part of the title.
	if i := strings.Index(rest, " #"); i >= 0 {
		tail := strings.TrimSpace(rest[i:])
		if tail != "" && strings.Trim(tail, "#") == "" {
			rest = strings.TrimSpace(rest[:i])
		}
	}
	if rest == "" {
		return 0, "", false
	}
	return level, cleanInline(rest), true
}

// listLine reads a bullet or numbered item into its indentation and text.
func listLine(line string) (int, string, bool) {
	indent := 0
	for indent < len(line) && (line[indent] == ' ' || line[indent] == '\t') {
		if line[indent] == '\t' {
			indent += 4
		} else {
			indent++
		}
	}
	rest := line[indent:]
	if len(rest) < 2 {
		return 0, "", false
	}
	switch rest[0] {
	case '-', '*', '+':
		if rest[1] != ' ' {
			return 0, "", false
		}
		rest = strings.TrimSpace(rest[2:])
	default:
		// "1. text" or "1) text"
		i := 0
		for i < len(rest) && rest[i] >= '0' && rest[i] <= '9' {
			i++
		}
		if i == 0 || i >= len(rest) || (rest[i] != '.' && rest[i] != ')') {
			return 0, "", false
		}
		if i+1 >= len(rest) || rest[i+1] != ' ' {
			return 0, "", false
		}
		rest = strings.TrimSpace(rest[i+1:])
	}
	// "- [ ] task" and "- [x] task" carry a checkbox, not words.
	if len(rest) > 2 && rest[0] == '[' && rest[2] == ']' &&
		(rest[1] == ' ' || rest[1] == 'x' || rest[1] == 'X') {
		rest = strings.TrimSpace(rest[3:])
	}
	if rest == "" {
		return 0, "", false
	}
	return indent, cleanInline(rest), true
}

// cleanInline drops the marks a map cannot draw: emphasis, code and links
// keep their words, images their alt text.
func cleanInline(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		switch {
		case strings.HasPrefix(s[i:], "!["):
			if alt, next, ok := linkAt(s, i+1); ok {
				b.WriteString(alt)
				i = next
				continue
			}
			b.WriteByte(s[i])
			i++
		case s[i] == '[':
			if text, next, ok := linkAt(s, i); ok {
				b.WriteString(text)
				i = next
				continue
			}
			b.WriteByte(s[i])
			i++
		case s[i] == '\\' && i+1 < len(s):
			// A backslash keeps the mark after it as a character.
			b.WriteByte(s[i+1])
			i += 2
		case s[i] == '<':
			// An inline tag such as <br> draws nothing in a node; "a < b"
			// is text and stays.
			if end := strings.IndexByte(s[i:], '>'); end > 1 && isTag(s[i+1:i+end]) {
				i += end + 1
				continue
			}
			b.WriteByte(s[i])
			i++
		case s[i] == '*' || s[i] == '_' || s[i] == '`' || s[i] == '~':
			i++
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	// Nothing is cut: a long paragraph keeps its words, and the layout
	// wraps them over as many lines as it takes.
	return strings.TrimSpace(b.String())
}

// isTag tells whether the inside of "<...>" is a tag's name.
func isTag(s string) bool {
	if s == "" || strings.ContainsAny(s, " \t") {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '/' {
			return false
		}
	}
	return true
}

// linkAt reads "[text](url)" at i and returns its text and the index after.
func linkAt(s string, i int) (string, int, bool) {
	if i >= len(s) || s[i] != '[' {
		return "", i, false
	}
	close := strings.IndexByte(s[i:], ']')
	if close < 0 {
		return "", i, false
	}
	close += i
	if close+1 >= len(s) || s[close+1] != '(' {
		return "", i, false
	}
	end := strings.IndexByte(s[close+1:], ')')
	if end < 0 {
		return "", i, false
	}
	end += close + 1
	return s[i+1 : close], end + 1, true
}
