// Package render produces trusted, offline screenplay markup and isolated controls.
package render

import (
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/oxenmentalist/king-of-fountains/internal/fountain"
)

//go:embed fonts/*.ttf fonts/OFL.txt screenplay.css controls.js
var assets embed.FS
var shellOnce sync.Once
var shell string

// Shell has no document-supplied URLs or executable page-world script. Controls
// must be injected into a separate WKContentWorld by the native application.
func Shell() string {
	shellOnce.Do(func() {
		css, _ := assets.ReadFile("screenplay.css")
		var fonts strings.Builder
		for _, face := range []struct{ name, weight, style string }{{"Regular", "400", "normal"}, {"Bold", "700", "normal"}, {"Italic", "400", "italic"}, {"BoldItalic", "700", "italic"}} {
			data, _ := assets.ReadFile("fonts/CourierPrime-" + face.name + ".ttf")
			fmt.Fprintf(&fonts, "@font-face{font-family:'Courier Prime';font-style:%s;font-weight:%s;src:url(data:font/ttf;base64,%s) format('truetype');font-display:block}", face.style, face.weight, base64.StdEncoding.EncodeToString(data))
		}
		shell = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; font-src data:; img-src data:; connect-src 'none'; base-uri 'none'; form-action 'none'"><title>King of Fountains</title><style>` + fonts.String() + string(css) + `</style></head><body><div id="status" role="status" hidden><span id="status-text"></span><button type="button" data-action="reload">Retry</button></div><div id="findbar" hidden><label for="find-query">Find in screenplay</label><input id="find-query" type="search" autocomplete="off" spellcheck="false"><span id="find-result"></span><button type="button" id="find-previous" aria-label="Previous match">Previous</button><button type="button" id="find-next" aria-label="Next match">Next</button><button type="button" id="find-close" aria-label="Close find">Close</button></div><div id="workspace"><aside id="outline" aria-label="Scene outline" hidden><header><h2>Outline</h2><button type="button" id="outline-close" aria-label="Hide scene outline">Hide</button></header><nav aria-label="Scenes and sections"><ul id="outline-list"></ul></nav><p id="outline-empty" hidden>No scene headings yet. Add an INT. or EXT. heading to your script.</p><footer><button type="button" id="follow-neovim" aria-pressed="true">Follow Neovim</button><p id="follow-status" role="status">Waiting for Neovim</p></footer></aside><main id="reader" tabindex="0" aria-label="Screenplay"><div id="pages"><section class="welcome"><h1>King of Fountains</h1><p>Open a Fountain screenplay to begin reading.</p><button type="button" data-action="open">Open screenplay…</button><p class="hint">Your screenplay stays on your Mac. Edit in your favorite editor; saved changes appear here.</p></section></div></main><aside id="inspector" aria-label="Source inspector" hidden><header><h2 id="inspector-title">Issues</h2><button type="button" id="inspector-close" aria-label="Close source inspector">Close</button></header><nav class="inspector-tabs" aria-label="Inspector view"><button id="issues-tab" type="button">Issues</button><button id="source-tab" type="button">Source</button></nav><div id="issue-list"></div><section id="issue-detail"></section><pre id="source-view" tabindex="0" hidden></pre><footer><button type="button" data-action="editor">Open in editor…</button><button type="button" id="copy-location">Copy location</button></footer></aside></div></body></html>`
	})
	return shell
}

func Script() string { b, _ := assets.ReadFile("controls.js"); return string(b) }

type issueView struct {
	DisplayOffset int    `json:"displayOffset"`
	DisplayEnd    int    `json:"displayEnd"`
	DisplayMapped bool   `json:"displayMapped"`
	OriginalStart int    `json:"originalStart"`
	Code          string `json:"code"`
	Severity      string `json:"severity"`
	Message       string `json:"message"`
	Suggestion    string `json:"suggestion"`
	BlockID       string `json:"blockID"`
	Start         int    `json:"start"`
	End           int    `json:"end"`
	Line          int    `json:"line"`
	Column        int    `json:"column"`
	Before        string `json:"before"`
	Marked        string `json:"marked"`
	After         string `json:"after"`
}
type payload struct {
	Revision uint64         `json:"revision"`
	Path     string         `json:"path"`
	HTML     string         `json:"html"`
	Source   string         `json:"source"`
	Issues   []issueView    `json:"issues"`
	Outline  []outlineEntry `json:"outline"`
}

// Payload encodes all source-bearing strings as JSON. html/template-style
// escaping is intentionally also applied to the HTML fragments it contains.
func Payload(doc *fountain.Document, path string, revision uint64) (string, error) {
	if doc == nil {
		return "", fmt.Errorf("no screenplay to render")
	}
	if len(doc.Issues) > 10000 {
		return "", fmt.Errorf("screenplay exceeds the 10,000-issue inspection limit")
	}
	if len(doc.Blocks) > 50000 {
		return "", fmt.Errorf("screenplay exceeds the 50,000-block rendering limit")
	}
	p := payload{Revision: revision, Path: path, Source: doc.Source, Outline: outline(doc), Issues: make([]issueView, 0, len(doc.Issues))}
	issuesByID := map[string][]fountain.Issue{}
	for _, issue := range doc.Issues {
		issuesByID[issue.BlockID] = append(issuesByID[issue.BlockID], issue)
	}
	var b strings.Builder
	for _, block := range doc.Blocks {
		writeBlock(&b, block, issuesByID)
		if b.Len() > 32<<20 {
			return "", fmt.Errorf("screenplay exceeds the 32 MiB rendered-markup limit")
		}
	}
	if b.Len() > 32<<20 {
		return "", fmt.Errorf("screenplay exceeds the 32 MiB rendered-markup limit")
	}
	p.HTML = b.String()
	offsets := make([]int, 0, len(doc.Issues)*2)
	for _, issue := range doc.Issues {
		offsets = append(offsets, clamp(issue.Range.Start, 0, len(doc.Source)), clamp(issue.Range.End, 0, len(doc.Source)))
	}
	browserOffsets := sourceUTF16Offsets(doc.Source, offsets)
	for _, i := range doc.Issues {
		start, end := clamp(i.Range.Start, 0, len(doc.Source)), clamp(i.Range.End, 0, len(doc.Source))
		if end < start {
			end = start
		}
		pos := doc.Location(start)
		lineStart := strings.LastIndexAny(doc.Source[:start], "\r\n") + 1
		if start-lineStart > 1024 {
			lineStart = start - 1024
			for lineStart < start && !utf8.RuneStart(doc.Source[lineStart]) {
				lineStart++
			}
		}
		lineEnd := end
		for lineEnd < len(doc.Source) && doc.Source[lineEnd] != '\n' && doc.Source[lineEnd] != '\r' {
			lineEnd++
		}
		// Keep a malformed multi-page construct inspectable without allocating an
		// entire duplicate source document for every issue.
		if lineEnd-lineStart > 4096 {
			lineEnd = min(len(doc.Source), lineStart+4096)
			for lineEnd > lineStart && lineEnd < len(doc.Source) && !utf8.RuneStart(doc.Source[lineEnd]) {
				lineEnd--
			}
			if end > lineEnd {
				end = lineEnd
			}
			if start > lineEnd {
				start = lineEnd
			}
		}
		displayOffset, mapped := doc.DisplayOffset(i.BlockID, i.Range.Start)
		displayEnd, _ := doc.DisplayOffset(i.BlockID, i.Range.End)
		p.Issues = append(p.Issues, issueView{DisplayOffset: displayOffset, DisplayEnd: displayEnd, DisplayMapped: mapped, OriginalStart: i.Range.Start, Code: i.Code, Severity: i.Severity, Message: i.Message, Suggestion: i.Suggestion, BlockID: i.BlockID, Start: browserOffsets[clamp(i.Range.Start, 0, len(doc.Source))], End: browserOffsets[clamp(i.Range.End, 0, len(doc.Source))], Line: pos.Line, Column: pos.Column, Before: doc.Source[lineStart:start], Marked: doc.Source[start:end], After: doc.Source[end:lineEnd]})
	}
	out, err := json.Marshal(p)
	return string(out), err
}

// sourceUTF16Offsets visits the source once, rather than rescanning a growing
// prefix for every diagnostic in an unusually malformed screenplay.
func sourceUTF16Offsets(source string, offsets []int) map[int]int {
	sort.Ints(offsets)
	mapped := make(map[int]int, len(offsets))
	at, units := 0, 0
	for _, offset := range offsets {
		for at < offset {
			r, size := utf8.DecodeRuneInString(source[at:])
			at += size
			units += utf16.RuneLen(r)
		}
		mapped[offset] = units
	}
	return mapped
}
func clamp(v, lo, hi int) int { return max(lo, min(v, hi)) }
func utf16Length(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}
func esc(s string) string { return html.EscapeString(s) }
func hidden(kind string) bool {
	return kind == "section" || kind == "synopsis" || kind == "note" || kind == "boneyard"
}
func writeBlock(b *strings.Builder, n fountain.Block, issues map[string][]fountain.Issue) {
	if b.Len() > 32<<20 {
		return
	}
	if n.Kind == "metadata" {
		switch strings.ToLower(n.Meta["key"]) {
		case "title", "credit", "author", "authors", "source", "contact", "draft date", "date":
		default:
			return
		}
	}
	if hidden(n.Kind) {
		return
	}
	kind := n.Kind
	switch kind {
	case "title", "metadata", "scene", "action", "dialogue-group", "dual-dialogue", "character", "parenthetical", "dialogue", "transition", "centered", "lyrics", "page-break", "blank":
	default:
		kind = "action"
	}
	hash := sha256.Sum256([]byte(kind + "\x00" + n.Text))
	fmt.Fprintf(b, `<div class="block %s" data-id="%s" data-kind="%s" data-fingerprint="%s" data-start="%d" data-end="%d"`, kind, esc(n.ID), kind, hex.EncodeToString(hash[:8]), n.Span.Start, n.Span.End)
	if kind == "metadata" {
		fmt.Fprintf(b, ` data-key="%s"`, esc(strings.ToLower(n.Meta["key"])))
	}
	if kind == "scene" && n.Meta["number"] != "" {
		fmt.Fprintf(b, ` data-scene-number="%s"`, esc(n.Meta["number"]))
	}
	if list := issues[n.ID]; len(list) > 0 {
		fmt.Fprintf(b, ` data-issue="%s" aria-label="%s"`, esc(list[0].Severity), esc(list[0].Severity+": "+list[0].Message))
	}
	b.WriteString(">")
	if len(n.Children) > 0 {
		for _, child := range n.Children {
			writeBlock(b, child, issues)
		}
	} else if len(n.Inlines) > 0 {
		for _, in := range n.Inlines {
			writeInline(b, in)
		}
	} else {
		b.WriteString(esc(n.Text))
	}
	b.WriteString("</div>")
}
func writeInline(b *strings.Builder, in fountain.Inline) {
	if b.Len() > 32<<20 {
		return
	}
	if in.Kind == "note" {
		return
	}
	tag := "span"
	switch in.Kind {
	case "italic":
		tag = "em"
	case "bold":
		tag = "strong"
	case "bold-italic":
		tag = "strong"
	case "underline":
		tag = "u"
	}
	b.WriteString("<" + tag + ` data-start="` + strconv.Itoa(in.Span.Start) + `" data-end="` + strconv.Itoa(in.Span.End) + `">`)
	if in.Kind == "bold-italic" {
		b.WriteString("<em>")
	}
	if len(in.Children) > 0 {
		for _, child := range in.Children {
			writeInline(b, child)
		}
	} else {
		b.WriteString(esc(in.Text))
	}
	if in.Kind == "bold-italic" {
		b.WriteString("</em>")
	}
	b.WriteString("</" + tag + ">")
}
