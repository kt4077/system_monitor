package mindmap

import (
	"strings"
	"testing"
)

// TestWrapTextKeepsEveryWord checks that wrapping breaks lines and loses
// nothing: the long node that used to be cut at sixty characters.
func TestWrapTextKeepsEveryWord(t *testing.T) {
	long := "这是一段很长的中文说明，用来验证节点不会把内容截断，而是折成多行显示，"
	long += "并且每一行都不会超过节点允许的宽度，内容一个字都不能少。"

	lines := wrapText(long, 200, 10)
	if len(lines) < 2 {
		t.Fatalf("no wrapping: %v", lines)
	}
	joined := strings.ReplaceAll(strings.Join(lines, ""), " ", "")
	if joined != strings.ReplaceAll(long, " ", "") {
		t.Fatalf("text lost:\n%v", lines)
	}
	for _, l := range lines {
		if w := textWidth(l, 10); w > 200+1e-3 {
			t.Fatalf("line %q is %.0f wide", l, w)
		}
	}
}

// TestWrapLatinAtSpaces prefers a space over a mid-word break.
func TestWrapLatinAtSpaces(t *testing.T) {
	lines := wrapText("the quick brown fox jumps over the lazy dog", 90, 10)
	joined := strings.Join(lines, " ")
	if joined != "the quick brown fox jumps over the lazy dog" {
		t.Fatalf("words lost: %v", lines)
	}
	for _, l := range lines {
		if strings.HasPrefix(l, " ") || strings.HasSuffix(l, " ") {
			t.Fatalf("line %q keeps a space", l)
		}
	}
}

// TestShortTextStaysOneLine keeps a short node as it was.
func TestShortTextStaysOneLine(t *testing.T) {
	lines := wrapText("短", 200, 10)
	if len(lines) != 1 || lines[0] != "短" {
		t.Fatalf("lines = %v", lines)
	}
}
