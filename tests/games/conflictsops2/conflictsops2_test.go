package conflictsops2_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/renwspy/internal/games/conflictsops2"
)

func TestRequestReason(t *testing.T) {
	require.Equal(t, "    ", conflictsops2.RequestReason(""))
	require.Equal(t, "aa    ", conflictsops2.RequestReason("aa"))
	require.Equal(t, "let me in    ", conflictsops2.RequestReason("let me in"))

	long := conflictsops2.RequestReason(strings.Repeat("x", 600))
	require.Equal(t, strings.Repeat("x", conflictsops2.MaxReason)+"    ", long, "the copy fits the client's buffer")

	multi := conflictsops2.RequestReason(strings.Repeat("x", conflictsops2.MaxReason-1) + "é")
	require.True(t, utf8.ValidString(multi), "a cut never splits a character")
	require.Equal(t, conflictsops2.MaxReason-1+len("    "), len(multi))
}
