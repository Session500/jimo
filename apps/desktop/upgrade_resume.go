package main

import (
	"crypto/sha256"
	"encoding/json"
	"time"

	"golang.org/x/mod/semver"
)

const upgradePositionKey = "updates.position"

// A one-shot bookmark for the first recent file. Keep no second copy of
// its path, contents, password or selection in preferences.
type upgradePosition struct {
	Version       string
	Identity      [32]byte
	Line          int
	Source, Focus bool
}

func documentIdentity(d document) [32]byte {
	hash := d.version(d.original)
	return sha256.Sum256(append(hash[:], d.path...))
}

// 只在确认退出后记录位置。保存、放弃或保留草稿仍由原有的退出流程决定。
func (w *workspace) rememberForUpgrade() {
	if w.updates == nil {
		return
	}
	store := w.cx.Storage()
	if w.sample || w.file.path == "" || w.file.format == legacyWord || w.pages != nil && w.pages.unlocked {
		store.RemoveItem(upgradePositionKey)
		return
	}
	pos := upgradePosition{Version: version, Identity: documentIdentity(w.file), Source: w.source.GetUntracked(), Focus: w.focus.GetUntracked()}
	switch {
	case w.pages != nil:
		pos.Line = w.pages.index
	case pos.Source:
		pos.Line = w.code.VisibleRange().Start.Line
	default:
		pos.Line = w.readingLine()
	}
	data, _ := json.Marshal(pos)
	_ = store.SetItem(upgradePositionKey, string(data))
}

func (w *workspace) resumeAfterUpgrade(explicit bool) {
	store := w.cx.Storage()
	raw, ok := store.GetItem(upgradePositionKey)
	if !ok {
		return
	}
	store.RemoveItem(upgradePositionKey)
	var pos upgradePosition
	paths := w.recentPaths()
	if explicit || !w.sample || len(paths) == 0 || json.Unmarshal([]byte(raw), &pos) != nil || pos.Line < 0 ||
		!stableTag("v"+pos.Version) || semver.Compare("v"+pos.Version, "v"+version) >= 0 {
		return
	}
	origin, generation := w.origin, w.generation
	idle := func() bool {
		return w.sample && w.origin == origin && w.generation == generation && !w.pending && !w.searching.GetUntracked() &&
			len(w.inbox.GetUntracked()) == 0 && w.front() == (foreground{origin: origin}) && !w.needsDraft()
	}
	// 先让系统投递打开文件事件。读盘完成时再确认用户尚未开始新的工作。
	w.cx.AfterFunc(350*time.Millisecond, func() {
		if !idle() {
			return
		}
		go func() {
			d, err := readDocument(paths[0])
			if err != nil || d.path != paths[0] || documentIdentity(d) != pos.Identity {
				return
			}
			w.cx.Post(func() {
				if !idle() {
					return
				}
				restore := func() {
					w.focus.Set(pos.Focus)
					if pos.Source && !w.source.GetUntracked() {
						w.toggleSource()
					}
					w.jump(pos.Line)
				}
				if d.format == pdfFormat {
					w.preparePDF(d, "", restore)
					return
				}
				w.acceptDocument(d, nil, restore)
			})
		}()
	})
}
