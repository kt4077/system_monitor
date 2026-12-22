package mindmap

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// Theme is the app's palette, in the colours the map needs.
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
	Amber  ui.Color
	Red    ui.Color
}

// Env is what the app gives the tool: its language, its palette, and the
// system's file dialogs. The tool asks for nothing else.
type Env struct {
	Lang   string
	Theme  Theme
	Pick   func() (string, error)
	Save   func(suggested string, data []byte) error
	Notify func()
	Recent []string
	// Remember remembers a file the user opened, for the next launch, and
	// Forget drops one from that list.
	Remember func(path string)
	Forget   func(path string)
	// Palette is the colours to draw with, and RememberPalette keeps a new
	// choice for the next launch.
	Palette         int
	RememberPalette func(int)
	// Format is the export format to start with, and RememberFormat keeps a
	// new choice.
	Format         int
	RememberFormat func(int)
	// Link is the connector to start with, and RememberLink keeps a new
	// choice.
	Link         int
	RememberLink func(int)
	// Render draws into windows of its own, off screen, and returns the
	// pixels: size is how large the map is, which draw reports as it lays
	// it out, and ox, oy are the corner of the part being drawn. A map
	// larger than any window is drawn in tiles and stitched.
	Render func(size func() (w, h float32), draw func(c *ui.Context, ox, oy float32)) (png []byte, err error)
}

// Tool draws a markdown file as a mind map. One file at a time, read from
// disk: the map is a view of the file, never a second copy of it.
type Tool struct {
	mu       sync.Mutex
	lang     string
	root     *node
	path     string
	zoom     float32
	dirty    bool
	m        metrics
	notice   string
	failed   bool
	palette  int
	format   int
	link     int
	linkName string
	// The names the two menus show, kept on the tool so that the widget's
	// chosen value outlives the frame that built it.
	paletteName string
	formatName  string
	// The size a picture needs, as drawing it reports.
	picW, picH float32
	pan        ui.ScrollState
	dragOn     bool
	dragX      float32
	dragY      float32
	env        Env
}

// New is a tool with nothing open.
func New() *Tool { return &Tool{zoom: 1} }

// Link is the index of the shape and style its connectors are drawn in.
func (t *Tool) Link() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.link
}

// SetLink picks another connector, and remembers it.
func (t *Tool) SetLink(i int) {
	if i < 0 || i >= linkCount() {
		i = 0
	}
	t.mu.Lock()
	t.link = i
	t.mu.Unlock()
	if t.env.RememberLink != nil {
		t.env.RememberLink(i)
	}
	t.wake()
}

// Format is the index of the file format the map is exported in.
func (t *Tool) Format() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.format
}

// SetFormat picks another export format, and remembers it.
func (t *Tool) SetFormat(f int) {
	if f < 0 || f >= formatCount() {
		f = 0
	}
	t.mu.Lock()
	t.format = f
	t.mu.Unlock()
	if t.env.RememberFormat != nil {
		t.env.RememberFormat(f)
	}
	t.wake()
}

// Palette is the index of the colours the map is drawn in.
func (t *Tool) Palette() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.palette
}

// SetPalette picks another set of colours, and remembers it.
func (t *Tool) SetPalette(i int) {
	t.mu.Lock()
	t.palette = i
	t.mu.Unlock()
	if t.env.RememberPalette != nil {
		t.env.RememberPalette(i)
	}
	t.wake()
}

// Path is the file the map shows.
func (t *Tool) Path() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.path
}

// Open reads a markdown file and maps it.
func (t *Tool) Open(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	root := parse(string(data))
	if strings.TrimSpace(root.text) == "" {
		// Several top headings and no title: the file's name is the root.
		root.text = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	t.mu.Lock()
	t.root, t.path = root, path
	t.dirty, t.notice, t.failed = true, "", false
	t.pan.X, t.pan.Y = slack, slack
	t.mu.Unlock()
	if t.env.Remember != nil {
		t.env.Remember(path)
	}
	t.wake()
	return nil
}

// Reload reads the open file again, keeping the folds of the nodes that are
// still there.
func (t *Tool) Reload() error {
	t.mu.Lock()
	path := t.path
	t.mu.Unlock()
	if path == "" {
		return nil
	}
	folds := map[string]bool{}
	t.mu.Lock()
	if t.root != nil {
		collectFolds(t.root, "", folds)
	}
	t.mu.Unlock()

	data, err := os.ReadFile(path)
	if err != nil {
		t.fail(err)
		return err
	}
	root := parse(string(data))
	applyFolds(root, "", folds)
	t.mu.Lock()
	t.root = root
	t.dirty = true
	t.mu.Unlock()
	t.wake()
	return nil
}

// Close forgets the open file.
func (t *Tool) Close() {
	t.mu.Lock()
	t.root, t.path, t.notice = nil, "", ""
	t.mu.Unlock()
	t.wake()
}

func collectFolds(n *node, prefix string, into map[string]bool) {
	key := prefix + "/" + n.text
	if n.collapsed {
		into[key] = true
	}
	for _, c := range n.children {
		collectFolds(c, key, into)
	}
}

func applyFolds(n *node, prefix string, folds map[string]bool) {
	key := prefix + "/" + n.text
	if folds[key] {
		n.collapsed = true
	}
	for _, c := range n.children {
		applyFolds(c, key, folds)
	}
}

func (t *Tool) wake() {
	if t.env.Notify != nil {
		t.env.Notify()
	}
}

func (t *Tool) fail(err error) {
	t.mu.Lock()
	t.notice, t.failed = err.Error(), true
	t.mu.Unlock()
}

// setZoom steps the zoom, keeping it in a range a map stays readable in.
func (t *Tool) setZoom(z float32) {
	if z < 0.4 {
		z = 0.4
	}
	if z > 2.5 {
		z = 2.5
	}
	t.mu.Lock()
	t.zoom, t.dirty = z, true
	t.mu.Unlock()
	t.wake()
}

var zoomSteps = []float32{0.4, 0.5, 0.65, 0.8, 1, 1.2, 1.5, 1.8, 2.2, 2.5}

func nextZoom(z float32, up bool) float32 {
	if up {
		for _, s := range zoomSteps {
			if s > z+0.001 {
				return s
			}
		}
		return zoomSteps[len(zoomSteps)-1]
	}
	for i := len(zoomSteps) - 1; i >= 0; i-- {
		if zoomSteps[i] < z-0.001 {
			return zoomSteps[i]
		}
	}
	return zoomSteps[0]
}

// toggle folds or unfolds a node, and lays the map out again.
func (t *Tool) toggle(n *node) {
	if len(n.children) == 0 {
		return
	}
	n.collapsed = !n.collapsed
	t.mu.Lock()
	t.dirty = true
	t.mu.Unlock()
	t.wake()
}

// fullyExpanded tells whether every node with children shows them.
func (t *Tool) fullyExpanded() bool {
	t.mu.Lock()
	root := t.root
	t.mu.Unlock()
	if root == nil {
		return true
	}
	open := true
	walkAll(root, func(n *node) {
		if len(n.children) > 0 && n.collapsed {
			open = false
		}
	})
	return open
}

// collapseAll folds every node but the root, so the map reads as its
// branches and every node says how much it holds.
func (t *Tool) collapseAll() {
	t.mu.Lock()
	if t.root != nil {
		walkAll(t.root, func(n *node) {
			if n != t.root && len(n.children) > 0 {
				n.collapsed = true
			}
		})
	}
	t.dirty = true
	t.mu.Unlock()
	t.wake()
}

func (t *Tool) expandAll() {
	t.mu.Lock()
	if t.root != nil {
		walkAll(t.root, func(n *node) { n.collapsed = false })
	}
	t.dirty = true
	t.mu.Unlock()
	t.wake()
}

func walkAll(n *node, fn func(*node)) {
	fn(n)
	for _, c := range n.children {
		walkAll(c, fn)
	}
}

// base is the file's name without its extension, for an export's name.
func (t *Tool) base() string {
	t.mu.Lock()
	path := t.path
	t.mu.Unlock()
	name := filepath.Base(path)
	return strings.TrimSuffix(name, filepath.Ext(name))
}

func (t *Tool) noticeText() (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.notice, t.failed
}

func (t *Tool) setNotice(msg string, failed bool) {
	t.mu.Lock()
	t.notice, t.failed = msg, failed
	t.mu.Unlock()
	t.wake()
}

func (t *Tool) zoomLabel() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return fmt.Sprintf("%d%%", int(t.zoom*100+0.5))
}

// FoldFirst folds the first node that has children, for the screenshot a
// test takes.
func (t *Tool) FoldFirst() {
	t.mu.Lock()
	var target *node
	var find func(*node)
	find = func(n *node) {
		if target != nil {
			return
		}
		if len(n.children) > 0 {
			target = n
			return
		}
		for _, c := range n.children {
			find(c)
		}
	}
	if t.root != nil {
		if len(t.root.children) > 1 {
			target = t.root.children[1]
		} else {
			find(t.root)
		}
	}
	if target != nil {
		target.collapsed = true
	}
	t.dirty = true
	t.mu.Unlock()
	t.wake()
}

// ExportTo writes the map into path in a format, for a script.
func (t *Tool) ExportTo(path string, format int) error {
	data, _, err := t.export(format)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// SetPan moves the map to a scroll position, for a script.
func (t *Tool) SetPan(x, y float32) {
	t.mu.Lock()
	t.pan.X, t.pan.Y = x, y
	t.mu.Unlock()
	t.wake()
}

// ZoomAt zooms around a point of the view, for a script.
func (t *Tool) ZoomAt(x, y, z float32) { t.zoomAt(x, y, z) }
