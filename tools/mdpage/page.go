package mdpage

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// View draws the tool: the source on the left, the page as it pastes on the
// right, and the looks above them.
func (t *Tool) View(c *ui.Context, e Env) {
	t.env = e
	setLang(e.Lang)
	p := e.Theme
	th := t.currentTheme()

	ui.Column(c).Fill().Gap(10).Children(func() {
		t.header(c, e, th)
		t.splitRow(c, e, th, p)
	})
}

func (t *Tool) header(c *ui.Context, e Env, th theme) {
	p := e.Theme
	t.mu.Lock()
	path := t.path
	t.mu.Unlock()

	ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		ui.Column(c).Gap(2).Grow(1).MinWidth(120).Children(func() {
			ui.Text(c, T("MD Page")).FontSize(10.5).Bold().TextColor(p.Muted).LetterSpacing(0.4)
			name := T("Untitled")
			if path != "" {
				name = filepathBase(path)
			}
			ui.Text(c, name).FontSize(14.5).Bold().TextColor(p.Text).SingleLine()
			if msg, failed := t.noticeText(); msg != "" {
				color := p.Green
				if failed {
					color = p.Red
				}
				ui.Text(c, msg).FontSize(9.5).TextColor(color).SingleLine()
			}
		})
		if ui.Button(c, T("Open")).Clicked() {
			t.askOpen(e)
		}
		t.platformSelect(c, e)
		t.themeSelect(c, e)
		t.templateSelect(c, e)
		if ui.Button(c, T("Copy Rich")).Tooltip(T("Copy Rich Hint")).Clicked() {
			t.copyRich(e)
		}
		if ui.Button(c, T("Copy Text")).Clicked() {
			t.copyPlain(e)
		}
		if ui.PrimaryButton(c, T("Save HTML")).Clicked() {
			t.saveHTML(e)
		}
	})
}

// splitRow is the source, a divider, and the page: the divider moves the
// line between them.
func (t *Tool) splitRow(c *ui.Context, e Env, th theme, p Theme) {
	row := ui.Row(c).Grow(1).MinHeight(0)
	// The width the row had last frame: the pointer's move is a share of it.
	rowW := row.Bounds().W
	row.Children(func() {
		ui.Box(c).Grow(t.split * 100).Basis(0).MinWidth(200).FillHeight().Children(func() {
			t.editor(c, e)
		})
		t.divider(c, p, rowW)
		ui.Box(c).Grow((1 - t.split) * 100).Basis(0).MinWidth(320).FillHeight().Children(func() {
			t.preview(c, e, th, p)
		})
	})
}

// divider is the grip between the two halves.
func (t *Tool) divider(c *ui.Context, p Theme, rowW float32) {
	bar := ui.Box(c).Width(10).FillHeight().Cursor(ui.CursorResizeEW).Center()
	// Always a line, so the grip is seen before it is found; the accent
	// while the pointer is on it.
	line, wide := 1, float32(1)
	color := p.Border
	if bar.Hovered() {
		wide, color = 2, p.Accent.Alpha(0.7)
	}
	bar.Children(func() {
		ui.Box(c).Width(wide).FillHeight().Radius(float32(line)).Background(color)
	})
	x, _, over := bar.PointerPosition()
	_, _, down := bar.PressedPointer()
	if !down || !over {
		t.dragOK = false
		return
	}
	// The pointer's place in the window: the divider moves under it as the
	// split changes, and this stays the same point.
	abs := bar.Bounds().X + x
	if t.dragOK && rowW > 0 {
		if dx := abs - t.dragX; dx != 0 {
			t.split += dx / rowW
			if t.split < 0.2 {
				t.split = 0.2
			}
			if t.split > 0.6 {
				t.split = 0.6
			}
		}
	}
	t.dragX, t.dragOK = abs, true
}

// editor is the Markdown source, as wide as the room allows.
func (t *Tool) editor(c *ui.Context, e Env) {
	p := e.Theme
	ui.Box(c).FillWidth().FillHeight().Radius(10).
		Background(p.Card).Border(1, p.Border).Padding(12).Children(func() {
		ui.TextArea(c, &t.src).Fill().FontSize(12).TextColor(p.Text).
			LineHeight(1.6).Placeholder(T("Source Hint"))
	})
}

// preview is the page as the platform will keep it: the app's web view draws
// the very HTML a paste carries, and the native one stands in for it when the
// app has no web view.
func (t *Tool) preview(c *ui.Context, e Env, th theme, p Theme) {
	src := t.Source()
	if e.Show != nil && e.Native != nil {
		if v := e.Native(); v != nil {
			e.Show(document(src, th, t.base(), platformAt(t.Platform()), templateAt(t.Template())))
			ui.Box(c).Grow(1).MinWidth(360).FillHeight().Radius(10).
				Background(p.Card).Border(1, p.Border).Padding(1).Children(func() {
				ui.WebView(c, v).Fill()
			})
			return
		}
	}
	ui.Box(c).FillWidth().FillHeight().Radius(10).
		Background(p.Card).Border(1, p.Border).Children(func() {
		ui.Scroll(c).Fill().Padding(18).Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
				// 1. Nothing to show: say so instead of drawing a blank page.
				if strings.TrimSpace(src) == "" {
					ui.Column(c).Gap(6).Padding(60, 0, 0).AlignItems(ui.Center).Children(func() {
						ui.Text(c, T("Empty Page")).FontSize(13).TextColor(p.Muted)
						ui.Text(c, T("Empty Page Hint")).FontSize(11).TextColor(p.Muted)
					})
					return
				}
				ui.Box(c).MaxWidth(920).FillWidth().Padding(th.pad).Radius(th.radius).
					Background(th.bg).Children(func() {
					markdown.View(c, src, previewOptions(th))
				})
			})
		})
	})
}

// templateSelect is the menu of shapes the page takes.
func (t *Tool) templateSelect(c *ui.Context, e Env) {
	all := templates()
	names := make([]string, len(all))
	for i, tp := range all {
		names[i] = T(tp.name)
	}
	idx := t.Template()
	if idx < 0 || idx >= len(names) {
		idx = 0
	}
	t.mu.Lock()
	t.tplName = names[idx]
	sel := ui.Select(c, &t.tplName, names).Width(110)
	chosen, changed := t.tplName, sel.Changed()
	t.mu.Unlock()
	if changed {
		for i, n := range names {
			if n == chosen {
				t.SetTemplate(i)
				return
			}
		}
	}
}

// platformSelect is the menu of sites a copy goes to.
func (t *Tool) platformSelect(c *ui.Context, e Env) {
	all := platforms()
	names := make([]string, len(all))
	for i, pf := range all {
		names[i] = T(pf.name)
	}
	idx := t.Platform()
	if idx < 0 || idx >= len(names) {
		idx = 0
	}
	t.mu.Lock()
	t.platName = names[idx]
	sel := ui.Select(c, &t.platName, names).Width(126)
	chosen, changed := t.platName, sel.Changed()
	t.mu.Unlock()
	if changed {
		for i, n := range names {
			if n == chosen {
				t.SetPlatform(i)
				return
			}
		}
	}
}

// themeSelect is the menu of looks.
func (t *Tool) themeSelect(c *ui.Context, e Env) {
	all := themes()
	names := make([]string, len(all))
	for i, th := range all {
		names[i] = T(th.name)
	}
	idx := t.Theme()
	if idx < 0 || idx >= len(names) {
		idx = 0
	}
	t.mu.Lock()
	t.themeName = names[idx]
	sel := ui.Select(c, &t.themeName, names).Width(120)
	chosen, changed := t.themeName, sel.Changed()
	t.mu.Unlock()
	if changed {
		for i, n := range names {
			if n == chosen {
				t.SetTheme(i)
				return
			}
		}
	}
}

func filepathBase(path string) string {
	if i := strings.LastIndexAny(path, "/\\"); i >= 0 {
		return path[i+1:]
	}
	return path
}

func (t *Tool) askOpen(e Env) {
	if e.Pick == nil {
		return
	}
	go func() {
		path, err := e.Pick()
		if err != nil || path == "" {
			return
		}
		if err := t.Open(path); err != nil {
			t.setNotice(Tf("Err Read", err.Error()), true)
		}
	}()
}

// copyRich puts the styled page on the clipboard: the platforms keep the
// styles written on the elements, which is what a paste needs.
func (t *Tool) copyRich(e Env) {
	if e.Copy == nil {
		return
	}
	src, th := t.Source(), t.currentTheme()
	if strings.TrimSpace(src) == "" {
		t.setNotice(T("Err Empty"), true)
		return
	}
	pf := platformAt(t.Platform())
	if pf.markdown {
		// These sites read Markdown: the source itself lands right.
		go func() {
			if err := e.Copy("", src); err != nil {
				t.setNotice(Tf("Err Copy", err.Error()), true)
				return
			}
			t.setNotice(Tf("Copied To", T(pf.name)), false)
		}()
		return
	}
	go func() {
		if err := e.Copy(clipboardHTML(src, th, pf, templateAt(t.Template())), plainText(src)); err != nil {
			t.setNotice(Tf("Err Copy", err.Error()), true)
			return
		}
		t.setNotice(Tf("Copied To", T(pf.name)), false)
	}()
}

func (t *Tool) copyPlain(e Env) {
	if e.Copy == nil {
		return
	}
	src := t.Source()
	go func() {
		if err := e.Copy("", plainText(src)); err != nil {
			t.setNotice(Tf("Err Copy", err.Error()), true)
			return
		}
		t.setNotice(T("Copied Text"), false)
	}()
}

func (t *Tool) saveHTML(e Env) {
	if e.Save == nil {
		return
	}
	src, th := t.Source(), t.currentTheme()
	name := t.base() + ".html"
	data := document(src, th, t.base(), platformAt(t.Platform()), templateAt(t.Template()))
	go func() {
		if err := e.Save(name, []byte(data)); err != nil {
			t.setNotice(Tf("Err Export", err.Error()), true)
			return
		}
		t.setNotice(Tf("Saved", name), false)
	}()
}
