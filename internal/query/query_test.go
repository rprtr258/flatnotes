package query

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDocumentation(t *testing.T) {
	t.Parallel()
	samples := regexp.MustCompile("(?s)```query\n(.*?)\n```").FindAllStringSubmatch(Docs, -1)
	require.GreaterOrEqual(t, len(samples), 5)
	for _, sample := range samples {
		_, err := Run(sample[1], nil, "Dashboard")
		require.NoError(t, err, sample[1])
	}
}

func TestNotes(t *testing.T) {
	t.Parallel()
	tables := map[string][]row{"notes": {
		{"title": "A", "tags": []string{"project"}, "meta": row{"book-rating": 9, "owner": "Ира"}, "modified": "2026-01-01T00:00:00Z"},
		{"title": "B", "tags": []string{"myproject", "book"}, "meta": row{"book-rating": 5}, "modified": "2026-01-01T00:00:00.1Z"},
		{"title": "C", "tags": []string{}, "meta": row{"book-rating": "unknown"}},
	}}
	for text, want := range map[string]string{
		`from notes where tags like "pro|project"`:                                             "A",
		`from notes where tags like ".*project.*" sort modified desc`:                          "BA",
		`from notes where meta["book-rating"] > 6 and meta.owner like "И.."`:                   "A",
		`from notes where meta.owner = null`:                                                   "BC",
		`from notes where title != current.title and (tags like "book" or meta.owner != null)`: "B",
		`from notes where title = "A" or title = "B" and false`:                                "A",
		`from notes sort modified desc limit 2`:                                                "BA",
	} {
		r, err := Run(text, tables, "A")
		require.NoError(t, err, text)
		var got string
		for _, item := range r.Groups[0].Rows {
			got += item["title"].(string)
		}
		require.Equal(t, want, got, text)
	}
	_, err := Run("from notes where title = current.title", tables, "")
	require.ErrorContains(t, err, "--note")
}

func TestTasks(t *testing.T) {
	t.Parallel()
	tables := map[string][]row{"tasks": {
		{"note": "Z", "line": 2, "done": false},
		{"note": "A", "line": 4, "done": true},
		{"note": "A", "line": 5, "done": false, "_revision": "one"},
	}}
	r, err := Run("from tasks where not done group by note", tables, "")
	require.NoError(t, err)
	require.Equal(t, "tasks", r.View)
	require.Len(t, r.Groups, 2)
	require.Equal(t, "A", r.Groups[0].Key)
	require.Equal(t, "one", r.Groups[0].Rows[0]["_revision"])
	r, err = Run("from tasks limit 2 group by note view count", tables, "")
	require.NoError(t, err)
	require.Len(t, r.Groups, 1)
	require.Equal(t, 2, r.Groups[0].Rows[0]["count"])
	r, err = Run("from tasks select note, line", tables, "")
	require.NoError(t, err)
	require.Equal(t, "table", r.View)
	require.Equal(t, row{"note": "A", "line": 4}, r.Groups[0].Rows[0])
}

func TestValidation(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"", "notes", "from pages", "from tasks where done = 1", "from tags where count like \".\"", "from notes limit -1", "from links view tasks", "from tasks select note view tasks", "from notes where title like \"[\"", "from notes select meta.", "from notes where (true", "from notes limit 2 junk", "from notes where title like current.title", strings.Repeat("x", 16385)} {
		require.Error(t, Validate(text), text)
	}
	err := Validate("from notes\nwhere titl = 2")
	var problem *Error
	require.True(t, errors.As(err, &problem))
	require.Equal(t, 2, problem.Line)
	require.Equal(t, 7, problem.Column)
	require.Contains(t, problem.Message, "title")
}

func TestOutputCap(t *testing.T) {
	t.Parallel()
	tables := map[string][]row{"tags": make([]row, maxRows+10)}
	r, err := Run("from tags", tables, "")
	require.NoError(t, err)
	require.True(t, r.Truncated)
	require.Len(t, r.Groups[0].Rows, maxRows)
	r, err = Run("from tags view count", tables, "")
	require.NoError(t, err)
	require.False(t, r.Truncated)
	require.Equal(t, maxRows+10, r.Groups[0].Rows[0]["count"])
}
