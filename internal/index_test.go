package internal

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSearchTracksFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "note.md")
	require.NoError(t, os.WriteFile(path, []byte("apple"), 0o600))
	app := use(New(dir))(t)
	search := func(term string) []SearchResultModel {
		t.Helper()
		return use(app.Search(term, SortScore, OrderDesc, 0))(t)
	}
	require.Len(t, search("apple"), 1)
	require.NoError(t, os.WriteFile(path, []byte("orange"), 0o600))
	modified := app.Notes["note"].Modtime.Add(time.Minute)
	require.NoError(t, os.Chtimes(path, modified, modified))
	require.Len(t, search("orange"), 1)
	require.Empty(t, search("apple"))
	require.NoError(t, os.Remove(path))
	require.Empty(t, search("orange"))
	require.Empty(t, search("*"))
}

func TestExternalDirectoryChanges(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	app := use(New(dir))(t)
	defer app.Close()
	sub := filepath.Join(dir, "sub")
	require.NoError(t, os.Mkdir(sub, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(sub, "a.md"), []byte("#outside\n- [ ] work"), 0o600))
	require.Equal(t, []string{"outside"}, use(app.GetTags())(t))
	require.NoError(t, os.Rename(sub, filepath.Join(dir, "moved")))
	todos := use(app.GetTodos())(t)
	require.Len(t, todos, 1)
	require.Equal(t, "moved/a", todos[0].Title)
	require.NoError(t, os.RemoveAll(filepath.Join(dir, "moved")))
	require.Empty(t, use(app.GetTags())(t))
}

func TestReconcileMissedWrite(t *testing.T) {
	t.Parallel()
	app := use(New(t.TempDir()))(t)
	defer app.Close()
	use(app.CreateNote("note", "old"))(t)
	stamp := app.Notes["note"].Modtime
	path := filepath.Join(app.Dir, "note.md")
	require.NoError(t, os.WriteFile(path, []byte("new"), 0o600))
	require.NoError(t, os.Chtimes(path, stamp, stamp))
	// Expire the deadline so reconciliation bypasses queued events.
	app.reconcileAt = time.Time{}
	require.Len(t, use(app.Search("new", SortScore, OrderDesc, 0))(t), 1)
	require.Empty(t, use(app.Search("old", SortScore, OrderDesc, 0))(t))
}
