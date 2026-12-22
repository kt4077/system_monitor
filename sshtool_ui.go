package main

import (
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

// sshPage draws the tool: the connections, the terminal and the server's
// files, side by side.
func (a *app) sshPage(c *ui.Context) {
	t := a.ssh
	if t.store == nil && t.errNow() {
		ui.Column(c).Fill().Children(func() { a.diskBackRow(c); ui.Text(c, t.statusNow()) })
		return
	}
	ui.Column(c).Fill().Padding(14, 20, 14).Gap(10).Children(func() {
		a.diskBackRow(c)
		a.sshTabBar(c)
		ui.Row(c).Grow(1).MinHeight(0).Gap(0).Children(func() {
			a.sshListPane(c)
			a.sshSplitter(c, &a.sshLeftW, 1)
			a.sshTerminalPane(c)
			a.sshSplitter(c, &a.sshRightW, -1)
			a.sshFilesPane(c)
		})
		if st := a.ssh.statusNow(); st != "" {
			color := a.pal.muted
			if a.ssh.errNow() {
				color = a.pal.red
			}
			ui.Text(c, st).FontSize(9.5).TextColor(color).SingleLine()
		}
	})
	if on, _, _, _, _ := t.xferView(); on {
		a.sshXferDialog(c)
	}
	if t.fileMenu != "" {
		a.sshFileMenu(c)
	}
	if t.renaming {
		a.sshRenameDialog(c)
	}
	if t.deleting {
		a.sshDeleteDialog(c)
	}
	if t.editing {
		a.sshEditor(c)
	}
	if t.groupOpen {
		a.sshGroupDialog(c)
	}
}

// ---- Left: the connections, by group.

func (a *app) sshListPane(c *ui.Context) {
	p := a.pal
	t := a.ssh
	ui.Column(c).Width(a.sshLeftW).Shrink(0).FillHeight().Background(p.card).Border(1, p.border).Radius(10).
		Padding(12, 10, 10).Justify(ui.Start).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			a.iconTile(c, iconLink, p.accent, 22)
			ui.Text(c, a.T("Connections")).FontSize(12.5).Bold().TextColor(p.text).Shrink(0)
			ui.Spacer(c)
			a.miniButton(c, iconPlus, a.T("New Connection"), func() {
				t.editHost = sshHost{Port: 22, User: "root", Auth: 0}
				t.saveError = ""
				t.editing = true
			})
			a.miniButton(c, iconFolder, a.T("New Group"), func() {
				t.groupName, t.renameID = "", 0
				t.groupOpen = true
			})
		})
		ui.Box(c).Height(8).Shrink(0)
		ui.Scroll(c).FillHeight().MinHeight(0).ScrollbarAxes(true, false).Children(func() {
			ui.Column(c).Gap(1).Justify(ui.Start).Children(func() {
				for _, g := range t.tree.groups {
					a.sshGroupRow(c, g)
				}
				if len(t.tree.loose) > 0 {
					ui.Text(c, a.T("Ungrouped")).FontSize(9.5).Bold().LetterSpacing(0.4).TextColor(p.muted).
						Padding(8, 4, 2)
					for _, h := range t.tree.loose {
						a.sshHostRow(c, h, false)
					}
				}
				if len(t.tree.groups) == 0 && len(t.tree.loose) == 0 {
					ui.Box(c).Height(80).Center().Children(func() {
						ui.Text(c, a.T("No connections")).FontSize(10.5).TextColor(p.muted)
					})
				}
			})
		})
	})
	if t.menuFor != 0 {
		a.sshHostMenu(c)
	}
}

func (a *app) sshGroupRow(c *ui.Context, g sshGroup) {
	p := a.pal
	t := a.ssh
	row := ui.ButtonBase(c).Height(26).Padding(0, 6).Gap(6).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
	if row.Hovered() {
		row.Background(p.hover)
	}
	row.Children(func() {
		ui.Icon(c, iconFolder).FontSize(11).TextColor(p.amber)
		ui.Text(c, g.Name).FontSize(11).Bold().TextColor(p.text).SingleLine().Grow(1).MinWidth(0)
		ui.Text(c, fmt.Sprintf("%d", len(t.tree.hosts[g.ID]))).FontSize(9.5).TextColor(p.muted)
	})
	if row.Clicked() {
		t.groupName, t.renameID = g.Name, g.ID
		t.groupOpen = true
	}
	for _, h := range t.tree.hosts[g.ID] {
		a.sshHostRow(c, h, true)
	}
}

func (a *app) sshHostRow(c *ui.Context, h sshHost, indented bool) {
	p := a.pal
	t := a.ssh
	selected := t.sel == h.ID
	// A plain Row hears no click of its children: the row is a button, and
	// its menu another beside it.
	ui.Row(c).Height(28).Gap(0).Children(func() {
		btn := ui.ButtonBase(c).Grow(1).MinWidth(0).Height(28).Padding(0, 6).Gap(6).
			AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
		if indented {
			btn.Padding(0, 6, 0, 14)
		}
		if selected {
			btn.Background(p.accent.Alpha(0.12))
		} else if btn.Hovered() {
			btn.Background(p.hover)
		}
		btn.Children(func() {
			live := false
			for _, tab := range a.sshTabs {
				if tab.sel == h.ID && tab.ready() {
					live = true
					break
				}
			}
			dot := p.border
			if live {
				dot = p.green
			}
			ui.Box(c).Size(6, 6).Radius(3).Background(dot)
			ui.Column(c).Gap(1).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, h.display()).FontSize(11).TextColor(p.text).SingleLine()
				ui.Text(c, h.String()).FontSize(9).TextColor(p.muted).SingleLine()
			})
		})
		if btn.Clicked() {
			a.openSSH(h)
		}
		more := ui.ButtonBase(c).Size(20, 20).Radius(5).Center().Cursor(ui.CursorPointer)
		if more.Hovered() {
			more.Background(p.border.Alpha(0.6))
		}
		more.Children(func() {
			ui.Text(c, "⋯").FontSize(11).TextColor(p.muted)
		})
		if more.Clicked() {
			t.menuFor = h.ID
		}
	})
}

// sshHostMenu is the little panel of a connection: move it, edit it, or
// delete it.
func (a *app) sshHostMenu(c *ui.Context) {
	p := a.pal
	t := a.ssh
	h, ok := t.tree.hostByID(t.menuFor)
	if !ok {
		t.menuFor = 0
		return
	}
	scrim := ui.ButtonBase(c).Absolute().Top(0).Bottom(0).Start(0).End(0).Cursor(ui.CursorDefault)
	if scrim.Clicked() {
		t.menuFor = 0
	}
	panel := ui.Column(c).Absolute().Width(190).Radius(10).Background(p.card).Border(1, p.border).
		Padding(6).Gap(1).AlignSelf(ui.Start).Cursor(ui.CursorDefault)
	panel.Top(56).Start(252)
	panel.Children(func() {
		ui.Text(c, a.T("Move To")).FontSize(9.5).Bold().LetterSpacing(0.4).TextColor(p.muted).
			Padding(6, 8, 4)
		item := func(label string, on bool, fn func()) {
			r := ui.ButtonBase(c).Height(26).Padding(0, 8).Radius(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
			if r.Hovered() {
				r.Background(p.hover)
			}
			r.Children(func() {
				ui.Text(c, label).FontSize(11).TextColor(p.text).SingleLine().Grow(1).MinWidth(0)
				if on {
					ui.Icon(c, iconCheck).FontSize(10).TextColor(p.accent)
				}
			})
			if r.Clicked() {
				fn()
			}
		}
		item(a.T("Ungrouped"), h.GroupID == 0, func() {
			_ = t.store.moveHost(h.ID, 0)
			t.reload()
			t.menuFor = 0
		})
		for _, g := range t.tree.groups {
			g := g
			item(g.Name, h.GroupID == g.ID, func() {
				_ = t.store.moveHost(h.ID, g.ID)
				t.reload()
				t.menuFor = 0
			})
		}
		ui.Divider(c)
		item(a.T("Edit"), false, func() {
			t.editHost = h
			t.saveError = ""
			t.editing = true
			t.menuFor = 0
		})
		item(a.T("Delete"), false, func() {
			_ = t.store.deleteHost(h.ID)
			a.closeHost(h.ID)
			t.reload()
			t.menuFor = 0
		})
	})
}

// ---- Center: the terminal.

// Each session has its own directory navigation, transfers and terminal.
// Only the main thread changes the tab list.
func (a *app) openSSH(h sshHost) {
	old := a.ssh
	t := newSSHTool()
	t.store, t.tree, t.query, t.notify = old.store, old.tree, old.query, old.notify
	store := t.store
	t.refreshHosts = func() {
		if a.win != nil {
			a.win.Update(func() {
				if a.ssh.store == store {
					a.ssh.reload()
				}
			})
		}
	}
	t.wantFocus = true
	a.sshTabs = append(a.sshTabs, t)
	a.ssh = t
	t.dial(h)
}
func (a *app) closeHost(id int64) {
	for i := len(a.sshTabs) - 1; i >= 0; i-- {
		if a.sshTabs[i].sel == id {
			a.closeTab(i)
		}
	}
}
func (a *app) closeTab(i int) {
	tab := a.sshTabs[i]
	tab.close()
	a.sshTabs = append(a.sshTabs[:i], a.sshTabs[i+1:]...)
	if tab != a.ssh {
		return
	}
	if len(a.sshTabs) > 0 {
		a.ssh = a.sshTabs[min(i, len(a.sshTabs)-1)]
		a.ssh.wantFocus = true
	} else {
		a.ssh = newSSHTool()
		a.ssh.store, a.ssh.notify, a.ssh.query = tab.store, tab.notify, tab.query
	}
	a.ssh.reload()
}
func (a *app) closeSSH() {
	for _, t := range a.sshTabs {
		t.close()
	}
	a.sshTabs = nil
	a.ssh.close()
}
func (a *app) sshTabBar(c *ui.Context) {
	if len(a.sshTabs) == 0 {
		return
	}
	p := a.pal
	ui.Row(c).Wrap().Gap(5).Shrink(0).Children(func() {
		for i, tab := range a.sshTabs {
			h, _ := a.ssh.tree.hostByID(tab.sel)
			bg, dot := p.card, p.muted
			if tab == a.ssh {
				bg = p.accent.Alpha(.14)
			}
			if tab.ready() {
				dot = p.green
			} else if tab.connectingNow() {
				dot = p.amber
			}
			row := ui.Row(c.Key(tab)).Background(bg).Height(28).Radius(6).AlignItems(ui.Center)
			row.Children(func() {
				btn := ui.ButtonBase(c).Height(28).Padding(0, 8).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				btn.Children(func() {
					ui.Box(c).Size(7, 7).Radius(4).Background(dot)
					ui.Text(c, h.display()).FontSize(11).SingleLine().MaxWidth(145).TextColor(p.text)
				})
				if btn.Clicked() {
					a.ssh = tab
					tab.reload()
					tab.wantFocus = true
				}
			})
			if ui.Button(c, "×").Tooltip(a.T("Disconnect")).Clicked() {
				a.closeTab(i)
				break
			}
		}
	})
}
func (a *app) sshTerminalPane(c *ui.Context) {
	t, p := a.ssh, a.pal
	t.mu.Lock()
	conn, prompt, connecting, status := t.conn, t.prompt, t.connecting, t.status
	t.mu.Unlock()
	ui.Column(c).Grow(1).Basis(0).MinWidth(0).FillHeight().Background(p.card).Border(1, p.border).Radius(10).Padding(9).Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			a.iconTile(c, iconTerminal, p.teal, 22)
			ui.Text(c, a.T("SSH Terminal")).Bold().FontSize(12).TextColor(p.text)
			ui.Spacer(c)
			if conn != nil {
				if ui.Button(c, a.T("Clear")).Clicked() {
					conn.term.ClearScrollback()
					conn.term.ClearScreen()
				}
				if ui.Button(c, a.T("Disconnect")).Clicked() {
					t.close()
				}
			} else if connecting {
				if ui.Button(c, a.T("Cancel")).Clicked() {
					t.close()
				}
			} else if h, ok := t.tree.hostByID(t.sel); ok && ui.Button(c, a.T("Connect")).Clicked() {
				for i, tab := range a.sshTabs {
					if tab == t {
						a.closeTab(i)
						break
					}
				}
				a.openSSH(h)
			}
		})
		if conn != nil {
			if conn.sftp != nil {
				if dir := conn.term.Dir(); t.follow && path.IsAbs(dir) && dir != t.lastDir {
					t.lastDir = dir
					t.goDir(dir)
				}
			}
			view := terminal.View(c.Key(t), conn.term).Grow(1).MinHeight(0).FillWidth()
			if !t.editing && !t.groupOpen && !t.renaming && !t.deleting && !t.menuForOpen() && t.fileMenu == "" {
				if t.wantFocus {
					view.Focus()
					t.wantFocus = false
				} else {
					view.AutoFocus()
				}
			}
			return
		}
		ui.Column(c).Grow(1).Center().Padding(10).Gap(10).Children(func() {
			if prompt != nil {
				ui.Text(c, a.T("SSH Trust Prompt")).TextColor(p.text).FontSize(12)
				ui.Text(c, prompt.address).Bold().TextColor(p.text)
				ui.Text(c, prompt.fingerprint).FontSize(11).TextColor(p.text)
				ui.Row(c).Gap(8).Children(func() {
					reject := ui.Button(c, a.T("Cancel")).Clicked()
					accept := ui.PrimaryButton(c, a.T("SSH Trust")).Clicked()
					if reject || accept {
						select {
						case prompt.answer <- accept:
						default:
						}
					}
				})
				return
			}
			if connecting {
				ui.Spinner(c).Size(22, 22)
			} else if t.sel == 0 {
				status = a.T("Pick a connection")
			}
			ui.Text(c, status).FontSize(12).TextColor(p.muted).MaxLines(6)
		})
	})
}

// ---- Right: the server's files.

func (a *app) sshFilesPane(c *ui.Context) {
	p := a.pal
	t := a.ssh
	cwd, files, ferr := t.filesView()
	ui.Column(c).Width(a.sshRightW).Shrink(0).FillHeight().Background(p.card).Border(1, p.border).Radius(10).
		Padding(12, 10, 10).Justify(ui.Start).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			a.iconTile(c, iconFolder, p.amber, 22)
			ui.Text(c, a.T("Server Files")).FontSize(12.5).Bold().TextColor(p.text).Grow(1).MinWidth(0).SingleLine()
			back := ui.ButtonBase(c).Size(22, 22).Radius(6).Center().Cursor(ui.CursorPointer).
				Tooltip(a.T("Back"))
			if back.Hovered() && t.canBack() {
				back.Background(p.hover)
			}
			back.Children(func() {
				color := p.muted
				if !t.canBack() {
					color = p.border
				}
				ui.Icon(c, iconBack).FontSize(11).TextColor(color)
			})
			if back.Clicked() {
				t.goBack()
			}
			fwd := ui.ButtonBase(c).Size(22, 22).Radius(6).Center().Cursor(ui.CursorPointer).
				Tooltip(a.T("Forward"))
			if fwd.Hovered() && t.canForward() {
				fwd.Background(p.hover)
			}
			fwd.Children(func() {
				color := p.muted
				if !t.canForward() {
					color = p.border
				}
				ui.Icon(c, iconForward).FontSize(11).TextColor(color)
			})
			if fwd.Clicked() {
				t.goForward()
			}
			a.miniButton(c, iconArrowUp, a.T("Upload File"), func() { t.pickUpload(false) })
			a.miniButton(c, iconFolder, a.T("Upload Folder"), func() { t.pickUpload(true) })
			a.miniButton(c, iconRefresh, a.T("Refresh"), func() { t.refreshFiles(cwd) })
		})
		if cwd != "" {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, cwd).FontSize(10).TextColor(p.muted).SingleLine().Grow(1).MinWidth(0)
				ui.Checkbox(c, &t.follow, a.T("SSH Follow"))
			})
		} else {
			ui.Box(c).Height(6).Shrink(0)
		}
		if !t.ready() {
			ui.Box(c).Grow(1).MinHeight(0).Center().Children(func() {
				hint, color := a.T("Connect to browse"), p.muted
				if t.errNow() && t.statusNow() != "" {
					hint, color = t.statusNow(), p.red
				}
				ui.Text(c, hint).FontSize(10.5).TextColor(color).MaxLines(4)
			})
			return
		}
		if ferr != "" {
			ui.Text(c, ferr).FontSize(9.5).TextColor(p.red).SingleLine()
		}
		ui.Scroll(c).FillHeight().MinHeight(0).ScrollbarAxes(true, false).Children(func() {
			ui.Column(c).Gap(1).Justify(ui.Start).Children(func() {
				if cwd != "" && cwd != "/" {
					up := ui.ButtonBase(c).Height(24).Padding(0, 5).Gap(6).Radius(5).
						AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if up.Hovered() {
						up.Background(p.hover)
					}
					up.Children(func() {
						ui.Icon(c, iconArrowUp).FontSize(10).TextColor(p.muted)
						ui.Text(c, "..").FontSize(10.5).TextColor(p.text).Grow(1).MinWidth(0)
					})
					if up.Clicked() {
						t.upDir()
					}
				}
				for _, f := range files {
					a.sshFileRow(c, f)
				}
				if len(files) == 0 && ferr == "" {
					ui.Box(c).Height(40).Center().Children(func() {
						ui.Text(c, a.T("Empty Folder")).FontSize(10.5).TextColor(p.muted)
					})
				}
			})
		})
	})
}

func (a *app) sshFileRow(c *ui.Context, f sshFile) {
	p := a.pal
	t := a.ssh
	row := ui.ButtonBase(c).Height(24).Padding(0, 5).Gap(6).Radius(5).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	if row.Hovered() {
		row.Background(p.hover)
	}
	row.Children(func() {
		ic := iconFile
		color := p.muted
		if f.Dir {
			ic, color = iconFolder, p.amber
		}
		ui.Icon(c, ic).FontSize(10).TextColor(color)
		ui.Text(c, f.Name).FontSize(10.5).TextColor(p.text).SingleLine().Grow(1).MinWidth(0)
		ui.Text(c, fileLabel(f)).FontSize(9).TextColor(p.muted)
	})
	if row.RightClicked() {
		t.fileMenu = path.Join(t.directory(), f.Name)
		t.menuDir = f.Dir
		return
	}
	if row.DoubleClicked() || (f.Dir && row.Clicked()) {
		t.enterFile(f)
	}
}

// ---- The connection editor and the group dialog.

func (a *app) sshEditor(c *ui.Context) {
	p := a.pal
	t := a.ssh
	h := &t.editHost
	scrim := ui.ButtonBase(c).Absolute().Top(0).Bottom(0).Start(0).End(0).Cursor(ui.CursorDefault)
	if p.dark {
		scrim.Background(ui.Hex("#000000").Alpha(0.45))
	} else {
		scrim.Background(ui.Hex("#000000").Alpha(0.22))
	}
	if scrim.Clicked() && !t.saving {
		t.editing = false
	}
	card := ui.ButtonBase(c).Absolute().Top(0).Bottom(0).Start(0).End(0).Center().Cursor(ui.CursorDefault)
	card.Children(func() {
		ui.Column(c).Width(420).Radius(14).Background(p.card).Border(1, p.border).Padding(18, 18, 16).
			Children(func() {
				ui.Text(c, a.T("Connection")).FontSize(15).Bold().TextColor(p.text)
				ui.Box(c).Height(12).Shrink(0)
				field := func(label string, fn func()) {
					ui.Column(c).Gap(3).Padding(0, 0, 8).Children(func() {
						ui.Text(c, label).FontSize(10).TextColor(p.muted)
						fn()
					})
				}
				field(a.T("Name"), func() { ui.TextInput(c, &h.Name).Label(a.T("Name")) })
				ui.Row(c).Gap(8).Children(func() {
					ui.Column(c).Gap(3).Grow(1).MinWidth(0).Padding(0, 0, 8).Children(func() {
						ui.Text(c, a.T("Address")).FontSize(10).TextColor(p.muted)
						ui.TextInput(c, &h.Addr).Label(a.T("Address"))
					})
					ui.Column(c).Gap(3).Width(80).Padding(0, 0, 8).Children(func() {
						ui.Text(c, a.T("Port")).FontSize(10).TextColor(p.muted)
						port := fmt.Sprintf("%d", h.Port)
						ui.TextInput(c, &port).Label(a.T("Port"))
						if n, err := strconv.Atoi(strings.TrimSpace(port)); err == nil && n > 0 {
							h.Port = n
						}
					})
					ui.Column(c).Gap(3).Width(110).Padding(0, 0, 8).Children(func() {
						ui.Text(c, a.T("User")).FontSize(10).TextColor(p.muted)
						ui.TextInput(c, &h.User).Label(a.T("User"))
					})
				})
				field(a.T("Group"), func() {
					names := []string{a.T("Ungrouped")}
					ids := []int64{0}
					for _, g := range t.tree.groups {
						names = append(names, g.Name)
						ids = append(ids, g.ID)
					}
					idx := 0
					for i, id := range ids {
						if id == h.GroupID {
							idx = i
						}
					}
					if ui.Select(c, &names[idx], names).Changed() {
						for i, n := range names {
							if n == names[idx] {
								h.GroupID = ids[i]
								break
							}
						}
					}
				})
				ui.Row(c).Gap(8).AlignItems(ui.End).Children(func() {
					ui.Column(c).Gap(3).Width(180).Padding(0, 0, 8).Children(func() {
						ui.Text(c, a.T("Auth")).FontSize(10).TextColor(p.muted)
						prev := h.Auth
						a.accentSegmented(c, &h.Auth, a.T("Password Auth"), a.T("Key Auth"), "Agent")
						if prev != h.Auth {
							h.Password = ""
						}
					})
					if h.Auth == 0 {
						ui.Column(c).Gap(3).Grow(1).MinWidth(0).Padding(0, 0, 8).Children(func() {
							ui.Text(c, a.T("Password")).FontSize(10).TextColor(p.muted)
							ui.TextInput(c, &h.Password).Password().Label(a.T("Password")).Placeholder(a.T("SSH Keep Secret"))
						})
					} else if h.Auth == 1 {
						ui.Column(c).Gap(3).Grow(1).MinWidth(0).Padding(0, 0, 8).Children(func() {
							ui.Text(c, a.T("Key Path")).FontSize(10).TextColor(p.muted)
							ui.TextInput(c, &h.KeyPath).Label(a.T("Key Path"))
							ui.TextInput(c, &h.Password).Password().Placeholder(a.T("SSH Passphrase"))
						})
					}
				})
				ui.Box(c).Height(6).Shrink(0)
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if t.saving {
						ui.Spinner(c).Size(18, 18)
						return
					}
					if t.saveError != "" {
						ui.Text(c, t.saveError).FontSize(10).MaxLines(3).TextColor(p.red).Grow(1).MinWidth(0)
					}
					if h.ID != 0 {
						if ui.Button(c, a.T("Delete")).Clicked() {
							_ = t.store.deleteHost(h.ID)
							a.closeHost(h.ID)
							t.reload()
							t.editing = false
						}
					}
					ui.Spacer(c)
					if ui.Button(c, a.T("Cancel")).Clicked() {
						t.editing = false
					}
					if ui.PrimaryButton(c, a.T("Save")).Clicked() {
						if strings.TrimSpace(h.Addr) == "" {
							t.saveError = a.T("Address Needed")
							return
						}
						if h.Port == 0 {
							h.Port = 22
						}
						t.saving = true
						host, store := *h, t.store
						go func() {
							_, err := store.saveHost(host)
							a.win.Update(func() {
								t.saving = false
								if err != nil {
									t.saveError = err.Error()
									return
								}
								t.editHost = sshHost{}
								t.editing = false
								if a.ssh.store == store {
									a.ssh.reload()
								}
							})
						}()

					}
				})
			})
	})
}

func (a *app) sshGroupDialog(c *ui.Context) {
	p := a.pal
	t := a.ssh
	scrim := ui.ButtonBase(c).Absolute().Top(0).Bottom(0).Start(0).End(0).Cursor(ui.CursorDefault)
	if p.dark {
		scrim.Background(ui.Hex("#000000").Alpha(0.45))
	} else {
		scrim.Background(ui.Hex("#000000").Alpha(0.22))
	}
	if scrim.Clicked() {
		t.groupOpen = false
	}
	card := ui.ButtonBase(c).Absolute().Top(0).Bottom(0).Start(0).End(0).Center().Cursor(ui.CursorDefault)
	card.Children(func() {
		ui.Column(c).Width(340).Radius(14).Background(p.card).Border(1, p.border).Padding(18, 18, 16).
			Children(func() {
				title := a.T("New Group")
				if t.renameID != 0 {
					title = a.T("Rename Group")
				}
				ui.Text(c, title).FontSize(15).Bold().TextColor(p.text)
				ui.Box(c).Height(12).Shrink(0)
				ui.TextInput(c, &t.groupName).Label(a.T("Name"))
				ui.Box(c).Height(14).Shrink(0)
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if t.renameID != 0 {
						if ui.Button(c, a.T("Delete")).Clicked() {
							_ = t.store.deleteGroup(t.renameID)
							t.reload()
							t.groupOpen = false
						}
					}
					ui.Spacer(c)
					if ui.Button(c, a.T("Cancel")).Clicked() {
						t.groupOpen = false
					}
					if ui.PrimaryButton(c, a.T("Save")).Clicked() {
						name := strings.TrimSpace(t.groupName)
						if name == "" {
							return
						}
						if t.renameID != 0 {
							_ = t.store.renameGroup(t.renameID, name)
						} else {
							_, _ = t.store.addGroup(name)
						}
						t.reload()
						t.groupOpen = false
					}
				})
			})
	})
}

// sshSplitter is the grip between two panes: dragging it gives width to the
// one on the side sign names, 1 for the left, -1 for the right.
func (a *app) sshSplitter(c *ui.Context, width *float32, sign float32) {
	p := a.pal
	grip := ui.ButtonBase(c).Width(10).FillHeight().Cursor(ui.CursorResizeEW).Center()
	if grip.Hovered() || grip.Pressed() {
		grip.Children(func() {
			ui.Box(c).Width(2).Height(40).Radius(1).Background(p.border)
		})
	}
	if dx, _, held := grip.Dragged(); held && dx != 0 {
		*width += dx * sign
		if *width < 200 {
			*width = 200
		}
		if *width > 460 {
			*width = 460
		}
	}
}

// accentSegmented draws a switch whose chosen segment takes the theme's
// color, which the default look leaves pale.
func (a *app) accentSegmented(c *ui.Context, value *int, labels ...string) {
	p := a.pal
	ui.Row(c).Height(28).Padding(2).Gap(2).Radius(7).Border(1, p.border).Background(p.bg).
		Children(func() {
			for i, label := range labels {
				i := i
				seg := ui.ButtonBase(c).Height(24).Padding(0, 12).Radius(5).Center().
					Cursor(ui.CursorPointer)
				if *value == i {
					seg.Background(p.accent)
				} else if seg.Hovered() {
					seg.Background(p.hover)
				}
				seg.Children(func() {
					color := p.muted
					if *value == i {
						color = ui.Hex("#FFFFFF")
					}
					ui.Text(c, label).FontSize(10.5).Bold().TextColor(color)
				})
				if seg.Clicked() {
					*value = i
				}
			}
		})
}

// miniButton is a small icon button of a pane's header.
func (a *app) miniButton(c *ui.Context, ic *ui.SVG, tip string, fn func()) {
	p := a.pal
	b := ui.ButtonBase(c).Size(22, 22).Radius(6).Center().Cursor(ui.CursorPointer).Tooltip(tip)
	if b.Hovered() {
		b.Background(p.hover)
	}
	b.Children(func() {
		ui.Icon(c, ic).FontSize(11).TextColor(p.muted)
	})
	if b.Clicked() {
		fn()
	}
}

// ---- The dialogs of the tool, all in the middle of the page.

// sshOverlay puts a scrim over the page and a card in its middle.
func (a *app) sshOverlay(c *ui.Context, width float32, build func()) {
	p := a.pal
	scrim := ui.ButtonBase(c).Absolute().Top(0).Bottom(0).Start(0).End(0).Cursor(ui.CursorDefault)
	if p.dark {
		scrim.Background(ui.Hex("#000000").Alpha(0.45))
	} else {
		scrim.Background(ui.Hex("#000000").Alpha(0.22))
	}
	scrim.Children(func() {})
	card := ui.ButtonBase(c).Absolute().Top(0).Bottom(0).Start(0).End(0).Center().Cursor(ui.CursorDefault)
	card.Children(func() {
		ui.Column(c).Width(width).Radius(14).Background(p.card).Border(1, p.border).
			Padding(18, 18, 16).Children(build)
	})
}

// sshXferDialog shows a transfer's progress.
func (a *app) sshXferDialog(c *ui.Context) {
	p := a.pal
	on, done, total, name, kind := a.ssh.xferView()
	_ = on
	title := a.T("Uploading")
	switch kind {
	case 1:
		title = a.T("Downloading")
	case 2:
		title = a.T("Deleting")
	}
	a.sshOverlay(c, 400, func() {
		ui.Text(c, title).FontSize(15).Bold().TextColor(p.text)
		ui.Box(c).Height(10).Shrink(0)
		ui.Text(c, name).FontSize(10.5).TextColor(p.muted).SingleLine()
		ui.Box(c).Height(10).Shrink(0)
		ratio := float32(0)
		if total > 0 {
			ratio = float32(done) / float32(total)
		}
		ui.Progress(c, float64(ratio)).TextColor(p.accent)
		ui.Box(c).Height(8).Shrink(0)
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("%d / %d", done, total)).FontSize(10).TextColor(p.muted)
			ui.Spacer(c)
			if ui.Button(c, a.T("Cancel")).Clicked() {
				a.ssh.cancelXfer()
			}
		})
	})
}

// sshFileMenu is the menu of a file: rename it, download it, delete it.
func (a *app) sshFileMenu(c *ui.Context) {
	p := a.pal
	t := a.ssh
	name := path.Base(t.fileMenu)
	scrim := ui.ButtonBase(c).Absolute().Top(0).Bottom(0).Start(0).End(0).Cursor(ui.CursorDefault)
	if scrim.Clicked() {
		t.fileMenu = ""
	}
	panel := ui.Column(c).Absolute().Width(170).Radius(10).Background(p.card).Border(1, p.border).
		Padding(6).Gap(1).Cursor(ui.CursorDefault).AlignItems(ui.Stretch)
	panel.End(24).Top(120)
	panel.Children(func() {
		ui.Text(c, name).FontSize(9.5).Bold().LetterSpacing(0.3).TextColor(p.muted).
			SingleLine().Padding(4, 8, 6).Width(156)
		item := func(label string, danger bool, fn func()) {
			r := ui.ButtonBase(c).Height(28).Width(156).Padding(0, 8).Radius(6).AlignItems(ui.Center).
				Justify(ui.Start).Cursor(ui.CursorPointer)
			if r.Hovered() {
				r.Background(p.hover)
			}
			r.Children(func() {
				color := p.text
				if danger {
					color = p.red
				}
				ui.Text(c, label).FontSize(11.5).TextColor(color)
			})
			if r.Clicked() {
				fn()
			}
		}
		item(a.T("Rename"), false, func() {
			t.renameFrom = t.fileMenu
			t.renameName = name
			t.renaming = true
			t.fileMenu = ""
		})
		item(a.T("Download"), false, func() {
			f := sshFile{Name: name, Dir: t.menuDir}
			t.fileMenu = ""
			t.pickDownload(f)
		})
		item(a.T("Delete"), true, func() {
			t.delFile = t.fileMenu
			t.deleting = true
			t.fileMenu = ""
		})
	})
}

// sshRenameDialog asks for the new name of a file.
func (a *app) sshRenameDialog(c *ui.Context) {
	p := a.pal
	t := a.ssh
	a.sshOverlay(c, 380, func() {
		ui.Text(c, a.T("Rename")).FontSize(15).Bold().TextColor(p.text)
		ui.Box(c).Height(12).Shrink(0)
		ui.TextInput(c, &t.renameName).Label(a.T("Name"))
		ui.Box(c).Height(14).Shrink(0)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Spacer(c)
			if ui.Button(c, a.T("Cancel")).Clicked() {
				t.renaming = false
			}
			if ui.PrimaryButton(c, a.T("Save")).Clicked() {
				from := t.renameFrom
				t.renaming = false
				go t.renameFile(from, t.renameName)
			}
		})
	})
}

// sshDeleteDialog confirms deleting a file of the server.
func (a *app) sshDeleteDialog(c *ui.Context) {
	t := a.ssh
	msg := fmt.Sprintf(a.T("Delete Message"), path.Base(t.delFile))
	switch ui.AlertDialog(c, &t.deleting, a.T("Confirm Delete"), msg, a.T("Cancel"), a.T("Delete")) {
	case 1:
		t.removeFile(t.delFile, t.menuDir)
	}
}
