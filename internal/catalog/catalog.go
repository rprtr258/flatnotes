// Package catalog builds a read-only view of the current files. No persistent
// diagnostic state is kept: callers choose when to obtain a fresh snapshot.
package catalog

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"maps"
	"mime"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rprtr258/fun/set"
)

type row = map[string]any

type Snapshot struct {
	Tables     map[string][]row
	Queries    []Block
	Incomplete bool
	anchors    map[string]set.Set[string]
}

type Block struct {
	Note string
	Line int // first line of the body, one-based
	Text string
}

// Cache retains only parsed source data. The graph and all cross-note
// diagnostics are rebuilt on every scan, including when a target disappears.
type Cache struct {
	mu      sync.Mutex
	entries map[string]entry
}
type entry struct {
	revision string
	note     row
	parsed   *Snapshot
}

func Scan(dir string) (*Snapshot, error) { return new(Cache).Scan(dir) }

func (c *Cache) Scan(dir string) (*Snapshot, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	next := map[string]entry{}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	s := &Snapshot{Tables: map[string][]row{}, anchors: map[string]set.Set[string]{}}
	for _, name := range []string{"notes", "tasks", "tags", "files", "links", "diagnostics"} {
		s.Tables[name] = []row{}
	}
	tags := map[string][]string{}
	files := map[string]row{}
	err = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			if name == "." {
				return err
			}
			s.unreadable(name)
			return nil
		}
		if name == ".meta" || strings.HasPrefix(name, ".meta/") {
			if !d.IsDir() {
				s.AddDiagnostic("warning", "reserved-path", name, 0, 0, "Path reserved for a system page", "")
			}
			return nil
		}
		if name != "." && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			s.unreadable(name)
			return nil
		}
		modified := info.ModTime().UTC().Format(time.RFC3339Nano)
		title, note := strings.CutSuffix(name, ".md")
		if !note {
			var typ any
			if value := mime.TypeByExtension(path.Ext(name)); value != "" {
				typ, _, _ = strings.Cut(value, ";")
			}
			f := row{"path": name, "size": info.Size(), "mime": typ, "modified": modified, "references": 0}
			files[name] = f
			s.Tables["files"] = append(s.Tables["files"], f)
			return nil
		}
		data, err := root.ReadFile(name)
		if err != nil {
			s.unreadable(name)
			return nil
		}
		revision := fmt.Sprintf("%x", sha256.Sum256(data))
		e := c.entries[name]
		if e.revision != revision {
			parsed := &Snapshot{Tables: map[string][]row{}, anchors: map[string]set.Set[string]{}}
			e = entry{revision, parsed.parse(title, data, revision), parsed}
		}
		next[name] = e
		s.anchors[title] = e.parsed.anchors[title]
		s.Queries = append(s.Queries, e.parsed.Queries...)
		for table, rows := range e.parsed.Tables {
			for _, item := range rows {
				s.Tables[table] = append(s.Tables[table], maps.Clone(item))
			}
		}
		r := maps.Clone(e.note)
		r["modified"] = modified
		for _, tag := range r["tags"].([]string) {
			tags[tag] = append(tags[tag], title)
		}
		s.Tables["notes"] = append(s.Tables["notes"], r)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read catalog: %w", err)
	}
	for _, tag := range slices.Sorted(maps.Keys(tags)) {
		s.Tables["tags"] = append(s.Tables["tags"], row{"name": tag, "count": len(tags[tag]), "notes": tags[tag]})
	}
	s.resolve(files)
	c.entries = next
	return s, nil
}

func (s *Snapshot) unreadable(name string) {
	s.Incomplete = true
	s.AddDiagnostic("error", "unreadable", name, 0, 0, "Cannot read this path", "")
}
