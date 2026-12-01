package fountain

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func parse(t *testing.T, src string) *Document {
	t.Helper()
	d, e := Parse([]byte(src))
	if e != nil {
		t.Fatal(e)
	}
	return d
}
func visibleBlocks(d *Document) []Block {
	var a []Block
	for _, b := range d.Blocks {
		if !hiddenKind(b.Kind) && b.Kind != "blank" {
			a = append(a, b)
		}
	}
	return a
}
func kinds(bs []Block) string {
	var a []string
	for _, b := range bs {
		a = append(a, b.Kind)
	}
	return strings.Join(a, ",")
}
func TestElements(t *testing.T) {
	cases := []struct{ name, src, want, text string }{
		{"scene", "INT. PUMP HOUSE - DAY\n\nA wheel turns.", "scene,action", "INT. PUMP HOUSE - DAY"},
		{"scene no empty following", "ext. canal - dawn\nA gate opens.", "scene,action", "ext. canal - dawn"},
		{"scene boundary", "A passerby mentions\nINT. STATION - DAY", "action", "A passerby mentions\nINT. STATION - DAY"},
		{"scene compound", "INT./EXT. CAR - DAY #A-1.2#\n", "scene", "INT./EXT. CAR - DAY"},
		{"forced scene", ".A WINDOW\n\nThe city wakes.", "scene,action", "A WINDOW"},
		{"ellipsis", "...a distant bell.", "action", "...a distant bell."},
		{"forced action", "!A LOUD ENGINE\nRattles every window.", "action", "A LOUD ENGINE\nRattles every window."},
		{"character", "MARA\nWater remembers.", "dialogue-group", "MARA\nWater remembers."},
		{"character extension", "MARA (on the radio)\nCan you hear it?", "dialogue-group", "MARA (on the radio)\nCan you hear it?"},
		{"forced character", "@mAra\nYes.", "dialogue-group", "mAra\nYes."},
		{"nonlatin character", "@小雨\n听。", "dialogue-group", "小雨\n听。"},
		{"numbers action", "23\nA numbered door.", "action", "23\nA numbered door."},
		{"standalone uppercase", "SILENCE", "action", "SILENCE"},
		{"standalone forced cue", "@mara", "dialogue-group", "mara"},
		{"forced action after cue-like action", "MARA\n!A breath.", "action", "MARA\nA breath."},
		{"transition", "CUT TO:\n\nA tower.", "transition,action", "CUT TO:"},
		{"transition forced", ">Then silence.\n", "transition", "Then silence."},
		{"transition trailing space", "CUT TO: \n\nA tower.", "action,action", "CUT TO: "},
		{"centered", ">   A LITTLE LATER   <", "centered", "A LITTLE LATER"},
		{"lyrics", "~The river bends\n~The city listens", "lyrics,lyrics", "The river bends"},
		{"pagebreak", "===\nA new act.", "page-break,action", ""},
		{"not pagebreak", "== ==", "", ""},
		{"punctuation", "A -- B... 'yes' \"no\".", "action", "A -- B... 'yes' \"no\"."},
		{"action tabs", "\t  quiet water", "action", "      quiet water"},
		{"escaped cue", "\\@MARA\nStill action.", "action", "@MARA\nStill action."},
		{"blank file", "", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := parse(t, c.src)
			bs := visibleBlocks(d)
			if got := kinds(bs); got != c.want {
				t.Fatalf("kinds %s, want %s: %#v", got, c.want, bs)
			}
			if len(bs) > 0 && bs[0].Text != c.text {
				t.Errorf("text %q, want %q", bs[0].Text, c.text)
			}
			if len(d.Issues) > 0 {
				t.Errorf("valid syntax diagnosed: %#v", d.Issues)
			}
		})
	}
}
func TestMetadata(t *testing.T) {
	src := "Title:\n   _**A Fountain**_\n   After the Rain\nCredit: Written by\nAuthors:\n\tMara Vale\n\tJ. Lin\nSource: An original story\nDraft date: 2026-11-30\nContact:\n   The clock tower\nCustom key: preserved\n\nINT. TOWER - DAY\n\nA clock stops."
	d := parse(t, src)
	bs := visibleBlocks(d)
	if kinds(bs) != "title,scene,action" {
		t.Fatal(kinds(bs))
	}
	title := bs[0]
	if len(title.Children) != 7 {
		t.Fatalf("%#v", title.Children)
	}
	if title.Children[0].Text != "A Fountain\nAfter the Rain" || title.Children[0].Meta["key"] != "title" {
		t.Fatal(title.Children[0])
	}
	if title.Children[2].Text != "Mara Vale\nJ. Lin" {
		t.Fatal(title.Children[2])
	}
	if title.Children[6].Meta["key"] != "custom key" {
		t.Fatal(title.Children[6])
	}
	for _, c := range title.Children {
		if !strings.Contains(src[c.Span.Start:c.Span.End], ":") {
			t.Fatal("metadata range omits key")
		}
	}
	d = parse(t, "Draft date: Tomorrow\n\nThe rain starts.")
	if visibleBlocks(d)[0].Kind != "title" {
		t.Fatal(d)
	}
}
func TestDialogueAndDual(t *testing.T) {
	d := parse(t, "MARA\n(listening)\nFirst line.\n  \nSecond line.\n\nJON ^\n(quietly)\nAt the same time.\n\nA pause.")
	bs := visibleBlocks(d)
	if kinds(bs) != "dual-dialogue,action" {
		t.Fatal(kinds(bs))
	}
	pair := bs[0]
	if len(pair.Children) != 2 || kinds(pair.Children[0].Children) != "character,parenthetical,dialogue" {
		t.Fatal(pair)
	}
	if got := pair.Children[0].Children[2].Text; got != "First line.\n\nSecond line." {
		t.Fatalf("%q", got)
	}
	if pair.Children[1].Children[0].Text != "JON" {
		t.Fatal(pair.Children[1])
	}
	if len(d.Issues) > 0 {
		t.Fatal(d.Issues)
	}
}
func TestHiddenMaterial(t *testing.T) {
	src := "# ACT ONE\n= The storm arrives\n\nA [[quiet\n  \nprivate]] bell rings.\n\n/*\nMARA\nUnheard words. [[bad\n*/\n\n## AFTERMATH\n\nA light fades."
	d := parse(t, src)
	bs := visibleBlocks(d)
	if kinds(bs) != "action,action" {
		t.Fatalf("%s %#v", kinds(bs), bs)
	}
	if bs[0].Text != "A  bell rings." {
		t.Fatalf("note not removed: %q", bs[0].Text)
	}
	if len(d.Issues) != 0 {
		t.Fatal(d.Issues)
	}
	hidden := 0
	for _, b := range d.Blocks {
		if hiddenKind(b.Kind) {
			hidden++
			if b.Span.End <= b.Span.Start {
				t.Fatal("hidden span lost")
			}
		}
	}
	if hidden != 5 {
		t.Fatalf("hidden elements %d", hidden)
	}
}
func TestInline(t *testing.T) {
	cases := []struct{ src, text, kind string }{
		{"*rain*", "rain", "italic"}, {"**rain**", "rain", "bold"}, {"***rain***", "rain", "bold-italic"}, {"_rain_", "rain", "underline"},
		{"_a *soft* rain_", "a soft rain", "underline"}, {"**a *soft* rain**", "a soft rain", "bold"}, {"**a *soft***", "a soft", "bold"},
		{"**\\*9765\\***", "*9765*", "bold"}, {"\\*rain\\*", "*rain*", "text"},
		{"He dialed *69 and then *23.", "He dialed *69 and then *23.", "text"},
		{"2 * 3 = 6; x_y is literal", "2 * 3 = 6; x_y is literal", "text"},
		{"*unclosed\nnext*", "*unclosed\nnext*", "text"},
		{"_**bold** and *light*_", "bold and light", "underline"},
	}
	for _, c := range cases {
		t.Run(c.src, func(t *testing.T) {
			d := parse(t, c.src)
			b := visibleBlocks(d)[0]
			if b.Text != c.text {
				t.Fatalf("got %q want %q %#v", b.Text, c.text, b.Inlines)
			}
			if b.Inlines[0].Kind != c.kind {
				t.Fatal(b.Inlines)
			}
			if len(d.Issues) > 0 {
				t.Fatal(d.Issues)
			}
		})
	}
}
func TestRecovery(t *testing.T) {
	cases := []struct{ src, code, marker, fixed string }{
		{"A [[note\n\nA visible ending.", "unclosed-note", "[[", "A [[note]]\n\nA visible ending."},
		{"/* draft\n\nINT. BRIDGE - DAY\n\nA visible ending.", "unclosed-boneyard", "/*", "/* draft */\n\nINT. BRIDGE - DAY\n\nA visible ending."},
		{"]]\n\nA visible ending.", "unmatched-closer", "]]", "[[annotation]]\n\nA visible ending."},
		{"*/\n\nA visible ending.", "unmatched-closer", "*/", "/*annotation*/\n\nA visible ending."},
		{"MARA ^\nA visible ending.", "orphan-dual", "^", "MARA\nA visible ending."},
		{"MARA\n(under her breath\nA visible ending.", "unfinished-parenthetical", "(under her breath", "MARA\n(under her breath)\nA visible ending."},
	}
	for _, c := range cases {
		t.Run(c.code+c.marker, func(t *testing.T) {
			d := parse(t, c.src)
			if len(d.Issues) != 1 {
				t.Fatalf("issues %#v", d.Issues)
			}
			i := d.Issues[0]
			if i.Code != c.code || d.Source[i.Range.Start:i.Range.End] != c.marker {
				t.Fatal(i)
			}
			if i.BlockID == "" || i.Suggestion == "" {
				t.Fatal("missing repair context", i)
			}
			var text strings.Builder
			for _, b := range visibleBlocks(d) {
				text.WriteString(b.Text)
			}
			if !strings.Contains(text.String(), "A visible ending.") {
				t.Fatalf("recovery lost source: %q", text.String())
			}
			if got := parse(t, c.fixed); len(got.Issues) > 0 {
				t.Fatal(got.Issues)
			}
		})
	}
	for _, s := range []string{"A \\[[ literal.", "A \\/* literal.", "A value ]] beside prose.", "A value */ beside prose.", "@mara\nYes.", "MARA\nA (parenthesis in prose."} {
		if d := parse(t, s); len(d.Issues) > 0 {
			t.Fatalf("false positive %q %#v", s, d.Issues)
		}
	}
}
func TestOriginalSourceMapping(t *testing.T) {
	src := "\xef\xbb\xbfTitle: 雨\r\nAuthor: Zoë\r\n\r\nINT. CAFÉ - DAY #2B#\r\n\r\n\tÉva sees [[bad\r\n\r\n@小雨\r(unfinished\rHello."
	d := parse(t, src)
	if d.Source != src {
		t.Fatal("source altered")
	}
	if got := d.Location(3); got != (Position{1, 1}) {
		t.Fatal(got)
	}
	bad := strings.Index(src, "[[")
	if got := d.Location(bad); got != (Position{6, 11}) {
		t.Fatal(got)
	}
	if d.SourceLine(6) != "\tÉva sees [[bad" {
		t.Fatal(d.SourceLine(6))
	}
	for _, i := range d.Issues {
		if i.Range.Start < 0 || i.Range.End > len(src) || !strings.Contains(src[i.Range.Start:i.Range.End], map[string]string{"unclosed-note": "[[", "unfinished-parenthetical": "("}[i.Code]) {
			t.Fatal(i)
		}
	}
	var check func([]Block)
	check = func(bs []Block) {
		for _, b := range bs {
			if b.Span.Start < 3 || b.Span.End > len(src) || b.Span.Start > b.Span.End {
				t.Fatal(b)
			}
			check(b.Children)
		}
	}
	check(d.Blocks)
}
func TestInputLimits(t *testing.T) {
	for _, src := range [][]byte{{0xff}, {0}, {1}, []byte(strings.Repeat("x", MaxBytes+1)), []byte(strings.Repeat("\n", MaxLines+1))} {
		if _, e := Parse(src); e == nil {
			t.Fatal("invalid or oversized input accepted")
		}
	}
}
func TestGolden(t *testing.T) {
	files, e := filepath.Glob("../../testdata/parser/*.fountain")
	if e != nil {
		t.Fatal(e)
	}
	if len(files) == 0 {
		t.Fatal("missing fixtures")
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			src, e := os.ReadFile(f)
			if e != nil {
				t.Fatal(e)
			}
			d, e := Parse(src)
			if e != nil {
				t.Fatal(e)
			}
			data, e := json.MarshalIndent(d, "", "  ")
			if e != nil {
				t.Fatal(e)
			}
			data = append(data, '\n')
			golden := strings.TrimSuffix(f, ".fountain") + ".json"
			if os.Getenv("KOF_UPDATE_GOLDENS") == "1" {
				if e := os.WriteFile(golden, data, 0644); e != nil {
					t.Fatal(e)
				}
			}
			want, e := os.ReadFile(golden)
			if e != nil {
				t.Fatal(e)
			}
			if string(want) != string(data) {
				t.Fatalf("AST/range golden differs for %s", f)
			}
		})
	}
}
func FuzzParse(f *testing.F) {
	for _, s := range []string{"", "INT. CANAL - DAY\n\nMARA\nHello.", "\xef\xbb\xbfA [[note\r\n\r\nB", "**a *b***", "/* unclosed", "@小雨 ^\n你好。"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, s []byte) {
		if len(s) > 1<<17 {
			t.Skip()
		}
		d, e := Parse(s)
		if e != nil {
			return
		}
		if d.Source != string(s) {
			t.Fatal("source mutation")
		}
		var check func([]Block)
		check = func(bs []Block) {
			for _, b := range bs {
				if b.Span.Start < 0 || b.Span.End > len(s) || b.Span.Start > b.Span.End {
					t.Fatal("invalid span")
				}
				check(b.Children)
			}
		}
		check(d.Blocks)
		for _, i := range d.Issues {
			if i.Range.Start < 0 || i.Range.End > len(s) || i.Range.Start > i.Range.End {
				t.Fatal("invalid issue range")
			}
		}
	})
}
func BenchmarkParse250KiB(b *testing.B) {
	src := []byte(strings.Repeat("INT. CANAL - NIGHT\n\nRain taps the railing.\n\nMARA\n(quietly)\nWait for the bell.\n\n", 3400))
	b.SetBytes(int64(len(src)))
	for b.Loop() {
		if _, e := Parse(src); e != nil {
			b.Fatal(e)
		}
	}
}

func TestNoteBoundaryAndStructuralRecovery(t *testing.T) {
	for _, space := range []string{"", " ", "\t"} {
		src := "A [[note\n" + space + "\nA later line]] stays visible."
		d := parse(t, src)
		if len(d.Issues) != 1 || d.Issues[0].Code != "unclosed-note" {
			t.Fatalf("%q: %#v", space, d.Issues)
		}
		if !strings.Contains(visibleBlocks(d)[len(visibleBlocks(d))-1].Text, "stays visible.") {
			t.Fatal("lost recovery text")
		}
	}
	for _, src := range []string{"/*unfinished *soft* rain", "A */ literal", "MARA ^"} {
		d := parse(t, src)
		if strings.HasPrefix(src, "/*") && !strings.HasPrefix(visibleBlocks(d)[0].Text, "/*") {
			t.Fatal("recovery marker interpreted as emphasis")
		}
		if src == "MARA ^" && (len(d.Issues) != 1 || d.Issues[0].Code != "orphan-dual") {
			t.Fatal(d.Issues)
		}
	}
	src := strings.Repeat("A [[small note]] bell.\n\n", 5000)
	if _, e := Parse([]byte(src)); e != nil {
		t.Fatalf("small valid notes exceeded work limit: %v", e)
	}
}

func TestLongMultilineBlocks(t *testing.T) {
	line := "The fountain keeps singing."
	body := strings.TrimSuffix(strings.Repeat(line+"\n", 12000), "\n")
	for _, prefix := range []string{"", "MARA\n"} {
		d := parse(t, prefix+body)
		bs := visibleBlocks(d)
		if len(bs) != 1 {
			t.Fatalf("%d blocks", len(bs))
		}
		b := bs[0]
		if prefix != "" {
			b = b.Children[1]
		}
		if b.Text != body {
			t.Fatal("long multiline text lost or duplicated")
		}
		if b.Span.End != len(prefix)+len(body) || b.Span.Start != len(prefix) {
			t.Fatal(b.Span)
		}
	}
	d := parse(t, "Title:\n"+strings.Repeat("   The fountain keeps singing.\n", 12000))
	if d.Blocks[0].Children[0].Text != body {
		t.Fatal("long title metadata lost or duplicated")
	}
}
func BenchmarkLongMultiline(b *testing.B) {
	for _, lines := range []int{1000, 10000} {
		b.Run(fmt.Sprintf("%d-lines", lines), func(b *testing.B) {
			src := []byte("MARA\n" + strings.Repeat("The fountain keeps singing.\n", lines))
			b.SetBytes(int64(len(src)))
			for b.Loop() {
				if _, e := Parse(src); e != nil {
					b.Fatal(e)
				}
			}
		})
	}
}

func TestDiagnosticDisplayOffsets(t *testing.T) {
	cases := []struct{ source, visiblePrefix string }{
		{"A [[unfinished", "A "},
		{"\ufeff!😀\t**quiet** \\* [[unfinished\r\n", "😀    quiet * "},
		{"A [[valid hidden note]] *bell* [[unfinished", "A  bell "},
		{"MARA\r\n   (unfinished\r\nYes.", ""},
		{"@小雨 ^\nYes.", "小雨"},
	}
	for _, c := range cases {
		t.Run(c.source, func(t *testing.T) {
			d := parse(t, c.source)
			if len(d.Issues) != 1 {
				t.Fatal(d.Issues)
			}
			issue := d.Issues[0]
			start, ok := d.DisplayOffset(issue.BlockID, issue.Range.Start)
			if !ok {
				t.Fatal("missing diagnostic display map")
			}
			want := 0
			for _, r := range c.visiblePrefix {
				if r > 0xffff {
					want += 2
				} else {
					want++
				}
			}
			if start != want {
				t.Fatalf("display offset %d, want %d (%q)", start, want, c.visiblePrefix)
			}
			end, ok := d.DisplayOffset(issue.BlockID, issue.Range.End)
			if !ok || end < start {
				t.Fatalf("end offset %d %v", end, ok)
			}
			if issue.Code == "unclosed-note" && end != start+2 {
				t.Fatalf("marker end %d, want %d", end, start+2)
			}
			if issue.Code == "orphan-dual" && end != start {
				t.Fatal("hidden caret must map to insertion boundary")
			}
			if _, ok := d.DisplayOffset("unknown", 0); ok {
				t.Fatal("invented source map")
			}
		})
	}
	source := strings.Repeat("A *quiet* fountain.\n", 12000) + "A [[unfinished"
	d := parse(t, source)
	issue := d.Issues[0]
	offset, ok := d.DisplayOffset(issue.BlockID, issue.Range.Start)
	if !ok || offset != len(strings.Repeat("A quiet fountain.\n", 12000))+2 {
		t.Fatalf("long block offset %d %v", offset, ok)
	}
}

func TestClosedParenthesisFollowedByDialogueIsNotWarning(t *testing.T) {
	d := parse(t, "MARA\n(As you said) this is the plan.")
	if len(d.Issues) != 0 {
		t.Fatalf("closed prose parenthesis diagnosed: %#v", d.Issues)
	}
	if got := d.Blocks[0].Children[1]; got.Kind != "dialogue" || got.Text != "(As you said) this is the plan." {
		t.Fatal(got)
	}
}
