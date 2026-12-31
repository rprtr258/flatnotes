package internal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIsValidTitle(t *testing.T) {
	t.Parallel()
	for _, title := range []string{"folder/sub note"} {
		require.True(t, isValidTitle(title))
	}
	for _, title := range []string{
		"../etc",
		".draft",
		"work/.pi/log",
		"a//b",
		"/leading",
		`back\slash`,
	} {
		require.False(t, isValidTitle(title))
	}
}

func TestHiddenNotes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "work/.jj"), 0o700))
	for _, name := range []string{".draft.md", "work/.jj/log.md", "work/v1.2.md"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("needle"), 0o600))
	}
	app := use(New(dir))(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "work/.later.md"), []byte("needle"), 0o600))
	results := use(app.Search("needle", SortScore, OrderNone, 0))(t)
	require.Len(t, results, 1)
	require.Equal(t, "work/v1.2", results[0].Title)
}

func TestNestedNotes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	app := use(New(dir))(t)

	// create nested note
	use(app.CreateNote("projects/wildpaper/ideas", "# ideas\n#tag"))(t)
	require.FileExists(t, filepath.Join(dir, "projects", "wildpaper", "ideas.md"))

	// it appears in getNotes (recursive)
	notes := use(app.getNotes(nil))(t)
	require.Len(t, notes, 1)
	require.Equal(t, "projects/wildpaper/ideas", notes[0].Title)

	// read it back
	got := use(app.GetNote("projects/wildpaper/ideas"))(t)
	require.Equal(t, "projects/wildpaper/ideas", got.Title)
	require.Contains(t, got.Content, "ideas")

	require.Contains(t, app.Notes, "projects/wildpaper/ideas")

	// rename across a new nested path
	use(app.UpdateNote("projects/wildpaper/ideas", NotePatchModel{NewTitle: new("archive/old/ideas2")}))(t)
	require.FileExists(t, filepath.Join(dir, "archive", "old", "ideas2.md"))
	// old empty dirs cleaned up
	require.NoDirExists(t, filepath.Join(dir, "projects"))

	// delete cleans empty parent dirs up to dir
	require.NoError(t, app.DeleteNote("archive/old/ideas2"))
	require.NoDirExists(t, filepath.Join(dir, "archive"))
}

func TestNestedSearch(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	app := use(New(dir))(t)

	use(app.CreateNote("docs/readme", "searchable needle here"))(t)
	res := use(app.Search("needle", SortScore, OrderNone, 0))(t)
	require.Len(t, res, 1)
	require.Equal(t, "docs/readme", res[0].Title)
}
