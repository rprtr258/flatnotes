package internal

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"

	"github.com/rprtr258/flatnotes/internal/catalog"
	"github.com/rprtr258/flatnotes/internal/query"
)

var (
	ErrStaleTask        = errors.New("note changed, refresh the query")
	ErrExternalDisabled = errors.New("external checks require FLATNOTES_ALLOW_EXTERNAL_CHECKS=1 and doctor.externalLinks")
)

// Use the very same snapshot for all blocks in a dashboard. External checks
// are an explicit operation, never a side effect of reading a note.
func (app *App) Snapshot(ctx context.Context, external bool) (*catalog.Snapshot, error) {
	app.mu.Lock()
	state := app.configuration()
	if external && (!state.Settings.Doctor.ExternalLinks || os.Getenv("FLATNOTES_ALLOW_EXTERNAL_CHECKS") != "1") {
		app.mu.Unlock()
		return nil, ErrExternalDisabled
	}
	s, err := app.catalog.Scan(app.Dir)
	app.mu.Unlock()
	if err != nil {
		return nil, err
	}
	for _, issue := range state.Issues {
		s.AddDiagnostic("error", "invalid-config", "CONFIG.md", issue.Line, issue.Column, issue.Message, "")
	}
	for _, block := range s.Queries {
		if err := query.Validate(block.Text); err != nil {
			line, col := block.Line, 1
			var pos *query.Error
			if errors.As(err, &pos) {
				line += pos.Line - 1
				col = pos.Column
			}
			s.AddDiagnostic("error", "invalid-query", block.Note+".md", line, col, err.Error(), "")
		}
	}
	if external {
		s.CheckExternal(ctx)
	}
	for _, ignore := range state.Settings.Doctor.Ignore {
		s.Ignore(ignore.Rule, ignore.Path)
	}
	return s, nil
}

func (app *App) SetTask(title, revision string, line int, done bool) error {
	app.mu.Lock()
	defer app.mu.Unlock()
	note, err := app.getNote(title)
	if err != nil {
		return err
	}
	content, err := note.GetContent()
	if err != nil {
		return err
	}
	if contentRevision(content) != revision {
		return ErrStaleTask
	}
	updated, err := catalog.Toggle(content, line, done)
	if err != nil {
		return ErrStaleTask
	}
	if updated == content {
		return nil
	}
	_, err = app.updateNote(title, NotePatchModel{NewContent: &updated})
	return err
}

func contentRevision(content string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(content)))
}
