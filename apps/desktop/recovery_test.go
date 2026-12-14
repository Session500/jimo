package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestDraftRecovery(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses mock alerts")
	}
	dir := t.TempDir()
	draftDir := filepath.Join(dir, "Drafts")
	path := filepath.Join(draftDir, "kept-test.json")
	d := draft{Schema: 1, Name: "draft.md", Source: "# Recovered\n\nalpha", Clips: []savedClip{{Name: "draft.md", Body: "alpha", Note: "check", Current: true, Version: textHash("# Recovered\n\nalpha")}}}
	if err := writeDraft(path, d); err != nil {
		t.Fatal(err)
	}
	if availableDraft(fmt.Sprintf("draft-%d-live.json", os.Getpid())) || !availableDraft("kept-test.json") {
		t.Fatal("draft ownership")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		t.Fatal(info, err)
	}
	// Windows exposes the read-only attribute through FileMode. Access rights come from the parent directory's ACL.
	if runtime.GOOS == "windows" {
		if info.Mode().Perm()&0200 == 0 {
			t.Fatal("draft is read-only")
		}
	} else if info.Mode().Perm()&0077 != 0 {
		t.Fatal("draft is accessible to other users", info.Mode())
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return editorWithData(cx, launchRequest{}, dir) }, nsgotest.Size(1100, 780), nsgotest.Locale("en"))
	app.Press("id:file-menu")
	app.Hover("id:recent-menu")
	app.Advance(550 * time.Millisecond)
	app.WaitFor("id:recover-draft", time.Second)
	app.Press("id:recover-draft")
	app.Answer(0)
	app.Find("id:clip-0-note")
	app.WaitFor("text:Untitled.md  ·  Unsaved", time.Second)
	app.Type("id:clip-0-note", "!")
	app.Advance(time.Second)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("restored draft not consumed", err)
	}
	matches, _ := filepath.Glob(filepath.Join(draftDir, "draft-*.json"))
	if len(matches) != 1 {
		t.Fatal("expected one checkpoint", matches)
	}
	b, err := os.ReadFile(matches[0])
	var got draft
	if err != nil || json.Unmarshal(b, &got) != nil || got.Source != d.Source || len(got.Clips) != 1 || !strings.Contains(got.Clips[0].Note, "!") {
		t.Fatal(got, err)
	}
	app.Press("id:clip-0-resolved")
	app.Advance(time.Second)
	b, err = os.ReadFile(matches[0])
	if err != nil || json.Unmarshal(b, &got) != nil || !got.Clips[0].Resolved || strings.Contains(combine([]excerpt{{note: "omit", body: "ok", resolved: true}}, false), "omit") {
		t.Fatal("resolved note")
	}
	app.Press("id:new")
	app.Answer(2)
	app.Find("id:clip-0-note")
	if _, err = os.Stat(matches[0]); err != nil {
		t.Fatal("cancellation erased checkpoint", err)
	}
	app.Press("id:clip-0-remove")
	app.Press("id:new")
	app.Answer(1)
	app.Advance(time.Second)
	if _, err = os.Stat(matches[0]); !os.IsNotExist(err) {
		t.Fatal("discard should clear checkpoint", err)
	}
}

func TestDropAndAttach(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses mock file drop")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "demo #文稿.md")
	if err := os.WriteFile(path, []byte("# Drop\n\nLine"), 0600); err != nil {
		t.Fatal(err)
	}
	asset, err := filepath.Abs("assets/Icon.png")
	if err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(dir, "Icon.png")
	if err := os.WriteFile(old, []byte("untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	uri := func(p string) string {
		return (&url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(p), "/")}).String()
	}
	if got := imageURI(path, "Icon.png"); got != uri(old) {
		t.Errorf("image URL = %q, want %q", got, uri(old))
	}
	app := nsgotest.Start(t, root, nsgotest.Size(1100, 780), nsgotest.Locale("en"))
	app.DropFiles("id:workspace", uri(path))
	app.Find("id:section-0 >> text:Drop")
	app.Key("mod+/")
	app.DropFiles("id:workspace", uri(asset))
	app.Answer(1)
	if _, err = os.Stat(filepath.Join(dir, "Icon-2.png")); !os.IsNotExist(err) {
		t.Fatal("copied before confirmation")
	}
	app.DropFiles("id:workspace", uri(asset))
	app.Answer(0)
	app.Key("mod+shift+c")
	if !strings.Contains(app.Clipboard, "(Icon-2.png)") || strings.Contains(app.Clipboard, dir) {
		t.Fatal(app.Clipboard, app.Alerts())
	}
	if _, err := printImage(path, "Icon-2.png"); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(old); err != nil || string(b) != "untouched" {
		t.Fatal("overwrote destination", err)
	}
}

func TestTypewriter(t *testing.T) {
	var src strings.Builder
	for i := range 30 {
		fmt.Fprintf(&src, "## Part %d\n\nLine %d\n\n", i, i)
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return editorRoot(cx, launchRequest{doc: &document{original: src.String()}})
	}, nsgotest.Size(1100, 780), nsgotest.Locale("en"))
	app.Key("mod+alt+t")
	app.Advance(200 * time.Millisecond)
	app.Press("id:section-5")
	app.Advance(350 * time.Millisecond)
	box := app.Find("id:rich-editor-content >> text:Part 5").Bounds()
	if mid := box.Origin.Y + box.Size.Height/2; mid < 325 || mid > 455 {
		t.Fatalf("cursor line not centered: %v", box)
	}
	captureTest(t, app, "typewriter")
}
