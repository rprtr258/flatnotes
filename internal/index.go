package internal

import (
	"fmt"

	"github.com/rprtr258/fun/set"
)

// Read all changed files before updating either the search index or the note snapshot.
func (app *App) updateIndex() error {
	notes, err := app.getNotes()
	if err != nil {
		return fmt.Errorf("get notes: %w", err)
	}
	unchanged := set.New[string](len(notes))
	var changed []NoteDocument
	for _, note := range notes {
		if previous, ok := app.Notes[note.Title]; ok {
			modified, err := note.LastModified()
			if err != nil {
				return err
			}
			if modified.Equal(previous.Modtime) {
				unchanged.Add(note.Title)
				continue
			}
		}
		doc, err := toDocument(note)
		if err != nil {
			return fmt.Errorf("get document %q: %w", note.Title, err)
		}
		changed = append(changed, doc)
	}

	// Add accumulates term counts, so remove both deleted and replaced documents first.
	for id := range app.Notes {
		if !unchanged.Contains(id) {
			app.Index.Delete(id)
			delete(app.Notes, id)
		}
	}
	app.Index.Add(changed...)
	for _, doc := range changed {
		app.Notes[doc.ID()] = doc
	}
	return nil
}
