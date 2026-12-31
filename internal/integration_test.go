package internal

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func useApp(t *testing.T) *App {
	t.Helper()
	return use(New(t.TempDir()))(t)
}

func useNote(t *testing.T, a *App, title, content string) string {
	t.Helper()
	use(a.CreateNote(title, content))(t)
	return filepath.Join(a.Dir, title+".md")
}

func searchNotes(t *testing.T, a *App, query string) []SearchResultModel {
	t.Helper()
	return use(a.Search(query, SortScore, OrderNone, 0))(t)
}

func TestRenameConflictPreservesBothNotes(t *testing.T) {
	t.Parallel()
	a := useApp(t)
	useNote(t, a, "A", "one")
	useNote(t, a, "sub/B", "two")
	_, err := a.UpdateNote("A", NotePatchModel{NewTitle: new("sub/B"), NewContent: new("three")})
	require.ErrorIs(t, err, ErrTitleExists)
	require.Equal(t, "one", use(a.GetNote("A"))(t).Content)
	require.Equal(t, "two", use(a.GetNote("sub/B"))(t).Content)
}

func TestSaveReplacesFileAtomically(t *testing.T) {
	t.Parallel()
	a := useApp(t)
	path := useNote(t, a, "A", "before")
	require.NoError(t, os.Chmod(path, 0o600))
	// A reader holding the previous inode must still see the complete old version.
	old := use(os.Open(path))(t)
	defer old.Close()
	use(a.UpdateNote("A", NotePatchModel{NewTitle: new("A"), NewContent: new("after")}))(t)
	require.False(t, os.SameFile(use(old.Stat())(t), use(os.Stat(path))(t)))
	require.Equal(t, os.FileMode(0o600), use(os.Stat(path))(t).Mode().Perm())
	require.Equal(t, "after", use(a.GetNote("A"))(t).Content)
}

func TestConcurrentIndexRefresh(t *testing.T) {
	t.Parallel()
	a := useApp(t)
	useNote(t, a, "A", "#todo\n- [ ] task")
	var wg sync.WaitGroup
	wg.Go(func() {
		tags, err := a.GetTags()
		if err != nil || len(tags) != 1 {
			t.Errorf("tags %v, %v", tags, err)
		}
	})
	wg.Go(func() {
		todos, err := a.GetTodos()
		if err != nil || len(todos) != 1 {
			t.Errorf("todos %v, %v", todos, err)
		}
	})
	wg.Wait()
}

func TestSearchReplacesOldTerms(t *testing.T) {
	t.Parallel()
	a := useApp(t)
	path := useNote(t, a, "A", "cactus #old")
	searchNotes(t, a, "cactus")
	require.NoError(t, os.WriteFile(path, []byte("river #new"), 0o600))
	now := time.Now().Add(time.Second)
	require.NoError(t, os.Chtimes(path, now, now))
	require.Len(t, searchNotes(t, a, "river"), 1)
	require.Empty(t, searchNotes(t, a, "cactus"))
	require.Empty(t, searchNotes(t, a, "#old"))
}

func TestTagFiltersAndUnicodeHighlights(t *testing.T) {
	t.Parallel()
	a := useApp(t)
	useNote(t, a, "A", "Привет <b>мир</b> #Дом #Работа #go")
	useNote(t, a, "B", "Дом #работа")
	require.ElementsMatch(t, []string{"дом", "работа", "go"}, use(a.GetTags())(t))
	res := searchNotes(t, a, "#дом #работа")
	require.Len(t, res, 1)
	require.ElementsMatch(t, []string{"дом", "работа"}, res[0].TagMatches)
	require.Equal(t, []string{"go", "дом", "работа"}, res[0].Tags)
	res = searchNotes(t, a, "привет #дом")
	require.Len(t, res, 1)
	require.NotNil(t, res[0].ContentHighlights)
	require.Contains(t, *res[0].ContentHighlights, `<b class="match term0">Привет</b>`)
	require.Contains(t, *res[0].ContentHighlights, "&lt;b&gt;мир")
	require.Empty(t, searchNotes(t, a, "missing #дом"))
}

func TestSearchSortBeforeLimit(t *testing.T) {
	t.Parallel()
	a := useApp(t)
	for i, title := range []string{"A", "C", "B"} {
		path := useNote(t, a, title, "text")
		stamp := time.Unix(int64(i+1), 0)
		require.NoError(t, os.Chtimes(path, stamp, stamp))
	}
	for _, tc := range []struct {
		sort  Sort
		order Order
		want  string
	}{
		{SortTitle, OrderAsc, "A"},
		{SortTitle, OrderDesc, "C"},
		{SortLastModified, OrderAsc, "A"},
		{SortLastModified, OrderDesc, "B"},
	} {
		res := use(a.Search("*", tc.sort, tc.order, 1))(t)
		require.Len(t, res, 1)
		require.Equal(t, tc.want, res[0].Title)
	}
}

func TestConcurrentRenamesNeverOverwrite(t *testing.T) {
	t.Parallel()
	a := useApp(t)
	b := use(New(a.Dir))(t)
	useNote(t, a, "A", "A")
	useNote(t, b, "B", "B")
	var wg sync.WaitGroup
	var first, second error
	wg.Go(func() { _, first = a.UpdateNote("A", NotePatchModel{NewTitle: new("target")}) })
	wg.Go(func() { _, second = b.UpdateNote("B", NotePatchModel{NewTitle: new("target")}) })
	wg.Wait()
	winner := use(a.GetNote("target"))(t).Content
	if winner == "A" {
		require.NoError(t, first)
		require.ErrorIs(t, second, ErrTitleExists)
		require.Equal(t, "B", use(a.GetNote("B"))(t).Content)
	} else {
		require.Equal(t, "B", winner)
		require.NoError(t, second)
		require.ErrorIs(t, first, ErrTitleExists)
		require.Equal(t, "A", use(a.GetNote("A"))(t).Content)
	}
}

func TestContentOnlyUpdateRefreshesIndex(t *testing.T) {
	t.Parallel()
	a := useApp(t)
	useNote(t, a, "note", "before")
	require.Len(t, searchNotes(t, a, "before"), 1)
	use(a.UpdateNote("note", NotePatchModel{NewContent: new("after")}))(t)
	require.Empty(t, searchNotes(t, a, "before"))
	require.Len(t, searchNotes(t, a, "after"), 1)
}

func TestSearchWordPrefixes(t *testing.T) {
	t.Parallel()
	a := useApp(t)
	useNote(t, a, "Aboba", "aboba running")
	useNote(t, a, "Other", "caboba")
	for _, query := range []string{"abob", "ABOBA", "runn", "run"} {
		hits := searchNotes(t, a, query)
		require.Len(t, hits, 1, query)
		require.Equal(t, "Aboba", hits[0].Title)
		require.NotNil(t, hits[0].ContentHighlights)
	}
	require.NotNil(t, searchNotes(t, a, "abob")[0].TitleHighlights)
}
