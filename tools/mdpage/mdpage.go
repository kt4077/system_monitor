package mdpage

import (
	"os"
	"path/filepath"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// Theme is the app's palette, for the parts of the page it draws itself.
type Theme struct {
	Dark   bool
	Bg     ui.Color
	Card   ui.Color
	Hover  ui.Color
	Border ui.Color
	Text   ui.Color
	Muted  ui.Color
	Accent ui.Color
	Green  ui.Color
	Red    ui.Color
}

// Env is what the app gives the tool.
type Env struct {
	Lang   string
	Theme  Theme
	Pick   func() (string, error)
	Save   func(suggested string, data []byte) error
	Copy   func(html, text string) error
	Notify func()
	// Show draws the page in the app's web view, and Native is that view:
	// the preview shows the very HTML a paste carries, not a likeness.
	Show   func(html string)
	Native func() ui.NativeWebView
}

// Tool renders Markdown as a page that pastes into the platforms' editors.
type Tool struct {
	mu        sync.Mutex
	src       string
	path      string
	theme     int
	themeName string
	plat      int
	platName  string
	tpl       int
	tplName   string
	// split is the share of the row the source takes; the drag that moves
	// it reads the pointer where it is in the window.
	split  float32
	dragOK bool
	dragX  float32
	notice string
	failed bool
	env    Env
}

// New is a tool with a page of its own: three parts of the row for the
// source, seven for the page, until the divider is dragged.
func New() *Tool { return &Tool{split: 0.3} }

// Source is the Markdown the page shows.
func (t *Tool) Source() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.src
}

// SetSource replaces the Markdown.
func (t *Tool) SetSource(src string) {
	t.mu.Lock()
	t.src = src
	t.mu.Unlock()
}

// Open reads a Markdown file.
func (t *Tool) Open(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	t.mu.Lock()
	t.src, t.path = string(data), path
	t.mu.Unlock()
	t.wake()
	return nil
}

// Theme is the index of the look the page is drawn in.
func (t *Tool) Theme() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.theme
}

// SetTheme picks another look.
func (t *Tool) SetTheme(i int) {
	if i < 0 || i >= themeCount() {
		i = 0
	}
	t.mu.Lock()
	t.theme = i
	t.mu.Unlock()
	t.wake()
}

func (t *Tool) wake() {
	if t.env.Notify != nil {
		t.env.Notify()
	}
}

func (t *Tool) setNotice(msg string, failed bool) {
	t.mu.Lock()
	t.notice, t.failed = msg, failed
	t.mu.Unlock()
	t.wake()
}

func (t *Tool) noticeText() (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.notice, t.failed
}

// base is the file's name without its extension.
func (t *Tool) base() string {
	t.mu.Lock()
	path := t.path
	t.mu.Unlock()
	if path == "" {
		return T("Untitled")
	}
	name := filepath.Base(path)
	return name[:len(name)-len(filepath.Ext(name))]
}

// page is the theme in use.
func (t *Tool) currentTheme() theme {
	return themes()[t.Theme()]
}

// previewOptions is how the native preview draws the page.
func previewOptions(th theme) *markdown.Options {
	return &markdown.Options{Theme: th.previewTheme()}
}

// Platform is the index of the site a copy goes to.
func (t *Tool) Platform() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.plat
}

// SetPlatform picks the site a copy goes to.
func (t *Tool) SetPlatform(i int) {
	if i < 0 || i >= platformCount() {
		i = 0
	}
	t.mu.Lock()
	t.plat = i
	t.mu.Unlock()
	t.wake()
}

// Template is the index of the page's shape.
func (t *Tool) Template() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.tpl
}

// SetTemplate picks another shape for the page.
func (t *Tool) SetTemplate(i int) {
	if i < 0 || i >= templateCount() {
		i = 0
	}
	t.mu.Lock()
	t.tpl = i
	t.mu.Unlock()
	t.wake()
}

// Clipboard is what a copy puts on the clipboard: the styled page, the source
// itself where the site reads Markdown, and the text beside it.
func (t *Tool) Clipboard() (html, text string) {
	src := t.Source()
	pf := platformAt(t.Platform())
	if pf.markdown {
		return "", src
	}
	return clipboardHTML(src, t.currentTheme(), pf, templateAt(t.Template())), plainText(src)
}

// SetSplit moves the divider, for a script: 0.5 splits the row in two.
func (t *Tool) SetSplit(f float32) {
	if f < 0.2 {
		f = 0.2
	}
	if f > 0.6 {
		f = 0.6
	}
	t.split = f
	t.wake()
}
