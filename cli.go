package main

import (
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

const version = "0.2.0"

const usage = `即墨 Jimo · Markdown 编辑器

  jimo [open] [--source] [--focus] [--line N] [--wait] 文件
  jimo new [--stdin] [文件]
  jimo append 文件
  jimo export 文件 [-o 输出.html] [--force]
  jimo outline 文件 [--json]
  jimo stats 文件 [--json]
  jimo --version

不带参数启动编辑器。open、export、outline 和 stats 的输入文件可以用 - 表示标准输入。
普通打开优先使用已有窗口。--source 打开源码，--focus 进入专注模式，--line 从第 1 行开始计数。
指定上述选项、--wait 或从管道打开时，启动独立窗口并等待关闭。
new 不带文件时打开空白文档，指定路径时只创建文件。--stdin 从标准输入读取初始内容。
append 从标准输入追加原文，不自动添加换行。export 默认写入标准输出，--force 允许替换已有输出文件。
文件名与命令同名或以连字符开头时，使用 jimo open -- 文件。
`

type launchRequest struct {
	doc                     *document
	source, focus, separate bool
	line                    int
}

// A command's stdout is always pipeable. Exit 2 is reserved for usage errors.
func runCLI(args []string, in io.Reader, out, errOut io.Writer, launch func(launchRequest)) int {
	if len(args) == 0 {
		launch(launchRequest{})
		return 0
	}
	cmd := args[0]
	switch cmd {
	case "help", "--help", "-h":
		fmt.Fprint(out, usage)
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
	var asJSON, force, stdin bool
	var output string
	switch cmd {
	case "open":
		fs.BoolVar(&req.source, "source", false, "源码模式")
		fs.BoolVar(&req.focus, "focus", false, "专注模式")
		fs.BoolVar(&req.separate, "wait", false, "等待独立窗口关闭")
		fs.IntVar(&req.line, "line", 0, "定位行号")
	case "new":
		fs.BoolVar(&stdin, "stdin", false, "读取标准输入")
	case "export":
		fs.StringVar(&output, "o", "-", "HTML 输出路径")
		fs.StringVar(&output, "output", "-", "HTML 输出路径")
		fs.BoolVar(&force, "force", false, "替换输出文件")
	case "stats", "outline":
		fs.BoolVar(&asJSON, "json", false, "输出 JSON")
	}
	fail := func(err error) int { fmt.Fprintln(errOut, "jimo:", err); return 1 }
	invalid := func(message string) int {
		fmt.Fprintln(errOut, "jimo:", message, "（请运行 jimo --help）")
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
			fmt.Fprint(out, usage)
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
		return invalid(cmd + " 需要一个文件路径")
	}
	path := operands[0]
	if cmd == "new" || cmd == "append" {
		if path == "-" {
			return invalid("请指定要写入的文件路径")
		}
		if err := writeMarkdown(cmd, path, stdin, in); err != nil {
			return fail(err)
		}
		return 0
	}
	if cmd == "export" && (output == "" || force && output == "-") {
		return invalid("请指定输出文件路径")
	}
	lineSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "line" {
			lineSet = true
		}
	})
	if lineSet && req.line < 1 {
		return invalid("行号必须大于 0")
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
	switch cmd {
	case "open":
		req.doc = &d
		req.separate = req.separate || req.source || req.focus || lineSet || path == "-" || len(args) > 0 && args[0] == "--"
		launch(req)
	case "export":
		title := "未命名"
		if d.path != "" {
			name := filepath.Base(d.path)
			title = strings.TrimSuffix(name, filepath.Ext(name))
		}
		data, e := exportHTML(title, d.original)
		if e != nil {
			return fail(e)
		}
		if output == "-" {
			_, err = out.Write(data)
		} else {
			err = writeHTML(d.path, output, data, force)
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

func writeHTML(input, path string, data []byte, force bool) error {
	err := createFile(path, data)
	if !errors.Is(err, os.ErrExist) || !force {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("只能覆盖普通文件")
	}
	if input != "" {
		source, err := os.Stat(input)
		if err != nil {
			return err
		}
		if os.SameFile(source, info) {
			return errors.New("不能覆盖输入文件")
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
	_, err = fmt.Fprintf(out, "%d 行 · %d 字 · %d 个标题\n", lines, count, len(items))
	return err
}
