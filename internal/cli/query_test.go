package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestQuery(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "Book.md"), []byte("#project"), 0o600))
	var out, stderr bytes.Buffer
	run := func(q string) error {
		out.Reset()
		return Query(t.Context(), []string{q, "--dir", dir, "--format", "json"}, &out, &stderr)
	}
	require.NoError(t, run(`from notes where tags like ".*proj.*" select title`))
	require.Contains(t, out.String(), `"title":"Book"`)
	require.Error(t, run("from unknown"))
	require.Error(t, run("from notes where title = current.title"))
	out.Reset()
	require.NoError(t, Query(t.Context(), []string{"from notes where title = current.title", "--dir", dir, "--note", "Book"}, &out, &stderr))
	require.Contains(t, out.String(), "Book")
}

func TestCheck(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "Work.md")
	require.NoError(t, os.WriteFile(path, []byte("[missing](lost.md)"), 0o600))
	var out, stderr bytes.Buffer
	require.Error(t, Check(t.Context(), []string{dir}, &out, &stderr))
	require.NoError(t, Check(t.Context(), []string{"--dir", dir}, &out, &stderr))
	require.Contains(t, out.String(), "broken-note")
	require.Error(t, Check(t.Context(), []string{"--external", "--dir", dir}, &out, &stderr))
	require.NoError(t, os.WriteFile(path, []byte("~~~query\nfrom invalid\n~~~"), 0o600))
	out.Reset()
	require.NoError(t, Check(t.Context(), []string{"--dir", dir}, &out, &stderr))
	require.NotContains(t, out.String(), "broken-note")
	require.Contains(t, out.String(), "invalid-query")
}
