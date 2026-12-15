package main

import (
	"context"
	"path/filepath"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// A mount point and BSD device number can both be reused after ejection.
type installerDisk struct {
	mount, device, image, version string
	pid                           int
}

type installerActions struct {
	list  func(context.Context) []installerDisk
	eject func(context.Context, installerDisk) error
}

type installerPanel struct {
	actions  *installerActions
	disks    *core.Signal[[]installerDisk]
	ejecting bool
	request  uint64
}

func (w *workspace) watchInstallers(actions *installerActions) {
	if actions == nil {
		return
	}
	w.installers = &installerPanel{actions: actions, disks: core.NewSignalFunc[[]installerDisk](w.cx, nil, slices.Equal[[]installerDisk])}
	// A newly opened document can be visible without the window being key.
	// Run once after launch, then on return from Finder. No polling.
	started := false
	w.cx.AfterFunc(time.Second, func() {
		started = true
		w.refreshInstallers(nil)
	})
	w.cx.Effect(func() {
		if w.cx.Env().Lifecycle() == core.LifecycleActive && started {
			w.cx.AfterFunc(time.Second, func() { w.refreshInstallers(nil) })
		}
	})
}

func (w *workspace) refreshInstallers(selected *installerDisk) {
	p := w.installers
	if p.ejecting || w.ctx.Err() != nil {
		return
	}
	if selected != nil && (w.pending || w.front() != (foreground{origin: w.origin}) || !slices.Contains(p.disks.GetUntracked(), *selected)) {
		return
	}
	// A click can supersede a discovery already in flight. A second
	// click cannot start a parallel detach or reuse its stale result.
	p.ejecting = selected != nil
	p.request++
	request := p.request
	go func() {
		var err error
		if selected != nil {
			ctx, cancel := context.WithTimeout(w.ctx, 15*time.Second)
			err = p.actions.eject(ctx, *selected)
			cancel()
		}
		ctx, cancel := context.WithTimeout(w.ctx, 5*time.Second)
		defer cancel()
		next := p.actions.list(ctx)
		w.cx.Post(func() {
			if w.ctx.Err() != nil || request != p.request {
				return
			}
			p.ejecting = false
			p.disks.Set(next)
			if err != nil {
				w.message(w.msg().EjectFailed())
			}
		})
	}()
}

func (w *workspace) installerLabel(disk installerDisk) string {
	// Isolate the volume and dotted version together in RTL menus.
	return w.msg().EjectInstaller() + " \u2066“" + filepath.Base(disk.mount) + "” · " + disk.version + "\u2069"
}

func (w *workspace) installerMenu(target foreground) []desktop.MenuItem {
	if w.installers == nil {
		return nil
	}
	var items []desktop.MenuItem
	for _, disk := range w.installers.disks.Get() {
		items = append(items, desktop.MenuItem{Label: w.installerLabel(disk), Disabled: target.blocked || target.proof != nil || target.copy != nil, OnSelect: func() {
			if w.front() == target {
				w.refreshInstallers(&disk)
			}
		}})
	}
	return items
}

func (w *workspace) installerNotice() core.Node {
	if w.installers == nil {
		return nil
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if w.focus.Get() || len(w.installers.disks.Get()) == 0 {
			return nil
		}
		menu := ui.Menu{Placement: core.PlaceTop, Align: core.AlignCenter, Label: w.msg().EjectInstaller(), TestID: "installer-menu", Trigger: ui.Button{Variant: ui.ButtonGhost, Icon: lucide.Eject, Text: "DMG"}}
		for _, disk := range w.installers.disks.Get() {
			menu.Children = append(menu.Children, ui.MenuItem{Text: w.installerLabel(disk), TestID: "eject-" + filepath.Base(disk.mount), OnSelect: func() { w.refreshInstallers(&disk) }})
		}
		return w.toolbarMenu(cx, menu)
	})
}
