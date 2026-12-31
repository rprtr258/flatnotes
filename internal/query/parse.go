// Package query parses and evaluates read-only WildPaper queries.
package query

import (
	_ "embed"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

//go:embed QUERY.md
var Docs string

type Error struct {
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return fmt.Sprintf("%d:%d: %s", e.Line, e.Column, e.Message) }

type table struct {
	fields []string
	types  []string
}

var schema = map[string]table{
	"notes":       {strings.Fields("title path modified created tags meta"), strings.Fields("string string datetime datetime array object")},
	"tasks":       {strings.Fields("note line text done tags"), strings.Fields("string number string bool array")},
	"links":       {strings.Fields("note line text raw kind target fragment image broken"), strings.Fields("string number string string string string string bool bool")},
	"files":       {strings.Fields("path size mime modified references"), strings.Fields("string number string datetime number")},
	"tags":        {strings.Fields("name count notes"), strings.Fields("string number array")},
	"diagnostics": {strings.Fields("severity rule path line column message target"), strings.Fields("string string string number number string string")},
}

type (
	row       = map[string]any
	predicate func(row) bool
	field     struct {
		name, kind string
		path       []string
		current    bool
	}
)

func (f field) get(r, current row) any {
	var v any = r
	if f.current {
		v = current
	}
	for _, part := range f.path {
		obj, _ := v.(row)
		v = obj[part]
	}
	return v
}

type plan struct {
	source, view string
	filter       predicate
	sort, group  field
	desc         bool
	limit        int
	selectFields []field
	current      row
	needsCurrent bool
}
type token struct {
	raw string
	pos int
}
type parser struct {
	text   string
	tokens []token
	err    error
	q      plan
}

var (
	identifier = regexp.MustCompile(`^[\pL_][\pL\pN_]*$`)
	lex        = regexp.MustCompile(`^(?:\s+|[\pL_][\pL\pN_]*|-?[0-9]+(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?|"(?:[^"\\\n]|\\.)*"|!=|<=|>=|[][.(),=<>])`)
)

func (p *parser) peek() string {
	if len(p.tokens) == 0 {
		return ""
	}
	return p.tokens[0].raw
}

func (p *parser) fail(pos int, format string, args ...any) {
	if p.err != nil {
		return
	}
	before := p.text[:pos]
	p.err = &Error{strings.Count(before, "\n") + 1, utf8.RuneCountInString(before[strings.LastIndexByte(before, '\n')+1:]) + 1, fmt.Sprintf(format, args...)}
}

func (p *parser) pop() token {
	if len(p.tokens) == 0 {
		p.fail(len(p.text), "unexpected end of query")
		return token{"", len(p.text)}
	}
	t := p.tokens[0]
	p.tokens = p.tokens[1:]
	return t
}

func (p *parser) take(s string) bool {
	if p.peek() != s {
		return false
	}
	p.pop()
	return true
}

func (p *parser) expect(s string) {
	t := p.pop()
	if t.raw != s {
		p.fail(t.pos, "expected %q", s)
	}
}

func Validate(text string) error { _, err := parse(text); return err }
func parse(text string) (*plan, error) {
	p := &parser{text: text}
	q := &p.q
	if len(text) > 16384 {
		return nil, &Error{1, 1, "query exceeds 16 KiB"}
	}
	for pos := 0; pos < len(text); {
		raw := lex.FindString(text[pos:])
		if raw == "" {
			p.fail(pos, "invalid token or unclosed string")
			return nil, p.err
		}
		if strings.TrimSpace(raw) != "" {
			p.tokens = append(p.tokens, token{raw, pos})
		}
		pos += len(raw)
	}
	p.expect("from")
	source := p.pop()
	q.source = source.raw
	spec, ok := schema[q.source]
	if !ok {
		p.fail(source.pos, "unknown source %q", source.raw)
		return nil, p.err
	}
	if p.take("where") {
		q.filter = p.expr(0)
	}
	if p.take("sort") {
		q.sort = p.field()
		q.desc = p.take("desc")
		if !q.desc {
			p.take("asc")
		}
	}
	q.limit = -1
	if p.take("limit") {
		t := p.pop()
		n, err := strconv.Atoi(t.raw)
		if err != nil || n < 0 {
			p.fail(t.pos, "expected nonnegative integer")
		}
		q.limit = n
	}
	if p.take("group") {
		p.expect("by")
		q.group = p.field()
	}
	q.view = "table"
	if p.take("select") {
		for {
			q.selectFields = append(q.selectFields, p.field())
			if !p.take(",") {
				break
			}
		}
	} else {
		switch q.source {
		case "tasks":
			q.view = "tasks"
		case "notes":
			q.view = "list"
		}
	}
	if p.take("view") {
		v := p.pop()
		q.view = v.raw
		switch v.raw {
		case "tasks":
			if q.source != "tasks" || len(q.selectFields) > 0 {
				p.fail(v.pos, "view tasks requires from tasks without select")
			}
		case "count", "list", "table":
		default:
			p.fail(v.pos, "unknown view %q", v.raw)
		}
	}
	if len(q.selectFields) == 0 {
		for i, name := range spec.fields {
			q.selectFields = append(q.selectFields, field{name, spec.types[i], []string{name}, false})
		}
	}
	if p.peek() != "" {
		t := p.pop()
		p.fail(t.pos, "unexpected %q", t.raw)
	}
	return q, p.err
}

func (p *parser) unquote(t token) string {
	s, err := strconv.Unquote(t.raw)
	if err != nil || !strings.HasPrefix(t.raw, "\"") {
		p.fail(t.pos, "expected double-quoted string")
	}
	return s
}

func (p *parser) field() field {
	t := p.pop()
	f := field{name: t.raw}
	spec := schema[p.q.source]
	if t.raw == "current" {
		p.expect(".")
		t = p.pop()
		f.current = true
		p.q.needsCurrent = true
		spec = schema["notes"]
		f.name += "." + t.raw
	}
	f.path = []string{t.raw}
	best := len(t.raw) + 100
	var suggestion string
	for i, name := range spec.fields {
		if name == t.raw {
			f.kind = spec.types[i]
			break
		}
		if d := distance(t.raw, name); d < best {
			best = d
			suggestion = name
		}
	}
	if f.kind == "" {
		p.fail(t.pos, "unknown field %q, did you mean %q?", t.raw, suggestion)
	}
	for p.peek() == "." || p.peek() == "[" {
		if f.kind != "object" && f.kind != "any" {
			p.fail(t.pos, "%s is not an object", f.name)
		}
		f.kind = "any"
		if p.take(".") {
			sub := p.pop()
			if !identifier.MatchString(sub.raw) {
				p.fail(sub.pos, "expected field name")
			}
			f.name += "." + sub.raw
			f.path = append(f.path, sub.raw)
		} else {
			p.expect("[")
			sub := p.pop()
			p.expect("]")
			f.name += "[" + sub.raw + "]"
			f.path = append(f.path, p.unquote(sub))
		}
	}
	return f
}

func distance(s, t string) int {
	d := make([]int, len(t)+1)
	for j := range d {
		d[j] = j
	}
	for i := range len(s) {
		prev := d[0]
		d[0]++
		for j := range len(t) {
			cost := 0
			if s[i] != t[j] {
				cost = 1
			}
			prev, d[j+1] = d[j+1], min(d[j]+1, d[j+1]+1, prev+cost)
		}
	}
	return d[len(t)]
}

type operand struct {
	kind string
	get  func(row) any
}

func (p *parser) operand() operand {
	raw := p.peek()
	var val any
	kind := "bool"
	switch {
	case p.take("true"):
		val = true
	case p.take("false"):
		val = false
	case p.take("null"):
		kind = "null"
	case strings.HasPrefix(raw, "\""):
		kind = "string"
		val = p.unquote(p.pop())
	case raw != "" && strings.ContainsRune("-0123456789", rune(raw[0])):
		t := p.pop()
		kind = "number"
		n, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			p.fail(t.pos, "invalid number")
		}
		val = n
	default:
		f := p.field()
		return operand{f.kind, func(r row) any { return f.get(r, p.q.current) }}
	}
	return operand{kind, func(row) any { return val }}
}

// Precedence levels from low to high: or, and, not, comparison.
func (p *parser) expr(level int) predicate {
	if level < 2 {
		left := p.expr(level + 1)
		for p.take([]string{"or", "and"}[level]) {
			a, b := left, p.expr(level+1)
			if level == 0 {
				left = func(r row) bool { return a(r) || b(r) }
			} else {
				left = func(r row) bool { return a(r) && b(r) }
			}
		}
		return left
	}
	if p.take("not") {
		sub := p.expr(level)
		return func(r row) bool { return !sub(r) }
	}
	if p.take("(") {
		sub := p.expr(0)
		p.expect(")")
		return sub
	}
	a := p.operand()
	switch p.peek() {
	case "like":
		op := p.pop()
		if a.kind != "string" && a.kind != "array" && a.kind != "any" {
			p.fail(op.pos, "like requires a string or string array")
		}
		t := p.pop()
		re, err := regexp.Compile(p.unquote(t))
		if err != nil {
			p.fail(t.pos, "invalid regular expression: %s", err)
		} else {
			re.Longest()
		}
		return func(r row) bool { return matches(re, a.get(r)) }
	case "=", "!=", "<", ">", "<=", ">=":
		op := p.pop()
		b := p.operand()
		equality := op.raw == "=" || op.raw == "!="
		dynamic := a.kind == "any" || b.kind == "any" || a.kind == "null" || b.kind == "null"
		datetime := a.kind == "datetime" || b.kind == "datetime"
		timeLiteral := datetime && (a.kind == "string" || b.kind == "string")
		if !dynamic && a.kind != b.kind && !timeLiteral {
			p.fail(op.pos, "cannot compare %s and %s", a.kind, b.kind)
		}
		if !equality && (a.kind == "array" || a.kind == "object" || a.kind == "bool" || b.kind == "array" || b.kind == "object" || b.kind == "bool") {
			p.fail(op.pos, "expected an ordered value")
		}
		return func(r row) bool { return compare(a.get(r), b.get(r), op.raw, datetime) }
	default:
		if a.kind != "bool" && a.kind != "any" {
			p.fail(len(p.text), "where expects a boolean condition")
		}
		return func(r row) bool { v, _ := a.get(r).(bool); return v }
	}
}
