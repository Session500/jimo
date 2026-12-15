package main

import (
	"path/filepath"
	"slices"

	"github.com/nsgo-dev/nsgo/base/editor"
	rich "github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/desktop"
)

type commandID string

const (
	cmdSave     commandID = "document.save"
	cmdSaveAs   commandID = "document.saveAs"
	cmdPDF      commandID = "markdown.pdf"
	cmdFind     commandID = "edit.find"
	cmdClip     commandID = "clips.add"
	cmdNewText  commandID = "text.new"
	cmdImport   commandID = "word.import"
	cmdWrap     commandID = "text.wrap"
	cmdPreview  commandID = "word.preview"
	cmdCopy     commandID = "edit.copySource"
	cmdLine     commandID = "text.goLine"
	cmdPageBack commandID = "pdf.previous"
	cmdPageNext commandID = "pdf.next"
	cmdFit      commandID = "pdf.fit"
	cmdZoomIn   commandID = "pdf.zoomIn"
	cmdZoomOut  commandID = "pdf.zoomOut"
)

type menuGroup uint8

const (
	fileGroup menuGroup = iota
	editGroup
	viewGroup
	clipGroup
)

type command struct {
	id         commandID
	group      menuGroup
	key, label string
	run        func()
}

func (w *workspace) commands() []command {
	m := w.msg()
	return []command{
		{"document.new", fileGroup, "mod+n", m.NewFile() + " · Markdown", w.newFile},
		{cmdNewText, fileGroup, "", m.NewFile() + " · " + m.PlainText(), func() { w.newDraft(plain) }},
		{"latex.new", fileGroup, "", m.NewFile() + " · LaTeX", func() { w.newDraft(latex) }},
		{"document.open", fileGroup, "mod+o", m.Open(), w.pick},
		{"document.paste", fileGroup, "", m.PasteDocument(), w.pasteDocument},
		{cmdSave, fileGroup, "mod+s", m.Save(), func() { w.write(false, nil) }},
		{cmdSaveAs, fileGroup, "mod+shift+s", m.SaveAs(), func() { w.write(true, nil) }},
		{cmdImport, fileGroup, "", m.ImportMarkdown(), w.importWord},
		{cmdPreview, fileGroup, "", m.SystemPreview(), w.systemPreview},
		{cmdPDF, fileGroup, "mod+p", m.ExportPdf(), w.previewPDF},
		{"markdown.html", fileGroup, "", m.ExportHtml(), w.export},
		{"window.close", fileGroup, "mod+w", m.Close(), func() {
			if win := w.cx.CurrentWindow(); win != nil {
				w.closeWindow(win.Close)
			} else {
				w.cx.RequestQuit()
			}
		}},
		{cmdFind, editGroup, "mod+f", m.Find(), w.showSearch},
		{"edit.next", editGroup, "mod+g", m.NextHit(), func() { w.find(false) }},
		{"edit.previous", editGroup, "mod+shift+g", m.PrevHit(), func() { w.find(true) }},
		{cmdCopy, editGroup, "mod+shift+c", m.CopyMarkdown(), w.copyMarkdown},
		{"markdown.link", editGroup, "mod+k", m.EditLink(), w.editLink},
		{"markdown.section", editGroup, "", m.CopySection(), w.copySection},
		{"markdown.code", editGroup, "", m.CopyCode(), w.copyCode},
		{"markdown.compare", editGroup, "", m.CompareFile(), w.pickReview},
		{"markdown.read", viewGroup, "mod+shift+r", m.ReadingView(), w.readOnly},
		{"markdown.source", viewGroup, "mod+/", m.SourceMode(), w.toggleSource},
		{"markdown.typewriter", viewGroup, "mod+alt+t", m.Typewriter(), w.toggleTypewriter},
		{"view.outline", viewGroup, "mod+shift+o", m.DocumentOutline(), w.toggleOutline},
		{"view.back", viewGroup, "mod+[", m.ReturnBack(), w.goBack},
		{"view.focus", viewGroup, "mod+shift+f", m.FocusMode(), w.toggleFocus},
		{cmdWrap, viewGroup, "", m.WrapLines(), w.toggleWrap},
		{cmdLine, viewGroup, "mod+l", m.GoLine(), func() { w.goLine.Set(true) }},
		{cmdPageBack, viewGroup, "", m.PreviousPage(), func() { w.pages.turn(-1) }},
		{cmdPageNext, viewGroup, "", m.NextPage(), func() { w.pages.turn(1) }},
		{cmdZoomOut, viewGroup, "", m.PageSmaller(), func() { w.pages.zoom(-1) }},
		{cmdFit, viewGroup, "", m.ZoomIn(), func() { w.pages.fit() }},
		{cmdZoomIn, viewGroup, "", m.PageLarger(), func() { w.pages.zoom(1) }},
		{"clips.show", clipGroup, "", m.Clips(), w.showClips},
		{cmdClip, clipGroup, "mod+shift+e", m.AddClip(), func() { w.addClip(currentClip) }},
		{"markdown.clipSection", clipGroup, "", m.SectionClip(), func() { w.addClip(wholeSection) }},
		{"clips.review", clipGroup, "", m.ReviewClips(), w.reviewClips},
	}
}

func (w *workspace) shortcuts() map[string]func() {
	keys := map[string]func(){"mod+q": w.cx.RequestQuit}
	for _, c := range w.commands() {
		if c.key == "" {
			continue
		}
		if keys[c.key] != nil {
			panic("duplicate shortcut: " + c.key)
		}
		keys[c.key] = func() { w.run(c.id) }
	}
	return keys
}

// A modal owns its shortcuts even when it cannot currently act. Never
// look behind it for an alternative writer.
type foreground struct {
	origin  int
	proof   *proof
	copy    *clipDraft
	blocked bool
}

func (w *workspace) front() foreground {
	return foreground{w.origin, w.preview.GetUntracked(), w.clips.reviewing.GetUntracked(),
		w.reader.GetUntracked() != "" || w.comparing.GetUntracked() || w.linking.GetUntracked() || w.clips.updating.GetUntracked() != nil || w.choosingLanguage.GetUntracked() || w.missing.GetUntracked() != nil || w.goLine.GetUntracked() || w.unlock.GetUntracked() != nil}
}
func (w *workspace) canFind() bool {
	return w.file.format != legacyWord && (w.pages == nil || w.pages.canCopy())
}

// Everything except host commands is opt-in for a format.
func (w *workspace) supported(id commandID) bool {
	switch id {
	case "document.new", cmdNewText, "latex.new", "document.open", "document.paste", cmdSave, "window.close", cmdFind, "edit.next", "edit.previous", "view.back", "view.focus", "clips.show", cmdClip, "clips.review":
		return true
	case cmdSaveAs:
		return w.file.format.writable()
	}
	return slices.Contains(w.file.format.provider().commands, id)
}

func (w *workspace) resolve(c command, target foreground) func() {
	if target.blocked {
		return nil
	}
	if target.copy != nil {
		switch c.id {
		case cmdSave, cmdSaveAs:
			return func() { w.sendClips(true) }
		case cmdCopy:
			return func() { w.sendClips(false) }
		}
		return nil
	}
	if target.proof != nil {
		if c.id == cmdSave && !w.printing.GetUntracked() && target.proof.invalid == "" && len(target.proof.data) > 0 {
			return w.savePDF
		}
		return nil
	}
	if !w.supported(c.id) {
		return nil
	}
	switch c.id {
	case cmdSave:
		if !w.file.format.writable() {
			return nil
		}
	case cmdFind, "edit.next", "edit.previous":
		if !w.canFind() {
			return nil
		}
	case cmdClip:
		if !w.canFind() || w.file.format != mdFormat && w.selectionText() == "" {
			return nil
		}
	case "clips.review":
		if w.clips.included() == 0 {
			return nil
		}
	case "markdown.link", "view.outline":
		if w.file.format == mdFormat && w.source.GetUntracked() {
			return nil
		}
	case cmdPDF:
		if w.printing.GetUntracked() {
			return nil
		}
	case cmdPageBack, cmdPageNext, cmdZoomIn, cmdZoomOut, cmdFit:
		if !w.pages.enabled(c.id) {
			return nil
		}
	}
	return c.run
}
func (w *workspace) dispatch(c command, target foreground) {
	if w.pending || target != w.front() {
		return
	}
	if action := w.resolve(c, target); action != nil {
		action()
	}
}
func (w *workspace) run(id commandID) {
	for _, c := range w.commands() {
		if c.id == id {
			w.dispatch(c, w.front())
			return
		}
	}
}
func (w *workspace) action(id commandID) func() { return func() { w.run(id) } }

func (w *workspace) bindMenu() {
	w.cx.Effect(func() {
		w.cx.Env().Language()
		w.mountBinding.Get()
		w.mount.Get()
		w.source.Get()
		w.focus.Get()
		w.typewriter.Get()
		w.wrap.Get()
		w.sidebar.Get()
		w.preview.Get()
		w.printing.Get()
		w.clips.revision.Get()
		w.clips.reviewing.Get()
		w.clips.updating.Get()
		w.linking.Get()
		w.reader.Get()
		w.choosingLanguage.Get()
		w.goLine.Get()
		w.unlock.Get()
		w.comparing.Get()
		w.missing.Get()
		if w.file.format != mdFormat {
			w.revision.Get()
		}
		if w.pages != nil {
			w.pages.nav.Get()
			w.pages.revision.Get()
		}
		target := w.front()
		m := w.msg()
		groups := []desktop.MenuItem{{Label: m.File()}, {Label: m.Edit()}, {Label: m.View()}, {Label: m.Clips()}}
		groups[editGroup].Items = w.editMenu(target)
		for _, c := range w.commands() {
			if !w.supported(c.id) && !(target.copy != nil && (c.id == cmdSaveAs || c.id == cmdCopy)) {
				continue
			}
			item := desktop.MenuItem{Label: c.label, Shortcut: c.key, Disabled: w.resolve(c, target) == nil, OnSelect: func() { w.dispatch(c, target) }}
			switch c.id {
			case cmdSave:
				if target.proof != nil {
					item.Label = m.SavePdf()
				} else if target.copy != nil {
					item.Label = m.Clips() + " · " + m.SaveAs()
				}
			case "markdown.source":
				item.Checkable = true
				item.Checked = w.source.Get()
			case "view.focus":
				item.Checkable = true
				item.Checked = w.focus.Get()
			case "markdown.typewriter":
				item.Checkable = true
				item.Checked = w.typewriter.Get()
			case cmdWrap:
				item.Checkable = true
				item.Checked = w.wrap.Get()
			}
			g := &groups[c.group]
			g.Items = append(g.Items, item)
			if c.id == "document.open" {
				var recent []desktop.MenuItem
				for _, path := range w.recentPaths() {
					recent = append(recent, desktop.MenuItem{Label: filepath.Base(path) + " · " + filepath.Base(filepath.Dir(path)), OnSelect: func() {
						if w.front() == target && w.resolve(c, target) != nil {
							w.guard(func() { w.open(path) })
						}
					}})
				}
				if len(recent) > 0 {
					g.Items = append(g.Items, desktop.MenuItem{Label: m.RecentFiles(), Items: recent, Disabled: item.Disabled})
				}
			}
		}
		app := []desktop.MenuItem{{Role: desktop.MenuAbout}}
		app = append(app, w.updateMenu(target)...)
		app = append(app, w.installerMenu(target)...)
		app = append(app, desktop.MenuItem{Label: m.Language(), Disabled: target.blocked || target.proof != nil || target.copy != nil, OnSelect: func() {
			if target == w.front() && !w.pending {
				w.choosingLanguage.Set(true)
			}
		}})
		app = append(app, []desktop.MenuItem{{Separator: true}, {Role: desktop.MenuServices}, {Role: desktop.MenuHide}, {Role: desktop.MenuHideOthers}, {Role: desktop.MenuShowAll}, {Separator: true}, {Role: desktop.MenuQuit}}...)
		items := []desktop.MenuItem{{Label: "Jimo", Items: app}}
		items = append(items, groups...)
		items = append(items, desktop.MenuItem{Role: desktop.MenuWindowMenu, Items: []desktop.MenuItem{{Role: desktop.MenuMinimize}, {Role: desktop.MenuZoom}, {Role: desktop.MenuToggleFullScreen}, {Role: desktop.MenuBringAllToFront}}}, desktop.MenuItem{Role: desktop.MenuHelpMenu})
		desktop.SetApplicationMenu(w.cx, items)
	})
}

// Native text fields (including search and notes) get first refusal.
// A focused document canvas uses NSGo's own editing operations.
func (w *workspace) editMenu(target foreground) []desktop.MenuItem {
	m := w.msg()
	labels := map[desktop.MenuRole]string{desktop.MenuUndo: m.Undo(), desktop.MenuRedo: m.Redo(), desktop.MenuCut: m.Cut(), desktop.MenuCopy: m.Copy(), desktop.MenuPaste: m.Paste(), desktop.MenuSelectAll: m.SelectAll()}
	var items []desktop.MenuItem
	for _, role := range []desktop.MenuRole{desktop.MenuUndo, desktop.MenuRedo, 0, desktop.MenuCut, desktop.MenuCopy, desktop.MenuPaste, desktop.MenuSelectAll, 0} {
		if role == 0 {
			items = append(items, desktop.MenuItem{Separator: true})
			continue
		}
		item := desktop.MenuItem{Label: labels[role], Role: role, OnSelect: func() {
			if target == w.front() && !w.pending && w.editorArea.HoldsFocus() && !target.blocked && target.copy == nil && target.proof == nil {
				w.editDocument(role)
			}
		}}
		if w.editing.Get() && !target.blocked && target.proof == nil && target.copy == nil {

			item.Shortcut = role.Shortcut(w.cx.Env().AppleKeys())
			item.Role = desktop.MenuRoleNone
			item.Disabled = !w.file.format.writable() && role != desktop.MenuCopy && role != desktop.MenuSelectAll
		}
		items = append(items, item)
	}
	return items
}

func (w *workspace) editDocument(role desktop.MenuRole) {
	if !w.file.format.writable() && role != desktop.MenuCopy && role != desktop.MenuSelectAll {
		return
	}
	if role == desktop.MenuUndo || role == desktop.MenuRedo {
		w.stepHistory(role == desktop.MenuRedo)
		return
	}
	if w.source.GetUntracked() {
		ref := &w.code
		if p := w.pages; p != nil {
			if !p.canCopy() {
				return
			}
			if !p.textMode {
				switch role {
				case desktop.MenuCopy:
					if text := p.selectedText(); text != "" {
						w.cx.SetClipboard(text)
					}
				case desktop.MenuSelectAll:
					p.selectPage()
				}
				return
			}
			ref = &p.code
		}
		switch role {
		case desktop.MenuCopy:
			if s := ref.SelectedText(); s != "" {
				w.cx.SetClipboard(s)
			}
		case desktop.MenuSelectAll:
			ref.Run(editor.SelectAll)
		case desktop.MenuCut:
			ref.Run(editor.Cut)
		case desktop.MenuPaste:
			ref.Run(editor.Paste)
		}
		return
	}
	m := w.rich
	switch role {
	case desktop.MenuSelectAll:
		m.Run(rich.SelectAll)
	case desktop.MenuCopy, desktop.MenuCut:
		if m.State().Selection.Empty() {
			return
		}
		var text string
		if role == desktop.MenuCut {
			text, _ = m.Cut()
		} else {
			text, _ = m.Copy()
		}
		w.cx.SetClipboard(text)
	case desktop.MenuPaste:
		id, selection := w.origin, m.State()
		w.cx.ReadClipboard(func(text string) {
			if w.origin == id && w.rich == m && m.State() == selection && w.editorArea.HoldsFocus() && text != "" {
				m.Paste(text, "")
			}
		})
	}
}

// Context-menu choices refer to the selection that opened the menu.
func (w *workspace) editorContext(ev editor.ContextMenuEvent) {
	target, version := w.front(), w.generation
	if target.blocked || target.proof != nil || target.copy != nil {
		return
	}
	selection := w.selectionText()
	valid := func() bool {
		return !w.pending && w.front() == target && w.generation == version && w.selectionText() == selection
	}
	m := w.msg()
	items := []desktop.MenuItem{{Label: m.Copy(), Disabled: selection == "", OnSelect: func() {
		if valid() {
			w.editDocument(desktop.MenuCopy)
		}
	}}}
	if w.file.format.writable() {
		items = append(items, desktop.MenuItem{Label: m.Cut(), Disabled: selection == "", OnSelect: func() {
			if valid() {
				w.editDocument(desktop.MenuCut)
			}
		}}, desktop.MenuItem{Label: m.Paste(), OnSelect: func() {
			if valid() {
				w.editDocument(desktop.MenuPaste)
			}
		}})
	}
	items = append(items, desktop.MenuItem{Separator: true})
	for _, c := range w.commands() {
		switch c.id {
		case cmdClip, cmdFind, cmdWrap:
			if w.supported(c.id) {
				items = append(items, desktop.MenuItem{Label: c.label, Shortcut: c.key, Disabled: w.resolve(c, target) == nil || c.id == cmdClip && selection == "", OnSelect: func() {
					if valid() {
						w.dispatch(c, target)
					}
				}})
			}
		}
	}
	desktop.PopupMenu(w.cx, items, ev.At, nil)
}
