package main

import (
	"net/url"
	"path/filepath"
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
			w.addImage(files[0].Path)
		}
	})
}

func (w *workspace) addImage(path string) {
	if w.source.GetUntracked() || path == "" {
		return
	}
	if w.file.path != "" {
		if rel, err := filepath.Rel(filepath.Dir(w.file.path), path); err == nil {
			path = rel
		}
	}
	src := (&url.URL{Path: filepath.ToSlash(path)}).String()
	src = strings.NewReplacer("(", "%28", ")", "%29").Replace(src)
	w.rich.RunNamed("setImage", rich.Attrs{"src": src, "alt": w.msg().Image()})
	w.rich.Focus()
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
		return (&url.URL{Scheme: "file", Path: filepath.ToSlash(path)}).String()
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
