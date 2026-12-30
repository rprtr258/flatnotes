package internal

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/rprtr258/fun/set"

	"github.com/rprtr258/flatnotes/internal/fts"
)

const _markdownExt = ".md"

type InvalidTitleError struct {
	message string
}

func (e *InvalidTitleError) Error() string {
	return fmt.Sprintf("specified title is invalid: %q", e.message)
}

type NoteDocument struct {
	Title   string
	Content string
	Tags    set.Set[string]
	Modtime time.Time
}

func (d NoteDocument) ID() string {
	return d.Title
}

var _reImageBase64 = regexp.MustCompile(`!\[[^\[\]]*\]\(data:image/\w+;base64,[a-zA-Z0-9+/=]+\)`)

func (d NoteDocument) Fields() map[string]fts.DocumentField {
	tags := d.Tags.List()
	return map[string]fts.DocumentField{
		"Title": {
			Content: d.Title,
			Weight:  2,
		},
		"Content": {
			Content: _reImageBase64.ReplaceAllString(d.Content, ""),
			Weight:  1,
		},
		"Tags": {
			Weight: 4,
			Terms:  tags,
		},
	}
}

type Note struct {
	Title    string
	NotesDir string
}

func (n Note) path() string {
	return filepath.FromSlash(n.Title + _markdownExt)
}

func removeEmptyParents(root *os.Root, path string) {
	for parent := filepath.Dir(path); parent != "."; parent = filepath.Dir(parent) {
		if root.Remove(parent) != nil {
			return
		}
	}
}

// Save publishes a complete file. Only a same-title edit may replace an
// existing path. A hard link claims a new name without a check/rename race.
func (n Note) save(previous *Note, content *string) (time.Time, error) {
	root, err := os.OpenRoot(n.NotesDir)
	if err != nil {
		return time.Time{}, err
	}
	defer root.Close()
	dst := n.path()
	dir := filepath.Dir(dst)
	if err := root.MkdirAll(dir, 0o755); err != nil {
		return time.Time{}, err
	}
	var src string
	var info os.FileInfo
	if previous != nil {
		src = previous.path()
		info, err = root.Lstat(src)
		if err != nil {
			return time.Time{}, err
		}
		if !info.Mode().IsRegular() {
			return time.Time{}, ErrTitleInvalid
		}
	}
	if content != nil {
		tmp := filepath.Join(dir, ".flatnotes-"+rand.Text())
		mode := os.FileMode(0o666)
		if previous != nil {
			mode = info.Mode().Perm()
		}
		f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			return time.Time{}, err
		}
		defer root.Remove(tmp)
		if previous != nil {
			err = f.Chmod(mode)
		}
		if err == nil {
			_, err = f.WriteString(*content)
		}
		if err == nil {
			err = f.Sync()
		}
		if err == nil {
			info, err = f.Stat()
		}
		if err = errors.Join(err, f.Close()); err != nil {
			return time.Time{}, err
		}
		if previous != nil && src == dst {
			return info.ModTime(), root.Rename(tmp, dst)
		}
		src = tmp
	} else if src == dst {
		return info.ModTime(), nil
	}
	if err := root.Link(src, dst); err != nil {
		if errors.Is(err, os.ErrExist) {
			return time.Time{}, ErrTitleExists
		}
		return time.Time{}, err
	}
	if previous != nil {
		if err := root.Remove(previous.path()); err != nil {
			return time.Time{}, fmt.Errorf("saved %q but could not remove old note: %w", n.Title, err)
		}
		removeEmptyParents(root, previous.path())
	}
	return info.ModTime(), nil
}

func toDocument(note Note) (NoteDocument, error) {
	content, err := note.GetContent()
	if err != nil {
		return NoteDocument{}, fmt.Errorf("get content %q: %w", note.Title, err)
	}

	_, tags := extractTags(content)

	modtime, err := note.LastModified()
	if err != nil {
		return NoteDocument{}, fmt.Errorf("get last modified time %q: %w", note.Title, err)
	}

	return NoteDocument{
		Title:   note.Title,
		Content: content,
		Tags:    tags,
		Modtime: modtime,
	}, nil
}

func (n Note) LastModified() (time.Time, error) {
	root, err := os.OpenRoot(n.NotesDir)
	if err != nil {
		return time.Time{}, err
	}
	defer root.Close()
	stat, err := root.Lstat(n.path())
	if err != nil {
		return time.Time{}, err
	}
	if !stat.Mode().IsRegular() {
		return time.Time{}, ErrTitleInvalid
	}
	return stat.ModTime(), nil
}

func (n Note) GetContent() (string, error) {
	root, err := os.OpenRoot(n.NotesDir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	data, err := root.ReadFile(n.path())
	return string(data), err
}

func (n Note) Delete() error {
	root, err := os.OpenRoot(n.NotesDir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.Remove(n.path()); err != nil {
		return err
	}
	removeEmptyParents(root, n.path())
	return nil
}
