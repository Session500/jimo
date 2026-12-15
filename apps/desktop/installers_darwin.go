//go:build !ios

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/mod/semver"
)

func installedMacActions(exe string) *installerActions {
	home, err := os.UserHomeDir()
	const path = "Applications/Jimo.app/Contents/MacOS/Jimo"
	if exe != "/"+path && (err != nil || exe != filepath.Join(home, path)) {
		return nil
	}
	return &installerActions{list: mountedInstallers, eject: ejectInstaller}
}

var (
	installerVolume = regexp.MustCompile(`^Jimo( [1-9][0-9]*)?$`)
	installerName   = regexp.MustCompile(`^jimo-([0-9.]+)-macos-universal( \([0-9]+\)| [0-9]+)?\.dmg$`)
	diskDevice      = regexp.MustCompile(`^/dev/disk[0-9]+$`)
)

type diskImage struct {
	Path      string `json:"image-path"`
	Owner     *int   `json:"owner-uid"`
	PID       int    `json:"hdid-pid"`
	Writable  *bool  `json:"writeable"`
	Removable bool   `json:"removable"`
	Entities  []struct {
		Device string `json:"dev-entry"`
		Mount  string `json:"mount-point"`
		Kind   string `json:"content-hint"`
	} `json:"system-entities"`
}

// Only offer a single-volume, read-only image in the release layout.
// Discovery reads mount metadata, never the contents of Downloads.
func (image diskImage) installer(uid int, current string) (installerDisk, bool) {
	if image.Owner == nil || *image.Owner != uid || image.PID <= 0 || image.Writable == nil || *image.Writable || !image.Removable || len(image.Entities) != 2 {
		return installerDisk{}, false
	}
	parent, part := image.Entities[0], image.Entities[1]
	if part.Kind == "GUID_partition_scheme" {
		parent, part = part, parent
	}
	if parent.Kind != "GUID_partition_scheme" || parent.Mount != "" || !diskDevice.MatchString(parent.Device) || part.Device != parent.Device+"s1" ||
		part.Kind != "48465300-0000-11AA-AA11-00306543ECAC" || part.Mount != "/Volumes/"+filepath.Base(part.Mount) || !installerVolume.MatchString(filepath.Base(part.Mount)) {
		return installerDisk{}, false
	}
	match := installerName.FindStringSubmatch(filepath.Base(image.Path))
	if !filepath.IsAbs(image.Path) || match == nil || !stableTag("v"+match[1]) || semver.Compare("v"+match[1], "v"+current) > 0 {
		return installerDisk{}, false
	}
	return installerDisk{mount: part.Mount, device: part.Device, image: image.Path, pid: image.PID, version: match[1]}, true
}

func mountedInstallers(ctx context.Context) []installerDisk {
	volumes, err := os.ReadDir("/Volumes")
	if err != nil || !slices.ContainsFunc(volumes, func(e os.DirEntry) bool { return installerVolume.MatchString(e.Name()) }) {
		return nil
	}
	info, err := exec.CommandContext(ctx, "/usr/bin/hdiutil", "info", "-plist").Output()
	if err != nil {
		return nil
	}
	convert := exec.CommandContext(ctx, "/usr/bin/plutil", "-extract", "images", "json", "-o", "-", "--", "-")
	convert.Stdin = bytes.NewReader(info)
	data, err := convert.Output()
	var images []diskImage
	if err != nil || json.Unmarshal(data, &images) != nil {
		return nil
	}
	var disks []installerDisk
	for _, image := range images {
		if disk, ok := image.installer(os.Getuid(), version); ok {
			disks = append(disks, disk)
		}
	}
	slices.SortFunc(disks, func(a, b installerDisk) int {
		if cmp := semver.Compare("v"+a.version, "v"+b.version); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.mount, b.mount)
	})
	return disks
}

func ejectInstaller(ctx context.Context, disk installerDisk) error {
	changed := errors.New("installer unavailable")
	if !slices.Contains(mountedInstallers(ctx), disk) {
		return changed
	}
	app := filepath.Join(disk.mount, "Jimo.app")
	if real, err := filepath.EvalSymlinks(app); err != nil || real != app {
		return changed
	}
	if link, err := os.Readlink(filepath.Join(disk.mount, "Applications")); err != nil || link != "/Applications" {
		return changed
	}
	const requirement = `-R=identifier "dev.nsgo.jimo" and anchor apple generic and certificate leaf[subject.OU] = "LXCL4Z68GU"`
	if err := exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "--deep", "--strict", requirement, app).Run(); err != nil {
		return err
	}
	raw, err := exec.CommandContext(ctx, "/usr/bin/plutil", "-extract", "CFBundleShortVersionString", "raw", filepath.Join(app, "Contents/Info.plist")).Output()
	if err != nil || strings.TrimSpace(string(raw)) != disk.version || !slices.Contains(mountedInstallers(ctx), disk) {
		return changed
	}
	// Let the system veto busy volumes. Never force, escalate or retry.
	return exec.CommandContext(ctx, "/usr/bin/hdiutil", "detach", disk.mount).Run()
}
