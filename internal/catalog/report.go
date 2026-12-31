package catalog

import (
	"cmp"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"
)

func (s *Snapshot) AddDiagnostic(severity, rule, name string, line, column int, message, target string) {
	d := row{"severity": severity, "rule": rule, "path": name, "message": message, "line": nil, "column": nil, "target": nil}
	if line > 0 {
		d["line"] = line
	}
	if column > 0 {
		d["column"] = column
	}
	if target != "" {
		d["target"] = target
	}
	s.Tables["diagnostics"] = append(s.Tables["diagnostics"], d)
}

func (s *Snapshot) Ignore(rule, glob string) {
	s.Tables["diagnostics"] = slices.DeleteFunc(s.Tables["diagnostics"], func(d row) bool {
		if rule != "*" && rule != "" && d["rule"] != rule {
			return false
		}
		name := d["path"].(string)
		if glob == "**" || glob == "" {
			return true
		}
		if prefix, ok := strings.CutSuffix(glob, "/**"); ok {
			return strings.HasPrefix(name, prefix+"/")
		}
		match, _ := path.Match(glob, name)
		return match
	})
}

// Avoid emitting user-provided Markdown constructs in generated reports.
var escape = strings.NewReplacer("\n", " ", "\r", " ", "\\", "\\\\", "[", "\\[", "]", "\\]", "*", "\\*", "_", "\\_", "<", "&lt;", ">", "&gt;", "`", "\\`")

func (s *Snapshot) Doctor() string {
	var b strings.Builder
	groups := map[string][]row{}
	counts := map[string]int{}
	sizes := map[string]int64{}
	for _, f := range s.Tables["files"] {
		sizes[f["path"].(string)] = f["size"].(int64)
	}
	var unused int64
	for _, d := range s.Tables["diagnostics"] {
		rule := d["rule"].(string)
		groups[rule] = append(groups[rule], d)
		counts[d["severity"].(string)]++
		if rule == "unused-file" {
			unused += sizes[d["path"].(string)]
		}
	}
	fmt.Fprintf(&b, "**DOCTOR.md**\n\n%s · %d notes · %d files · %d links\n\n", time.Now().UTC().Format(time.RFC3339), len(s.Tables["notes"]), len(s.Tables["files"]), len(s.Tables["links"]))
	fmt.Fprintf(&b, "%d errors · %d warnings · %d info\n\n", counts["error"], counts["warning"], counts["info"])
	if s.incomplete {
		b.WriteString("Incomplete scan. Orphan and unused results may be inaccurate.\n\n")
	}
	var rules []string
	for _, level := range []string{"error", "warning", "info"} {
		for _, d := range s.Tables["diagnostics"] {
			rule := d["rule"].(string)
			if d["severity"] == level && !slices.Contains(rules, rule) {
				rules = append(rules, rule)
			}
		}
	}
	if len(rules) > 0 {
		b.WriteString("**Table of contents**\n\n")
	}
	var body strings.Builder
	for _, rule := range rules {
		rows := groups[rule]
		slices.SortStableFunc(rows, func(a, b row) int {
			if c := cmp.Compare(a["path"].(string), b["path"].(string)); c != 0 {
				return c
			}
			for _, key := range []string{"line", "column"} {
				x, _ := a[key].(int)
				y, _ := b[key].(int)
				if x != y {
					return cmp.Compare(x, y)
				}
			}
			return 0
		})
		fmt.Fprintf(&b, "- [%s (%d)](#%s)\n", rule, len(rows), rule)
		fmt.Fprintf(&body, "\n# %s\n\n", rule)
		if rule == "unused-file" {
			fmt.Fprintf(&body, "%d bytes total. Check before deleting.\n\n", unused)
		}
		var href string
		for i, d := range rows {
			name := d["path"].(string)
			if i == 0 || rows[i-1]["path"] != name {
				label := escape.Replace(name)
				href = ""
				if title, ok := strings.CutSuffix(name, ".md"); ok && rule != "reserved-path" {
					href = (&url.URL{Path: "/note/" + title}).EscapedPath()
				} else if rule == "unused-file" {
					href = (&url.URL{Path: "/attachments/" + name}).EscapedPath()
				}
				id := fmt.Sprintf("%s-%d", rule, i+1)
				fmt.Fprintf(&b, "  - [%s](#%s)\n", label, id)
				if href != "" {
					label = "[" + label + "](" + href + ")"
				}
				fmt.Fprintf(&body, "\n<a id=\"%s\"></a>\n\n## %s\n\n", id, label)
			}
			body.WriteString("- ")
			if line, ok := d["line"].(int); ok {
				label := fmt.Sprintf("Line %d", line)
				if col, ok := d["column"].(int); ok {
					label += fmt.Sprintf(":%d", col)
				}
				fmt.Fprintf(&body, "[%s](%s?line=%d) — ", label, href, line)
			}
			body.WriteString(escape.Replace(d["message"].(string)))
			if target, ok := d["target"].(string); ok {
				fmt.Fprintf(&body, " · %s", escape.Replace(target))
			}
			body.WriteString("\n")
		}
	}
	return b.String() + body.String()
}
