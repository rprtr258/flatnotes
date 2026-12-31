package internal

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func (app *App) getNote(title string) (Note, error) {
	if !isValidTitle(title) {
		return Note{}, ErrTitleInvalid
	}
	note := Note{Title: title, NotesDir: app.Dir}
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
func (app *App) getNotes(w directoryWatch) ([]Note, error) {
	res := []Note{}
	err := filepath.WalkDir(app.Dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && path != app.Dir && strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir
		}
		if d.IsDir() && w != nil {
			w.add(path)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if !strings.HasSuffix(path, _markdownExt) {
			return nil
		}
		rel, err := filepath.Rel(app.Dir, path)
		if err != nil {
			return fmt.Errorf("rel path %q: %w", path, err)
		}
		title := filepath.ToSlash(strings.TrimSuffix(rel, _markdownExt))
		if !isValidTitle(title) {
			return nil
		}
		res = append(res, Note{Title: title, NotesDir: app.Dir})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk: %w", err)
	}
	return res, nil
}
