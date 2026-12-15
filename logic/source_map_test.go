package logic

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecodeSourceMapMultipleSegments(t *testing.T) {
	sm, err := DecodeSourceMap(map[string]interface{}{
		"version":  3,
		"sources":  []string{"main.teal"},
		"mappings": "AAAA,CAEA;AAAA",
	})
	require.NoError(t, err)

	// PC 0 uses its first segment, but its second segment moves the
	// relative source line to 2 for the next mapped PC.
	for pc, wantLine := range []int{0, 2} {
		line, ok := sm.GetLineForPc(pc)
		require.True(t, ok)
		assert.Equal(t, wantLine, line)
		loc, ok := sm.GetLocationForPc(pc)
		require.True(t, ok)
		assert.Equal(t, SourceLocation{Source: "main.teal", Line: wantLine}, loc)
		assert.Equal(t, []int{pc}, sm.GetPcsForLine(wantLine))
		assert.Equal(t, []PcLocation{{Pc: pc}}, sm.GetPcsForSourceLine("main.teal", wantLine))
	}
}

func TestDecodeSourceMapFillsLegacyLinesForUnmappedPCs(t *testing.T) {
	sm, err := DecodeSourceMap(map[string]interface{}{
		"version":  3,
		"sources":  []string{"main.teal"},
		"mappings": ";AAEA;A;;AAAA;",
	})
	require.NoError(t, err)

	for pc, wantLine := range []int{0, 2, 2, 2, 2, 2} {
		line, ok := sm.GetLineForPc(pc)
		require.True(t, ok)
		assert.Equal(t, wantLine, line)
	}
	assert.Equal(t, []int{0}, sm.GetPcsForLine(0))
	assert.Equal(t, []int{1, 2, 3, 4, 5}, sm.GetPcsForLine(2))
	assert.Equal(t, []int{1, 4}, sm.GetPcs())
	assert.Equal(t, []PcLocation{{Pc: 1}, {Pc: 4}}, sm.GetPcsForSourceLine("main.teal", 2))
}
