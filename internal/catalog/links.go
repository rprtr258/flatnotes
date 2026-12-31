package catalog

import (
	"fmt"
	"net/url"
	"path"
	"strings"
)

func (s *Snapshot) addLink(note string, line int, label, raw string, image, wiki bool) {
	r := row{"note": note, "line": line, "text": label, "raw": raw, "image": image, "fragment": nil, "broken": nil, "target": raw, "kind": "external"}
	s.Tables["links"] = append(s.Tables["links"], r)
	target, fragment, _ := strings.Cut(raw, "#")
	if !wiki && strings.HasPrefix(strings.ToLower(target), "www.") {
		target = "https://" + target
	}
	u, err := url.Parse(target)
	if wiki && !image {
		u, err = &url.URL{Path: target}, nil
	}
	if err != nil {
		r["broken"] = true
		s.AddDiagnostic("warning", "markdown-link", note+".md", line, 1, "Invalid URL", raw)
		return
	}
	if fragment != "" {
		if decoded, err := url.PathUnescape(fragment); err == nil {
			fragment = decoded
		}
		r["fragment"] = fragment
	}
	if u.IsAbs() || u.Host != "" {
		r["target"] = target
		return
	}
	p := u.Path
	switch {
	case p == "":
		p = note + ".md"
	case strings.HasPrefix(p, "/note/"):
		p = strings.TrimPrefix(p, "/note/") + ".md"
	case strings.HasPrefix(p, "/attachments/"):
		p = strings.TrimPrefix(p, "/attachments/")
	case strings.HasPrefix(p, "/"):
		p = strings.TrimPrefix(p, "/")
	case wiki && !image:
	default:
		p = path.Join(path.Dir(note), p)
	}
	p = path.Clean(p)
	switch {
	case strings.HasPrefix(p, ".meta/"):
		r["kind"] = "system"
		r["target"] = strings.TrimSuffix(p, ".md")
	case strings.HasSuffix(p, ".md") || (!image && (wiki || path.Ext(p) == "")):
		r["kind"] = "note"
		r["target"] = strings.TrimSuffix(p, ".md")
	default:
		r["kind"] = "file"
		r["target"] = p
	}
}

func (s *Snapshot) resolve(files map[string]row) {
	for _, r := range s.Tables["links"] {
		from, to := r["note"].(string), r["target"].(string)
		rule, message := "", ""
		switch r["kind"] {
		case "external":
			continue
		case "system":
			switch to {
			case ".meta/TAGS", ".meta/DOCTOR", ".meta/docs/index", ".meta/docs/QUERY", ".meta/docs/CONFIG", ".meta/CONFIG.resolved":
			default:
				rule, message = "broken-note", "Unknown system page"
			}
		case "note":
			if headings, ok := s.anchors[to]; !ok {
				rule, message = "broken-note", "Note not found"
			} else if frag, ok := r["fragment"].(string); ok && !headings.Contains(slug(frag)) {
				rule, message = "broken-anchor", "Heading not found"
			}
		case "file":
			if f := files[to]; f != nil {
				f["references"] = f["references"].(int) + 1
			} else {
				rule, message = "missing-file", "Attachment not found"
			}
		}
		r["broken"] = rule != ""
		if rule != "" {
			s.AddDiagnostic("error", rule, from+".md", r["line"].(int), 1, message, r["raw"].(string))
		}
	}
	for _, f := range s.Tables["files"] {
		if f["references"] == 0 {
			s.AddDiagnostic("info", "unused-file", f["path"].(string), 0, 0, fmt.Sprintf("No known references (%d bytes)", f["size"]), "")
		}
	}
}
