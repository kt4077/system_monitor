package accounts

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// View draws the tool: the lock, or the accounts behind it.
func (t *Tool) View(c *ui.Context, e Env) {
	t.env = e
	setLang(e.Lang)
	p := e.Theme

	if t.Locked() {
		t.lockView(c, e, p)
		return
	}
	ui.Column(c).Fill().Gap(10).Children(func() {
		t.header(c, e, p)
		ui.Row(c).Grow(1).MinHeight(0).Gap(12).Children(func() {
			t.categories(c, e, p)
			t.accounts(c, e, p)
		})
	})
}

// lockView asks for the password, and asks for one to be set the first time.
func (t *Tool) lockView(c *ui.Context, e Env, p Theme) {
	setting := !t.HasPassword()
	ui.Box(c).Fill().Center().Children(func() {
		ui.Column(c).Width(360).Gap(12).Padding(28).Radius(14).
			Background(p.Card).Border(1, p.Border).Children(func() {
			ui.Text(c, T("Accounts")).FontSize(17).Bold().TextColor(p.Text)
			ui.Text(c, T(map[bool]string{true: "Set Pass Hint", false: "Unlock Hint"}[setting])).
				FontSize(11).TextColor(p.Muted)
			ui.Box(c).Height(4)
			t.passField(c, p, &t.pw, T("Password"))
			if setting {
				t.passField(c, p, &t.pw2, T("Password Again"))
			}
			if msg := t.lockErr; msg != "" {
				ui.Text(c, msg).FontSize(10.5).TextColor(p.Red)
			}
			label := map[bool]string{true: "Create", false: "Unlock"}[setting]
			var err error
			if ui.PrimaryButton(c, T(label)).Clicked() {
				if setting {
					if t.pw != t.pw2 {
						err = fmt.Errorf("%s", T("Err Pass Mismatch"))
					} else {
						err = t.SetPassword(t.pw)
					}
				} else {
					err = t.Unlock(t.pw)
				}
				if err != nil {
					t.lockErr = err.Error()
					t.wake()
				}
			}
			ui.Text(c, T("Lock Remember")).FontSize(9.5).TextColor(p.Muted)
		})
	})
}

// eyeButton shows what the password fields hide, and hides it again.
func (t *Tool) eyeButton(c *ui.Context, p Theme) {
	icon, hint := iconEye, T("Show Pass")
	if t.showPass {
		icon, hint = iconEyeOff, T("Hide Pass")
	}
	btn := ui.ButtonBase(c).Padding(6).Radius(6).Cursor(ui.CursorPointer).Tooltip(hint)
	if btn.Hovered() {
		btn.Background(p.Hover)
	}
	btn.Children(func() {
		ui.Icon(c, icon).FontSize(14).TextColor(p.Muted)
	})
	if btn.Clicked() {
		t.showPass = !t.showPass
		t.wake()
	}
}

// passField is a password field with an eye: what it hides is shown while the
// eye is pressed, and hidden again when the page is drawn anew.
func (t *Tool) passField(c *ui.Context, p Theme, value *string, placeholder string) {
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		field := ui.TextInput(c, value).Placeholder(placeholder).Grow(1)
		if !t.showPass {
			field.Password()
		}
		icon, hint := iconEye, T("Show Pass")
		if t.showPass {
			icon, hint = iconEyeOff, T("Hide Pass")
		}
		if ui.ButtonBase(c).Padding(6).Radius(6).Cursor(ui.CursorPointer).
			Tooltip(hint).Clicked() {
			t.showPass = !t.showPass
			t.wake()
		}
		ui.Icon(c, icon).FontSize(14).TextColor(p.Muted)
	})
}

func (t *Tool) header(c *ui.Context, e Env, p Theme) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Gap(2).Grow(1).Children(func() {
			ui.Text(c, T("Accounts")).FontSize(15).Bold().TextColor(p.Text)
			if msg, failed := t.noticeText(); msg != "" {
				color := p.Green
				if failed {
					color = p.Red
				}
				ui.Text(c, msg).FontSize(9.5).TextColor(color).SingleLine()
			}
		})
		ui.TextInput(c, &t.query).Placeholder(T("Search")).Width(220)
		if ui.Button(c, T("New Account")).Clicked() {
			t.startNew()
		}
		if ui.Button(c, T("Lock")).Tooltip(T("Lock Hint")).Clicked() {
			t.Lock()
		}
	})
}

// categories is the column of groups.
func (t *Tool) categories(c *ui.Context, e Env, p Theme) {
	ui.Box(c).Width(190).FillHeight().Padding(10).Radius(10).
		Background(p.Card).Border(1, p.Border).Children(func() {
		ui.Column(c).Fill().Gap(2).Children(func() {
			t.catRow(c, p, 0, T("All Accounts"))
			ui.Box(c).Height(6)
			for _, cat := range t.groups() {
				cat := cat
				t.catRow(c, p, cat.ID, cat.Name)
			}
			ui.Box(c).Height(6)
			if t.adding {
				ui.TextInput(c, &t.addText).Placeholder(T("Group Name"))
				ui.Row(c).Gap(6).Children(func() {
					if ui.Button(c, T("Add")).Clicked() {
						t.addGroup()
					}
					if ui.Button(c, T("Cancel")).Clicked() {
						t.adding, t.addText = false, ""
						t.wake()
					}
				})
				return
			}
			if ui.Button(c, "+ "+T("New Group")).Clicked() {
				t.adding, t.addText = true, ""
				t.wake()
			}
		})
	})
}

func (t *Tool) catRow(c *ui.Context, p Theme, id int64, name string) {
	active := t.cat == id
	b := ui.Button(c, name).FillWidth().AlignItems(ui.Start)
	if active {
		b.Background(p.Accent.Alpha(0.16)).TextColor(p.Accent)
	}
	if b.Clicked() {
		t.cat, t.sel, t.creating = id, 0, false
		t.wake()
	}
}

func (t *Tool) addGroup() {
	name := t.addText
	if name == "" {
		return
	}
	if _, err := t.store.SaveCategory(Category{Name: name}); err != nil {
		t.setNotice(err.Error(), true)
		return
	}
	t.adding, t.addText = false, ""
	t.wake()
}

// accounts is the list, or the form of the one being edited.
func (t *Tool) accounts(c *ui.Context, e Env, p Theme) {
	ui.Box(c).Grow(1).MinWidth(0).FillHeight().Padding(10).Radius(10).
		Background(p.Card).Border(1, p.Border).Children(func() {
		ui.Column(c).Fill().Gap(6).Children(func() {
			if t.creating || t.sel != 0 {
				t.form(c, e, p)
				return
			}
			list := t.items()
			if len(list) == 0 {
				ui.Box(c).Grow(1).Center().Children(func() {
					ui.Text(c, T("No Accounts")).FontSize(11).TextColor(p.Muted)
				})
				return
			}
			ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
				ui.Column(c).Gap(6).Children(func() {
					for _, it := range list {
						it := it
						t.itemRow(c, p, it)
					}
				})
			})
		})
	})
}

func (t *Tool) itemRow(c *ui.Context, p Theme, it Item) {
	ui.Row(c).Gap(10).AlignItems(ui.Center).Padding(10).Radius(8).
		Background(p.Bg).Border(1, p.Border).Children(func() {
		ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, it.Title).FontSize(12.5).Bold().TextColor(p.Text).SingleLine()
			ui.Text(c, it.User+"  ·  "+it.URL).FontSize(10).TextColor(p.Muted).SingleLine()
		})
		if plain, ok := t.secret(it); ok && plain != "" {
			if ui.Button(c, T("Copy")).Tooltip(T("Copy Pass Hint")).Clicked() {
				if e := t.env; e.Copy != nil {
					if err := e.Copy(plain); err == nil {
						t.setNotice(T("Copied"), false)
					}
				}
			}
		}
		if ui.Button(c, T("Edit")).Clicked() {
			t.beginEdit(it)
		}
		if ui.Button(c, T("Delete")).Clicked() {
			_ = t.store.DeleteItem(it.ID)
			t.sel, t.creating = 0, false
			t.wake()
		}
	})
}

// form is one account's fields.
func (t *Tool) form(c *ui.Context, e Env, p Theme) {
	// The fields bind to the tool's own state, not to a copy of it: a copy
	// dies with the frame, and with it every keystroke — and a Chinese input
	// method, whose composing text is rewritten each time, loses the lot.
	title := map[bool]string{true: "New Account", false: "Edit Account"}[t.creating]
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Text(c, T(title)).FontSize(13).Bold().TextColor(p.Text)
		ui.TextInput(c, &t.edit.Title).Placeholder(T("Title"))
		ui.TextInput(c, &t.edit.User).Placeholder(T("Login"))
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			field := ui.TextInput(c, &t.plain).Placeholder(T("Password Field")).Grow(1)
			if !t.showPass {
				field.Password()
			}
			icon := iconEye
			hint := T("Show Pass")
			if t.showPass {
				icon, hint = iconEyeOff, T("Hide Pass")
			}
			if ui.ButtonBase(c).Padding(6).Radius(6).Cursor(ui.CursorPointer).
				Tooltip(hint).Clicked() {
				t.showPass = !t.showPass
				t.wake()
			}
			ui.Icon(c, icon).FontSize(14).TextColor(p.Muted)
			if ui.Button(c, T("Generate")).Tooltip(T("Generate Hint")).Clicked() {
				t.plain = randomPassword()
				t.wake()
			}
		})
		ui.TextInput(c, &t.edit.URL).Placeholder(T("URL"))
		ui.TextInput(c, &t.edit.Note).Placeholder(T("Note"))
		ui.Row(c).Gap(6).Children(func() {
			if ui.Button(c, T("Save")).Clicked() {
				it := t.edit
				if it.CategoryID == 0 && t.cat != 0 {
					it.CategoryID = t.cat
				}
				if err := t.save(it, t.plain); err != nil {
					t.setNotice(err.Error(), true)
				} else {
					t.setNotice(T("Saved"), false)
				}
			}
			if ui.Button(c, T("Cancel")).Clicked() {
				t.sel, t.creating, t.plain = 0, false, ""
				t.wake()
			}
		})
		if !t.edit.Updated.IsZero() {
			ui.Text(c, T("Changed")+" "+t.edit.Updated.Format("2006-01-02 15:04")).
				FontSize(9.5).TextColor(p.Muted)
		}
	})
}

func (t *Tool) startNew() {
	t.mu.Lock()
	t.creating, t.sel = true, 0
	t.edit = Item{CategoryID: t.cat}
	t.plain = ""
	t.mu.Unlock()
	t.wake()
}

func (t *Tool) beginEdit(it Item) {
	plain, _ := t.secret(it)
	t.mu.Lock()
	t.sel, t.creating = it.ID, false
	t.edit, t.plain = it, plain
	t.mu.Unlock()
	t.wake()
}
