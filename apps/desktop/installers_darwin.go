//go:build !ios

package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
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

type diskEntity struct {
	Device string
	Mount  string
	Kind   string
}

type diskImage struct {
	Path      string
	Owner     *int
	PID       int
	Writable  *bool
	Removable bool
	Entities  []diskEntity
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
	images, err := parseDiskImages(info)
	if err != nil {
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
	if err := exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "--deep", "--strict", requirement, "--", app).Run(); err != nil {
		return err
	}
	info := filepath.Join(app, "Contents/Info.plist")
	if real, err := filepath.EvalSymlinks(info); err != nil || real != info {
		return changed
	}
	raw, err := exec.CommandContext(ctx, "/usr/bin/plutil", "-extract", "CFBundleShortVersionString", "raw", "--", info).Output()
	if err != nil || strings.TrimSpace(string(raw)) != disk.version || !slices.Contains(mountedInstallers(ctx), disk) {
		return changed
	}
	// Let the system veto busy volumes. Never force, escalate or retry.
	return exec.CommandContext(ctx, "/usr/bin/hdiutil", "detach", disk.mount).Run()
}

// Parse hdiutil's XML plist directly rather than via plutil's JSON conversion,
// which fails whenever any mounted image includes <data> (e.g. image-alias)
// or <date> fields.
func parseDiskImages(data []byte) ([]diskImage, error) {
	invalid := errors.New("invalid hdiutil plist")
	dec := xml.NewDecoder(bytes.NewReader(data))
	tok, ok, err := nextStart(dec)
	if err != nil {
		return nil, err
	}
	if !ok || tok.Name.Local != "plist" {
		return nil, invalid
	}
	tok, ok, err = nextStart(dec)
	if err != nil {
		return nil, err
	}
	if !ok || tok.Name.Local != "dict" {
		return nil, invalid
	}
	var images []diskImage
	err = readPlistDict(dec, func(key string, val xml.StartElement) error {
		if key != "images" || val.Name.Local != "array" {
			return dec.Skip()
		}
		for {
			item, ok, err := nextStart(dec)
			if err != nil || !ok {
				return err
			}
			if item.Name.Local != "dict" {
				if err := dec.Skip(); err != nil {
					return err
				}
				continue
			}
			img, err := readDiskImage(dec)
			if err != nil {
				return err
			}
			images = append(images, img)
		}
	})
	return images, err
}

func readDiskImage(dec *xml.Decoder) (diskImage, error) {
	var img diskImage
	err := readPlistDict(dec, func(key string, val xml.StartElement) error {
		switch key {
		case "image-path":
			if val.Name.Local == "string" {
				return dec.DecodeElement(&img.Path, &val)
			}
		case "owner-uid":
			if val.Name.Local == "integer" {
				var raw string
				if err := dec.DecodeElement(&raw, &val); err != nil {
					return err
				}
				if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil {
					img.Owner = &n
				}
				return nil
			}
		case "hdid-pid":
			if val.Name.Local == "integer" {
				var raw string
				if err := dec.DecodeElement(&raw, &val); err != nil {
					return err
				}
				if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil {
					img.PID = n
				}
				return nil
			}
		case "writeable":
			if b, ok := plistBool(val); ok {
				img.Writable = &b
				return dec.Skip()
			}
		case "removable":
			if b, ok := plistBool(val); ok {
				img.Removable = b
				return dec.Skip()
			}
		case "system-entities":
			if val.Name.Local == "array" {
				entities, err := readDiskEntities(dec)
				if err == nil {
					img.Entities = entities
				}
				return err
			}
		}
		return dec.Skip()
	})
	return img, err
}

func readDiskEntities(dec *xml.Decoder) ([]diskEntity, error) {
	var entities []diskEntity
	for {
		item, ok, err := nextStart(dec)
		if err != nil || !ok {
			return entities, err
		}
		if item.Name.Local != "dict" {
			if err := dec.Skip(); err != nil {
				return nil, err
			}
			continue
		}
		var e diskEntity
		err = readPlistDict(dec, func(key string, val xml.StartElement) error {
			if val.Name.Local == "string" {
				switch key {
				case "dev-entry":
					return dec.DecodeElement(&e.Device, &val)
				case "mount-point":
					return dec.DecodeElement(&e.Mount, &val)
				case "content-hint":
					return dec.DecodeElement(&e.Kind, &val)
				}
			}
			return dec.Skip()
		})
		if err != nil {
			return nil, err
		}
		entities = append(entities, e)
	}
}

func nextStart(dec *xml.Decoder) (xml.StartElement, bool, error) {
	for {
		tok, err := dec.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return xml.StartElement{}, false, nil
			}
			return xml.StartElement{}, false, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			return t, true, nil
		case xml.EndElement:
			return xml.StartElement{}, false, nil
		}
	}
}

func readPlistDict(dec *xml.Decoder, onField func(string, xml.StartElement) error) error {
	for {
		tok, ok, err := nextStart(dec)
		if err != nil || !ok {
			return err
		}
		if tok.Name.Local != "key" {
			if err := dec.Skip(); err != nil {
				return err
			}
			continue
		}
		var key string
		if err := dec.DecodeElement(&key, &tok); err != nil {
			return err
		}
		val, ok, err := nextStart(dec)
		if err != nil {
			return err
		}
		if !ok {
			return io.ErrUnexpectedEOF
		}
		if err := onField(key, val); err != nil {
			return err
		}
	}
}

func plistBool(tok xml.StartElement) (bool, bool) {
	switch tok.Name.Local {
	case "true":
		return true, true
	case "false":
		return false, true
	default:
		return false, false
	}
}
