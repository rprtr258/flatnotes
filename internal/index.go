package internal

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/rprtr258/fun/set"
)

type directoryWatch interface {
	add(path string)
	changes(root string) (set.Set[string], bool)
	close()
}

func (app *App) replace(doc NoteDocument) {
	if doc.Title == "CONFIG" {
		app.applyConfig(doc.Content)
	}
	app.invalidate(doc.Title)
	app.Index.Add(doc)
	app.Notes[doc.Title] = doc
}

// Call under app.mu. If a batch fails after consuming events, force a
// reconciliation on the next request before serving any results.
func (app *App) updateIndex() error {
	if app.watch != nil && time.Now().Before(app.reconcileAt) {
		if dirty, ok := app.watch.changes(app.Dir); ok {
			for title := range dirty.All {
				if err := app.refresh(title); err != nil {
					app.reconcileAt = time.Time{}
					return err
				}
			}
			return nil
		}
	}
	deadline := app.reconcileAt
	verifyContent := app.watch != nil || !time.Now().Before(app.reconcileAt)
	if app.watch != nil {
		app.watch.close()
	}
	app.watch = newWatch()
	app.reconcileAt = time.Time{}
	notes, err := app.getNotes(app.watch)
	if err != nil {
		return fmt.Errorf("get notes: %w", err)
	}
	seen := set.New[string](len(notes))
	var changed []NoteDocument
	for _, note := range notes {
		modified, err := note.LastModified()
		if err != nil {
			return err
		}
		seen.Add(note.Title)
		old, ok := app.Notes[note.Title]
		if !verifyContent && ok && modified.Equal(old.Modtime) {
			continue
		}
		content, err := note.GetContent()
		if err != nil {
			return err
		}
		if ok && modified.Equal(old.Modtime) && old.Content == content {
			continue
		}
		changed = append(changed, document(note.Title, content, modified))
	}
	for id := range app.Notes {
		if !seen.Contains(id) {
			app.invalidate(id)
		}
	}
	for _, doc := range changed {
		app.replace(doc)
	}
	if verifyContent {
		deadline = time.Now().Add(time.Minute)
	}
	app.reconcileAt = deadline
	return nil
}

func (app *App) refresh(title string) error {
	note := Note{Title: title, NotesDir: app.Dir}
	modified, err := note.LastModified()
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, ErrTitleInvalid) {
		app.invalidate(title)
		return nil
	}
	if err != nil {
		return err
	}
	content, err := note.GetContent()
	if err != nil {
		return err
	}
	if old, ok := app.Notes[title]; !ok || old.Content != content || !old.Modtime.Equal(modified) {
		app.replace(document(title, content, modified))
	}
	return nil
}

// Close releases directory watches when the application shuts down.
func (app *App) Close() {
	app.mu.Lock()
	defer app.mu.Unlock()
	if app.watch != nil {
		app.watch.close()
		app.watch = nil
	}
}
