package render

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/oxenmentalist/king-of-fountains/internal/fountain"
)

func rendered(t *testing.T, source string) payload {
	t.Helper()
	doc, err := fountain.Parse([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := Payload(doc, "/tmp/My Script.fountain", 7)
	if err != nil {
		t.Fatal(err)
	}
	var p payload
	if err = json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	return p
}
func TestSourceRemainsInert(t *testing.T) {
	p := rendered(t, "!<script>window.webkit.messageHandlers.kof.postMessage('attack')</script>\n\n!<img src=https://example.com onerror=alert(1)>\n")
	if strings.Contains(p.HTML, "<script>") || strings.Contains(p.HTML, "<img ") {
		t.Fatal("source introduced an HTML tag")
	}
	if !strings.Contains(p.HTML, "&lt;script&gt;") || !strings.Contains(p.HTML, "&lt;img src=") {
		t.Fatal("literal source missing")
	}
	if p.Revision != 7 || p.Path != "/tmp/My Script.fountain" {
		t.Fatal("revision or path lost")
	}
	shell := Shell()
	for _, directive := range []string{"default-src 'none'", "connect-src 'none'", "font-src data:", "base-uri 'none'"} {
		if !strings.Contains(shell, directive) {
			t.Fatalf("missing CSP %s", directive)
		}
	}
	if strings.Contains(shell, "<script") {
		t.Fatal("shell executes page-world script")
	}
}
func TestAllFourOfflineFonts(t *testing.T) {
	shell := Shell()
	if strings.Count(shell, "data:font/ttf;base64,") != 4 {
		t.Fatal("font faces must be bundled offline")
	}
	for _, name := range []string{"Regular", "Bold", "Italic", "BoldItalic"} {
		data, err := assets.ReadFile("fonts/CourierPrime-" + name + ".ttf")
		if err != nil || len(data) < 10000 {
			t.Fatalf("missing font %s: %v", name, err)
		}
	}
	notice, err := assets.ReadFile("fonts/OFL.txt")
	if err != nil || !strings.Contains(string(notice), "SIL OPEN FONT LICENSE") {
		t.Fatal("font license missing")
	}
}
func TestHiddenMaterialExcludedFromScript(t *testing.T) {
	source := "# Hidden section\n\n= Hidden synopsis\n\nAn ordinary *emphasized* action. [[private note]]\n\n/* private boneyard */\n"
	p := rendered(t, source)
	for _, hidden := range []string{"Hidden section", "Hidden synopsis", "private note", "private boneyard"} {
		if strings.Contains(p.HTML, hidden) {
			t.Fatalf("hidden source leaked: %s", hidden)
		}
	}
	if p.Source != source {
		t.Fatal("source inspector lost original bytes")
	}
	if !strings.Contains(p.HTML, "<em ") || !strings.Contains(p.HTML, "emphasized") {
		t.Fatal("inline emphasis missing")
	}
}
func TestDiagnosticOriginalAndBrowserOffsets(t *testing.T) {
	source := "\ufeffINT. CAFÉ — DAY\r\n\r\n!😀 [[unfinished\r\n"
	p := rendered(t, source)
	if len(p.Issues) != 1 {
		t.Fatalf("issues: %+v", p.Issues)
	}
	issue := p.Issues[0]
	byteOffset := strings.Index(source, "[[")
	if issue.OriginalStart != byteOffset || issue.Start != utf16Length(source[:byteOffset]) {
		t.Fatalf("offset mapping: %+v", issue)
	}
	if issue.Line != 3 || issue.Column != 4 {
		t.Fatalf("source coordinates: %+v", issue)
	}
	if !strings.Contains(issue.Marked, "[[") {
		t.Fatalf("exact source highlight missing: %+v", issue)
	}
	if !strings.Contains(p.HTML, `data-issue="problem"`) {
		t.Fatal("render issue highlight missing")
	}
}
func TestAllVisibleKindsHaveSourceSpans(t *testing.T) {
	source := "Title: The Fountain\nAuthor: A. Writer\n\nINT. ROOM - DAY #12#\n\nA *quiet* room.\n\n@first\n(whispering)\nHello.\n\n@second ^\nHi.\n\n> CUT TO:\n\n> The End <\n\n~A lyric\n\n===\n"
	p := rendered(t, source)
	for _, kind := range []string{"metadata", "scene", "action", "dual-dialogue", "character", "parenthetical", "dialogue", "transition", "centered", "lyrics", "page-break"} {
		if !strings.Contains(p.HTML, `data-kind="`+kind+`"`) {
			t.Errorf("missing kind %s", kind)
		}
	}
	if !strings.Contains(p.HTML, `data-scene-number="12"`) {
		t.Fatal("scene number missing")
	}
	if strings.Count(p.HTML, `data-id=`) != strings.Count(p.HTML, `data-fingerprint=`) {
		t.Fatal("block fingerprints missing")
	}
}
func TestEmptyAndInvalidDocument(t *testing.T) {
	p := rendered(t, "")
	if p.HTML != "" || len(p.Issues) != 0 {
		t.Fatal("empty script should remain valid")
	}
	if _, err := Payload(nil, "", 1); err == nil {
		t.Fatal("nil document accepted")
	}
}

func TestUnknownMetadataStaysInSourceOnly(t *testing.T) {
	p := rendered(t, "Title: Known title\nArchive code: PRIVATE-42\n\nAn action.\n")
	if strings.Contains(p.HTML, "PRIVATE-42") {
		t.Fatal("unsupported metadata must not appear in screenplay")
	}
	if !strings.Contains(p.Source, "PRIVATE-42") {
		t.Fatal("unsupported metadata missing from source inspector")
	}
}
func TestLongLineDiagnosticKeepsExactMarkedRange(t *testing.T) {
	source := "!" + strings.Repeat("x", 10000) + " [[unfinished"
	p := rendered(t, source)
	if len(p.Issues) != 1 || !strings.Contains(p.Issues[0].Marked, "[[") {
		t.Fatalf("long source highlight lost: %+v", p.Issues)
	}
	if len(p.Issues[0].Before)+len(p.Issues[0].Marked)+len(p.Issues[0].After) > 4096 {
		t.Fatal("snippet budget exceeded")
	}
}

func TestBatchUTF16Offsets(t *testing.T) {
	source := "a😀é水\r\nend"
	offsets := []int{len(source), 1, 5, 7, 10, 0, 5}
	mapped := sourceUTF16Offsets(source, offsets)
	for _, offset := range offsets {
		if mapped[offset] != utf16Length(source[:offset]) {
			t.Fatalf("offset %d: %d", offset, mapped[offset])
		}
	}
}
func BenchmarkManyDiagnostics(b *testing.B) {
	doc, err := fountain.Parse([]byte(strings.Repeat("!]]\n\n", 10000)))
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for b.Loop() {
		if _, err := Payload(doc, "/tmp/problems.fountain", 1); err != nil {
			b.Fatal(err)
		}
	}
}
