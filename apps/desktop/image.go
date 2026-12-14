package main

import (
	"bytes"
	"fmt"
	"jimo/apps/desktop/locales"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	rich "github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
)

func (w *workspace) pickImage() {
	if w.pending {
		return
	}
	w.pending = true
	w.cx.PickFiles(core.PickFilesOptions{Types: []string{"image/*"}}, func(files []core.File, err error) {
		w.pending = false
		if err != nil {
			w.report(err)
			return
		}
		if len(files) > 0 {
			w.addImages([]string{files[0].Path})
		}
	})
}

func imageLink(path string) string {
	src := (&url.URL{Path: filepath.ToSlash(path)}).String()
	return strings.NewReplacer("(", "%28", ")", "%29").Replace(src)
}

func (w *workspace) dropFiles(uris []string) {
	if w.pending {
		return
	}
	var paths, docs []string
	for _, uri := range uris {
		u, err := url.Parse(uri)
		if err != nil || u.Scheme != "file" || (u.Host != "" && u.Host != "localhost") {
			w.message(w.msg().InvalidLink())
			return
		}
		// Only allow local drive URLs before FileFromURL performs a filesystem lookup. Windows also supports UNC hosts.
		if runtime.GOOS == "windows" && (len(u.Path) < 4 || u.Path[0] != '/' || u.Path[2:4] != ":/" || !filepath.IsAbs(u.Path[1:])) {
			w.message(w.msg().InvalidLink())
			return
		}
		file, err := core.FileFromURL(uri)
		if err != nil || !filepath.IsAbs(file.Path) {
			w.message(w.msg().InvalidLink())
			return
		}
		if formatFor(file.Path) != nil {
			docs = append(docs, file.Path)
			continue
		}
		switch strings.ToLower(filepath.Ext(file.Path)) {
		case ".png", ".jpg", ".jpeg", ".gif":
			if w.file.format != mdFormat {
				w.message(w.msg().UnsupportedFile())
				return
			}
			paths = append(paths, file.Path)
		default:
			w.message(w.msg().UnsupportedFile())
			return
		}
	}
	if len(docs) > 0 {
		if len(paths) > 0 {
			w.message(w.msg().DropOne())
			return
		}
		w.receiveFiles(docs)
		return
	}
	w.addImages(paths)
}

// Exclusive creation prevents a dropped filename overwriting an existing
// attachment, original manuscript, or symlink. Reuse an identical image.
func copyImage(file, name string, data []byte) (string, error) {
	dir := filepath.Dir(file)
	name = filepath.Base(name)
	ext := filepath.Ext(name)
	for i := 1; i <= 1000; i++ {
		candidate := name
		if i > 1 {
			candidate = fmt.Sprintf("%s-%d%s", strings.TrimSuffix(name, ext), i, ext)
		}
		dst := filepath.Join(dir, candidate)
		f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if os.IsExist(err) {
			if old, err := readImage(file, imageLink(candidate)); err == nil && bytes.Equal(old, data) {
				return candidate, nil
			}
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(data)
		closeErr := f.Close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			os.Remove(dst)
			return "", err
		}
		return candidate, nil
	}
	return "", os.ErrExist
}

func (w *workspace) addImages(paths []string) {
	if w.file.format != mdFormat || w.pending || len(paths) == 0 {
		return
	}
	if w.file.path == "" {
		w.write(true, func() { w.addImages(paths) })
		return
	}
	path, err := filepath.EvalSymlinks(paths[0])
	if err != nil {
		w.report(err)
		return
	}
	name := filepath.Base(path)
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif":
	default:
		w.report(issue(locales.Messages.LocalImage))
		return
	}
	data, err := readImage(path, imageLink(name))
	if err != nil {
		w.report(err)
		return
	}
	insert := func(rel string) {
		src := imageLink(rel)
		if w.source.GetUntracked() {
			w.code.Insert("![" + w.msg().Image() + "](" + src + ")")
		} else {
			w.rich.RunNamed("setImage", rich.Attrs{"src": src, "alt": w.msg().Image()})
		}
		w.focusEditor()
		if len(paths) > 1 {
			w.cx.Post(func() { w.addImages(paths[1:]) })
		}
	}
	if rel, err := filepath.Rel(filepath.Dir(w.file.path), path); err == nil && filepath.IsLocal(rel) {
		insert(rel)
		return
	}
	w.pending = true
	m := w.msg()
	w.cx.ShowAlert(core.AlertConfig{Title: m.CopyImage(), Message: name, Actions: []core.AlertAction{{Label: m.Copy()}, {Label: m.Cancel(), Role: core.AlertCancel}}}, func(choice int) {
		w.pending = false
		if choice != 0 {
			return
		}
		rel, err := copyImage(w.file.path, name, data)
		if err != nil {
			w.report(err)
			return
		}
		insert(rel)
	})
}

func imageURI(file, src string) string {
	u, err := url.Parse(src)
	if err != nil {
		return ""
	}
	switch u.Scheme {
	case "http", "https", "data", "file":
		return u.String()
	case "":
		path := filepath.FromSlash(u.Path)
		if !filepath.IsAbs(path) {
			if file == "" {
				return ""
			}
			path = filepath.Join(filepath.Dir(file), path)
		}
		return localFileURL(path)
	}
	return ""
}

func (w *workspace) image(cx *core.Scope, p rich.NodeProps) core.Node {
	size := core.NewSignal(cx, core.Size{})
	return core.View{StyleFunc: func() core.Style {
		s := core.Style{AlignSelf: core.AlignStart, CornerRadius: 6, Overflow: core.Hidden}
		if p.Selected() {
			s.OutlineColor = accent
			s.OutlineWidth = 2
		}
		return s
	}, Children: []core.Node{core.Image{
		Label: p.Node().AttrStr("alt"), ResizeMode: core.Contain, OnLoad: size.Set,
		SourceFunc: func() core.ImageSource {
			w.content.Get()
			return core.Src(imageURI(w.file.path, p.Node().AttrStr("src")))
		},
		StyleFunc: func() core.Style {
			s := size.Get()
			if p.Node().IsInline() {
				width := core.Points(24)
				if s.Height > 0 {
					width = 24 * s.Width / s.Height
				}
				return core.Style{Height: core.Pt(24), Width: core.Pt(width)}
			}
			if s.Height > 0 && s.Width > 0 {
				return core.Style{MaxWidth: core.Pct(100), Width: core.Pt(s.Width), AspectRatio: float32(s.Width / s.Height)}
			}
			return core.Style{Height: core.Pt(200), Width: core.Pct(100)}
		},
	}}}
}
