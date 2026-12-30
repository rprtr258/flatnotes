package fts

import (
	"testing"

	"github.com/stretchr/testify/require"
)

type testDocument struct{ id, content string }

func (d testDocument) ID() string { return d.id }
func (d testDocument) Fields() map[string]DocumentField {
	return map[string]DocumentField{"body": {Content: d.content, Weight: 1}}
}

func TestIndexDelete(t *testing.T) {
	t.Parallel()
	idx := NewIndex[testDocument]()
	idx.Add(testDocument{"first", "glass plate"}, testDocument{"second", "glass"})
	require.Len(t, idx.Search("glass", nil), 2)
	idx.Delete("first")
	require.Empty(t, idx.Search("plate", nil))
	hits := idx.Search("glass", nil)
	require.Len(t, hits, 1)
	require.Equal(t, "second", hits[0].ID)
	require.Equal(t, 1.0, hits[0].Score)
}
