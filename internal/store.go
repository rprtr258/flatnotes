package internal

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type noteStore struct{ dir string }

func (store noteStore) getNote(title string) (Note, error) {
	if !isValidTitle(title) {
		return Note{}, ErrTitleInvalid
	}
	note := Note{Title: title, NotesDir: store.dir}
	if _, err := note.LastModified(); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Note{}, ErrNotFound
		}
		return Note{}, err
	}
	return note, nil
}

// Return a list containing a Note object for every markdown file in the
// notes directory, including those in nested subdirectories.
func (store noteStore) getNotes() ([]Note, error) {
	res := []Note{}
	err := filepath.WalkDir(store.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if !strings.HasSuffix(path, _markdownExt) {
			return nil
		}
		rel, err := filepath.Rel(store.dir, path)
		if err != nil {
			return fmt.Errorf("rel path %q: %w", path, err)
		}
		title := filepath.ToSlash(strings.TrimSuffix(rel, _markdownExt))
		if !isValidTitle(title) {
			return nil
		}
		note, err := store.getNote(title)
		if err != nil {
			return fmt.Errorf("new note %q: %w", title, err)
		}
		res = append(res, note)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk: %w", err)
	}
	return res, nil
}
