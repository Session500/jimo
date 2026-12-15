//go:build !ios

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestMacInstalledAppOnly(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	const app = "Jimo.app/Contents/MacOS/Jimo"
	for _, path := range []string{"/Applications/" + app, filepath.Join(home, "Applications", app)} {
		if installedMacActions(path) == nil {
			t.Fatal(path)
		}
	}
	for _, path := range []string{"/Volumes/Jimo/" + app, "/private/var/AppTranslocation/123/d/" + app, "/tmp/" + app, "/usr/local/bin/jimo", "/Applications/JimoProbe.app/Contents/MacOS/JimoProbe"} {
		if installedMacActions(path) != nil {
			t.Fatal(path)
		}
	}
}
func TestMacInstallerEligibility(t *testing.T) {
	const fixture = `{"image-path":"/tmp/jimo-0.3.1-macos-universal.dmg","owner-uid":501,"writeable":false,"removable":true,"hdid-pid":901,
 "system-entities":[{"dev-entry":"/dev/disk14","content-hint":"GUID_partition_scheme"},
 {"dev-entry":"/dev/disk14s1","mount-point":"/Volumes/Jimo 1","content-hint":"48465300-0000-11AA-AA11-00306543ECAC"}]}`
	var image diskImage
	if err := json.Unmarshal([]byte(fixture), &image); err != nil {
		t.Fatal(err)
	}
	disk, ok := image.installer(501, "0.3.2")
	if !ok || disk.version != "0.3.1" || disk.mount != "/Volumes/Jimo 1" || disk.device != "/dev/disk14s1" || disk.pid != 901 {
		t.Fatal(disk)
	}
	image.Entities[0], image.Entities[1] = image.Entities[1], image.Entities[0]
	image.Path = "/tmp/jimo-0.3.2-macos-universal (1).dmg"
	if _, ok := image.installer(501, "0.3.2"); !ok {
		t.Fatal("same release mounted twice")
	}
	for name, change := range map[string]func(*diskImage){
		"newer":               func(i *diskImage) { i.Path = "/tmp/jimo-0.3.10-macos-universal.dmg" },
		"different image":     func(i *diskImage) { i.Path = "/tmp/personal.dmg" },
		"invalid release":     func(i *diskImage) { i.Path = "/tmp/jimo-0.3-macos-universal.dmg" },
		"owner absent":        func(i *diskImage) { i.Owner = nil },
		"other user":          func(i *diskImage) { *i.Owner = 502 },
		"writeable":           func(i *diskImage) { *i.Writable = true },
		"permissions unknown": func(i *diskImage) { i.Writable = nil },
		"system disk":         func(i *diskImage) { i.Removable = false },
		"no pid":              func(i *diskImage) { i.PID = 0 },
		"wrong path":          func(i *diskImage) { i.Entities[1].Mount = "/Users/test/Jimo" },
		"other volume":        func(i *diskImage) { i.Entities[1].Mount = "/Volumes/Jimo Backup" },
		"multiple partitions": func(i *diskImage) { i.Entities = append(i.Entities, i.Entities[1]) },
		"other disk":          func(i *diskImage) { i.Entities[1].Device = "/dev/disk4s1" },
	} {
		t.Run(name, func(t *testing.T) {
			var candidate diskImage
			if err := json.Unmarshal([]byte(fixture), &candidate); err != nil {
				t.Fatal(err)
			}
			change(&candidate)
			if _, ok := candidate.installer(501, "0.3.2"); ok {
				t.Fatal("unexpected eject offer")
			}
		})
	}
}
