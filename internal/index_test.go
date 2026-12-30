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
