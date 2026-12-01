// kof-check exercises actual AppKit and WKWebView. It is never bundled in releases.
package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"

	"github.com/oxenmentalist/king-of-fountains/internal/app"
	"strings"
	"syscall"
	"time"

	"github.com/oxenmentalist/king-of-fountains/internal/fountain"
	"github.com/oxenmentalist/king-of-fountains/internal/native"
	"github.com/oxenmentalist/king-of-fountains/internal/render"
)

type assertion struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail any    `json:"detail,omitempty"`
}
type sample struct {
	Name         string  `json:"name"`
	Milliseconds float64 `json:"milliseconds"`
	Bytes        int     `json:"bytes"`
	Pages        any     `json:"pages,omitempty"`
}
type report struct {
	Passed   bool               `json:"passed"`
	Platform string             `json:"platform"`
	Go       string             `json:"go"`
	Tests    []assertion        `json:"tests"`
	Samples  []sample           `json:"samples"`
	Error    string             `json:"error,omitempty"`
	Metrics  map[string]float64 `json:"metrics,omitempty"`
}
type suite struct {
	activeID   uint64
	controller *app.Controller
	events     chan native.Event
	backlog    []native.Event
	token      uint64
	revision   uint64
	report     report
}

func (s *suite) check(name string, passed bool, detail any) {
	s.report.Tests = append(s.report.Tests, assertion{name, passed, detail})
	fmt.Fprintf(os.Stderr, "%s: %t\n", name, passed)
}
func (s *suite) wait(kind string, id, token uint64) native.Event {
	match := func(e native.Event) bool {
		return e.Kind == kind && (id == 0 || id == e.ID) && (token == 0 || token == e.Token)
	}
	for i, e := range s.backlog {
		if match(e) {
			s.backlog = append(s.backlog[:i], s.backlog[i+1:]...)
			return e
		}
	}
	timer := time.NewTimer(45 * time.Second)
	defer timer.Stop()
	for {
		select {
		case e := <-s.events:
			if kind == "loaded" && e.Kind == "error" && e.ID == id && e.Token == token {
				panic("native layout: " + e.Value)
			}
			if match(e) {
				return e
			}
			s.backlog = append(s.backlog, e)
		case <-timer.C:
			panic(fmt.Sprintf("timed out waiting for %s id=%d token=%d; pending=%v", kind, id, token, s.backlog))
		}
	}
}
func (s *suite) evaluate(script string) any {
	s.token++
	id := s.activeID
	if id == 0 {
		id = 1
	}
	native.Evaluate(id, s.token, script)
	event := s.wait("evaluated", id, s.token)
	var value any
	if err := json.Unmarshal([]byte(event.Value), &value); err != nil {
		panic(err)
	}
	return value
}
func (s *suite) inspect() map[string]any {
	value := s.evaluate("KOF.inspect()")
	m, ok := value.(map[string]any)
	if !ok {
		panic(fmt.Sprintf("invalid inspector: %#v", value))
	}
	return m
}
func (s *suite) load(name, source string) map[string]any {
	s.revision++
	started := time.Now()
	doc, err := fountain.Parse([]byte(source))
	if err != nil {
		panic(err)
	}
	payload, err := render.Payload(doc, "/tmp/native-check.fountain", s.revision)
	if err != nil {
		panic(err)
	}
	native.Begin(1, s.revision)
	stopTelemetry := make(chan struct{})
	defer close(stopTelemetry)
	go func() {
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				native.Evaluate(1, ^uint64(0), "KOF.inspect().layoutProgress")
			case <-stopTelemetry:
				return
			}
		}
	}()
	native.Update(1, s.revision, payload)
	event := s.wait("loaded", 1, s.revision)
	_ = event
	geometry := s.inspect()
	s.report.Samples = append(s.report.Samples, sample{name, float64(time.Since(started).Microseconds()) / 1000, len(source), geometry["pages"]})
	return geometry
}
func number(v any) float64 { n, _ := v.(float64); return n }
func (s *suite) geometry(name string, g map[string]any) {
	s.check(name+" fonts loaded", g["fontReady"] == true, g["fontReady"])
	s.check(name+" pages have no overflow", number(g["overflowCount"]) == 0, g)
	s.check(name+" produced pages", number(g["pages"]) >= 1, g["pages"])
}
func fixture() string {
	return "Title: The Last Fountain\nCredit: Written by\nAuthor: A. Writer\nDraft date: November 2026\nContact:\n    writer@example.test\n\nINT. CONSERVATORY - DAWN #1#\n\nA fountain waits in a room full of light. **Gold**, *water*, and _silence_. 日本語 café 👑.\n\nMARA (quietly)\nIs anyone there?\n\nELI ^\nOnly the water.\n\n> THE WATER REMEMBERS <\n\n~One small drop\n~One long day\n\n# A hidden section\n= A hidden synopsis\n[[A hidden note]]\n/* A hidden boneyard */\n\n> CUT TO:\n\nEXT. GARDEN - DAY\n\n!<script>window.pwned = true</script><img src=\"https://example.test/private\">\n\n" + strings.Repeat("EXT. GARDEN - DAY\n\nA traveler crosses the garden, counting the quiet fountains.\n\nMARA\nThere is still time to change the ending.\n\n", 60)
}
func (s *suite) run(snapshot, fixturePath string, stress, missingFonts bool, idle int) {
	s.wait("ready", 0, 0)
	native.Show(1, "/tmp/native-check.fountain")
	s.wait("opened", 1, 0)
	s.wait("web-ready", 1, 0)
	source := fixture()
	if fixturePath != "" {
		b, err := os.ReadFile(fixturePath)
		if err != nil {
			panic(err)
		}
		source = string(b)
	}
	if missingFonts {
		s.revision++
		doc, err := fountain.Parse([]byte(source))
		if err != nil {
			panic(err)
		}
		p, err := render.Payload(doc, "/tmp/native-check.fountain", s.revision)
		if err != nil {
			panic(err)
		}
		native.Begin(1, s.revision)
		native.Update(1, s.revision, p)
		e := s.wait("error", 1, s.revision)
		s.check("missing fonts produce visible failure", e.Value != "", e.Value)
		return
	}
	first := s.load("initial", source)
	s.geometry("initial", first)
	s.check("script source stays inert", s.evaluate(`typeof globalThis.pwned === 'undefined' && !document.querySelector('#pages script, #pages img, #pages iframe')`) == true, nil)
	if snapshot != "" {
		p, err := filepath.Abs(snapshot)
		if err != nil {
			panic(err)
		}
		if err = os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			panic(err)
		}
		s.capturePNG(p)
		if fixturePath == "" {
			for _, size := range []struct {
				name  string
				width int
			}{{"script", 940}, {"narrow", 430}} {
				native.Resize(1, size.width, 800)
				for _, theme := range []string{"light", "dark"} {
					s.evaluate(`KOF.command('theme','` + theme + `');KOF.command('zoom-fit');document.querySelector('#pages .scene').closest('.page-slot').scrollIntoView({block:'start'});true`)
					s.capturePNG(strings.TrimSuffix(p, filepath.Ext(p)) + "-" + size.name + "-" + theme + ".png")
				}
			}
			native.Resize(1, 940, 800)
			s.evaluate(`KOF.command('theme','system');KOF.command('zoom-reset');true`)
		}
	}
	if idle > 0 {
		fmt.Fprintf(os.Stderr, "idle measurement pid=%d seconds=%d\n", os.Getpid(), idle)
		var startUsage, endUsage syscall.Rusage
		_ = syscall.Getrusage(syscall.RUSAGE_SELF, &startUsage)
		start := time.Now()
		time.Sleep(time.Duration(idle) * time.Second)
		_ = syscall.Getrusage(syscall.RUSAGE_SELF, &endUsage)
		cpu := func(r syscall.Rusage) float64 {
			return float64(r.Utime.Sec+r.Stime.Sec) + float64(r.Utime.Usec+r.Stime.Usec)/1e6
		}
		s.report.Metrics = map[string]float64{"native_process_idle_cpu_percent": 100 * (cpu(endUsage) - cpu(startUsage)) / time.Since(start).Seconds(), "native_process_max_rss_bytes": float64(endUsage.Maxrss), "idle_sample_seconds": time.Since(start).Seconds()}
	}
	if fixturePath != "" {
		return
	}
	s.check("author-only material excluded", s.evaluate(`!document.querySelector('#pages').textContent.includes('A hidden note') && !document.querySelector('#pages').textContent.includes('A hidden boneyard') && !document.querySelector('#pages').textContent.includes('A hidden synopsis')`) == true, nil)
	s.evaluate(`KOF.command('find'); document.querySelector('#find-query').value='Gold, water'; document.querySelector('#find-query').dispatchEvent(new Event('input')); true`)
	s.check("find crosses emphasis boundaries", s.evaluate(`document.querySelector('#find-result').textContent.startsWith('1 of 1')`) == true, nil)
	s.evaluate(`document.querySelector('#find-query').value=''; document.querySelector('#find-query').dispatchEvent(new Event('input')); document.querySelector('#find-close').click(); KOF.command('source'); document.querySelector('#reader').focus(); KOF.command('select-all'); true`)
	s.check("select all excludes source-only material and chrome", s.evaluate(`getSelection().toString().toLowerCase().includes('the last fountain') && !getSelection().toString().includes('A hidden note') && !getSelection().toString().includes('Open in editor')`) == true, nil)
	s.evaluate(`getSelection().removeAllRanges(); document.querySelector('#inspector-close').click(); true`)

	before := s.inspect()
	native.Action(1, "zoom-in")
	s.evaluate("true")
	after := s.inspect()
	s.check("zoom preserves pagination and text", before["pages"] == after["pages"] && before["textHash"] == after["textHash"] && number(after["zoom"]) > number(before["zoom"]), after)
	native.Resize(1, 430, 500)
	s.evaluate("true")
	narrow := s.inspect()
	s.check("narrow windows preserve physical pagination", narrow["pages"] == before["pages"] && narrow["textHash"] == before["textHash"], narrow)
	native.Resize(1, 940, 800)
	native.Action(1, "zoom-reset")
	s.evaluate("true")
	for _, theme := range []string{"dark", "light", "system"} {
		s.evaluate(`KOF.command('theme','` + theme + `'); true`)
		g := s.inspect()
		s.check(theme+" theme preserves page geometry", g["pages"] == before["pages"] && g["textHash"] == before["textHash"], nil)
	}
	broken := "INT. ROOM - DAY\n\nAn unfinished [[note\n\nMARA\n(still waiting\nHello.\n"
	g := s.load("diagnostics", broken)
	s.check("recoverable syntax exposes issues", number(g["issues"]) >= 1, g)
	s.evaluate(`KOF.command('issues'); true`)
	s.check("source inspector exposes repair", s.evaluate(`!document.querySelector('#inspector').hidden && document.querySelector('#issue-list').textContent.length > 0`) == true, nil)
	fixed := "INT. ROOM - DAY\n\nAn unfinished [[note]]\n\nMARA\n(still waiting)\nHello.\n"
	g = s.load("repaired", fixed)
	s.check("repair clears current diagnostics", number(g["issues"]) == 0, g)
	s.evaluate(`KOF.command('issues'); true`)
	longSpeech := "MARA\n" + strings.Repeat("The fountain keeps singing. ", 2500) + "\n\nELI ^\n" + strings.Repeat("The answer is in the water. ", 2000) + "\n"
	g = s.load("long-dialogue", longSpeech)
	s.geometry("long dual dialogue", g)
	s.check("long dual dialogue spans pages", number(g["pages"]) > 2, g["pages"])
	longDoc, _ := fountain.Parse([]byte(longSpeech))
	var speechTexts []string
	var collectSpeech func([]fountain.Block)
	collectSpeech = func(blocks []fountain.Block) {
		for _, block := range blocks {
			if block.Kind == "dialogue" {
				speechTexts = append(speechTexts, block.Text)
			}
			collectSpeech(block.Children)
		}
	}
	collectSpeech(longDoc.Blocks)
	sort.Strings(speechTexts)
	wantSpeech, _ := json.Marshal(speechTexts)
	s.check("both dual dialogue columns survive every page split", s.evaluate(`(() => {const groups={};for(const node of document.querySelectorAll('#pages .dialogue'))groups[node.dataset.id]=(groups[node.dataset.id]||'')+node.textContent; return JSON.stringify(Object.values(groups).sort())===JSON.stringify(`+string(wantSpeech)+`);})()`) == true, nil)

	g = s.load("long-title", "Title: "+strings.Repeat("The Fountain ", 500)+"\nAuthor: A. Writer\nContact:\n    "+strings.Repeat("A long address ", 500)+"\n\nINT. ROOM - DAY\n\nThe script survives its title page.\n")
	s.geometry("long metadata", g)
	var anchorSource strings.Builder
	for n := 0; n < 100; n++ {
		fmt.Fprintf(&anchorSource, "!Paragraph %04d keeps a clear anchor in the screenplay.\n\n", n)
	}
	s.load("anchor-before", anchorSource.String())
	s.evaluate(`(() => {const block=[...document.querySelectorAll('#pages .action')].find(n=>n.textContent.includes('Paragraph 0060'));block.scrollIntoView({block:'start'});document.querySelector('#reader').focus();const node=block.firstChild.firstChild||block.firstChild;const range=document.createRange();range.setStart(node,0);range.setEnd(node,14);getSelection().removeAllRanges();getSelection().addRange(range);globalThis.anchorCheck={selection:getSelection().toString(),top:block.getBoundingClientRect().top};return true;})()`)
	s.load("anchor-after", "!An insertion above the reader.\n\n"+anchorSource.String())
	s.check("reload preserves source selection and reading anchor", s.evaluate(`(() => {const block=[...document.querySelectorAll('#pages .action')].find(n=>n.textContent.includes('Paragraph 0060'));return getSelection().toString()===anchorCheck.selection && Math.abs(block.getBoundingClientRect().top-anchorCheck.top)<2;})()`) == true, nil)
	g = s.load("empty", "")
	s.check("empty screenplay is valid", number(g["issues"]) == 0, g)
	// Request a newer revision before the older layout finishes. The isolated
	// controller and native bridge must both reject the delayed update.
	s.revision++
	old := s.revision
	doc, _ := fountain.Parse([]byte(strings.Repeat("An older view.\n\n", 1000)))
	p, _ := render.Payload(doc, "/tmp/native-check.fountain", old)
	native.Begin(1, old)
	native.Update(1, old, p)
	current := s.load("latest-revision", "!THE LATEST REVISION\n")
	native.Update(1, old, p)
	s.evaluate("true")
	last := s.inspect()
	s.check("older result cannot replace latest revision", last["revision"] == current["revision"] && s.evaluate(`document.querySelector('#pages').textContent.includes('THE LATEST REVISION')`) == true, last)
	s.checkNavigation(snapshot)
	s.checkPDF()
	if stress {
		unit := "EXT. GARDEN - DAY\n\n!" + strings.Repeat("A traveler crosses the garden, listening to the fountains and waiting for the morning light. ", 12) + "\n\n===\n\n"
		src := strings.Repeat(unit, (1<<20)/len(unit)+1)
		g = s.load("stress-1MiB", src)
		s.geometry("1 MiB stress", g)
	}
	native.Close(1)
	s.wait("closed", 1, 0)
	s.wait("disposed", 1, 0)
	s.check("closed native document is released", true, nil)
}
func main() {
	snapshot := flag.String("snapshot", "", "write initial WKWebView capture to PNG")
	fixturePath := flag.String("fixture", "", "inspect only this Fountain file")
	stress := flag.Bool("stress", false, "also render a 1 MiB screenplay")
	liveWatch := flag.Bool("live-watch", false, "exercise directory watches through the real native renderer and measure 12 saves")
	missingFonts := flag.Bool("missing-fonts", false, "verify missing font failure instead of normal checks")
	idle := flag.Int("idle-seconds", 0, "pause for external idle profiling (0–60)")
	flag.Parse()
	if *idle < 0 || *idle > 60 {
		fmt.Fprintln(os.Stderr, "idle-seconds must be 0–60")
		os.Exit(2)
	}
	runtime.LockOSThread()
	os.Setenv("KOF_CHECK", "1")
	s := &suite{events: make(chan native.Event, 4096), report: report{Platform: runtime.GOOS + "/" + runtime.GOARCH, Go: runtime.Version()}}
	if *liveWatch {
		s.controller = app.New(checkUI{s.events})
		defer s.controller.Shutdown()
	}
	nativeEvents := make(chan native.Event, 4096)
	processed := make(chan struct{})
	native.Handler = func(e native.Event) { nativeEvents <- e }
	go func() {
		defer close(processed)
		for e := range nativeEvents {
			if s.controller != nil {
				switch e.Kind {
				case "loaded":
					s.controller.Loaded(e.ID, e.Token)
				case "error":
					s.controller.LayoutError(e.ID, e.Token, e.Value)
				case "closed":
					s.controller.Close(e.ID)
				case "reload":
					s.controller.Reload(e.ID)
				case "renderer-reset":
					s.controller.RendererReset(e.ID)
				case "activated":
					s.controller.Activate()
				}
			}
			if e.Kind == "evaluated" && e.Token == ^uint64(0) {
				fmt.Fprintln(os.Stderr, "layout progress:", e.Value)
				continue
			}
			s.events <- e
		}
	}()
	done := make(chan report, 1)
	go func() {
		defer func() {
			if v := recover(); v != nil {
				s.report.Error = fmt.Sprint(v)
			}
			s.report.Passed = s.report.Error == ""
			for _, a := range s.report.Tests {
				s.report.Passed = s.report.Passed && a.Passed
			}
			done <- s.report
			native.Stop()
		}()
		if *liveWatch {
			s.runLiveWatch()
		} else {
			s.run(*snapshot, *fixturePath, *stress, *missingFonts, *idle)
		}
	}()
	shell := render.Shell()
	if *missingFonts { // Corrupt each embedded font, retaining the real resource-loading path.
		for {
			start := strings.Index(shell, "data:font/ttf;base64,")
			if start < 0 {
				break
			}
			end := strings.Index(shell[start:], ")")
			if end < 0 {
				break
			}
			shell = shell[:start] + "data:font/invalid;base64,AA==" + shell[start+end:]
		}
	}
	native.Run(shell, render.Script())
	close(nativeEvents)
	<-processed
	result := <-done
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(result)
	if !result.Passed {
		os.Exit(1)
	}
}

type checkUI struct{ events chan native.Event }

func (u checkUI) Show(id uint64, path string)           { native.Show(id, path) }
func (u checkUI) Unchanged(id, rev uint64)              { native.Unchanged(id, rev) }
func (u checkUI) Follow(id uint64, line int)            { native.Follow(id, line) }
func (u checkUI) Focus(id uint64)                       { native.Focus(id) }
func (u checkUI) Close(id uint64)                       { native.Close(id) }
func (u checkUI) Begin(id, rev uint64)                  { native.Begin(id, rev) }
func (u checkUI) Update(id, rev uint64, payload string) { native.Update(id, rev, payload) }
func (u checkUI) Status(id, rev uint64, message string) { native.Status(id, rev, message) }
func (u checkUI) Error(id, rev uint64, message string) {
	native.Error(id, rev, message)
	u.events <- native.Event{Kind: "file-error", ID: id, Value: message, Token: rev}
}
func writeFile(path, source string) {
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		panic(err)
	}
}
func (s *suite) runLiveWatch() {
	s.wait("ready", 0, 0)
	dir, err := os.MkdirTemp("", "kof-native-watch-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "-Draft 日本語 with spaces.fountain")
	var body strings.Builder
	body.WriteString("INT. GARDEN - DAY\n\n")
	for i := 0; body.Len() < 250<<10; i++ {
		fmt.Fprintf(&body, "!Fountain %06d catches the morning light while a traveler waits beside the water.\n\n", i)
	}
	source := body.String()
	writeFile(path, source)
	sum := sha256.Sum256([]byte(source))
	started := time.Now()
	id := s.controller.Open(path)
	s.report.Samples = append(s.report.Samples, sample{"open-call", float64(time.Since(started).Microseconds()) / 1000, len(source), nil})
	s.activeID = id
	s.wait("opened", id, 0)
	s.report.Samples = append(s.report.Samples, sample{"native-window-open", float64(time.Since(started).Microseconds()) / 1000, len(source), nil})
	s.wait("web-ready", id, 0)
	s.report.Samples = append(s.report.Samples, sample{"webkit-ready", float64(time.Since(started).Microseconds()) / 1000, len(source), nil})
	s.wait("loaded", id, 0)
	g := s.inspect()
	s.report.Samples = append(s.report.Samples, sample{"open-250KiB", float64(time.Since(started).Microseconds()) / 1000, len(source), g["pages"]})
	s.geometry("250 KiB screenplay", g)
	b, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	s.check("opening does not modify screenplay bytes", sha256.Sum256(b) == sum, nil)
	same := s.controller.Open(filepath.Join(dir, ".", filepath.Base(path)))
	s.check("normalized path focuses existing window", same == id, nil)
	alias := filepath.Join(dir, "alias.fountain")
	if err = os.Symlink(path, alias); err != nil {
		panic(err)
	}
	same = s.controller.Open(alias)
	s.check("symlink alias focuses existing window", same == id, nil)
	var timings []float64
	for i := 0; i < 12; i++ {
		current := fmt.Sprintf("!SAVE %02d\n\n", i) + source
		started = time.Now()
		if i%2 == 0 {
			writeFile(path, current)
		} else {
			temp := filepath.Join(dir, "replacement.tmp")
			writeFile(temp, current)
			if err = os.Rename(temp, path); err != nil {
				panic(err)
			}
		}
		s.wait("loaded", id, 0)
		ms := float64(time.Since(started).Microseconds()) / 1000
		timings = append(timings, ms)
		kind := "direct-save"
		if i%2 == 1 {
			kind = "atomic-save"
		}
		s.report.Samples = append(s.report.Samples, sample{kind, ms, len(current), nil})
		s.check(fmt.Sprintf("save %02d reaches native view", i), s.evaluate(fmt.Sprintf(`document.querySelector('#pages').textContent.includes('SAVE %02d')`, i)) == true, nil)
	}
	sort.Float64s(timings)
	s.report.Samples = append(s.report.Samples, sample{"save-to-visible-p95", timings[len(timings)-1], len(source), nil})
	before := s.inspect()
	if err = os.Remove(path); err != nil {
		panic(err)
	}
	failure := s.wait("file-error", id, 0)
	after := s.inspect()
	s.check("deletion retains last successful view", after["textHash"] == before["textHash"] && strings.Contains(strings.ToLower(failure.Value), "missing"), failure.Value)
	writeFile(path, "!RECREATED AFTER DELETE\n")
	s.wait("loaded", id, 0)
	s.check("recreation resumes live updates", s.evaluate(`document.querySelector('#pages').textContent.includes('RECREATED AFTER DELETE')`) == true, nil)
	writeFile(path, "")
	s.wait("loaded", id, 0)
	s.check("stable empty save becomes an empty screenplay", s.evaluate(`document.querySelector('#pages').textContent.includes('This screenplay is empty')`) == true, nil)
	writeFile(path, "INT. ROOM - DAY\n\n[[broken note\n")
	s.wait("loaded", id, 0)
	s.check("live malformed source has current diagnostics", number(s.inspect()["issues"]) > 0, nil)
	writeFile(path, "INT. ROOM - DAY\n\n[[repaired note]]\n")
	s.wait("loaded", id, 0)
	s.check("external repair clears native diagnostics", number(s.inspect()["issues"]) == 0, nil)
	followSource := "INT. FIRST ROOM - DAY\n\nA room.\n\n===\n\nEXT. SECOND SCENE - NIGHT\n\nA street.\n"
	writeFile(path, followSource)
	s.wait("loaded", id, 0)
	s.check("saved document accepts cursor locations through aliases", s.controller.Follow(alias, 7), nil)
	s.check("controller cursor update reaches native scene navigation", s.evaluate(`document.querySelector('#outline-list [aria-current]').textContent.includes('SECOND SCENE')`) == true, nil)
	writeFile(path, "!A new opening.\n\n"+followSource)
	s.controller.Reload(id)
	s.controller.Follow(path, 9)
	s.wait("loaded", id, 0)
	s.check("cursor following survives a source revision", s.evaluate(`KOF.inspect().followLine===9 && document.querySelector('#outline-list [aria-current]').textContent.includes('SECOND SCENE')`) == true, s.inspect())

	native.Close(id)
	s.wait("closed", id, 0)
	s.wait("disposed", id, 0)
	target2 := filepath.Join(dir, "target-two.fountain")
	writeFile(target2, "!THE SECOND TARGET\n")
	id = s.controller.Open(alias)
	s.activeID = id
	s.wait("opened", id, 0)
	s.wait("loaded", id, 0)
	if err = os.Remove(alias); err != nil {
		panic(err)
	}
	if err = os.Symlink(target2, alias); err != nil {
		panic(err)
	}
	s.wait("loaded", id, 0)
	s.check("retargeted symlink loads new target", s.evaluate(`document.querySelector('#pages').textContent.includes('THE SECOND TARGET')`) == true, nil)
	native.Close(id)
	s.wait("closed", id, 0)
	s.wait("disposed", id, 0)
	s.check("native watch sessions close cleanly", true, nil)
}

func (s *suite) capturePNG(path string) {
	s.token++
	id := s.activeID
	if id == 0 {
		id = 1
	}
	native.Snapshot(id, s.token, path)
	e := s.wait("snapshot", id, s.token)
	s.check("native screenshot saved", e.Value == path, e.Value)
}
