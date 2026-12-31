package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rprtr258/fun/set"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	ext "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
	"gopkg.in/yaml.v3"
)

var (
	// Keep every definition in source order. Goldmark's HTML transformer
	// drops duplicate and unused definitions and sorts by first reference.
	markdown = goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithParserOptions(
		parser.WithBlockParsers(util.Prioritized(extension.NewFootnoteBlockParser(), 999)),
	))
	footnotePattern = regexp.MustCompile(`\[\^([^\[\]\s]+)\]`)
	tagPattern      = regexp.MustCompile(`(?:^|\s)#([\p{L}\p{M}\p{N}_]+)`)
	wikiPattern     = regexp.MustCompile(`!?\[\[([^\[\]\n]+)\]\]`)
	incomplete      = regexp.MustCompile(`\[[^\[\]\n]+\]\([^\n)]*$`)
	delimiter       = regexp.MustCompile(`(?m)^---[ \t]*\r?$`)
)

// Keep source offsets unchanged when stripping frontmatter.
func frontmatter(src []byte) (map[string]any, error) {
	empty := map[string]any{}
	if !bytes.HasPrefix(src, []byte("---")) {
		return empty, nil
	}
	m := delimiter.FindAllIndex(src, 2)
	if len(m) == 0 || m[0][0] != 0 {
		return empty, nil
	}
	if len(m) < 2 {
		return empty, errors.New("unclosed YAML frontmatter")
	}
	body := src[m[0][1]:m[1][0]]
	var meta map[string]any
	err := yaml.Unmarshal(body, &meta)
	for i, b := range src[:m[1][1]] {
		if b != '\n' {
			src[i] = ' '
		}
	}
	if err != nil {
		return empty, err
	}
	if meta == nil {
		return empty, nil
	}
	// Reject non-JSON YAML, including numeric keys in nested maps and infinities.
	data, err := json.Marshal(meta)
	if err != nil {
		return empty, err
	}
	err = json.Unmarshal(data, &empty)
	return empty, err
}

func tagsIn(value string) []string {
	tags := []string{}
	for _, m := range tagPattern.FindAllStringSubmatch(value, -1) {
		tags = append(tags, strings.ToLower(m[1]))
	}
	slices.Sort(tags)
	return slices.Compact(tags)
}

func slug(value string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return '-'
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-':
			return unicode.ToLower(r)
		default:
			return -1
		}
	}, strings.TrimSpace(value))
}

func lineStarts(src []byte) []int {
	starts := []int{0}
	for i, b := range src {
		if b == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

func lineOf(starts []int, pos int) int { return sort.SearchInts(starts, pos+1) }

func marker(src []byte, pos int) bool {
	return pos >= 0 && pos+3 <= len(src) && src[pos] == '[' && src[pos+2] == ']' && strings.ContainsRune(" xX", rune(src[pos+1])) && (pos+3 == len(src) || strings.ContainsRune(" \t\r\n", rune(src[pos+3])))
}

// Toggle requires an actual task node, even if a line in a code sample looks identical.
func Toggle(content string, line int, done bool) (string, error) {
	src := []byte(content)
	_, _ = frontmatter(src)
	starts := lineStarts(src)
	pos := -1
	_ = ast.Walk(markdown.Parser().Parse(text.NewReader(src)), func(n ast.Node, enter bool) (ast.WalkStatus, error) {
		if enter && n.Kind() == ext.KindTaskCheckBox && lineOf(starts, n.Pos()) == line && marker(src, n.Pos()) {
			pos = n.Pos()
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	if pos < 0 {
		return content, errors.New("no task at the requested line")
	}
	if (content[pos+1] != ' ') == done {
		return content, nil
	}
	state := " "
	if done {
		state = "x"
	}
	return content[:pos+1] + state + content[pos+2:], nil
}

func inlineText(n ast.Node, src []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(child ast.Node, enter bool) (ast.WalkStatus, error) {
		if enter {
			switch t := child.(type) {
			case *ast.Text:
				b.Write(t.Segment.Value(src))
			case *ast.String:
				b.Write(t.Value)
			case *ast.AutoLink:
				b.Write(t.Label(src))
			}
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}

func (s *Snapshot) parse(title string, src []byte, rev string) row {
	meta, err := frontmatter(src)
	name := title + ".md"
	if err != nil {
		s.AddDiagnostic("error", "invalid-frontmatter", name, 1, 1, err.Error(), "")
	}
	starts := lineStarts(src)
	anchors := set.New[string](0)
	s.anchors[title] = anchors
	// Only prose is eligible for wiki links, tags and lint heuristics.
	prose := bytes.Repeat([]byte(" "), len(src))
	tasks := []row{}
	footnotes := make(map[string]bool)
	_ = ast.Walk(markdown.Parser().Parse(text.NewReader(src)), func(node ast.Node, enter bool) (ast.WalkStatus, error) {
		if !enter {
			return ast.WalkContinue, nil
		}
		pos := node.Pos()
		line := lineOf(starts, pos)
		switch n := node.(type) {
		case *ext.Footnote:
			label := string(n.Ref)
			if footnotes[label] {
				s.AddDiagnostic("error", "duplicate-footnote", name, line, utf8.RuneCount(src[starts[line-1]:pos])+1, "Duplicate footnote definition [^"+label+"]", label)
			}
			footnotes[label] = true
		case *ast.CodeSpan:
			return ast.WalkSkipChildren, nil
		case *ast.Text:
			copy(prose[n.Segment.Start:n.Segment.Stop], src[n.Segment.Start:n.Segment.Stop])
		case *ast.Heading:
			anchors.Add(slug(inlineText(n, src)))
		case *ast.FencedCodeBlock:
			if n.Parent().Kind() != ast.KindDocument {
				break
			}
			if n.Info != nil && strings.TrimSpace(string(n.Info.Segment.Value(src))) == "query" {
				s.Queries = append(s.Queries, Block{title, line + 1, string(n.Lines().Value(src))})
			}
			if line+n.Lines().Len() >= len(starts) || starts[line+n.Lines().Len()] >= len(src) {
				s.AddDiagnostic("warning", "markdown-fence", name, line, 1, "Unclosed code fence", "")
			}
		case *ext.TaskCheckBox:
			if marker(src, pos) {
				body, _, _ := bytes.Cut(src[pos+3:], []byte("\n"))
				task := row{"note": title, "line": line, "text": strings.TrimSpace(string(body)), "done": n.IsChecked, "_revision": rev}
				tasks = append(tasks, task)
			}
		case *ast.Link:
			s.addLink(title, line, inlineText(n, src), string(n.Destination), false)
		case *ast.Image:
			s.addLink(title, line, inlineText(n, src), string(n.Destination), true)
		case *ast.AutoLink:
			raw := string(n.URL(src))
			if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(raw, "mailto:") {
				raw = "mailto:" + raw
			}
			s.addLink(title, line, string(n.Label(src)), raw, false)
		}
		return ast.WalkContinue, nil
	})
	for i, start := range starts {
		end := len(src)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		line := prose[start:end]
		for _, match := range footnotePattern.FindAllSubmatchIndex(line, -1) {
			label := string(line[match[2]:match[3]])
			escaped := match[0] > 0 && line[match[0]-1] == '\\'
			wiki := match[0] > 0 && line[match[0]-1] == '[' && match[1] < len(line) && line[match[1]] == ']'
			if footnotes[label] || escaped || wiki {
				continue
			}
			s.AddDiagnostic("error", "missing-footnote", name, i+1, utf8.RuneCount(line[:match[0]])+1, "Missing footnote definition [^"+label+"]", label)
		}
		for _, match := range wikiPattern.FindAllSubmatchIndex(line, -1) {
			if match[0] > 0 && line[match[0]-1] == '\\' {
				continue
			}
			raw, label, alias := strings.Cut(string(line[match[2]:match[3]]), "|")
			if strings.TrimSpace(raw) == "" || (alias && label == "") {
				continue
			}
			if !alias {
				label = raw
			}
			s.addLink(title, i+1, label, raw, line[match[0]] == '!')
		}
		if match := incomplete.FindIndex(line); match != nil && (match[0] == 0 || line[match[0]-1] != '\\') {
			s.AddDiagnostic("warning", "markdown-link", name, i+1, utf8.RuneCount(line[:match[0]])+1, "Possibly unfinished Markdown link", "")
		}
	}
	for _, task := range tasks {
		i := task["line"].(int)
		end := len(src)
		if i < len(starts) {
			end = starts[i]
		}
		task["tags"] = tagsIn(string(prose[starts[i-1]:end]))
	}
	s.Tables["tasks"] = append(s.Tables["tasks"], tasks...)
	// Wiki markup is scanned after Markdown links. Restore source order.
	slices.SortStableFunc(s.Tables["links"], func(a, b row) int { return a["line"].(int) - b["line"].(int) })
	return row{"title": title, "path": name, "created": nil, "tags": tagsIn(string(prose)), "meta": meta}
}
