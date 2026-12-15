package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const checkLabel = "Check for Updates…"
const autoLabel = "Automatically Check for Updates"

var newer = release{Tag: "v99.10.1", Notes: "Better PDF reading"}

func updateFixture(t *testing.T, lang string, req launchRequest, lookup releaseLookup, opts ...nsgotest.Option) *nsgotest.App {
	t.Helper()
	dir := t.TempDir()
	return nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return editorSession(cx, req, dir, lookup, nil)
	}, append([]nsgotest.Option{nsgotest.Size(1100, 780), nsgotest.Locale(lang), nsgotest.UpdaterState(core.UpdaterState{Managed: core.UpdaterChannel})}, opts...)...)
}

func waitUpdate(t *testing.T, a *nsgotest.App, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); !done(); {
		if time.Now().After(deadline) {
			t.Fatal("update did not settle")
		}
		a.Advance(20 * time.Millisecond)
		time.Sleep(5 * time.Millisecond)
	}
}

func TestReleaseMetadata(t *testing.T) {
	for _, tag := range []string{"v1.2", "v0.3.1-beta", "v01.2.3", "v0.3.1+local", "1.2.3", "v0.3.1/other", ""} {
		if stableTag(tag) {
			t.Fatal(tag)
		}
	}
	data := `{"tag_name":"v2.10.1","body":"Old intro\n## What's Changed\nOne new thing\n**Full Changelog**: ...","assets":[{"name":"jimo-2.10.1-macos-universal.dmg"}]}`
	r, err := readRelease(200, strings.NewReader(data))
	if err != nil || r.Tag != "v2.10.1" || r.Notes != "One new thing" {
		t.Fatal(r, err)
	}
	for _, txt := range []string{"{}", data + "!", strings.Replace(data, "macos-universal", "linux-x64", 1), strings.Replace(data, "{", `{"draft":true,`, 1), strings.Replace(data, "{", `{"prerelease":true,`, 1), data + strings.Repeat(" ", 1<<20)} {
		if _, err := readRelease(200, strings.NewReader(txt)); err == nil {
			t.Fatal("accepted an incomplete release")
		}
	}
	if _, err := readRelease(http.StatusForbidden, strings.NewReader(data)); err == nil {
		t.Fatal("ignored HTTP status")
	}
}

func TestUpdateMenuWindow(t *testing.T) {
	a := updateFixture(t, "zh-Hans", launchRequest{}, func(context.Context) (release, error) { return newer, nil })
	a.WaitFor("id:writing", time.Second)
	before := a.Find("id:writing").Bounds()
	a.Advance(3500 * time.Millisecond)
	a.WaitFor("id:update-available", 3*time.Second)
	if len(a.Alerts()) != 0 || before != a.Find("id:writing").Bounds() {
		t.Fatal("background interruption")
	}
	captureFormat(t, a, "new-version")
	a.ChooseMenu("Jimo", "自动检查更新")
	a.WaitForGone("id:update-available", time.Second)
	if nsgotest.Target() == "" {
		a.ChooseMenu("Jimo", "检查更新…")
		waitUpdate(t, a, func() bool { return len(a.Alerts()) > 0 })
		m := a.Alerts()[0].Message
		if !strings.Contains(m, newer.Notes) || !strings.Contains(m, version) || !strings.Contains(m, "99.10.1") {
			t.Fatal(m)
		}
		a.Answer(1)
		if len(a.OpenedURLs) > 0 {
			t.Fatal("opened before consent")
		}
		a.ChooseMenu("Jimo", "检查更新…")
		waitUpdate(t, a, func() bool { return len(a.Alerts()) > 0 })
		a.Answer(0)
		if len(a.OpenedURLs) != 1 || a.OpenedURLs[0] != releaseURL+newer.Tag {
			t.Fatal(a.OpenedURLs)
		}
	}
}

func TestUpdateArabicWindow(t *testing.T) {
	a := updateFixture(t, "ar", launchRequest{}, func(context.Context) (release, error) { return newer, nil })
	a.Advance(3500 * time.Millisecond)
	a.WaitFor("id:update-available", 3*time.Second)
	captureFormat(t, a, "update-ar")
	a.ChooseMenu("Jimo", "البحث عن التحديثات تلقائيًا")
	a.WaitForGone("id:update-available", time.Second)
}

func TestUpdateSchedule(t *testing.T) {
	var n atomic.Int32
	lookup := func(context.Context) (release, error) { n.Add(1); return newer, nil }
	now := time.Unix(1800000000, 0)
	start := func(last int64) *nsgotest.App {
		return updateFixture(t, "en", launchRequest{}, lookup, nsgotest.WallTime(now), nsgotest.Storage(map[string]string{checkedKey: fmt.Sprint(last)}))
	}
	a := start(now.Unix() - 86395)
	a.Advance(4 * time.Second)
	if n.Load() != 0 {
		t.Fatal("checked too early")
	}
	a.Advance(2 * time.Second)
	a.WaitFor("id:update-available", 2*time.Second)
	if n.Load() != 1 {
		t.Fatal(n.Load())
	}
	a.ChooseMenu("Jimo", autoLabel)
	if val, _ := a.Storage().GetItem(automaticKey); val != "false" {
		t.Fatal(val)
	}
	b := start(now.Unix() + 3600)
	b.Advance(4 * time.Second)
	b.WaitFor("id:update-available", 2*time.Second)
	if n.Load() != 2 {
		t.Fatal("clock reset")
	}
}

func TestUpdateCoalescing(t *testing.T) {
	var n atomic.Int32
	ch := make(chan struct{})
	a := updateFixture(t, "en", launchRequest{}, func(ctx context.Context) (release, error) {
		n.Add(1)
		select {
		case <-ch:
		case <-ctx.Done():
		}
		return release{Tag: "v" + version}, nil
	})
	a.Advance(4 * time.Second)
	waitUpdate(t, a, func() bool { return n.Load() > 0 })
	a.ChooseMenu("Jimo", checkLabel)
	a.ChooseMenu("Jimo", checkLabel)
	close(ch)
	waitUpdate(t, a, func() bool { return len(a.Alerts()) > 0 })
	if n.Load() != 1 || !strings.Contains(a.Alerts()[0].Message, version) || a.Exists("id:update-available") {
		t.Fatalf("%d %v", n.Load(), a.Alerts())
	}
}

func TestUpdateOffline(t *testing.T) {
	a := updateFixture(t, "en", launchRequest{}, func(context.Context) (release, error) { return release{}, errors.New("offline") })
	a.Advance(4 * time.Second)
	waitUpdate(t, a, func() bool { _, ok := a.Storage().GetItem(checkedKey); return ok })
	if len(a.Alerts()) != 0 {
		t.Fatal("background alert")
	}
	a.ChooseMenu("Jimo", checkLabel)
	waitUpdate(t, a, func() bool { return len(a.Alerts()) > 0 })
	if !strings.Contains(a.Alerts()[0].Message, "Try again later") {
		t.Fatal(a.Alerts())
	}
}

func TestUpdateNativeOwner(t *testing.T) {
	var n atomic.Int32
	a := updateFixture(t, "en", launchRequest{}, func(context.Context) (release, error) { n.Add(1); return newer, nil },
		nsgotest.UpdaterState(core.UpdaterState{Managed: core.UpdaterSelf, NativePreferences: true, AutomaticChecks: true}))
	a.Update = func(background bool) core.UpdateCheck { return core.UpdateCheck{Shown: true} }
	a.Advance(5 * time.Second)
	a.ChooseMenu("Jimo", checkLabel)
	if n.Load() != 0 || len(a.UpdateChecks) != 1 || a.UpdateChecks[0] || len(a.Alerts()) != 0 {
		t.Fatal(n.Load(), a.UpdateChecks, a.Alerts())
	}
}

func resumeFixture(d document, line int, from string) nsgotest.Option {
	pos, _ := json.Marshal(upgradePosition{Version: from, Identity: documentIdentity(d), Line: line, Source: d.format != mdFormat, Focus: true})
	recents, _ := json.Marshal([]string{d.path})
	return nsgotest.Storage(map[string]string{upgradePositionKey: string(pos), recentKey: string(recents), automaticKey: "false"})
}

func offlineLookup(context.Context) (release, error) {
	return release{}, errors.New("unexpected request")
}

func TestUpdateResume(t *testing.T) {
	d := fixture(t, "old.txt", []byte(strings.Repeat("one line\n", 140)))
	a := updateFixture(t, "en", launchRequest{}, offlineLookup, resumeFixture(d, 80, "0.0.1"))
	a.Advance(550 * time.Millisecond)
	a.WaitFor("id:source", 2*time.Second)
	a.WaitFor("id:exit-focus", time.Second)
	a.Advance(300 * time.Millisecond)
	if a.Find("id:editor-text").Bounds().Origin.Y >= 0 {
		t.Fatal("lost reading position")
	}
	if _, ok := a.Storage().GetItem(upgradePositionKey); ok {
		t.Fatal("replayed bookmark")
	}
	for _, scenario := range []string{"normal", "explicit", "editing", "changed"} {
		t.Run(scenario, func(t *testing.T) {
			var req launchRequest
			from := "0.0.1"
			switch scenario {
			case "normal":
				from = version
			case "explicit":
				other := fixture(t, "other.md", []byte("# Other"))
				req.doc = &other
			case "changed":
				if err := os.WriteFile(d.path, []byte("different"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			b := updateFixture(t, "en", req, offlineLookup, resumeFixture(d, 80, from))
			if scenario == "editing" {
				b.Type("id:writing", "My draft")
			}
			b.Advance(time.Second)
			time.Sleep(50 * time.Millisecond)
			b.Advance(time.Second)
			if !b.Exists("id:writing") || b.Exists("id:exit-focus") {
				t.Fatal("replaced current work")
			}
		})
	}
}

func TestUpdateQuit(t *testing.T) {
	d := fixture(t, "writing.txt", []byte("hello"))
	a := updateFixture(t, "en", launchRequest{doc: &d}, offlineLookup, nsgotest.Storage(map[string]string{automaticKey: "false"}), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	a.Type("id:source", "new")
	a.ChooseMenu("Jimo", "Quit")
	if len(a.Alerts()) != 1 {
		t.Fatal("did not ask to save", a.Quits)
	}
	a.Answer(2)
	if _, ok := a.Storage().GetItem(upgradePositionKey); ok || a.Quits != 0 {
		t.Fatal("cancelled quit left an upgrade bookmark")
	}
	verifyFile(t, d.path, []byte("hello"))
	a.ChooseMenu("Jimo", "Quit")
	a.Answer(0)
	if a.Quits != 1 {
		t.Fatal("did not complete approved quit")
	}
	saved, err := readDocument(d.path)
	if err != nil || !strings.Contains(saved.original, "new") {
		t.Fatal(saved.original, err)
	}
	raw, _ := a.Storage().GetItem(upgradePositionKey)
	var pos upgradePosition
	if json.Unmarshal([]byte(raw), &pos) != nil || pos.Identity != documentIdentity(saved) || pos.Version != version || strings.Contains(raw, d.path) {
		t.Fatal("wrong saved version", raw)
	}
}

func TestUpdateResumePDF(t *testing.T) {
	d := fixture(t, "old.pdf", readerPDF(4))
	a := updateFixture(t, "en", launchRequest{}, offlineLookup, resumeFixture(d, 2, "0.0.1"))
	a.Advance(500 * time.Millisecond)
	a.WaitFor("id:exit-focus", 2*time.Second)
	page := a.WaitFor("id:page-image >> label:PDF page 3", 3*time.Second)
	a.Advance(250 * time.Millisecond)
	if y := page.Bounds().Origin.Y; y < -50 || y > 100 || a.Exists("id:page-source") {
		t.Fatalf("expected PDF page 3 at the top in focus mode, y=%v", y)
	}
}

func TestUpdateDisabled(t *testing.T) {
	var calls atomic.Int32
	a := updateFixture(t, "en", launchRequest{}, func(context.Context) (release, error) { calls.Add(1); return newer, nil }, nsgotest.Storage(map[string]string{automaticKey: "false"}))
	a.Advance(5 * time.Second)
	if calls.Load() != 0 {
		t.Fatal("disabled check ran")
	}
	a.ChooseMenu("Jimo", autoLabel)
	a.Advance(5 * time.Second)
	a.WaitFor("id:update-available", 2*time.Second)
	if calls.Load() != 1 {
		t.Fatal("automatic checks not reenabled")
	}
}

func TestUpdateResumeWriting(t *testing.T) {
	d := fixture(t, "old.md", []byte(strings.Repeat("A paragraph\n\n", 110)))
	a := updateFixture(t, "en", launchRequest{}, offlineLookup, resumeFixture(d, 120, "0.0.1"))
	a.Advance(550 * time.Millisecond)
	a.WaitFor("id:exit-focus", 2*time.Second)
	a.Advance(350 * time.Millisecond)
	if a.Find("id:rich-editor-content").Bounds().Origin.Y >= 0 {
		t.Fatal("lost rich reading position")
	}
}

func TestUpdateCancelCheck(t *testing.T) {
	var n atomic.Int32
	cancelled := make(chan struct{})
	a := updateFixture(t, "en", launchRequest{}, func(ctx context.Context) (release, error) {
		if n.Add(1) == 1 {
			<-ctx.Done()
			close(cancelled)
			return newer, nil
		}
		return release{Tag: "v" + version}, nil
	})
	a.Advance(4 * time.Second)
	waitUpdate(t, a, func() bool { return n.Load() == 1 })
	a.ChooseMenu("Jimo", autoLabel)
	a.ChooseMenu("Jimo", checkLabel)
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("request not canceled")
	}
	waitUpdate(t, a, func() bool { return len(a.Alerts()) > 0 })
	if n.Load() != 2 || len(a.Alerts()) != 1 || a.Exists("id:update-available") || !strings.Contains(a.Alerts()[0].Message, version) {
		t.Fatal(n.Load(), a.Alerts())
	}
}
