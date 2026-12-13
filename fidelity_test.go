package vdf

import (
	"runtime/debug"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Recursion would hit the stack limit, a fatal error no caller can recover from, so nesting depth must cost heap only.
func TestParse_DeepNestingStaysOffTheStack(t *testing.T) {
	defer debug.SetMaxStack(debug.SetMaxStack(256 << 10))

	const depth = 20000
	section := strings.Repeat(`"s"{`, depth) + strings.Repeat(`}`, depth)
	got, err := NewParser(strings.NewReader(`"a"{` + section + section + `}`)).Parse()
	require.NoError(t, err)
	require.NotNil(t, got)
}

func TestParse_ManyCommentLinesStayOffTheStack(t *testing.T) {
	defer debug.SetMaxStack(debug.SetMaxStack(256 << 10))

	got, err := NewParser(strings.NewReader(`"a"{` + strings.Repeat("//\n", 20000) + `"k" "v"}`)).Parse()
	require.NoError(t, err)
	require.Equal(t, map[string]any{"a": map[string]any{"k": "v"}}, got)
}
