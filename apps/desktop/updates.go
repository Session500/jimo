package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"jimo/apps/desktop/locales"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	menu "github.com/nsgo-dev/nsgo/desktop/locales"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/nsgo-dev/nsgo/updater"
	messages "github.com/nsgo-dev/nsgo/updater/locales"
	"golang.org/x/mod/semver"
)

const (
	latestURL     = "https://api.github.com/repos/nsgo-dev/jimo/releases/latest"
	releaseURL    = "https://github.com/nsgo-dev/jimo/releases/tag/"
	automaticKey  = "updates.automatic"
	checkedKey    = "updates.checked"
	availableKey  = "updates.available"
	checkInterval = 24 * time.Hour
)

type release struct {
	Tag   string
	Notes string
}
type releaseLookup func(context.Context) (release, error)

// Match the release workflow's canonical vMAJOR.MINOR.PATCH tags.
func stableTag(tag string) bool {
	return len(tag) <= 48 && semver.IsValid(tag) && tag == semver.Canonical(tag) && semver.Prerelease(tag) == ""
}

func latestRelease(ctx context.Context) (release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestURL, nil)
	if err != nil {
		return release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Jimo")
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return release{}, err
	}
	defer res.Body.Close()
	return readRelease(res.StatusCode, res.Body)
}

func readRelease(status int, body io.Reader) (release, error) {
	var r struct {
		Tag               string `json:"tag_name"`
		Body              string
		Draft, Prerelease bool
		Assets            []struct{ Name string }
	}
	const limit = 1 << 20
	invalid := errors.New("no stable Jimo macOS release")
	if status != http.StatusOK {
		return release{}, invalid
	}
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil || len(data) > limit || json.Unmarshal(data, &r) != nil || r.Draft || r.Prerelease || !stableTag(r.Tag) {
		return release{}, invalid
	}
	for _, asset := range r.Assets {
		if asset.Name == "jimo-"+r.Tag[1:]+"-macos-universal.dmg" {
			// Only display plain text. Links always come from the fixed tag URL.
			notes := strings.TrimSpace(r.Body)
			if _, changes, ok := strings.Cut(notes, "## What's Changed"); ok {
				notes = strings.TrimSpace(changes)
			}
			notes, _, _ = strings.Cut(notes, "**Full Changelog**")
			notes = strings.TrimSpace(notes)
			if chars := []rune(notes); len(chars) > 480 {
				notes = string(chars[:480]) + "…"
			}
			return release{Tag: r.Tag, Notes: notes}, nil
		}
	}
	return release{}, invalid
}

// Sparkle owns both timing and presentation on direct builds. The page
// checker has no installation privileges and never downloads an installer.
type updateChecks struct {
	cx        *core.Scope
	lookup    releaseLookup
	native    bool
	auto      *core.Signal[bool]
	available *core.Signal[release]
	stop      func() bool
	ctx       context.Context
	last      time.Time
	active    *releaseCheck
}

type releaseCheck struct {
	cancel context.CancelFunc
	manual bool
}

func newUpdateChecks(cx *core.Scope, lookup releaseLookup) *updateChecks {
	if lookup == nil {
		return nil
	}
	u := &updateChecks{cx: cx, ctx: cx.Context(), lookup: lookup, available: core.NewSignal(cx, release{})}
	store := cx.Storage()
	pref, saved := store.GetItem(automaticKey)
	switch updater.CapabilityOf(cx).Managed {
	case updater.ManagedSelf, updater.ManagedPage:
		u.native = true
		if saved {
			updater.SetAutomaticChecks(cx, pref != "false")
			store.RemoveItem(automaticKey)
		}
	case updater.ManagedChannel, updater.ManagedUnavailable:
		u.auto = core.NewSignal(cx, pref != "false")
		if raw, ok := store.GetItem(checkedKey); ok {
			if last, err := strconv.ParseInt(raw, 10, 64); err == nil {
				u.last = time.Unix(last, 0)
			}
		}
		if u.auto.GetUntracked() {
			var old release
			if data, ok := store.GetItem(availableKey); ok && json.Unmarshal([]byte(data), &old) == nil && stableTag(old.Tag) && semver.Compare(old.Tag, "v"+version) > 0 {
				u.available.Set(old)
			}
			u.schedule()
		}
	default:
		return nil
	}
	return u
}

func (u *updateChecks) schedule() {
	if u.stop != nil {
		u.stop()
		u.stop = nil
	}
	if !u.auto.GetUntracked() {
		return
	}
	elapsed := u.cx.WallTime().Sub(u.last)
	delay := 3 * time.Second
	if !u.last.IsZero() && elapsed >= 0 && elapsed < checkInterval {
		delay = checkInterval - elapsed
	}
	// A menu click rebuilds the menu and disposes its event scope.
	u.cx.Run(func() {
		u.stop = u.cx.AfterFunc(delay, func() { u.stop = nil; u.check(false) })
	})
}

func (u *updateChecks) automatic() bool {
	if u.native {
		return updater.Status(u.cx).AutomaticChecks
	}
	return u.auto.Get()
}

func (u *updateChecks) toggle() {
	on := !u.automatic()
	if u.native {
		updater.SetAutomaticChecks(u.cx, on)
		return
	}
	if err := u.cx.Storage().SetItem(automaticKey, strconv.FormatBool(on)); err != nil {
		u.failed()
		return
	}
	u.auto.Set(on)
	if !on {
		if u.active != nil && !u.active.manual {
			u.active.cancel()
			u.active = nil
		}
		u.remember(release{})
	}
	u.schedule()
}

func (u *updateChecks) remember(r release) {
	u.available.Set(r)
	if r.Tag == "" {
		u.cx.Storage().RemoveItem(availableKey)
		return
	}
	data, _ := json.Marshal(r)
	_ = u.cx.Storage().SetItem(availableKey, string(data))
}

func (u *updateChecks) check(manual bool) {
	if u.native {
		updater.Check(u.cx)
		return
	}
	if !manual && !u.auto.GetUntracked() {
		return
	}
	if u.active != nil {
		u.active.manual = u.active.manual || manual
		return
	}
	ctx, cancel := context.WithTimeout(u.ctx, 12*time.Second)
	check := &releaseCheck{cancel: cancel, manual: manual}
	u.active = check
	go func() {
		r, err := u.lookup(ctx)
		defer cancel()
		u.cx.Post(func() {
			if u.active != check || u.ctx.Err() != nil {
				return
			}
			u.active = nil
			u.last = u.cx.WallTime()
			if err != nil {
				// Retry a failed background check after an hour.
				u.last = u.last.Add(time.Hour - checkInterval)
			}
			_ = u.cx.Storage().SetItem(checkedKey, strconv.FormatInt(u.last.Unix(), 10))
			u.schedule()
			if err != nil {
				if check.manual {
					u.failed()
				}
				return
			}
			if semver.Compare(r.Tag, "v"+version) <= 0 {
				r = release{}
			}
			if u.auto.GetUntracked() {
				u.remember(r)
			}
			if check.manual {
				u.show(r)
			}
		})
	}()
}

func (u *updateChecks) failed() {
	m := messages.For(u.cx)
	u.cx.ShowAlert(core.AlertConfig{Title: m.UpdateError(), Message: m.UpdateErrorMessage(), Actions: []core.AlertAction{{Label: m.Ok()}}}, func(int) {})
}

func (u *updateChecks) show(r release) {
	m, name := messages.For(u.cx), locales.AppName(u.cx)
	if r.Tag == "" {
		u.cx.ShowAlert(core.AlertConfig{Title: m.UpToDate(), Message: m.UpToDateMessage(name, version), Actions: []core.AlertAction{{Label: m.Ok()}}}, func(int) {})
		return
	}
	body := m.UpdateAvailableMessage(name, strings.TrimPrefix(r.Tag, "v"), version)
	if r.Notes != "" {
		body += "\n\n" + r.Notes
	}
	u.cx.ShowAlert(core.AlertConfig{Title: m.UpdateAvailable(name), Message: body, Cancelable: true, Actions: []core.AlertAction{{Label: m.OpenPage()}, {Label: m.Later(), Role: core.AlertCancel}}}, func(i int) {
		if i == 0 {
			u.cx.OpenURL(releaseURL+r.Tag, func(ok bool) {
				if !ok {
					u.failed()
				}
			})
		}
	})
}

func (w *workspace) updateMenu(target foreground) []desktop.MenuItem {
	u := w.updates
	if u == nil {
		return nil
	}
	blocked := target.blocked || target.proof != nil || target.copy != nil
	return []desktop.MenuItem{
		{Label: menu.CheckForUpdates(w.cx), Disabled: blocked, OnSelect: func() {
			if w.front() == target && !w.pending {
				u.check(true)
			}
		}},
		{Label: w.msg().AutomaticUpdates(), Checkable: true, Checked: u.automatic(), Disabled: blocked, OnSelect: func() {
			if w.front() == target && !w.pending {
				u.toggle()
			}
		}},
		{Separator: true},
	}
}

func (w *workspace) updateNotice() core.Node {
	u := w.updates
	if u == nil || u.native {
		return nil
	}
	return core.Dynamic(func(*core.Scope) core.Node {
		r := u.available.Get()
		if r.Tag == "" || w.focus.Get() {
			return nil
		}
		label := messages.For(w.cx).UpdateAvailable(locales.AppName(w.cx)) + " " + r.Tag
		return ui.Button{TestID: "update-available", Label: label, Variant: ui.ButtonGhost, Text: "↑ " + r.Tag, OnPress: func() {
			if !w.pending && w.front() == (foreground{origin: w.origin}) {
				u.show(r)
			}
		}}
	})
}
