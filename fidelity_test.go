package vdf

import (
	"errors"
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

type failAfter struct {
	s    string
	n, i int
}

func (f *failAfter) Read(p []byte) (int, error) {
	if f.i >= f.n {
		return 0, errors.New("disk error")
	}
	p[0] = f.s[f.i]
	f.i++

	return 1, nil
}

func TestParse_ReadErrorSurfaces(t *testing.T) {
	for _, n := range []int{12, 8, 1, 14} {
		_, err := NewParser(&failAfter{s: `"a"{ "k" "v" "z" "w" }`, n: n}).Parse()
		require.ErrorContains(t, err, "disk error")
	}
}

func TestParse_SkipsUTF8BOM(t *testing.T) {
	got, err := NewParser(strings.NewReader("\ufeff\"a\"\n{\n\"k\" \"v\"\n}")).Parse()
	require.NoError(t, err)
	require.Equal(t, map[string]any{"a": map[string]any{"k": "v"}}, got)
}
