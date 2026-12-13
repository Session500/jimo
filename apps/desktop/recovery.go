package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// Recovery stores UTF-8 Markdown byte ranges, independent of editor nodes and UTF-16 positions.
// A recovered copy can never silently acquire the original's save destination.
type savedClip struct {
	Format                                formatID
	From, To                              int
	Title, Body, Path, Name, Note         string
	Line                                  int
	Version, Disk, SectionKey, RowKey     [32]byte
	Archived, Resolved, Current, Excluded bool
}

type draft struct {
	Format       formatID
	ImportedFrom string
	Encoded      string
	Schema       int
	Name, Source string
	Headings     bool
	Clips        []savedClip
	Proposal     *string
	Span         *reviewRange
	Chosen       map[int]bool
}

type recoveryStore struct {
	dir, path string
	cancel    func() bool
	revision  *core.Signal[int]
	closed    bool
}

func (w *workspace) initRecovery(dir string) {
	if dir == "" {
		return
	}
	dir = filepath.Join(dir, "Drafts")
	s := &w.recovery
	s.dir = dir
	s.path = filepath.Join(dir, fmt.Sprintf("draft-%d-%s.json", os.Getpid(), rand.Text()))
	s.revision = core.NewSignal(w.cx, 0)
	w.cx.Effect(func() {
		w.content.Get()
		w.clips.revision.Get()
		w.clips.headings.Get()
		s.revision.Get()
		w.comparing.Get()
		w.change.Get()
		if s.cancel != nil {
			s.cancel()
		}
		if s.closed {
			return
		}
		save := func() {
			if err := w.checkpoint(); err != nil {
				w.message(err.Error())
			}
		}
		if !w.needsDraft() {
			save()
			return
		}
		s.cancel = w.cx.AfterFunc(450*time.Millisecond, save)
	})
}

func (w *workspace) noteEdited() {
	if w.recovery.revision != nil {
		bump(w.recovery.revision)
	}
}

func (w *workspace) hasNotes() bool {
	return slices.ContainsFunc(w.clips.items, func(c excerpt) bool { return !c.resolved && strings.TrimSpace(c.note) != "" })
}

// A pending image pick is scoped to the original folder. A recovered
// unsaved copy has no such folder, so never restore that proposal.
func (w *workspace) proposal() *string {
	if w.comparing.GetUntracked() && w.review != nil && w.review.image == nil && w.review.before == w.value() {
		return &w.review.after
	}
	if c := w.change.GetUntracked(); c != nil && c.conflict {
		return &c.incoming.original
	}
	return nil
}

func (w *workspace) needsDraft() bool {
	return w.dirty() || w.clips.unsaved || w.hasNotes() || w.proposal() != nil
}

func (w *workspace) snapshot() draft {
	d := draft{Schema: 1, Name: w.name(), Source: w.value(), Headings: w.clips.headings.GetUntracked(), Proposal: w.proposal()}
	if w.comparing.GetUntracked() && w.review != nil && w.review.image == nil && w.review.before == d.Source {
		d.Chosen = w.review.chosen
		if w.review.span != nil {
			d.Schema = 2
			d.Span = w.review.span
		}
	}
	if w.file.format.writable() {
		d.Format = w.file.format
		d.ImportedFrom = w.file.importedFrom
		if d.Format != mdFormat && (w.file.bom || w.file.crlf) {
			d.Encoded = string(w.file.encode(d.Source))
		}
	} else {
		// A reader's disk image and full text must never be copied into a draft.
		d.Source = ""
		d.Proposal = nil
	}
	v3 := d.Format != mdFormat || d.ImportedFrom != ""
	for _, c := range w.clips.items {
		v3 = v3 || c.format != mdFormat
		// Older readers must not silently re-include an omitted clip.
		if c.excluded {
			d.Schema = 2
		}
		d.Clips = append(d.Clips, savedClip{Format: c.format, From: c.from, To: c.to, Title: c.title, Body: c.body, Path: c.path, Name: c.name, Note: c.note, Line: c.line, Version: c.version, Disk: c.disk, SectionKey: c.sectionKey, RowKey: c.rowKey, Archived: c.archived, Resolved: c.resolved, Current: c.path == "" && w.ownsClip(c), Excluded: c.excluded})
	}
	if v3 {
		d.Schema = 3
	}
	return d
}

func removeDraft(path string) error {
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func writeDraft(path string, d draft) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".draft-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(d); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func (w *workspace) checkpoint() error {
	s := &w.recovery
	if s.closed || s.path == "" {
		return nil
	}
	if !w.needsDraft() {
		return removeDraft(s.path)
	}
	return writeDraft(s.path, w.snapshot())
}

func (w *workspace) finishDraft(keep bool, close func()) {
	s := &w.recovery
	if s.path != "" {
		if keep {
			if err := writeDraft(filepath.Join(s.dir, "kept-"+rand.Text()+".json"), w.snapshot()); err != nil {
				w.report(err)
				return
			}
		}
		if err := removeDraft(s.path); err != nil {
			w.report(err)
			return
		}
		s.closed = true
		if s.cancel != nil {
			s.cancel()
		}
	}
	w.clips.unsaved = false
	w.clips.items = nil
	w.change.Set(nil)
	w.comparing.Set(false)
	close()
}

// Ignore another live instance's rotating checkpoint. Deliberately kept
// drafts have no owner. A stale PID can only delay recovery, never erase it.
func availableDraft(name string) bool {
	if !strings.HasSuffix(name, ".json") {
		return false
	}
	if strings.HasPrefix(name, "kept-") {
		return true
	}
	var pid int
	if _, err := fmt.Sscanf(name, "draft-%d-", &pid); err != nil || pid <= 0 {
		return false
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return true
	}
	defer p.Release()
	err = p.Signal(syscall.Signal(0))
	return errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.ESRCH)
}

func (w *workspace) recoverFile(path string) {
	if w.pending {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		w.report(err)
		return
	}
	var d draft
	if err = json.Unmarshal(data, &d); err != nil || (d.Schema < 1 || d.Schema > 3) || !d.Format.writable() || (d.Schema < 3 && d.Format != mdFormat) {
		w.report(os.ErrInvalid)
		return
	}
	if d.Span != nil {
		if d.Proposal == nil {
			w.report(os.ErrInvalid)
			return
		}
		if _, _, ok := d.Span.split(d.Source, *d.Proposal); !ok {
			w.report(os.ErrInvalid)
			return
		}
	}
	m := w.msg()
	w.pending = true
	w.cx.ShowAlert(core.AlertConfig{Title: m.RecoverDraft(), Message: d.Name, Actions: []core.AlertAction{{Label: m.RecoverDraft()}, {Label: m.Discard(), Role: core.AlertDestructive}, {Label: m.Cancel(), Role: core.AlertCancel}}}, func(index int) {
		w.pending = false
		if index != 0 && index != 1 {
			return
		}
		b, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(data, b) {
			w.report(errChanged)
			return
		}
		if index == 1 {
			if err := removeDraft(path); err != nil {
				w.report(err)
			}
			return
		}
		w.guard(func() {
			w.history = nil
			doc := document{format: d.Format, original: d.Source, importedFrom: d.ImportedFrom}
			if d.Encoded != "" {
				if err := decodeText(&doc, []byte(d.Encoded)); err != nil || doc.original != d.Source {
					w.report(os.ErrInvalid)
					return
				}
				doc.disk = []byte(d.Encoded)
			}
			w.load(doc, false)
			w.file.original = ""
			bump(w.content)
			if len(w.clips.items) == 0 {
				w.clips.headings.Set(d.Headings)
			}
			for _, c := range d.Clips {
				origin := -1
				if c.Current && c.Path == "" {
					origin = w.origin
				}
				w.clips.items = append(w.clips.items, excerpt{format: c.Format, from: c.From, to: c.To, title: c.Title, body: c.Body, path: c.Path, name: c.Name, note: c.Note, line: c.Line, version: c.Version, disk: c.Disk, sectionKey: c.SectionKey, rowKey: c.RowKey, archived: c.Archived, resolved: c.Resolved, excluded: c.Excluded, origin: origin})
			}
			if len(d.Clips) > 0 {
				w.clipsChanged()
				w.showClips()
			}
			if d.Proposal != nil {
				w.startReview(&revisionReview{after: *d.Proposal, label: m.Snapshot(), chosen: d.Chosen, span: d.Span})
			}
			if err := w.checkpoint(); err != nil {
				w.report(err)
				return
			}
			if err := removeDraft(path); err != nil {
				w.report(err)
			}
		})
	})
}

const recentKey = "documents.recent.v1"

func (w *workspace) recentPaths() []string {
	var paths []string
	raw, _ := w.cx.Storage().GetItem(recentKey)
	if json.Unmarshal([]byte(raw), &paths) != nil {
		return nil
	}
	return paths
}
func (w *workspace) rememberFile() {
	path := w.file.path
	if path == "" || w.recovery.dir == "" {
		return
	}
	paths := w.recentPaths()
	if len(paths) > 0 && paths[0] == path {
		return
	}
	paths = slices.DeleteFunc(paths, func(p string) bool { return p == path })
	paths = append([]string{path}, paths[:min(len(paths), 7)]...)
	data, _ := json.Marshal(paths)
	if err := w.cx.Storage().SetItem(recentKey, string(data)); err != nil {
		w.message(err.Error())
	}
}

func (w *workspace) recentMenu() core.Node {
	m := w.msg()
	return ui.Submenu{Text: m.RecentFiles(), TestID: "recent-menu", Children: []core.Node{
		core.Dynamic(func(cx *core.Scope) core.Node {
			var items []core.Node
			if dir := w.recovery.dir; dir != "" {
				entries, _ := os.ReadDir(dir)
				for _, f := range entries {
					if !f.Type().IsRegular() || !availableDraft(f.Name()) {
						continue
					}
					info, err := f.Info()
					if err != nil {
						continue
					}
					path := filepath.Join(dir, f.Name())
					items = append(items, ui.MenuItem{Text: m.RecoverDraft() + " · " + info.ModTime().Format("01-02 15:04:05"), TestID: "recover-draft", OnSelect: func() { w.recoverFile(path) }})
				}
			}
			for _, path := range w.recentPaths() {
				if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
					items = append(items, ui.MenuItem{Text: filepath.Base(path) + "   ·   " + filepath.Base(filepath.Dir(path)), OnSelect: func() { w.guard(func() { w.open(path) }) }})
				}
			}
			if len(items) == 0 {
				return ui.MenuItem{Text: "—", Disabled: func() bool { return true }}
			}
			return core.Group(items)
		}),
	}}
}
