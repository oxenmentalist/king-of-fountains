package fountain

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type line struct {
	start, end int
	text       string
	hidden     bool
}
type hiddenRange struct {
	start, end int
	kind       string
}
type parser struct {
	doc                 *Document
	normalized          string
	offsets             []int
	lines               []line
	hidden              []hiddenRange
	serial, nodes, work int
	err                 error
	initialIssueStarts  []int
	displayMapped       map[string]mapped
}

// Parse accepts UTF-8 with optional BOM, and LF, CRLF, or CR newlines.
// Malformed explicit markup is retained as visible text with recoverable issues.
func Parse(input []byte) (*Document, error) {
	if len(input) > MaxBytes {
		return nil, fmt.Errorf("screenplay exceeds the %d MiB limit", MaxBytes>>20)
	}
	if !utf8.Valid(input) {
		return nil, errors.New("screenplay is not valid UTF-8; save it as UTF-8 in your editor")
	}
	for _, c := range input {
		if c == 0 || (c < 0x20 && c != '\t' && c != '\r' && c != '\n') {
			return nil, errors.New("screenplay contains binary control characters; open a UTF-8 text file")
		}
	}
	p := &parser{doc: &Document{Source: string(input), Issues: []Issue{}, Blocks: []Block{}}}
	p.doc.lineStarts = originalLineStarts(p.doc.Source)
	if len(p.doc.lineStarts) > MaxLines {
		return nil, fmt.Errorf("screenplay exceeds the %d-line work limit", MaxLines)
	}
	var b strings.Builder
	start := 0
	if len(input) >= 3 && string(input[:3]) == "\xef\xbb\xbf" {
		start = 3
	}
	for i := start; i < len(input); i++ {
		p.offsets = append(p.offsets, i)
		if input[i] == '\r' {
			b.WriteByte('\n')
			if i+1 < len(input) && input[i+1] == '\n' {
				i++
			}
		} else {
			b.WriteByte(input[i])
		}
	}
	p.offsets = append(p.offsets, len(input))
	p.normalized = b.String()
	p.scanHidden()
	for _, issue := range p.doc.Issues {
		p.initialIssueStarts = append(p.initialIssueStarts, issue.Range.Start)
	}
	visible := p.visible(0, len(p.normalized))
	for start := 0; start < len(visible.text); {
		end := strings.IndexByte(visible.text[start:], '\n')
		if end < 0 {
			end = len(visible.text)
		} else {
			end += start
		}
		v := visible.slice(start, end)
		p.lines = append(p.lines, line{start: v.offsets[0], end: v.offsets[len(v.text)], text: v.text})
		start = end + 1
	}
	// A trailing newline terminates the last line; it does not author another blank line.
	at := p.titlePage()
	for at < len(p.lines) && p.err == nil {
		l := p.lines[at]
		t := strings.TrimSpace(l.text)
		if l.hidden {
			at++
			continue
		}
		if t == "" {
			p.doc.Blocks = append(p.doc.Blocks, p.block("blank", l.start, l.end, p.visible(l.start, l.end)))
			at++
			continue
		}
		before := at == 0 || p.blankBefore(at)
		after := at+1 == len(p.lines) || p.blankAfter(at)
		if b, ok := p.special(at, before, after); ok {
			p.doc.Blocks = append(p.doc.Blocks, b)
			at++
			continue
		}
		forced := strings.HasPrefix(t, "@")
		usableNext := at+1 < len(p.lines) && !p.endsDialogue(at+1) && !speechBoundary(p.lines[at+1].text)
		if forced || before && isCharacter(t) && (usableNext || strings.HasSuffix(t, "^")) {
			speech, next, dual := p.speech(at)
			if dual {
				prev := len(p.doc.Blocks) - 1
				for prev >= 0 && (p.doc.Blocks[prev].Kind == "blank" || hiddenKind(p.doc.Blocks[prev].Kind)) {
					prev--
				}
				if prev >= 0 && p.doc.Blocks[prev].Kind == "dialogue-group" && len(p.doc.Blocks[prev].Children) > 1 && len(speech.Children) > 1 {
					left := p.doc.Blocks[prev]
					pair := p.block("dual-dialogue", p.normOffset(left.Span.Start), p.lines[next-1].end, mapped{})
					pair.Children = []Block{left, speech}
					pair.Text = left.Text + "\n" + speech.Text
					p.doc.Blocks = append(p.doc.Blocks[:prev], pair)
				} else {
					caret := strings.LastIndex(p.normalized[l.start:l.end], "^") + l.start
					p.issue("orphan-dual", "problem", "This dual-dialogue cue has no preceding speech to pair with.", "Remove ^, or place a complete speech immediately before this one.", caret, caret+1)
					p.doc.Blocks = append(p.doc.Blocks, speech)
				}
			} else {
				p.doc.Blocks = append(p.doc.Blocks, speech)
			}
			at = next
			continue
		}
		// Action paragraphs preserve every authored line and indentation. A forced
		// marker is removed on each line, without making subsequent uppercase lines cues.
		end := at + 1
		for end < len(p.lines) {
			n := p.lines[end]
			if n.hidden || strings.TrimSpace(n.text) == "" || startsSpecial(n.text) {
				break
			}
			end++
		}
		v := p.joinLines(at, end, false, "!")
		p.doc.Blocks = append(p.doc.Blocks, p.block("action", l.start, p.lines[end-1].end, v))
		at = end
	}
	// Retain author-only elements in the source model, in source order.
	for _, h := range p.hidden {
		p.doc.Blocks = append(p.doc.Blocks, p.block(h.kind, h.start, h.end, mapped{text: p.normalized[h.start:h.end], offsets: p.identity(h.start, h.end)}))
	}
	sort.SliceStable(p.doc.Blocks, func(i, j int) bool { return p.doc.Blocks[i].Span.Start < p.doc.Blocks[j].Span.Start })
	p.attachIssues()
	if p.err != nil {
		return nil, p.err
	}
	return p.doc, nil
}
func hiddenKind(k string) bool {
	return k == "note" || k == "boneyard" || k == "section" || k == "synopsis"
}
func (p *parser) normOffset(original int) int { return sort.SearchInts(p.offsets, original) }
func (p *parser) span(a, b int) Range         { return Range{p.offsets[a], p.offsets[b]} }
func (p *parser) block(kind string, a, b int, v mapped) Block {
	p.serial++
	p.nodes++
	if p.nodes > MaxNodes {
		p.err = errors.New("screenplay exceeds the rendered-node work limit")
	}
	if hiddenKind(kind) {
		return Block{ID: fmt.Sprintf("b%d", p.serial), Kind: kind, Text: v.text, Span: p.span(a, b)}
	}
	inlines := p.inlines(v, 0)
	span := p.span(a, b)
	issueIndex := sort.SearchInts(p.initialIssueStarts, span.Start)
	needsMapping := kind == "character" || issueIndex < len(p.initialIssueStarts) && p.initialIssueStarts[issueIndex] <= span.End
	if n := len(p.doc.Issues); n > 0 {
		latest := p.doc.Issues[n-1]
		needsMapping = needsMapping || latest.Range.Start >= span.Start && latest.Range.Start <= span.End
	}
	if needsMapping && len(v.offsets) > 0 {
		if p.displayMapped == nil {
			p.displayMapped = make(map[string]mapped)
		}
		p.displayMapped[fmt.Sprintf("b%d", p.serial)] = v
	}
	return Block{ID: fmt.Sprintf("b%d", p.serial), Kind: kind, Text: plain(inlines), Span: p.span(a, b), Inlines: inlines}
}
func (p *parser) issue(code, severity, message, suggestion string, a, b int) {
	p.doc.Issues = append(p.doc.Issues, Issue{Code: code, Severity: severity, Message: message, Suggestion: suggestion, Range: p.span(a, b)})
}
func (p *parser) attachIssues() {
	var leaves []Block
	var walk func([]Block)
	walk = func(bs []Block) {
		for _, b := range bs {
			if hiddenKind(b.Kind) {
				continue
			}
			if len(b.Children) > 0 {
				walk(b.Children)
			} else {
				leaves = append(leaves, b)
			}
		}
	}
	walk(p.doc.Blocks)
	sort.SliceStable(leaves, func(i, j int) bool { return leaves[i].Span.Start < leaves[j].Span.Start })
	for i := range p.doc.Issues {
		issue := &p.doc.Issues[i]
		j := sort.Search(len(leaves), func(j int) bool { return leaves[j].Span.Start > issue.Range.Start }) - 1
		if j < 0 {
			j = 0
		}
		if j >= len(leaves) {
			continue
		}
		if leaves[j].Span.End < issue.Range.Start && j+1 < len(leaves) {
			j++
		}
		issue.BlockID = leaves[j].ID
	}
	sort.SliceStable(p.doc.Issues, func(i, j int) bool { return p.doc.Issues[i].Range.Start < p.doc.Issues[j].Range.Start })
	p.cacheDisplayOffsets(leaves)
}
func (p *parser) blankBefore(i int) bool {
	for j := i - 1; j >= 0; j-- {
		if !p.lines[j].hidden {
			return strings.TrimSpace(p.lines[j].text) == ""
		}
	}
	return true
}
func (p *parser) blankAfter(i int) bool {
	for j := i + 1; j < len(p.lines); j++ {
		if !p.lines[j].hidden {
			return strings.TrimSpace(p.lines[j].text) == ""
		}
	}
	return true
}
func (p *parser) endsDialogue(i int) bool {
	l := p.lines[i]
	return !l.hidden && strings.TrimSpace(l.text) == "" && l.text != "  "
}
func startsSpecial(s string) bool {
	t := strings.TrimSpace(s)
	return strings.HasPrefix(t, "#") || strings.HasPrefix(t, "=") || strings.HasPrefix(t, ">") || strings.HasPrefix(t, "~") || strings.HasPrefix(t, "@") || forcedScene(t)
}
func speechBoundary(s string) bool {
	t := strings.TrimSpace(s)
	return strings.HasPrefix(t, "!") || startsSpecial(t) && !strings.HasPrefix(t, "~")
}
func forcedScene(t string) bool {
	if len(t) < 2 || t[0] != '.' {
		return false
	}
	r, _ := utf8.DecodeRuneInString(t[1:])
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}
func isScene(t string) bool {
	u := strings.ToUpper(t)
	for _, prefix := range []string{"INT./EXT", "INT/EXT", "I/E", "INT", "EXT", "EST"} {
		if strings.HasPrefix(u, prefix) && len(u) > len(prefix) && (u[len(prefix)] == '.' || u[len(prefix)] == ' ') {
			return true
		}
	}
	return false
}
func isCharacter(t string) bool {
	t = strings.TrimSpace(strings.TrimSuffix(t, "^"))
	if i := strings.IndexByte(t, '('); i >= 0 {
		t = strings.TrimSpace(t[:i])
	}
	hasLetter := false
	for _, r := range t {
		if unicode.IsLetter(r) {
			hasLetter = true
			if unicode.IsLower(r) {
				return false
			}
		}
	}
	return hasLetter && !strings.HasPrefix(t, "!") && !strings.HasPrefix(t, "\\")
}
func (p *parser) special(i int, before, after bool) (Block, bool) {
	l := p.lines[i]
	v := trimMapped(p.visible(l.start, l.end))
	t := v.text
	kind := ""
	meta := map[string]string{}
	switch {
	case strings.HasPrefix(t, "#"):
		n := 0
		for n < len(t) && t[n] == '#' {
			n++
		}
		kind = "section"
		meta["depth"] = strconv.Itoa(n)
		v = trimMapped(v.slice(n, len(t)))
	case len(t) >= 3 && strings.Trim(t, "=") == "":
		kind = "page-break"
		v = mapped{}
	case strings.HasPrefix(t, "="):
		kind = "synopsis"
		v = trimMapped(v.slice(1, len(t)))
	case strings.HasPrefix(t, ">") && strings.HasSuffix(t, "<"):
		kind = "centered"
		v = trimMapped(v.slice(1, len(t)-1))
	case strings.HasPrefix(t, ">"):
		kind = "transition"
		v = trimMapped(v.slice(1, len(t)))
	case strings.HasPrefix(t, "~"):
		kind = "lyrics"
		v = v.slice(1, len(t))
	case forcedScene(t):
		kind = "scene"
		v = v.slice(1, len(t))
	case before && isScene(t):
		kind = "scene"
	case before && after && isCharacter(t) && strings.HasSuffix(strings.TrimLeft(l.text, " \t"), "TO:"):
		kind = "transition"
	default:
		return Block{}, false
	}
	if kind == "scene" {
		if a, b, number, ok := sceneNumber(v.text); ok {
			meta["number"] = number
			v = trimMapped(v.slice(0, a))
			_ = b
		}
	}
	b := p.block(kind, l.start, l.end, v)
	if len(meta) > 0 {
		b.Meta = meta
	}
	return b, true
}
func sceneNumber(t string) (int, int, string, bool) {
	if !strings.HasSuffix(t, "#") {
		return 0, 0, "", false
	}
	a := strings.LastIndex(t[:len(t)-1], "#")
	if a < 0 || a == len(t)-2 {
		return 0, 0, "", false
	}
	n := t[a+1 : len(t)-1]
	for _, r := range n {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '.' {
			return 0, 0, "", false
		}
	}
	return a, len(t), n, true
}
func (p *parser) speech(at int) (Block, int, bool) {
	l := p.lines[at]
	v := trimMapped(p.visible(l.start, l.end))
	if strings.HasPrefix(v.text, "@") {
		v = v.slice(1, len(v.text))
	}
	dual := strings.HasSuffix(v.text, "^")
	if dual {
		v = trimMapped(v.slice(0, len(v.text)-1))
	}
	cue := p.block("character", l.start, l.end, v)
	children := []Block{cue}
	end := at + 1
	for end < len(p.lines) && !p.endsDialogue(end) {
		if p.lines[end].hidden {
			end++
			continue
		}
		q := trimMapped(p.visible(p.lines[end].start, p.lines[end].end))
		t := q.text
		if speechBoundary(t) {
			break
		}
		if strings.HasPrefix(t, "(") {
			close := strings.HasSuffix(t, ")")
			kind := "parenthetical"
			if !close {
				kind = "dialogue"
				if !strings.ContainsRune(t, ')') {
					p.issue("unfinished-parenthetical", "warning", "This dialogue line begins a parenthetical without a closing parenthesis.", "Add ) to finish the parenthetical, or remove the opening parenthesis.", q.offsets[0], p.lines[end].end)
				}
			}
			children = append(children, p.block(kind, p.lines[end].start, p.lines[end].end, q))
			end++
			continue
		}
		if strings.HasPrefix(t, "~") {
			children = append(children, p.block("lyrics", p.lines[end].start, p.lines[end].end, q.slice(1, len(t))))
			end++
			continue
		}
		start := end
		end++
		for end < len(p.lines) && !p.endsDialogue(end) && !p.lines[end].hidden {
			t := strings.TrimSpace(p.lines[end].text)
			if strings.HasPrefix(t, "(") || startsSpecial(t) || strings.HasPrefix(t, "!") {
				break
			}
			end++
		}
		children = append(children, p.block("dialogue", p.lines[start].start, p.lines[end-1].end, p.joinLines(start, end, true, "")))
	}
	b := p.block("dialogue-group", l.start, p.lines[end-1].end, mapped{})
	b.Children = children
	var s []string
	for _, c := range children {
		s = append(s, c.Text)
	}
	b.Text = strings.Join(s, "\n")
	return b, end, dual
}
func (p *parser) titlePage() int {
	if len(p.lines) == 0 {
		return 0
	}
	key, _, ok := metadata(p.lines[0].text)
	if !ok || key == "" {
		return 0
	}
	at := 0
	var children []Block
	for at < len(p.lines) {
		key, colon, ok := metadata(p.lines[at].text)
		if !ok {
			break
		}
		l := p.lines[at]
		v := trimMapped(p.visible(l.start+colon+1, l.end))
		parts := []mapped{v}
		start := at
		at++
		for at < len(p.lines) {
			s := p.lines[at].text
			if !strings.HasPrefix(s, "   ") && !strings.HasPrefix(s, "\t") {
				break
			}
			next := trimMapped(p.visible(p.lines[at].start, p.lines[at].end))
			parts = append(parts, next)
			at++
		}
		b := p.block("metadata", p.lines[start].start, p.lines[at-1].end, joinMetadata(parts))
		b.Meta = map[string]string{"key": strings.ToLower(key)}
		children = append(children, b)
	}
	b := p.block("title", p.lines[0].start, p.lines[at-1].end, mapped{})
	b.Children = children
	p.doc.Blocks = append(p.doc.Blocks, b)
	for at < len(p.lines) && strings.TrimSpace(p.lines[at].text) == "" {
		at++
	}
	return at
}
func metadata(s string) (string, int, bool) {
	n := strings.IndexByte(s, ':')
	if n <= 0 {
		return "", 0, false
	}
	key := s[:n]
	for _, r := range key {
		if !unicode.IsLetter(r) && r != ' ' && r != '-' {
			return "", 0, false
		}
	}
	// A transition at the beginning is still a transition, not a title page.
	if strings.HasSuffix(key, " TO") || key == "FADE OUT" {
		return "", 0, false
	}
	return strings.TrimSpace(key), n, true
}
