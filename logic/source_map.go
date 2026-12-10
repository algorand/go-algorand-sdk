package logic

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// SourceMap provides a mapping of the source to assembled program
type SourceMap struct {
	Version    int      `json:"version"`
	File       string   `json:"file,omitempty"`
	SourceRoot string   `json:"sourceRoot,omitempty"`
	Sources    []string `json:"sources"`
	Names      []string `json:"names"`
	Mappings   string   `json:"mappings"`
	// Decoded mapping results
	LineToPc map[int][]int
	PcToLine map[int]int
	// PcToLocation holds the source location of every pc that has a mapping
	// segment. Unlike PcToLine, it names the source file and column, so it
	// also covers programs assembled from several files.
	PcToLocation map[int]SourceLocation
}

// SourceLocation is a position in one of a source map's sources. Line and
// Column are zero based, as in the source map format.
type SourceLocation struct {
	// SourceIndex indexes SourceMap.Sources.
	SourceIndex int
	Source      string
	Line        int
	Column      int
}

// PcLocation is a pc and the source column it was assembled from.
type PcLocation struct {
	Pc     int
	Column int
}

// DecodeSourceMap decodes a source map
func DecodeSourceMap(ism map[string]interface{}) (SourceMap, error) {
	var sm SourceMap

	buff, err := json.Marshal(ism)
	if err != nil {
		return sm, err
	}

	err = json.Unmarshal(buff, &sm)
	if err != nil {
		return sm, err
	}

	if sm.Version != 3 {
		return sm, fmt.Errorf("only version 3 is supported")
	}

	if sm.Mappings == "" {
		return sm, fmt.Errorf("no mappings defined")
	}

	sm.PcToLine = map[int]int{}
	sm.LineToPc = map[int][]int{}
	sm.PcToLocation = map[int]SourceLocation{}

	// The source index, line and column of each segment are relative to the
	// previous segment, across the whole mapping.
	var sourceIndex, sourceLine, sourceColumn int
	for pc, line := range strings.Split(sm.Mappings, ";") {
		for i, segment := range strings.Split(line, ",") {
			vals := decodeSourceMapLine(segment)
			if len(vals) < 4 {
				continue // no source position for this segment
			}
			sourceIndex += vals[1]
			sourceLine += vals[2]
			sourceColumn += vals[3]
			if i > 0 {
				continue // a pc maps to where its first segment starts
			}
			if sourceIndex < 0 || sourceIndex >= len(sm.Sources) {
				return sm, fmt.Errorf("pc %d maps to source %d, but there are %d sources", pc, sourceIndex, len(sm.Sources))
			}
			sm.PcToLocation[pc] = SourceLocation{
				SourceIndex: sourceIndex,
				Source:      sm.Sources[sourceIndex],
				Line:        sourceLine,
				Column:      sourceColumn,
			}
		}
	}

	lastLine := 0
	for idx, chunk := range strings.Split(sm.Mappings, ";") {
		vals := decodeSourceMapLine(chunk)
		// If the vals length >= 3 the lineDelta
		if len(vals) >= 3 {
			lastLine = lastLine + vals[2] // Add the line delta
		}

		if _, ok := sm.LineToPc[lastLine]; !ok {
			sm.LineToPc[lastLine] = []int{}
		}

		sm.LineToPc[lastLine] = append(sm.LineToPc[lastLine], idx)
		sm.PcToLine[idx] = lastLine
	}

	return sm, nil
}

// GetLineForPc returns the line number for the given pc
func (s *SourceMap) GetLineForPc(pc int) (int, bool) {
	line, ok := s.PcToLine[pc]
	return line, ok
}

// GetPcsForLine returns the program counter for the given line
func (s *SourceMap) GetPcsForLine(line int) []int {
	return s.LineToPc[line]
}

// GetPcs returns, in ascending order, every pc that maps to a source location.
func (s *SourceMap) GetPcs() []int {
	pcs := make([]int, 0, len(s.PcToLocation))
	for pc := range s.PcToLocation {
		pcs = append(pcs, pc)
	}
	sort.Ints(pcs)
	return pcs
}

// GetLocationForPc returns the source location the given pc was assembled from.
func (s *SourceMap) GetLocationForPc(pc int) (SourceLocation, bool) {
	loc, ok := s.PcToLocation[pc]
	return loc, ok
}

// GetPcsForSourceLine returns, in ascending pc order, the pcs assembled from
// the given zero-based line of the named source, with the column of each.
func (s *SourceMap) GetPcsForSourceLine(source string, line int) []PcLocation {
	var pcs []PcLocation
	for _, pc := range s.GetPcs() {
		loc := s.PcToLocation[pc]
		if loc.Source == source && loc.Line == line {
			pcs = append(pcs, PcLocation{Pc: pc, Column: loc.Column})
		}
	}
	return pcs
}

const (
	// consts used for vlq encoding/decoding
	b64table     string = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	vlqShiftSize        = 5
	vlqFlag             = 1 << vlqShiftSize
	vlqMask             = vlqFlag - 1
)

func decodeSourceMapLine(vlq string) []int {

	var (
		results      []int
		value, shift int
	)

	for i := 0; i < len(vlq); i++ {
		digit := strings.Index(b64table, string(vlq[i]))

		value |= (digit & int(vlqMask)) << shift

		if digit&vlqFlag > 0 {
			shift += vlqShiftSize
			continue
		}

		if value&1 > 0 {
			value = (value >> 1) * -1
		} else {
			value = value >> 1
		}

		results = append(results, value)

		// Reset
		value, shift = 0, 0
	}

	return results
}
