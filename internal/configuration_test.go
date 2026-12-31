package internal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestConfigLifecycle(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	app, err := New(dir)
	require.NoError(t, err)
	defer app.Close()
	const valid = "~~~yaml config\nui: {theme: dark}\n~~~"
	invalid := "~~~yaml config\nui: {theme: nope}\n~~~"
	name := "CONFIG"
	_, err = app.CreateNote("Folder/CONFIG", invalid)
	require.NoError(t, err)
	_, err = app.UpdateNote("Folder/CONFIG", NotePatchModel{NewTitle: &name})
	require.ErrorAs(t, err, new(*InvalidConfig))
	_, err = app.CreateNote(name, valid)
	require.NoError(t, err)
	resolved, err := app.GetNote(".meta/CONFIG.resolved")
	require.NoError(t, err)
	require.Contains(t, resolved.Content, "# [CONFIG.md:2](/note/CONFIG#L2)\n    theme: dark")
	require.NotContains(t, resolved.Content, "## Sources")
	require.Equal(t, 1, strings.Count(resolved.Content, "/note/CONFIG#"))
	_, err = app.UpdateNote(name, NotePatchModel{NewContent: &invalid})
	require.ErrorAs(t, err, new(*InvalidConfig))
	n, err := app.GetNote(name)
	require.NoError(t, err)
	require.Equal(t, valid, n.Content)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "CONFIG.md"), []byte(invalid), 0o600))
	state := app.Configuration()
	require.Equal(t, "dark", state.Settings.UI.Theme)
	require.Equal(t, "previous", state.Fallback)
	restarted, err := New(dir)
	require.NoError(t, err)
	defer restarted.Close()
	require.Equal(t, "defaults", restarted.Configuration().Fallback)
	require.Equal(t, "auto", restarted.Configuration().Settings.UI.Theme)
	require.NoError(t, app.DeleteNote(name))
	require.Equal(t, "auto", app.Configuration().Settings.UI.Theme)
	require.Empty(t, app.Configuration().Issues)
}

func TestVirtualNotes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".meta/docs"), 0o700))
	path := filepath.Join(dir, ".meta/docs/CONFIG.md")
	require.NoError(t, os.WriteFile(path, []byte("existing"), 0o600))
	app, err := New(dir)
	require.NoError(t, err)
	defer app.Close()
	require.Empty(t, app.Notes)
	for _, name := range []string{".meta/CHEATSHEET", ".meta/docs/CONFIG", ".meta/docs/index", ".meta/CONFIG.resolved"} {
		doc, err := app.GetNote(name)
		require.NoError(t, err)
		require.NotContains(t, doc.Content, "existing")
		_, err = app.CreateNote(name, "replace")
		require.ErrorIs(t, err, ErrTitleInvalid)
		_, err = app.UpdateNote(name, NotePatchModel{})
		require.ErrorIs(t, err, ErrTitleInvalid)
		require.ErrorIs(t, app.DeleteNote(name), ErrTitleInvalid)
	}
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "existing", string(data))
}

func TestTagIndex(t *testing.T) {
	t.Parallel()
	app, err := New(t.TempDir())
	require.NoError(t, err)
	defer app.Close()
	_, err = app.CreateNote("A note", "---\ntags: [Work, Дом]\n---\n#work #Work `#ignored`")
	require.NoError(t, err)
	_, err = app.CreateNote("B/Page", "#work")
	require.NoError(t, err)
	index, err := app.GetNote(".meta/TAGS")
	require.NoError(t, err)
	require.Equal(t, "# work\n\n- [A note](/note/A%20note)\n- [B/Page](/note/B/Page)\n\n# дом\n\n- [A note](/note/A%20note)\n", index.Content)
}
