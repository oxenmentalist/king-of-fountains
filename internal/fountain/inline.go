package fountain

import (
	"errors"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// mapped carries a normalized text fragment and its original normalized offsets.
// Its final offset is the exclusive boundary, so slices preserve source ranges.
type mapped struct {
	text    string
	offsets []int
}

func (m mapped) slice(a, b int) mapped {
	if m.offsets == nil {
		return mapped{}
	}
	return mapped{text: m.text[a:b], offsets: m.offsets[a : b+1]}
}
func trimMapped(m mapped) mapped {
	a := len(m.text) - len(strings.TrimLeft(m.text, " \t"))
	b := len(strings.TrimRight(m.text, " \t"))
	if b < a {
		b = a
	}
	return m.slice(a, b)
}

// joinMetadata keeps the historical omission of empty metadata values while
// appending each text byte and source offset at most once.
func joinMetadata(parts []mapped) mapped {
	var text strings.Builder
	var offsets []int
	last := 0
	for _, part := range parts {
		if part.text == "" {
			continue
		}
		if text.Len() > 0 {
			text.WriteByte('\n')
			offsets = append(offsets, last)
		}
		text.WriteString(part.text)
		offsets = append(offsets, part.offsets[:len(part.text)]...)
		last = part.offsets[len(part.text)]
	}
	if text.Len() == 0 {
		return mapped{}
	}
	offsets = append(offsets, last)
	return mapped{text.String(), offsets}
}

func (p *parser) identity(a, b int) []int {
	m := make([]int, b-a+1)
	for i := range m {
		m[i] = a + i
	}
	return m
}
func (p *parser) visible(a, b int) mapped {
	var s strings.Builder
	offsets := make([]int, 0, b-a+1)
	cursor := a
	first := sort.Search(len(p.hidden), func(i int) bool { return p.hidden[i].end > cursor })
	for _, h := range p.hidden[first:] {
		if h.end <= cursor {
			continue
		}
		if h.start >= b {
			break
		}
		e := h.start
		if e > b {
			e = b
		}
		if e > cursor {
			s.WriteString(p.normalized[cursor:e])
			for j := cursor; j < e; j++ {
				offsets = append(offsets, j)
			}
		}
		if h.end > cursor {
			cursor = h.end
		}
		if cursor >= b {
			break
		}
	}
	if cursor < b {
		s.WriteString(p.normalized[cursor:b])
		for j := cursor; j < b; j++ {
			offsets = append(offsets, j)
		}
	}
	offsets = append(offsets, b)
	return mapped{s.String(), offsets}
}
func (p *parser) isHidden(a, b int) bool {
	for _, h := range p.hidden {
		if h.start <= a && h.end >= b {
			return true
		}
		if h.start > b {
			break
		}
	}
	return false
}
func (p *parser) joinLines(a, b int, trim bool, strip string) mapped {
	if a >= b {
		return mapped{}
	}
	var text strings.Builder
	capacity := p.lines[b-1].end - p.lines[a].start
	text.Grow(capacity)
	offsets := make([]int, 0, capacity+1)
	last := p.lines[a].start
	for j := a; j < b; j++ {
		v := p.visible(p.lines[j].start, p.lines[j].end)
		if trim {
			v = trimMapped(v)
		}
		if j > a {
			text.WriteByte('\n')
			offsets = append(offsets, p.lines[j-1].end)
		}
		marker := -1
		if strip != "" {
			lead := len(v.text) - len(strings.TrimLeft(v.text, " \t"))
			if strings.HasPrefix(v.text[lead:], strip) {
				marker = lead
			}
		}
		if marker >= 0 {
			text.WriteString(v.text[:marker])
			offsets = append(offsets, v.offsets[:marker]...)
			text.WriteString(v.text[marker+len(strip):])
			offsets = append(offsets, v.offsets[marker+len(strip):len(v.text)]...)
		} else {
			text.WriteString(v.text)
			offsets = append(offsets, v.offsets[:len(v.text)]...)
		}
		last = v.offsets[len(v.text)]
	}
	offsets = append(offsets, last)
	return mapped{text.String(), offsets}
}

func escapedAt(s string, i int) bool {
	n := 0
	for j := i - 1; j >= 0 && s[j] == '\\'; j-- {
		n++
	}
	return n%2 == 1
}
func nextUnescaped(s, token string, start, end int) int {
	for start < end {
		i := strings.Index(s[start:end], token)
		if i < 0 {
			return -1
		}
		i += start
		if !escapedAt(s, i) {
			return i
		}
		start = i + len(token)
	}
	return -1
}
func (p *parser) scanHidden() {
	s := p.normalized
	noBoneClose := false
	for i := 0; i < len(s)-1; i++ {
		if s[i] != '/' && s[i] != '[' && s[i] != ']' && s[i] != '*' {
			continue
		}
		if escapedAt(s, i) {
			continue
		}
		kind, close := "", ""
		if s[i:i+2] == "/*" {
			kind, close = "boneyard", "*/"
		}
		if s[i:i+2] == "[[" {
			kind, close = "note", "]]"
		}
		if kind != "" {
			j := -1
			if kind != "boneyard" || !noBoneClose {
				j = nextUnescaped(s, close, i+2, len(s))
			}
			searched := len(s) - i
			if j >= 0 {
				searched = j + 2 - i
			} else if kind == "boneyard" && noBoneClose {
				searched = 2
			}
			p.work += searched
			if p.work > MaxBytes*32 {
				p.err = errors.New("screenplay exceeds the markup scanning work limit")
				return
			}
			if kind == "note" && j >= 0 && noteBoundary(s, i+2, j) {
				j = -1
			}
			if j >= 0 {
				p.hidden = append(p.hidden, hiddenRange{i, j + 2, kind})
				i = j + 1
				continue
			}
			if kind == "boneyard" {
				noBoneClose = true
			}
			p.issue("unclosed-"+kind, "problem", "This "+kind+" is not closed; its text remains visible.", "Add "+close+" to close this "+kind+", or remove its opening marker.", i, i+2)
			i++
			continue
		}
		if s[i:i+2] == "]]" || s[i:i+2] == "*/" {
			start := strings.LastIndex(s[:i], "\n") + 1
			end := strings.IndexByte(s[i:], '\n')
			if end < 0 {
				end = len(s)
			} else {
				end += i
			}
			if strings.TrimSpace(s[start:end]) == s[i:i+2] {
				p.issue("unmatched-closer", "problem", "This closing marker has no opening marker.", "Remove this marker, or add its matching opener before the intended note or boneyard.", i, i+2)
			}
			i++
		}
	}
}
func noteBoundary(s string, start, end int) bool {
	for start < end {
		n := strings.IndexByte(s[start:end], '\n')
		if n < 0 {
			return false
		}
		start += n + 1
		n = strings.IndexByte(s[start:end], '\n')
		if n < 0 {
			return false
		}
		line := s[start : start+n]
		if strings.TrimSpace(line) == "" && line != "  " {
			return true
		}
	}
	return false
}

func plain(in []Inline) string {
	var b strings.Builder
	for _, v := range in {
		if v.Kind == "note" {
			continue
		}
		if len(v.Children) > 0 {
			b.WriteString(plain(v.Children))
		} else {
			b.WriteString(v.Text)
		}
	}
	return b.String()
}
func isEscape(c byte) bool { return strings.ContainsRune("\\*_[]/*!.@#=><~^", rune(c)) }
func whitespaceBefore(s string, i int) bool {
	if i <= 0 {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return unicode.IsSpace(r)
}
func whitespaceAfter(s string, i int) bool {
	if i >= len(s) {
		return true
	}
	r, _ := utf8.DecodeRuneInString(s[i:])
	return unicode.IsSpace(r)
}
func (p *parser) inlines(m mapped, depth int) []Inline {
	if m.text == "" {
		return nil
	}
	if depth > 24 {
		p.err = errors.New("screenplay exceeds the emphasis nesting limit")
		return nil
	}
	var out []Inline
	start := 0
	flush := func(end int) {
		if end > start {
			out = append(out, Inline{Kind: "text", Text: strings.ReplaceAll(m.text[start:end], "\t", "    "), Span: p.span(m.offsets[start], m.offsets[end])})
			p.nodes++
		}
	}
	for i := 0; i < len(m.text); {
		if m.text[i] == '\\' && i+1 < len(m.text) && isEscape(m.text[i+1]) {
			flush(i)
			out = append(out, Inline{Kind: "text", Text: string(m.text[i+1]), Span: p.span(m.offsets[i], m.offsets[i+2])})
			p.nodes++
			i += 2
			start = i
			continue
		}
		c := m.text[i]
		if c == '*' && ((i > 0 && m.text[i-1] == '/') || (i+1 < len(m.text) && m.text[i+1] == '/')) {
			i++
			continue
		}
		if c != '*' && c != '_' {
			i++
			continue
		}
		n := 1
		if c == '*' {
			for i+n < len(m.text) && m.text[i+n] == '*' && n < 3 {
				n++
			}
		}
		if whitespaceAfter(m.text, i+n) {
			i += n
			continue
		}
		// Matching cannot cross an authored newline. Whitespace flanking prevents
		// ordinary '*69 and *23' and arithmetic expressions becoming emphasis.
		end := strings.IndexByte(m.text[i+n:], '\n')
		if end < 0 {
			end = len(m.text)
		} else {
			end += i + n
		}
		p.work += end - i
		if p.work > MaxBytes*32 {
			p.err = errors.New("screenplay exceeds the inline work limit")
			return out
		}
		close := -1
		closeN := n
		for j := i + n; j < end; j++ {
			if m.text[j] != c || escapedAt(m.text, j) || whitespaceBefore(m.text, j) {
				continue
			}
			run := 1
			for j+run < end && m.text[j+run] == c {
				run++
			}
			if run >= n {
				close = j
				// A closing triple run may close an inner italic and outer bold.
				// Keep the extra leading star inside the outer contents.
				if c == '*' && run > n {
					close = j + run - n
				}
				break
			}
			j += run - 1
		}
		if close < 0 {
			i += n
			continue
		}
		flush(i)
		kind := "underline"
		if c == '*' {
			kind = map[int]string{1: "italic", 2: "bold", 3: "bold-italic"}[n]
		}
		children := p.inlines(m.slice(i+n, close), depth+1)
		out = append(out, Inline{Kind: kind, Text: plain(children), Span: p.span(m.offsets[i], m.offsets[close+closeN]), Children: children})
		p.nodes++
		i = close + closeN
		start = i
	}
	flush(len(m.text))
	if p.nodes > MaxNodes {
		p.err = errors.New("screenplay exceeds the rendered-node work limit")
	}
	return out
}
