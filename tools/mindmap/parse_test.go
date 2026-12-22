package mindmap

import "testing"

const sample = `---
title: thing
---

# 项目 Alpha

一段介绍。

## 目标

- 三个月上线
- 团队 5 人
  - 后端 2
  - 前端 2
- 预算 200 万

### 风险

1. 招人慢
2. 需求变更

## 排期

` + "```go" + `
func main() {}
` + "```" + `

| a | b |
|---|---|
| 1 | 2 |

### 里程碑

- M1 **原型**
- M2 [发布](https://example.com)
`

func TestParseMakesTheTree(t *testing.T) {
	root := parse(sample)
	if root.text != "项目 Alpha" {
		t.Fatalf("root = %q", root.text)
	}
	// The paragraph under the title, then the two headings.
	if len(root.children) != 3 {
		t.Fatalf("root has %d children: %v", len(root.children), childTexts(root))
	}
	if root.children[0].text != "一段介绍。" {
		t.Fatalf("paragraph = %q", root.children[0].text)
	}
	goal := root.children[1]
	if goal.text != "目标" {
		t.Fatalf("second child = %q", goal.text)
	}
	// Three list items, the middle one of which has two nested.
	if len(goal.children) != 4 {
		t.Fatalf("目标 has %d children: %v", len(goal.children), childTexts(goal))
	}
	if goal.children[0].text != "三个月上线" {
		t.Fatalf("list item = %q", goal.children[0].text)
	}
	team := goal.children[1]
	if len(team.children) != 2 {
		t.Fatalf("团队 has %d children: %v", len(team.children), childTexts(team))
	}
	if team.children[0].text != "后端 2" {
		t.Fatalf("nested = %q", team.children[0].text)
	}
	// ### 风险 is deeper than ## 目标, so it hangs under it, after the list.
	risk := goal.children[3]
	if risk.text != "风险" {
		t.Fatalf("deep heading = %q", risk.text)
	}
	if len(risk.children) != 2 || risk.children[0].text != "招人慢" {
		t.Fatalf("risks = %v", childTexts(risk))
	}
	// Code fences and tables leave nothing behind.
	walkAll(root, func(n *node) {
		if n.text == "a" || n.text == "func main() {}" {
			t.Fatalf("noise got in: %q", n.text)
		}
	})
}

func TestParseKeepsMarksOut(t *testing.T) {
	root := parse("## **[发布](https://x.com) 计划**\n")
	if root.text != "发布 计划" {
		t.Fatalf("text = %q", root.text)
	}
}

func TestParseEmphasisAndImages(t *testing.T) {
	a := parse("# A\n- ![图](a.png) 说明\n- `code` 与 ~~删除~~\n")
	if len(a.children) != 2 {
		t.Fatalf("children = %v", childTexts(a))
	}
	if a.children[0].text != "图 说明" {
		t.Fatalf("image = %q", a.children[0].text)
	}
	if a.children[1].text != "code 与 删除" {
		t.Fatalf("marks = %q", a.children[1].text)
	}
}

func TestParseSingleTitle(t *testing.T) {
	root := parse("# Only\n")
	if root.text != "Only" || root.parent != nil {
		t.Fatalf("root = %+v", root.text)
	}
}

func TestFoldCount(t *testing.T) {
	root := parse("# A\n## B\n### C\n")
	// A -> B -> C
	if got := root.foldCount(); got != 2 {
		t.Fatalf("foldCount = %d, want 2", got)
	}
}

func childTexts(n *node) []string {
	out := make([]string, 0, len(n.children))
	for _, c := range n.children {
		out = append(out, c.text)
	}
	return out
}

// TestParseOddMarkdown covers the syntax that used to come out wrong: closing
// hashes, quotes, checkboxes, link titles, escapes and inline tags.
func TestParseOddMarkdown(t *testing.T) {
	md := "## 标题 ##\n\n" +
		"> 引用一\n> 引用二\n" +
		"- [ ] 待办\n- [x] 做完\n" +
		"[链接](https://x.com \"备注\")\n" +
		"a < b 与 <br> 换行\n"
	root := parse(md)
	if root.text != "标题" {
		t.Fatalf("heading = %q", root.text)
	}
	want := []string{"引用一 引用二", "待办", "做完", "链接", "a < b 与  换行"}
	if len(root.children) != len(want) {
		t.Fatalf("children = %v", childTexts(root))
	}
	for i, w := range want {
		if got := root.children[i].text; got != w {
			t.Errorf("child %d = %q, want %q", i, got, w)
		}
	}
	// The quote must not hold the lines after it.
	if len(root.children[0].children) != 0 {
		t.Fatalf("the quote swallowed %v", childTexts(root.children[0]))
	}
}

// TestParseQuotedList keeps a list item under a quote's heading, not under
// the quote.
func TestParseQuotedList(t *testing.T) {
	root := parse("# A\n> 引用\n- 项目\n")
	if len(root.children) != 2 {
		t.Fatalf("children = %v", childTexts(root))
	}
	if root.children[1].text != "项目" {
		t.Fatalf("item = %q", root.children[1].text)
	}
}

// TestParseEscapes keeps what a backslash protects and drops inline tags.
func TestParseEscapes(t *testing.T) {
	root := parse("# A\n- \\*字面星号\\* <b>粗</b>\n")
	if got := root.children[0].text; got != "*字面星号* 粗" {
		t.Fatalf("text = %q", got)
	}
}

// TestFoldToggle checks the one button's two sides: an open map offers to
// fold, a folded one offers to open, and the root never folds away.
func TestFoldToggle(t *testing.T) {
	tool := New()
	tool.root = parse("# A\n## B\n- c\n- d\n")

	if !tool.fullyExpanded() {
		t.Fatal("a new map is open")
	}
	tool.collapseAll()
	if tool.fullyExpanded() {
		t.Fatal("collapseAll left the map open")
	}
	if tool.root.collapsed {
		t.Fatal("the root folded, hiding the whole map")
	}
	// The root's child folded, and its own children with it.
	if !tool.root.children[0].collapsed {
		t.Fatal("B did not fold")
	}
	tool.expandAll()
	if !tool.fullyExpanded() {
		t.Fatal("expandAll left a node folded")
	}
	// A fold anywhere counts as not open.
	tool.root.children[0].collapsed = true
	if tool.fullyExpanded() {
		t.Fatal("a folded node read as open")
	}
}
