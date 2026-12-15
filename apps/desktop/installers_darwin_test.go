//go:build !ios

package main

import (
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

const sampleInstallerPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>framework</key>
	<string>DiskImages2</string>
	<key>images</key>
	<array>
		<dict>
			<key>image-alias</key>
			<data>AAAAAQ==</data>
			<key>mounted-at</key>
			<date>2026-12-15T00:00:00Z</date>
			<key>image-path</key>
			<string>/tmp/legacy-backup.sparsebundle</string>
			<key>owner-uid</key>
			<integer>501</integer>
			<key>writeable</key>
			<true/>
			<key>removable</key>
			<true/>
			<key>hdid-pid</key>
			<integer>800</integer>
			<key>system-entities</key>
			<array>
				<dict>
					<key>dev-entry</key>
					<string>/dev/disk10</string>
					<key>content-hint</key>
					<string>GUID_partition_scheme</string>
				</dict>
			</array>
		</dict>
		<dict>
			<key>image-path</key>
			<string>/tmp/jimo-0.3.1-macos-universal.dmg</string>
			<key>owner-uid</key>
			<integer>501</integer>
			<key>writeable</key>
			<false/>
			<key>removable</key>
			<true/>
			<key>hdid-pid</key>
			<integer>901</integer>
			<key>system-entities</key>
			<array>
				<dict>
					<key>dev-entry</key>
					<string>/dev/disk14</string>
					<key>content-hint</key>
					<string>GUID_partition_scheme</string>
				</dict>
				<dict>
					<key>dev-entry</key>
					<string>/dev/disk14s1</string>
					<key>mount-point</key>
					<string>/Volumes/Jimo 1</string>
					<key>content-hint</key>
					<string>48465300-0000-11AA-AA11-00306543ECAC</string>
				</dict>
			</array>
		</dict>
	</array>
</dict>
</plist>`

func TestParseDiskImagesPlist(t *testing.T) {
	images, err := parseDiskImages([]byte(sampleInstallerPlist))
	if err != nil {
		t.Fatal(err)
	}
	if len(images) != 2 {
		t.Fatalf("expected 2 images, got %d", len(images))
	}
	if _, ok := images[0].installer(501, "0.3.2"); ok {
		t.Fatal("unrelated legacy image matched")
	}
	disk, ok := images[1].installer(501, "0.3.2")
	if !ok || disk.version != "0.3.1" || disk.mount != "/Volumes/Jimo 1" || disk.device != "/dev/disk14s1" || disk.pid != 901 {
		t.Fatalf("unexpected disk: %+v ok=%v", disk, ok)
	}
	empty, err := parseDiskImages([]byte(`<plist version="1.0"><dict><key>images</key><array/></dict></plist>`))
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty array: images=%v err=%v", empty, err)
	}
	if _, err := parseDiskImages([]byte(`not xml`)); err == nil {
		t.Fatal("expected error for invalid plist")
	}
}

func TestMacInstallerEligibility(t *testing.T) {
	parseSample := func(t *testing.T) diskImage {
		t.Helper()
		images, err := parseDiskImages([]byte(sampleInstallerPlist))
		if err != nil || len(images) < 2 {
			t.Fatalf("parse sample: len=%d err=%v", len(images), err)
		}
		return images[1]
	}
	image := parseSample(t)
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
			candidate := parseSample(t)
			change(&candidate)
			if _, ok := candidate.installer(501, "0.3.2"); ok {
				t.Fatal("unexpected eject offer")
			}
		})
	}
}
