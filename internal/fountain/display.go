package fountain

import (
	"sort"
	"unicode/utf16"
	"unicode/utf8"
)

// cacheDisplayOffsets consumes temporary mapped text once per affected leaf.
// Only the requested diagnostic boundaries survive in Document; no per-byte
// source map or screenplay duplicate is retained after Parse returns.
func (p *parser) cacheDisplayOffsets(leaves []Block) {
	targets := make(map[string][]int)
	for _, issue := range p.doc.Issues {
		targets[issue.BlockID] = append(targets[issue.BlockID], issue.Range.Start, issue.Range.End)
	}
	p.doc.displayOffsets = make(map[string]map[int]int, len(targets))
	for _, block := range leaves {
		wanted := targets[block.ID]
		if len(wanted) == 0 {
			continue
		}
		sort.Ints(wanted)
		m, ok := p.displayMapped[block.ID]
		if !ok {
			continue
		}
		result := make(map[int]int, len(wanted))
		at, units := 0, 0
		record := func(original int) {
			for at < len(wanted) && wanted[at] <= original {
				result[wanted[at]] = units
				at++
			}
		}
		var walk func([]Inline)
		walk = func(inlines []Inline) {
			for _, in := range inlines {
				if in.Kind == "note" {
					continue
				}
				if len(in.Children) > 0 {
					walk(in.Children)
					continue
				}
				start := sort.SearchInts(m.offsets, p.normOffset(in.Span.Start))
				end := sort.SearchInts(m.offsets, p.normOffset(in.Span.End))
				if start > len(m.text) || end > len(m.text) {
					continue
				}
				raw := m.text[start:end]
				// Escaped punctuation occupies two source characters and one display
				// character. Other text leaves preserve Unicode and expand a tab to four.
				if len(raw) == 2 && raw[0] == '\\' && isEscape(raw[1]) && in.Text == raw[1:] {
					record(in.Span.Start)
					record(p.offsets[m.offsets[start+1]])
					units++
					continue
				}
				for index := start; index < end; {
					record(p.offsets[m.offsets[index]])
					r, size := utf8.DecodeRuneInString(m.text[index:end])
					if r == '\t' {
						units += 4
					} else {
						units += utf16.RuneLen(r)
					}
					index += size
				}
			}
		}
		walk(block.Inlines)
		for at < len(wanted) {
			result[wanted[at]] = units
			at++
		}
		p.doc.displayOffsets[block.ID] = result
	}
	p.displayMapped = nil
}
