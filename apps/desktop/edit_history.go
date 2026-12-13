package main

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/base/editor"
	rich "github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
)

// The Markdown bytes belong to a document, independent of which editor is
// mounted. Store only the changed range, never references into old manuscripts.
type editStep struct {
	at                int
	removed, inserted string
}

func (s editStep) cost() int         { return len(s.removed) + len(s.inserted) }
func (s editStep) reverse() editStep { return editStep{s.at, s.inserted, s.removed} }
func (s editStep) apply(src string) string {
	return src[:s.at] + s.inserted + src[s.at+len(s.removed):]
}

func changedRange(before, after string) editStep {
	i := 0
	for i < min(len(before), len(after)) && before[i] == after[i] {
		i++
	}
	for i > 0 && i < len(before) && !utf8.RuneStart(before[i]) {
		i--
	}
	a, b := len(before), len(after)
	for a > i && b > i && before[a-1] == after[b-1] {
		a--
		b--
	}
	for a < len(before) && !utf8.RuneStart(before[a]) {
		a++
		b++
	}
	return editStep{i, before[i:a], after[i:b]}
}

const (
	maxEditSteps = 500
	maxEditBytes = 32 << 20
)

type editHistory struct {
	text          string
	steps         []editStep
	cursor, bytes int
	replaying     bool
	typing        time.Time
}

func (h *editHistory) record(next string, merge bool) {
	if h.replaying || h.text == next {
		return
	}
	h.push(next, changedRange(h.text, next), merge)
}

func (h *editHistory) push(next string, step editStep, merge bool) {
	for _, s := range h.steps[h.cursor:] {
		h.bytes -= s.cost()
	}
	clear(h.steps[h.cursor:])
	h.steps = h.steps[:h.cursor]
	if merge && h.cursor > 0 {
		h.cursor--
		last := h.steps[h.cursor]
		h.bytes -= last.cost()
		prev := last.reverse().apply(h.text)
		step = changedRange(prev, next)
		h.steps[h.cursor] = editStep{}
		h.steps = h.steps[:h.cursor]
	}
	h.text = next
	if step.cost() == 0 {
		return
	}
	step.removed = strings.Clone(step.removed)
	step.inserted = strings.Clone(step.inserted)
	h.steps = append(h.steps, step)
	h.bytes += step.cost()
	// Like the editor, retain at least the last edit, even for a large paste.
	for len(h.steps) > maxEditSteps || h.bytes > maxEditBytes && len(h.steps) > 1 {
		h.bytes -= h.steps[0].cost()
		h.steps[0] = editStep{}
		h.steps = h.steps[1:]
	}
	h.cursor = len(h.steps)
}

// A new rich session starts after any real source change. Two independent
// source edits may even return to the exact bytes of an older session.
func (w *workspace) sourceChanged(next string) {
	if !w.file.format.writable() || w.raw == next {
		return
	}
	if w.rich != nil {
		w.attach(nil)
	}
	h := &w.edits
	if !h.replaying {
		step := changedRange(w.raw, next)
		text := step.inserted
		if text == "" {
			text = step.removed
		}
		single := len(text) <= utf8.UTFMax && utf8.RuneCountInString(text) == 1 && text != "\n"
		now := time.Now()
		join := false
		if single && h.cursor > 0 && h.cursor == len(h.steps) && now.Sub(h.typing) < 500*time.Millisecond {
			last := h.steps[h.cursor-1]
			if step.removed == "" {
				join = last.inserted != "" && last.at+len(last.inserted) == step.at
			} else if step.inserted == "" {
				join = last.inserted == "" && (last.at == step.at || last.at == step.at+len(step.removed))
			}
		}
		h.push(next, step, join)
		h.typing = time.Time{}
		if single {
			h.typing = now
		}
	}
	w.generation++
	w.raw = next
	bump(w.content)
}

// Limit history shortcuts to the manuscript. Search, links and notes keep
// their own text-input undo behavior.
func (w *workspace) bindHistory() {
	for key, redo := range map[string]bool{"mod+z": false, "mod+shift+z": true, "mod+y": true} {
		w.cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways, Repeat: true, FocusWithin: &w.editorArea}, func() { w.stepHistory(redo) })
	}
}

func (w *workspace) stepHistory(redo bool) {
	h := &w.edits
	if !w.file.format.writable() || h.replaying || w.pending {
		return
	}
	h.replaying = true
	defer func() { h.replaying = false }()
	h.typing = time.Time{}
	index, delta := h.cursor-1, -1
	if redo {
		index, delta = h.cursor, 1
	}
	if index < 0 || index >= len(h.steps) {
		return
	}
	active := !w.source.GetUntracked()
	// Keep IME grouping, caret and structural operations from the active
	// rich editor. It can have a purely structural step with identical text.
	if active {
		command := rich.Undo
		if redo {
			command = rich.Redo
		}
		if w.rich.Run(command) && w.rich.value() == h.text {
			return
		}
	}
	step := h.steps[index]
	if !redo {
		step = step.reverse()
	}
	next := step.apply(h.text)
	h.cursor += delta
	h.text = next
	if active && w.rich.value() == next {
		return
	}
	w.restoreEdit(next, step.at+len(step.inserted))
}

func (w *workspace) restoreEdit(next string, at int) {
	w.generation++
	caret := sourcePosition(next, at)
	if w.source.GetUntracked() {
		w.code.SetValueOutsideHistory(next)
		w.code.ClearHistory()
		w.code.SetSelections([]editor.Selection{{Head: caret, Anchor: caret}})
		return
	}
	m, err := parse(next, w.openURL, w.editorShortcuts())
	w.raw = next
	w.attach(m)
	if err == nil {
		m.restoreSelection(editor.Selection{Anchor: caret, Head: caret})
	} else {
		// Older source revisions may be impossible to represent as rich text.
		w.source.Set(true)
		w.message(describeError(w.msg(), err))
		w.cx.Post(func() { w.code.SetSelections([]editor.Selection{{Head: caret, Anchor: caret}}) })
	}
	bump(w.content)
	bump(w.mount)
	w.focusEditor()
}
