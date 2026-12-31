package query

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"
)

type Result struct {
	Source    string   `json:"source"`
	View      string   `json:"view"`
	Columns   []string `json:"columns"`
	Groups    []Group  `json:"groups"`
	Truncated bool     `json:"truncated"`
}
type Group struct {
	Key  any              `json:"key"`
	Rows []map[string]any `json:"rows"`
}

func fullMatch(re *regexp.Regexp, s string) bool {
	span := re.FindStringIndex(s)
	return span != nil && span[0] == 0 && span[1] == len(s)
}

func matches(re *regexp.Regexp, v any) bool {
	switch val := v.(type) {
	case string:
		return fullMatch(re, val)
	case []string:
		for _, s := range val {
			if fullMatch(re, s) {
				return true
			}
		}
	case []any:
		for _, e := range val {
			if s, ok := e.(string); ok && fullMatch(re, s) {
				return true
			}
		}
	}
	return false
}

func number(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint64:
		return float64(x), true
	case float64:
		return x, true
	default:
		return 0, false
	}
}

func encoded(v any) string { b, _ := json.Marshal(v); return string(b) }

func order(a, b any, datetime bool) (int, bool) {
	if a == nil || b == nil {
		return 0, false
	}
	if datetime {
		ta, ea := time.Parse(time.RFC3339, fmt.Sprint(a))
		tb, eb := time.Parse(time.RFC3339, fmt.Sprint(b))
		if ea == nil && eb == nil {
			return ta.Compare(tb), true
		}
		return 0, false
	}
	if x, ok := a.(string); ok {
		y, ok := b.(string)
		return cmp.Compare(x, y), ok
	}
	if x, ok := number(a); ok {
		y, ok := number(b)
		return cmp.Compare(x, y), ok
	}
	return 0, false
}

func compare(a, b any, op string, datetime bool) bool {
	c, ok := order(a, b, datetime)
	if op == "=" || op == "!=" {
		equal := c == 0
		if !ok {
			equal = encoded(a) == encoded(b)
		}
		return equal == (op == "=")
	}
	if !ok {
		return false
	}
	switch op {
	case "<":
		return c < 0
	case "<=":
		return c <= 0
	case ">":
		return c > 0
	default:
		return c >= 0
	}
}

func sortOrder(a, b any, datetime, desc bool) int {
	if a == nil {
		if b == nil {
			return 0
		}
		return 1
	}
	if b == nil {
		return -1
	}
	c, ok := order(a, b, datetime)
	if !ok {
		// Use a stable type order even for heterogeneous frontmatter keys.
		c = cmp.Compare(fmt.Sprintf("%T", a), fmt.Sprintf("%T", b))
		if c == 0 {
			c = cmp.Compare(encoded(a), encoded(b))
		}
	}
	if desc {
		return -c
	}
	return c
}

const maxRows = 1000

// Run uses an immutable snapshot. The user limit is applied before grouping,
// while the output cap is applied after counts have been computed.
func Run(text string, tables map[string][]map[string]any, current string) (Result, error) {
	q, err := parse(text)
	if err != nil {
		return Result{}, err
	}
	if q.needsCurrent {
		if current == "" {
			return Result{}, errors.New("current requires a note context (--note)")
		}
		q.current = row{"title": current, "path": current + ".md"}
		for _, r := range tables["notes"] {
			if r["title"] == current {
				q.current = r
				break
			}
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	timeout := errors.New("query exceeded time budget")
	var rows []row
	for _, r := range tables[q.source] {
		if time.Now().After(deadline) {
			return Result{}, timeout
		}
		if q.filter == nil || q.filter(r) {
			rows = append(rows, r)
		}
	}
	defaults := map[string][]string{
		"notes": {"title"}, "tasks": {"note", "line"}, "links": {"note", "line"},
		"files": {"path"}, "tags": {"name"}, "diagnostics": {"path", "line", "column", "rule"},
	}[q.source]
	slices.SortStableFunc(rows, func(a, b row) int {
		if q.sort.name != "" {
			if c := sortOrder(q.sort.get(a, q.current), q.sort.get(b, q.current), q.sort.kind == "datetime", q.desc); c != 0 {
				return c
			}
		}
		for _, name := range defaults {
			if c := sortOrder(a[name], b[name], false, false); c != 0 {
				return c
			}
		}
		return 0
	})
	if time.Now().After(deadline) {
		return Result{}, timeout
	}
	if q.limit >= 0 && q.limit < len(rows) {
		rows = rows[:q.limit]
	}
	result := Result{Source: q.source, View: q.view, Groups: []Group{}}
	for _, f := range q.selectFields {
		result.Columns = append(result.Columns, f.name)
	}
	count := q.view == "count"
	if count {
		result.Columns = []string{"count"}
	}
	indices := map[string]int{}
	makeGroup := func(key any) int {
		g := Group{Key: key, Rows: []row{}}
		if count {
			g.Rows = append(g.Rows, row{"count": 0})
		}
		result.Groups = append(result.Groups, g)
		return len(result.Groups) - 1
	}
	if q.group.name == "" {
		makeGroup(nil)
	}
	for i, r := range rows {
		if time.Now().After(deadline) {
			return Result{}, timeout
		}
		if !count && i >= maxRows {
			result.Truncated = true
			break
		}
		index := 0
		if q.group.name != "" {
			key := q.group.get(r, q.current)
			k := encoded(key)
			var found bool
			index, found = indices[k]
			if !found {
				if len(result.Groups) >= maxRows {
					result.Truncated = true
					continue
				}
				index = makeGroup(key)
				indices[k] = index
			}
		}
		group := &result.Groups[index]
		if count {
			counter := group.Rows[0]
			counter["count"] = counter["count"].(int) + 1
			continue
		}
		out := row{}
		for _, f := range q.selectFields {
			out[f.name] = f.get(r, q.current)
		}
		if q.view == "tasks" {
			out["_revision"] = r["_revision"]
		}
		group.Rows = append(group.Rows, out)
	}
	return result, nil
}
