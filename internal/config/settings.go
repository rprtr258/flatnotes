package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"gopkg.in/yaml.v3"
)

// Settings is shared by the schema, YAML decoder and HTTP responses. The
// bootstrap Config (including the data path) is intentionally separate.
type Settings struct {
	UI struct {
		Theme string `json:"theme" yaml:"theme" enum:"auto,light,dark" doc:"Color scheme. Auto follows the system."`
		Home  string `json:"home" yaml:"home" doc:"Start note, without .md. Leave empty to open search."`
	} `json:"ui" yaml:"ui" doc:"Application appearance and navigation."`
	Editor struct {
		LineNumbers bool `json:"lineNumbers" yaml:"lineNumbers" doc:"Show line numbers in the editor."`
	} `json:"editor" yaml:"editor" doc:"Markdown editor preferences."`
	Doctor struct {
		Ignore        []Ignore `json:"ignore" yaml:"ignore" doc:"Suppress a diagnostic rule for matching paths."`
		ExternalLinks bool     `json:"externalLinks" yaml:"externalLinks" doc:"Allow manual checks of external links if permitted by the server."`
	} `json:"doctor" yaml:"doctor" doc:"Diagnostic report settings."`
}

type Ignore struct {
	Rule string `json:"rule" yaml:"rule" doc:"Rule name, e.g. missing-file."`
	Path string `json:"path" yaml:"path" doc:"Path pattern, e.g. Archive/**."`
}

func Defaults() Settings {
	var s Settings
	s.UI.Theme = "auto"
	s.Doctor.Ignore = []Ignore{}
	return s
}

type SchemaNode struct {
	ID                   string                 `json:"$id,omitempty" yaml:"$id,omitempty"`
	Type                 string                 `json:"type" yaml:"type"`
	Description          string                 `json:"description,omitempty" yaml:"description,omitempty"`
	Default              any                    `json:"default,omitempty" yaml:"default,omitempty"`
	Enum                 []string               `json:"enum,omitempty" yaml:"enum,omitempty"`
	Properties           map[string]*SchemaNode `json:"properties,omitempty" yaml:"properties,omitempty"`
	AdditionalProperties *bool                  `json:"additionalProperties,omitempty" yaml:"additionalProperties,omitempty"`
	Required             []string               `json:"required,omitempty" yaml:"required,omitempty"`
	Items                *SchemaNode            `json:"items,omitempty" yaml:"items,omitempty"`
}

func Schema() *SchemaNode {
	schema := describe(reflect.ValueOf(Defaults()), false)
	schema.ID = "urn:wildpaper:config:1"
	return schema
}

func describe(v reflect.Value, required bool) *SchemaNode {
	n := &SchemaNode{}
	switch v.Kind() {
	case reflect.Struct:
		n.Type = "object"
		n.Properties = map[string]*SchemaNode{}
		n.AdditionalProperties = new(bool)
		for i := range v.NumField() {
			f := v.Type().Field(i)
			key := f.Tag.Get("yaml")
			prop := describe(v.Field(i), required)
			prop.Description = f.Tag.Get("doc")
			if values := f.Tag.Get("enum"); values != "" {
				prop.Enum = strings.Split(values, ",")
			}
			n.Properties[key] = prop
			if required {
				n.Required = append(n.Required, key)
			}
		}
	case reflect.Slice:
		n.Type = "array"
		n.Items = describe(reflect.Zero(v.Type().Elem()), true)
	case reflect.String:
		n.Type = "string"
	case reflect.Bool:
		n.Type = "boolean"
	default:
		panic("unsupported config type: " + v.Type().String())
	}
	if !required && n.Type != "object" {
		n.Default = v.Interface()
	}
	return n
}

type Issue struct {
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Message string `json:"message"`
}

type State struct {
	Settings Settings       `json:"settings"`
	Sources  map[string]int `json:"sources"`
	Issues   []Issue        `json:"issues"`
	Fallback string         `json:"fallback"`
}

func Parse(content string) (Settings, []Issue) {
	s := Resolve(content)
	return s.Settings, s.Issues
}

var markdown = goldmark.New()

func Resolve(content string) State {
	s := State{Settings: Defaults(), Sources: map[string]int{}, Issues: []Issue{}}
	src := []byte(content)
	doc := markdown.Parser().Parse(text.NewReader(src))
	schema := Schema()
	pos, line := 0, 1
	for child := doc.FirstChild(); child != nil; child = child.NextSibling() {
		block, ok := child.(*ast.FencedCodeBlock)
		if !ok || block.Info == nil || string(block.Info.Segment.Value(src)) != "yaml config" {
			continue
		}
		start := block.Info.Segment.Start
		line += bytes.Count(src[pos:start], []byte("\n"))
		pos = start
		// Goldmark excludes the closing fence from Lines, including for empty blocks.
		end := block.Info.Segment.Stop
		if count := block.Lines().Len(); count > 0 {
			end = block.Lines().At(count - 1).Stop
		}
		if len(bytes.TrimLeft(src[end:], " \t\n\r")) == 0 {
			s.Issues = append(s.Issues, Issue{line, 1, "Unclosed yaml config block"})
			continue
		}
		s.decodeBlock(block.Lines().Value(src), line, schema)
	}
	if len(s.Issues) > 0 {
		s.Settings = Defaults()
		s.Sources = map[string]int{}
	}
	return s
}

func (s *State) decodeBlock(data []byte, offset int, schema *SchemaNode) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
		return
	} else if err != nil {
		line := 1
		msg := strings.TrimPrefix(err.Error(), "yaml: ")
		if before, after, ok := strings.Cut(msg, ": "); ok {
			if n, e := strconv.Atoi(strings.TrimPrefix(before, "line ")); e == nil {
				line = n
				msg = after
			}
		}
		s.Issues = append(s.Issues, Issue{offset + line, 1, msg})
		return
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		s.Issues = append(s.Issues, Issue{offset + max(1, extra.Line), 1, "Expected a single YAML object"})
		return
	}
	before := len(s.Issues)
	s.check(doc.Content[0], schema, "", offset)
	if len(s.Issues) == before {
		// Decoding into the previous struct retains absent fields and replaces slices.
		if err := doc.Decode(&s.Settings); err != nil {
			s.Issues = append(s.Issues, Issue{offset + 1, 1, err.Error()})
		}
	}
}

func (s *State) check(n *yaml.Node, schema *SchemaNode, path string, offset int) {
	issue := func(node *yaml.Node, msg string) {
		s.Issues = append(s.Issues, Issue{offset + node.Line, node.Column, msg})
	}
	tag := map[string]string{"object": "!!map", "array": "!!seq", "string": "!!str", "boolean": "!!bool"}[schema.Type]
	kind := map[string]yaml.Kind{"object": yaml.MappingNode, "array": yaml.SequenceNode, "string": yaml.ScalarNode, "boolean": yaml.ScalarNode}[schema.Type]
	if n.Kind != kind || n.ShortTag() != tag {
		issue(n, fmt.Sprintf("Expected %s for %s", schema.Type, strings.TrimSpace("config "+path)))
		return
	}
	switch schema.Type {
	case "array":
		for _, item := range n.Content {
			s.check(item, schema.Items, path+"[]", offset)
		}
	case "object":
		seen := map[string]bool{}
		for i := 0; i < len(n.Content); i += 2 {
			key := n.Content[i]
			field := schema.Properties[key.Value]
			switch {
			case key.Kind != yaml.ScalarNode || key.ShortTag() != "!!str":
				issue(key, "Expected a string key")
			case field == nil:
				issue(key, "Unknown setting: "+key.Value)
			case seen[key.Value]:
				issue(key, "Duplicate setting: "+key.Value)
			default:
				seen[key.Value] = true
				name := strings.TrimPrefix(path+"."+key.Value, ".")
				if field.Type != "object" && !strings.Contains(name, "[]") {
					s.Sources[name] = offset + key.Line
				}
				s.check(n.Content[i+1], field, name, offset)
			}
		}
		for _, key := range schema.Required {
			if !seen[key] {
				issue(n, "Missing setting: "+key)
			}
		}
	case "string":
		if len(schema.Enum) > 0 && !slices.Contains(schema.Enum, n.Value) {
			issue(n, "Expected one of: "+strings.Join(schema.Enum, ", "))
		}
	}
}
