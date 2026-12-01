package render

import (
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"

	"github.com/oxenmentalist/king-of-fountains/internal/fountain"
)

// Outline entries remain separate from printable markup. Parent indexes always
// precede children, so even deeply nested author sections can be walked linearly.
type outlineEntry struct {
	ID     string `json:"id"`
	Key    string `json:"key"`
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	Number string `json:"number,omitempty"`
	Line   int    `json:"line"`
	Parent int    `json:"parent"`
	Depth  int    `json:"depth"`
}

func outline(doc *fountain.Document) []outlineEntry {
	entries := make([]outlineEntry, 0)
	type section struct{ index, depth int }
	var sections []section
	occurrences := make(map[string]int)
	for _, block := range doc.Blocks {
		if block.Kind != "scene" && block.Kind != "section" {
			continue
		}
		depth, _ := strconv.Atoi(block.Meta["depth"])
		if block.Kind == "section" {
			for len(sections) > 0 && sections[len(sections)-1].depth >= depth {
				sections = sections[:len(sections)-1]
			}
		}
		parent := -1
		if len(sections) > 0 {
			parent = sections[len(sections)-1].index
		}
		title := block.Text
		if len(block.Inlines) > 0 {
			var text strings.Builder
			outlineText(&text, block.Inlines)
			title = text.String()
		}
		fingerprint := fmt.Sprintf("%x", sha256.Sum256([]byte(block.Kind+"\x00"+title)))
		key := fingerprint + ":" + strconv.Itoa(occurrences[fingerprint])
		occurrences[fingerprint]++
		entries = append(entries, outlineEntry{ID: block.ID, Key: key, Kind: block.Kind, Title: title, Number: block.Meta["number"], Line: doc.Location(block.Span.Start).Line, Parent: parent, Depth: len(sections)})
		if block.Kind == "section" {
			sections = append(sections, section{len(entries) - 1, depth})
		}
	}
	return entries
}

func outlineText(text *strings.Builder, inlines []fountain.Inline) {
	for _, in := range inlines {
		if in.Kind == "note" {
			continue
		}
		if len(in.Children) > 0 {
			outlineText(text, in.Children)
		} else {
			text.WriteString(in.Text)
		}
	}
}
