package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

const version = "0.3.2"

func usage() string {
	m := cliMessages()
	return m.CliHeading() + `

  jimo [open] [--format markdown|text|latex] [--source] [--focus] [--line N] [--wait] FILE
  jimo new [--stdin] [FILE]
  jimo append FILE
  jimo export FILE [-o FILE.html|FILE.pdf] [--pdf] [--paper A4|A5|Letter] [--margin-mm 8..40] [--page-numbers] [--force]
  jimo outline FILE [--json]
  jimo stats FILE [--json]
  jimo --version

` + strings.Join([]string{m.CliRead(), m.CliWindow(), m.CliWrite(), m.CliOutput(), m.CliLiteral()}, "\n") + "\n"
}

type launchRequest struct {
	doc                     *document
	source, focus, separate bool
	fileHandoff             bool
	line                    int
}

// A command's stdout is always pipeable. Exit 2 is reserved for usage errors.
func runCLI(args []string, in io.Reader, out, errOut io.Writer, launch func(launchRequest)) int {
	if len(args) == 0 {
		launch(launchRequest{})
		return 0
	}
	m := cliMessages()
	cmd := args[0]
	switch cmd {
	case "help", "--help", "-h":
		fmt.Fprint(out, usage())
		return 0
	case "version", "--version", "-v":
		fmt.Fprintln(out, "Jimo", version)
		return 0
	case "open", "new", "append", "export", "stats", "outline":
		args = args[1:]
	default:
		cmd = "open"
	}
	fs := flag.NewFlagSet("jimo "+cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var req launchRequest
	var asJSON, force, stdin, pdf bool
	var output, inputFormat string
	if cmd != "new" && cmd != "append" {
		fs.StringVar(&inputFormat, "format", "", "")
	}
	var layout pageLayout
	switch cmd {
	case "open":
		fs.BoolVar(&req.source, "source", false, "")
		fs.BoolVar(&req.focus, "focus", false, "")
		fs.BoolVar(&req.separate, "wait", false, "")
		fs.IntVar(&req.line, "line", 0, "")
	case "new":
		fs.BoolVar(&stdin, "stdin", false, "")
	case "export":
		fs.StringVar(&output, "o", "-", "")
		fs.StringVar(&output, "output", "-", "")
		fs.BoolVar(&pdf, "pdf", false, "")
		fs.StringVar(&layout.Paper, "paper", "", "")
		fs.IntVar(&layout.Margin, "margin-mm", 0, "")
		fs.BoolVar(&layout.Numbers, "page-numbers", false, "")
		fs.BoolVar(&force, "force", false, "")
	case "stats", "outline":
		fs.BoolVar(&asJSON, "json", false, "")
	}
	fail := func(err error) int { fmt.Fprintln(errOut, "jimo:", err); return 1 }
	invalid := func(message string) int {
		fmt.Fprintln(errOut, "jimo:", message, m.CliError())
		return 2
	}
	// Permit the input operand before the options as well as after them.
	var operands []string
	if len(args) > 0 && (args[0] == "-" || !strings.HasPrefix(args[0], "-")) {
		operands = append(operands, args[0])
		args = args[1:]
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(out, usage())
			return 0
		}
		return invalid(err.Error())
	}
	operands = append(operands, fs.Args()...)
	if cmd == "new" && len(operands) == 0 && !stdin {
		launch(launchRequest{doc: &document{}, separate: true})
		return 0
	}
	if len(operands) != 1 || operands[0] == "" {
		return invalid(cmd + " · " + m.CliPath())
	}
	path := operands[0]
	if cmd == "new" || cmd == "append" {
		if path == "-" {
			return invalid(m.CliPath())
		}
		if err := writeMarkdown(cmd, path, stdin, in); err != nil {
			return fail(err)
		}
		return 0
	}
	if cmd == "export" && (output == "" || force && output == "-") {
		return invalid(m.CliOutputPath())
	}
	lineSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "line" {
			lineSet = true
		}
	})
	if lineSet && req.line < 1 {
		return invalid(m.CliLine())
	}
	var d document
	var err error
	if path == "-" {
		d, err = readInput(in)
	} else {
		d, err = readDocument(path)
	}
	if err != nil {
		return fail(err)
	}
	if inputFormat != "" {
		f, ok := map[string]formatID{"markdown": mdFormat, "text": plain, "latex": latex}[inputFormat]
		if !ok || !d.format.writable() {
			return invalid(m.UnsupportedFile())
		}
		if f != d.format {
			d.format = f
			if cmd == "open" && d.path != "" {
				d.importedFrom, d.path = d.path, ""
			}
		}
	} else if cmd != "open" && filepath.Ext(d.path) == "" && d.format == plain {
		d.format = mdFormat
	}
	if cmd != "open" && d.format != mdFormat {
		return fail(errors.New(m.UnsupportedFile()))
	}
	switch cmd {
	case "open":
		if (req.source || lineSet) && !d.format.writable() {
			return invalid(m.UnsupportedFile())
		}
		req.doc = &d
		req.separate = req.separate || inputFormat != "" || req.source || req.focus || lineSet || path == "-" || len(args) > 0 && args[0] == "--"
		launch(req)
	case "export":
		if output != "-" && !strings.EqualFold(filepath.Ext(output), ".pdf") && (pdf || !htmlName(output)) {
			return fail(errors.New(m.FormatMismatch()))
		}
		title := m.Untitled()
		if d.path != "" {
			name := filepath.Base(d.path)
			title = strings.TrimSuffix(name, filepath.Ext(name))
		}
		var data []byte
		if pdf || strings.EqualFold(filepath.Ext(output), ".pdf") {
			layout.Paper = optionPaper(layout.Paper)
			if !layout.valid() {
				return invalid(m.PageInvalid())
			}
			data, err = printLayout(title, d.path, d.original, layout)
			if err == nil {
				data, err = printPDF(context.Background(), data)
			}
		} else {
			if layout != (pageLayout{}) {
				return invalid(m.PageInvalid())
			}
			data, err = exportHTML(title, d.original)
		}
		if err != nil {
			return fail(err)
		}
		if output == "-" {
			_, err = out.Write(data)
		} else {
			err = writeExport(d.path, output, data, force)
		}
	case "outline", "stats":
		err = reportMarkdown(out, d.original, cmd, asJSON)
	}
	if err != nil {
		return fail(err)
	}
	return 0
}

func readInput(in io.Reader) (document, error) {
	data, err := io.ReadAll(in)
	if err != nil {
		return document{}, err
	}
	return decodeDocument("", data)
}

func createFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0666)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}

func writeMarkdown(cmd, path string, stdin bool, in io.Reader) error {
	p := formatFor(path)
	if p == nil || p.encode == nil {
		return errors.New(cliMessages().FormatMismatch())
	}
	if cmd == "new" {
		if !stdin {
			return createFile(path, nil)
		}
		initial, err := readInput(in)
		if err != nil {
			return err
		}
		return createFile(path, initial.disk)
	}
	d, err := readDocument(path)
	if err != nil {
		return err
	}
	if d.format != p.id || !d.format.writable() {
		return errors.New(cliMessages().FormatMismatch())
	}
	extra, err := readInput(in)
	if err != nil {
		return err
	}
	if extra.original == "" {
		return nil
	}
	// Preserve every existing byte, including mixed line endings.
	if d.crlf {
		extra.original = strings.ReplaceAll(extra.original, "\n", "\r\n")
	}
	return d.replace(append(d.disk, extra.original...))
}

func writeExport(input, path string, data []byte, force bool) error {
	err := createFile(path, data)
	if !errors.Is(err, os.ErrExist) || !force {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New(cliMessages().CliRegular())
	}
	if input != "" {
		source, err := os.Stat(input)
		if err != nil {
			return err
		}
		if os.SameFile(source, info) {
			return errors.New(cliMessages().CliConflict())
		}
	}
	old, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	d := document{path: path, disk: old}
	return d.replace(data)
}

type outlineEntry struct {
	Line  int    `json:"line"`
	Level int    `json:"level"`
	Title string `json:"title"`
}

func reportMarkdown(out io.Writer, source, cmd string, asJSON bool) error {
	data := []byte(source)
	root := markdown.Parser().Parse(text.NewReader(data))
	items := []outlineEntry{}
	line, offset := 1, 0
	err := ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if h, ok := n.(*ast.Heading); entering && ok {
			pos := h.Pos()
			if pos >= offset && pos <= len(source) {
				line += strings.Count(source[offset:pos], "\n")
				offset = pos
			}
			items = append(items, outlineEntry{line, h.Level, string(h.Text(data))})
		}
		return ast.WalkContinue, nil
	})
	if err != nil {
		return err
	}
	if cmd == "outline" {
		if asJSON {
			return json.NewEncoder(out).Encode(items)
		}
		for _, item := range items {
			if _, err := fmt.Fprintf(out, "%d\t%s%s\n", item.Line, strings.Repeat("  ", item.Level-1), item.Title); err != nil {
				return err
			}
		}
		return nil
	}
	lines := strings.Count(source, "\n")
	if source != "" && !strings.HasSuffix(source, "\n") {
		lines++
	}
	visible := source
	if m, err := parse(source, nil); err == nil {
		visible = m.Text()
	} else if !errors.Is(err, sourceOnly) {
		return err
	}
	count := characterCount(visible)
	if asJSON {
		return json.NewEncoder(out).Encode(map[string]int{"lines": lines, "characters": count, "headings": len(items)})
	}
	_, err = fmt.Fprintln(out, cliMessages().CliStats(fmt.Sprint(lines), fmt.Sprint(count), fmt.Sprint(len(items))))
	return err
}
