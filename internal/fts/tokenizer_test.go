package fts

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTokenByteOffsets(t *testing.T) {
	t.Parallel()
	require.Empty(t, tokenize("").Slice())
	require.Equal(t, []Term{{Term: "猫", I: 0, J: 3}, {Term: "cat2", I: 5, J: 9}}, tokenize("猫, cat2").Slice())
}
