package main

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func installerFixture(t *testing.T, lang string, width core.Points, actions *installerActions) *nsgotest.App {
	t.Helper()
	dir := t.TempDir()
	return nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return editorSession(cx, launchRequest{}, dir, nil, actions)
	}, nsgotest.Size(width, 600), nsgotest.Locale(lang))
}

func TestInstallerWindow(t *testing.T) {
	old := installerDisk{mount: "/Volumes/Jimo", pid: 1, version: "0.3.1"}
	current := installerDisk{mount: "/Volumes/Jimo 1", pid: 2, version: "0.3.2"}
	var calls atomic.Int32
	a := installerFixture(t, "zh-Hans", 1100, &installerActions{
		list: func(context.Context) []installerDisk { return []installerDisk{old, current}[calls.Load():] },
		eject: func(_ context.Context, d installerDisk) error {
			if d != []installerDisk{old, current}[calls.Add(1)-1] {
				t.Error("wrong disk")
			}
			return nil
		},
	})
	a.WaitFor("id:writing", time.Second)
	before := a.Find("id:writing").Bounds()
	a.Advance(1500 * time.Millisecond)
	a.WaitFor("id:installer-menu", 3*time.Second)
	if len(a.Alerts()) != 0 || before != a.Find("id:writing").Bounds() || calls.Load() != 0 {
		t.Fatal("background interference")
	}
	a.Press("id:focus")
	a.WaitForGone("id:installer-menu", time.Second)
	a.Press("id:exit-focus")
	a.Press("id:installer-menu")
	a.WaitFor("id:eject-Jimo", time.Second)
	captureFormat(t, a, "installer-zh")
	if calls.Load() != 0 {
		t.Fatal("ejected before selection")
	}
	a.Press("id:eject-Jimo")
	a.WaitForGone("id:eject-Jimo", time.Second)
	waitUpdate(t, a, func() bool { return calls.Load() == 1 })
	a.Advance(200 * time.Millisecond)
	a.ChooseMenu("Jimo", "推出安装盘 \u2066“Jimo 1” · 0.3.2\u2069")
	a.WaitForGone("id:installer-menu", 3*time.Second)
	if calls.Load() != 2 {
		t.Fatal("expected exactly two user actions")
	}
}

func TestInstallerBusyArabicWindow(t *testing.T) {
	one := installerDisk{mount: "/Volumes/Jimo", pid: 1, version: "0.3.2"}
	var calls atomic.Int32
	a := installerFixture(t, "ar", 800, &installerActions{
		list:  func(context.Context) []installerDisk { return []installerDisk{one} },
		eject: func(context.Context, installerDisk) error { calls.Add(1); return errors.New("busy") },
	})
	a.Advance(1500 * time.Millisecond)
	a.WaitFor("id:installer-menu", 3*time.Second)
	a.Press("id:installer-menu")
	a.WaitFor("id:eject-Jimo", time.Second)
	captureFormat(t, a, "installer-ar")
	a.Press("id:eject-Jimo")
	a.WaitFor("text:تعذر إخراج القرص. حاول مرة أخرى من فايندر.", 3*time.Second)
	if calls.Load() != 1 || !a.Exists("id:installer-menu") {
		t.Fatal("busy volume dropped or retried")
	}
}

func TestInstallerActivation(t *testing.T) {
	var mounted atomic.Bool
	var checks atomic.Int32
	a := installerFixture(t, "en", 800, &installerActions{
		list: func(context.Context) []installerDisk {
			checks.Add(1)
			if !mounted.Load() {
				return nil
			}
			return []installerDisk{{mount: "/Volumes/Jimo", version: "0.3.2", pid: 98}}
		},
		eject: func(context.Context, installerDisk) error { t.Error("ejected on activation"); return nil },
	})
	a.Advance(1500 * time.Millisecond)
	waitUpdate(t, a, func() bool { return checks.Load() > 0 })
	if a.Exists("id:installer-menu") {
		t.Fatal("visible without an installer")
	}
	a.Advance(10 * time.Minute)
	if checks.Load() != 1 {
		t.Fatal("polled while writing")
	}
	for _, present := range []bool{true, false} {
		a.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleInactive})
		mounted.Store(present)
		a.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive})
		a.Advance(1500 * time.Millisecond)
		if present {
			a.WaitFor("id:installer-menu", time.Second)
		} else {
			a.WaitForGone("id:installer-menu", time.Second)
		}
	}
}
