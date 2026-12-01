// Package fountain parses the Fountain screenplay format without changing source bytes.
package fountain

import (
	"sort"
	"unicode/utf8"
)

const MaxBytes = 8 << 20
const MaxLines = 150000
const MaxNodes = 150000

// Range addresses the original UTF-8 input, including any BOM and CRLF bytes.
// Start is inclusive and End exclusive. All offsets are byte offsets, not UTF-16.
type Range struct {
	Start int `json:"start"`
	End   int `json:"end"`
}
type Position struct {
	Line   int `json:"line"`
	Column int `json:"column"`
}
type Inline struct {
	Kind     string   `json:"kind"`
	Text     string   `json:"text,omitempty"`
	Span     Range    `json:"span"`
	Children []Inline `json:"children,omitempty"`
}
type Block struct {
	ID       string            `json:"id"`
	Kind     string            `json:"kind"`
	Text     string            `json:"text,omitempty"`
	Span     Range             `json:"span"`
	Inlines  []Inline          `json:"inlines,omitempty"`
	Children []Block           `json:"children,omitempty"`
	Meta     map[string]string `json:"meta,omitempty"`
}
type Issue struct {
	Code       string `json:"code"`
	Severity   string `json:"severity"`
	Message    string `json:"message"`
	Suggestion string `json:"suggestion"`
	BlockID    string `json:"blockId"`
	Range      Range  `json:"range"`
}
type Document struct {
	Source         string  `json:"source"`
	Blocks         []Block `json:"blocks"`
	Issues         []Issue `json:"issues"`
	lineStarts     []int
	displayOffsets map[string]map[int]int
}

// Location returns one-based Unicode scalar coordinates. A tab is one scalar.
func (d *Document) Location(offset int) Position {
	if offset < 0 {
		offset = 0
	}
	if offset > len(d.Source) {
		offset = len(d.Source)
	}
	starts := d.lineStarts
	if len(starts) == 0 {
		starts = originalLineStarts(d.Source)
	}
	line := sort.Search(len(starts), func(i int) bool { return starts[i] > offset }) - 1
	if line < 0 {
		line = 0
	}
	start := starts[line]
	if line == 0 && len(d.Source) >= 3 && d.Source[:3] == "\xef\xbb\xbf" && offset >= 3 {
		start = 3
	}
	return Position{line + 1, utf8.RuneCountInString(d.Source[start:offset]) + 1}
}

// SourceLine returns the original line content without the newline or initial BOM.
func (d *Document) SourceLine(line int) string {
	starts := d.lineStarts
	if len(starts) == 0 {
		starts = originalLineStarts(d.Source)
	}
	if line < 1 || line > len(starts) {
		return ""
	}
	start, end := starts[line-1], len(d.Source)
	if line < len(starts) {
		end = starts[line]
	}
	for end > start && (d.Source[end-1] == '\r' || d.Source[end-1] == '\n') {
		end--
	}
	if line == 1 && end-start >= 3 && d.Source[start:start+3] == "\xef\xbb\xbf" {
		start += 3
	}
	return d.Source[start:end]
}
func originalLineStarts(s string) []int {
	a := []int{0}
	for i := 0; i < len(s); i++ {
		if s[i] == '\r' {
			if i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			a = append(a, i+1)
		} else if s[i] == '\n' {
			a = append(a, i+1)
		}
	}
	return a
}

// DisplayOffset returns a UTF-16 offset into a diagnostic's related visible
// leaf block. Only diagnostic Range.Start and Range.End boundaries are cached;
// false means this is not a known diagnostic boundary for the requested block.
// Markup that does not render maps to the nearest visible insertion boundary.
func (d *Document) DisplayOffset(blockID string, originalByte int) (int, bool) {
	value, ok := d.displayOffsets[blockID][originalByte]
	return value, ok
}
