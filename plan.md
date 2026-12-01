# KING OF FOUNTAINS — implementation plan

Status: implemented as a local macOS app on 2026-11-30. Native validation results and remaining release checks are recorded in [docs/validation.md](docs/validation.md). The core requirements below remain the product contract, extended on 2026-12-01 with the navigation, Neovim following, and PDF features described below.

## 1. Product and scope

Build a small macOS app for writers who keep screenplays as local Fountain files and edit them in an external text editor. The central loop is **open → read → edit elsewhere → save → see the updated screenplay**. The preview must interpret Fountain correctly, remain responsive, and make malformed markup easy to locate and repair.

The deliverable is now a runnable `.app`, the `kof` launcher, a local release ZIP, original fixtures, and automated Go/native checks. Build with `make build`; measured results and explicit verification gaps are maintained in `docs/validation.md`.

### Required for v1

- Open UTF-8 `.fountain` files via `kof <path>`, native Open, Finder Open With, and drag/drop. Allow explicitly selected plain-text `.txt` scripts without claiming all text files by default.
- One document per native window. Reopening the same normalized path focuses its window. Support spaces, Unicode, and leading-dash filenames.
- Render all official Fountain elements, with conventional screenplay geometry and paginated on-screen output.
- Automatically watch each open file, including saves that replace the file. Preserve the reader's place and zoom.
- Highlight recoverable syntax problems, show their exact source locations, explain a manual repair, and update diagnostics with the rendered revision.
- Read-only operation: inspect source and launch an editor, but never rewrite a screenplay or apply automatic fixes.
- Work offline. Retain the last successfully loaded view when a read or reload fails and visibly identify it as stale.
- Native menus, keyboard navigation, copy/select, find, manual reload, zoom, and System/Light/Dark appearance.

### Added on 2026-12-01

- Collapsible scene outline with Fountain section hierarchy, source-line mapping, scene numbers, and page references. Sidebar navigation preserves screenplay geometry.
- Optional Neovim integration sends saved-buffer cursor locations through a private current-user Unix socket while the viewer runs. It follows existing documents without opening or activating windows. This is not an always-running service.
- Native PDF export freezes the current completed layout, renders clean vector pages in an isolated WKWebView, and assembles US Letter pages with system CoreGraphics. Output omits all author-only material and viewer annotations. No new third-party dependency.
- Unchanged source snapshots explicitly settle the new revision without repagination, keeping export availability and queued cursor following correct.

### Deferred

An integrated editor, autosave, direct printing, Final Draft import/export, collaborative writing, accounts, project databases, cloud services, mobile/Windows/Linux ports, general plugin infrastructure, screenplay-writing advice, and an always-running background service. Recent-file persistence can follow the core loop. Automatic professional continuation marks and exact pagination parity with Final Draft are also outside v1.

Local filesystems are the supported live-watch target. Network shares and provider-backed placeholders may require manual reload; expose watcher limitations instead of silently claiming live updates. Do not change default file associations during installation.

## 2. What to carry over from King of Lunch

Reference inspected: [King of Lunch at `a1f85e9`](https://github.com/oxenmentalist/king-of-lunch/tree/a1f85e955c0271f9798c4ff22d6111b42597b80e). Its implemented source is the authority when its earlier plan differs from current behavior.

| Area | Observed in King of Lunch | Decision for King of Fountains |
| --- | --- | --- |
| Runtime | Go 1.25 baseline; Objective-C/cgo AppKit bridge; system WebKit | Keep this architecture and macOS 13 deployment baseline. Select and pin a supported Go toolchain at implementation. |
| Rendering | Goldmark/Chroma generate HTML; embedded CSS and isolated control script | Replace Markdown/highlighting with an owned Fountain AST and renderer; retain the narrow native boundary. No Goldmark or Chroma dependency. |
| Window state | Per-document generation, bounded rendering workers, path deduplication | Extend this pattern with watcher ownership and revision-coupled diagnostics. |
| Style | Kanagawa Wave/Lotus, native chrome, selectable text, restrained controls | Keep themes and native interaction; use screenplay-specific typography and margins. |
| Reload | Deliberate manual reload; previous view retained after read failure | Add watching by default; retain manual reload and last-good-view behavior. |
| Navigation | Open, zoom, find, `gg`, `G`, Ctrl-U/Ctrl-D | Retain these where appropriate, add standard Cmd-F and a keyboard-accessible issue inspector. |
| Packaging | Makefile/scripts, `.app` plus launcher, local ad-hoc signing | Follow the same personal-use build/install approach. Keep the diagnostic executable out of releases. |
| Branding | Gold crown, ivory condensed wordmark, bold dark outlines, red food detail | Original crowned fountain-pen/fountain emblem, teal water, gold accents; no tomato or Markdown page. |

Useful source references: [native bridge](https://github.com/oxenmentalist/king-of-lunch/blob/a1f85e955c0271f9798c4ff22d6111b42597b80e/internal/native/native_darwin.go), [document lifecycle](https://github.com/oxenmentalist/king-of-lunch/blob/a1f85e955c0271f9798c4ff22d6111b42597b80e/internal/app/app.go), [theme CSS](https://github.com/oxenmentalist/king-of-lunch/blob/a1f85e955c0271f9798c4ff22d6111b42597b80e/internal/render/theme.css), and [build/install instructions](https://github.com/oxenmentalist/king-of-lunch/blob/a1f85e955c0271f9798c4ff22d6111b42597b80e/README.md).

Reuse selectively rather than importing the whole application. When copying implementation, preserve its MIT notice and record provenance. Carry Kanagawa's notice with copied palette definitions. Before implementation distribution, select the project license and add appropriate third-party notices; this planning repository does not yet vendor code, fonts, or dependencies.

## 3. Technical decisions

### App shell and dependencies

Use Go for loading, parsing, diagnostics, document state, and HTML generation. AppKit owns windows, menus, dialogs, editor launching, and lifecycle. WKWebView displays trusted app-generated HTML; a small embedded script handles pagination, navigation, and source-linked highlights. There is no local HTTP server, Electron runtime, React app, or Node build pipeline.

Use `fsnotify` as the proposed small file-watch dependency, pinned in `go.mod`/`go.sum` during implementation. Its [maintainer guidance](https://github.com/fsnotify/fsnotify#watching-a-file-doesnt-work-well) specifically recommends watching the containing directory because editors often replace the original file. Add its license to notices and validate the macOS backend under real editor saves.

### Parser

Implement a small, deterministic Go parser against the [official Fountain syntax](https://fountain.io/syntax/), with original-source spans from the start. Separate a line/block scanner, inline parser, diagnostic pass, and renderer. Parsing must be bounded and recoverable, not a chain of whole-document regular-expression replacements.

Existing candidates are useful evaluation references, not selected dependencies: [Fountain.js](https://github.com/mattdaly/Fountain.js) has an older token model without original-source positions; [rsdoiel/fountain](https://github.com/rsdoiel/fountain) describes itself as experimental and advertises AGPL-3.0. Neither is a drop-in answer for the required source mapping. Verify any candidate's coverage and license before reconsidering this choice; do not port code merely to avoid attribution or license obligations.

The first parser milestone is a conformance spike. If source mapping or grammar coverage is not tractable, record the failing fixtures and revisit the parser decision before building more UI. Keep all parser-specific data behind the document model so a future replacement does not change native APIs.

### Data flow and ownership

```text
Open / watch event / Cmd-R
    → document session + incremented revision
    → bounded immutable file snapshot
    → source map → Fountain AST + diagnostics
    → escaped HTML + source/block map
    → offscreen layout with loaded fonts
    → commit latest revision to WKWebView + restore reading position
```

A `DocumentSession` owns the chosen path, normalized identity, watcher subscription, revision, last-good snapshot, last-good rendered revision, theme-independent zoom, view anchor, and issue selection. Go workers must never block the AppKit main thread. Start with at most two render workers; cancel/coalesce pending work per document.

Keep UTF-8 source bytes immutable. Accept an initial BOM and LF/CRLF/CR line endings, while mapping normalized parsing offsets back to the original file. Nodes and inline spans carry half-open byte ranges plus stable-within-revision IDs. Expose one-based line/column locations, counting Unicode scalar values for columns (a tab counts as one source character); explicitly convert bytes to browser UTF-16 offsets where needed. Never mistake a Go byte index for a JavaScript character offset.

An issue contains code, severity, message, original range, related block ID, and a suggested manual repair. Nodes omitted from the screenplay still retain source locations. Diagnostics, source inspector, and screenplay view must all refer to the same revision.

Planned layout, created incrementally rather than as empty scaffolding:

```text
cmd/king-of-fountains/   application entry
cmd/kof/                CLI launcher
cmd/kof-check/          separate native diagnostic runner
internal/app/           sessions, revisions, open/reload lifecycle
internal/fountain/      source map, AST, parser, diagnostics
internal/render/        escaped HTML, screenplay CSS, pagination script
internal/watch/         watch subscriptions, debounce, recovery
internal/native/        Objective-C/cgo bridge and isolated controls
assets/                 committed branding; later licensed fonts
packaging/              Info.plist and file-type registration
scripts/                build, install, package
testdata/               original Fountain fixtures and expected results
docs/validation.md      measured results and known coverage gaps
```

## 4. Rendering contract

“To spec” has two independent acceptance gates: **Fountain interpretation** and **screenplay presentation**. Fountain defines textual semantics, but not one universal automatic page count; page geometry below is this app's explicit layout policy. The [Fountain FAQ](https://fountain.io/faq/) and official sample PDFs are references, not a promise of identical pagination across applications.

### Syntax coverage

The fixture matrix must cover:

| Element family | Required cases |
| --- | --- |
| Title page | Inline/multiline metadata, optional/unknown keys, implicit following page break |
| Scenes/action | Inferred and forced headings, scene numbers, forced action, preserved whitespace |
| Speech | Inferred/forced character cues, extensions, dialogue, parentheticals, paired dual dialogue |
| Other visible elements | Lyrics, inferred/forced transitions, centered action, explicit page breaks |
| Inline text | Italic/bold/underline combinations, escapes, literal punctuation, Unicode |
| Author material | Notes, boneyards, nested sections, synopses |
| Boundaries | Blank-line rules, two-space dialogue continuation, tabs, document ends |

Follow the [official rules](https://fountain.io/syntax/) rather than Markdown heuristics. Preserve authored punctuation. Hide sections, synopses, valid boneyards, and notes from the default screenplay; expose notes and structure through source inspection. Recover unrecognized text as action. Fixtures must also cover legal ambiguity and combinations, not only isolated examples.

### Screenplay page policy

- Default US Letter portrait: 8.5 × 11 inches; at CSS 96 dpi, an unscaled page is 816 × 1056 CSS pixels. Screen zoom scales the page as a whole, leaving line breaks and page count unchanged.
- Use locally bundled, unmodified [Courier Prime](https://quoteunquoteapps.com/courierprime/) regular, bold, italic, and bold italic, at 12 pt with a 12 pt line grid. Include its SIL OFL notice. Wait for `document.fonts.ready` before measuring. Font failure is a visible rendering failure, not silent pagination with different metrics.
- Body top/bottom margins: 1 inch. Action/scene text begins 1.5 inches from the page's left edge and ends 1 inch from its right edge. Dialogue begins at 2.5 inches and is 3.5 inches wide. Character cues begin at 3.7 inches; parentheticals at 3.1 inches with 2.5 inches available. These are explicit product defaults, adjustable only after fixture review.
- Transitions align to the right body edge; centered action uses the body width. Lyrics use italic text at the action width, preserving authored line breaks. Title/credit/author/source occupy the title-page center; contact/date sit lower left. Handle long metadata without overlap. Show scene numbers in margins when supplied.
- Dual dialogue uses two equal columns in the body region, aligned at the top. Each keeps its cue, parentheticals, and dialogue together logically. Maintain column widths when resizing the window; use page scaling or horizontal scrolling rather than stacking the columns.
- Automatic pagination is part of v1. Honor authored breaks, keep a scene heading with at least the next two text lines when available, and keep a character cue/parenthetical with the opening dialogue. Split oversized dialogue/action at measured line boundaries; never clip or loop on a block taller than a page. Paginate dual dialogue in aligned page fragments so both speakers' remaining content survives.
- Title page is unnumbered; script numbering starts at 1, with its first numeral hidden. Show later numbers at the upper right outside the body grid. Generated numbers and page chrome are excluded from ordinary script copy/search.
- Do not insert automatic `(MORE)`/`(CONT'D)` or scene continuation labels in v1. Explicitly authored text remains. Label page-count differences from other software as layout differences, not syntax errors.
- Use a measured layout pass and explicit page containers; browser print CSS alone cannot supply dependable on-screen page breaks. Render offscreen, measure, then swap the complete latest result. Keep speech in semantic DOM reading order and preserve selection/copy without duplicated hidden text.
- Long unbroken tokens wrap only as a final overflow safeguard; Unicode fallback glyphs remain visible and get measured. Validate non-Latin text without promising a multilingual typesetting system. Font fallback for unsupported glyphs must not silently drop characters.

Window resizing changes the viewport and fit-to-width scale, not physical page geometry. Default to 100% when it fits and fit-width otherwise; retain an explicit user zoom. A minimum usable zoom and horizontal page scrolling preserve legibility in very narrow windows. Do not make the screenplay editable.

## 5. Problems and repair

Fountain is intentionally permissive; invalid-looking prose is not automatically an error. Build a **recoverable diagnostic layer**, not a validator that refuses to render. The following issue classifications are app policy, grounded in [Fountain's recovery behavior](https://fountain.io/syntax/).

| Severity | Initial rules | Presentation and recovery |
| --- | --- | --- |
| Problem | Unclosed explicit note/boneyard opener, unmatched structural closer in recognized markup context, dual-dialogue marker without a usable preceding dialogue block | Vermilion wavy underline + gutter exclamation icon + “Problem” label; preserve affected source visibly. |
| Warning | Strong evidence of an unfinished parenthetical within dialogue or unintended emphasis | Amber dotted underline + triangle icon + “Warning” label; explain the interpretation, never suppress content. |
| File/watch failure | Unreadable, missing, oversized, non-UTF-8 input, lost watch, layout/load failure | Persistent status banner and retry action; retain and label the previous successful revision. |

Start conservatively: only ship contextual warning rules with both positive and negative fixtures. Do not flag ordinary apostrophes, mathematical asterisks, escaped delimiters, unknown metadata, unusual scene names, or lowercase `@` character names merely for looking unconventional. Recognize escapes and ignored regions before emitting delimiter issues. No spelling, grammar, or story-quality checks.

**Recovery policy:** an unterminated explicit construct remains literal visible text in its recovery range; an unmatched boneyard opener must not silently swallow the rest of the script. Recover locally where the grammar permits and continue parsing subsequent blocks. For a trailing dual-dialogue marker with no partner, render the available speech as ordinary dialogue and highlight the marker in source. Legal constructs never gain visible syntax markers in normal output.

**Repair flow:** a compact issue count opens a docked inspector. Selecting an issue scrolls to its rendered block and reveals the exact original source line(s), line/column, problematic range, and one concrete suggestion, such as “Add `]]` to close this note, or remove the opening brackets.” Issues for hidden elements still have source snippets and navigate to the nearest visible boundary. Next/previous issue actions are accessible from menus and keyboard.

The inspector is selectable but read-only. **Open in editor…** uses a user-chosen application through NSWorkspace, remembers that choice, and opens the file. Generic apps may not support a line argument, so offer **Copy location** (`path:line:column`) and do not promise line jumping. Never use the `.fountain` default handler blindly, which could reopen this viewer; do not interpolate a filename into a shell command.

### Visual and accessibility rules

The screenplay leads; controls remain small and quiet. Use a restrained native toolbar/status strip with filename, watch state, zoom, and issue count. Keep the source inspector closed until requested. Preserve focus while live reloads happen; do not announce every save to assistive technology.

| Role | Dark (Wave) | Light (Lotus) |
| --- | --- | --- |
| Background / text | `#1F1F28` / `#DCD7BA` | `#F2ECBC` / `#545464` |
| Page surface | `#16161D` | `#FFFCF0` |
| Accent / focus | `#7AA89F` / `#7FB4CA` | `#4E6854` / `#326B75` |
| Problem | `#FF7A85` | `#B32632` |
| Warning | `#E6C384` | `#805600` |

Base background/text/accent/focus colors follow the inspected King of Lunch theme; page surfaces and diagnostic colors are proposed additions. Verify contrast against every actual surface, including highlights: at least 4.5:1 for normal text and 3:1 for non-text indicators. Pair colors with underline patterns, icons, labels, and accessible descriptions. Keep keyboard focus distinguishable from problem highlights and text selection. Use system UI fonts for controls and Courier Prime only for script/source. Support VoiceOver, keyboard-only repair navigation, and reduced motion; default reload has no animation.

System appearance is the default. A persisted Light/Dark override applies to all windows. Theme changes alter colors only; they must not reparse, repaginate, or move the reader.

## 6. Live reload and failure handling

1. **Subscribe before the first read.** Watch the selected file's containing directory, filter by the relevant normalized path, and share/ref-count subscriptions for windows in the same directory. Record events arriving during initial load so there is no read/watch race.
2. **Track the pathname, not a single inode.** Handle write/create/rename/remove/permission events. Reopen the path after replacements. Normalize path aliases consistently; for a symlink, retain the selected alias and resolved target, observe the relevant parent directories, and re-resolve on events. Retargeting a symlink must update subscriptions and deduplication safely.
3. **Coalesce bursts.** Start with a 150 ms quiet-period debounce and a 1 second maximum delay during continuous writes. Schedule at most one active parse per document and retain only the latest pending revision. Ignore unrelated neighboring-file events and byte-identical content.
4. **Read a bounded snapshot.** Accept UTF-8 with optional BOM; reject nonregular/binary/invalid input with an actionable message. Start with an 8 MiB cap, checked before and during reading. Compare file identity/size/modification state around the read and retry a changing snapshot. Retry transient missing/partial-read cases with bounded backoff (50, 100, 200, 400 ms). Do not claim this can prove that an editor has finished every possible write.
5. **Commit only the newest result.** Tag read, parse, layout, native callbacks, and diagnostics with a revision token. Check the token at every asynchronous handoff. A slow older result cannot replace a newer request, and callbacks after window close are ignored. The normal manual-reload action uses this same pipeline immediately.
6. **Preserve context.** Capture the top visible semantic block's type/text fingerprint plus its fractional offset, zoom, find query, focus, and source-linked selection. Match it in the new AST; fall back to the closest surviving neighbor, then the nearest relative position. Clear an invalid selection without moving keyboard focus. Do not reuse ephemeral node IDs as cross-revision identity.
7. **Expose failures.** States are `Watching`, `Updating`, `Changed on disk — reload failed`, `File missing`, and `Watch unavailable — manual reload`. Display last-success time only when useful. A malformed but readable file renders with current diagnostics; an I/O, encoding, parser crash, or layout failure retains the previous view with a stale banner. An initially unreadable file gets an error view, not a blank window.
8. **Recover.** A rename/delete keeps the old render and the original-path watch so recreation resumes automatically. Do not silently follow an unrelated new path; offer Locate/Open. A stable empty file is valid and becomes an empty screenplay after debounce/recheck. A briefly truncated save should recover on the following write without a modal alert.
9. **Watch lifecycle.** On watch error/overflow, rescan open paths and re-establish subscriptions; show a degraded state if that fails. On app activation or wake, re-stat/reload changed paths to catch missed events. Release watchers, descriptors, timers, workers, and native callbacks when the last interested window closes. No continuous polling while idle; no v1 guarantee for network filesystems.

The event debounce and timing targets are initial choices to tune from measurements. Establish both synthetic event-order tests and real temporary-directory integration tests; a mocked watcher alone cannot prove atomic-save behavior.

## 7. Input and native boundary

Escape all source and diagnostic text before generating HTML. Fountain never supplies raw HTML, scripts, URLs to fetch, fonts, or native messages. Restrict navigation/resources to bundled app content; block document-origin network requests and unexpected URL schemes. App controls execute in an isolated content world with allowlisted message names and payload validation. Use copied strings across cgo and dispatch UI operations on the main thread, following the sibling's boundary design.

Document size, line/token counts, rendered nodes, and pagination work need finite budgets so hostile or accidental huge inputs cannot hang the UI. Oversized or excessive-work input gets a clear error and leaves the last view intact. No logging entire screenplay content. Reading never changes file bytes, permissions, encoding, or modified time. Dependency and font assets are bundled for offline runtime.

## 8. Milestones and exit gates

Each milestone should be a focused, validated commit. Future commands below describe targets to implement; they do not run in this planning repository.

| Milestone | Work | Exit evidence |
| --- | --- | --- |
| 0 — shell and fixtures | Adapt native shell/CLI/build conventions; establish notices, original fixtures, and baseline file loading | Build a `.app`; CLI/Open/Finder route to one window per path; failures are visible; Go unit tests run. |
| 1 — source-preserving parser | Implement AST, source map, all element families, recovery, and contextual diagnostics | Table-driven golden AST/range tests cover the syntax matrix, malformed inputs, CRLF/BOM/Unicode; fuzzing terminates without lost text or panics. |
| 2 — screenplay layout spike | Bundle font, render escaped semantic HTML, add page measurement, dual dialogue, breaks, title and margins | Actual WKWebView captures and geometry assertions validate representative and oversized blocks. Resolve font/pagination risk before watch/UI expansion. |
| 3 — reliable live watch | Directory subscriptions, debounce, revisions, retries, rearm, stale state, scroll preservation | Integration tests pass direct/atomic saves and destructive-save recovery; no stale result wins; watcher resources close cleanly. |
| 4 — repair and reading UX | Source inspector, highlights, editor chooser, copy location, find, themes and keyboard controls | Repair a known error externally; its source/render highlights disappear together after save; VoiceOver and keyboard checks pass. |
| 5 — validation and packaging | Native diagnostic runner, stress measurements, final notices, app icon export, installer and ZIP | `make test`, `make check`, `make package` pass on documented hardware; install/open/watch smoke test works offline; README contains actual commands and limitations. |

Do not mark a milestone complete based only on unit tests when its exit gate needs native UI evidence. Start with Apple silicon/macOS 13+; validate Intel before advertising it as tested. Local ad-hoc signing is sufficient for the personal-use prototype. Developer ID signing/notarization is later distribution work, not a prerequisite to proving the core loop.

## 9. Acceptance and validation

### Automated checks to implement

- **Grammar:** every syntax family/forced form, whitespace significance, valid literal delimiters, unknown metadata, nested emphasis, empty input, missing final newline, Unicode and newline mapping. Compare structured AST and original spans, not only HTML snapshots.
- **Diagnostics:** each shipped rule has a valid counterexample, an invalid example, expected source range, visible fallback, and repair that clears it. Include hidden notes/boneyards and first-block dual dialogue.
- **Renderer:** source resembling HTML/JavaScript remains inert text; hidden author material is excluded from script copy/search; all rendered spans map back to source. Golden HTML complements actual WebKit layout tests.
- **Pagination:** title, very long title metadata, scene near a page bottom, long dialogue/parenthetical, dual dialogue crossing pages, explicit break adjacent to an automatic break, long unbroken tokens, missing fonts, and Unicode fallback. Ensure no clipped or duplicated text, empty-page loops, or orphaned cues.
- **Watcher/session:** direct save, atomic replacement, same-size content changes, burst saves, transient truncation, stable empty file, deletion/recreation, rename, permissions, symlink retargeting, lost/overflowed watch, initial-load race, wake/activation, manual reload, several windows, and close during parse/layout.
- **Concurrency:** deterministic latest-revision-wins tests, resource cleanup, `go test -race` for the Go-owned pipeline, and bounded fuzz tests for parser/diagnostic recovery.

### Native/manual release evidence

- Use the actual AppKit/WKWebView app in a graphical macOS session. Check a normal desktop window and a narrow window in both themes, 50–200% zoom, text selection/copy, find, focus, VoiceOver, and keyboard-only repair.
- Compare an original multi-page fixture to the official Fountain samples/PDFs for semantic and visual sanity. Do not commit third-party scripts without checking redistribution rights. Record intentional page-layout differences rather than changing valid syntax to chase a page count.
- Edit a real script in at least two editors with different save strategies. Test paths containing spaces, non-ASCII characters, and a leading dash. Confirm that the viewer never writes the script.
- Record app launch, memory, CPU, watch-to-visible timing, machine/OS, font revision, and fixture size in `docs/validation.md`. Provisional targets: first render under 1 second for a 250 KiB script; stable-save-to-visible p95 under 500 ms including debounce; idle CPU below 1% averaged over 30 seconds. Stress a 1 MiB/roughly 1,000-page synthetic script for responsiveness and cleanup. Targets are goals to measure, not current performance claims.
- Inspect the packaged app on a clean user installation. No Go/Node runtime is needed after packaging; no hidden network requests are made while opening a local script. Include font/dependency notices and state untested platform combinations explicitly.

### Done means

A user can open a local Fountain screenplay, see every supported element with the defined screenplay layout, save edits externally and reliably see the latest revision without losing their place, locate malformed markup through visible accessible diagnostics, repair it, and watch those diagnostics clear. Build/install instructions and measured validation evidence must match the shipped implementation.

## 10. Risks to resolve early

| Risk | Planned response |
| --- | --- |
| Permissive grammar makes false positives easy | Conservative contextual rules, valid counterexamples, visible literal recovery; keep stylistic lint out. |
| Pagination is more complex than HTML styling | Prove measured page layout and long dual dialogue in milestone 2; make product conventions explicit. |
| Atomic saves and stale asynchronous callbacks | Parent-directory watching, immutable snapshots, generation checks at native and layout boundaries. |
| Updates move the reader | Source/block-aware anchors and selection mapping; regression tests with edits above the viewport. |
| Font metrics or OS WebKit differences change layout | Bundle a pinned font, wait for it, capture native goldens per supported OS; disclose platform gaps. |
| Feature growth undermines a small viewer | Keep additions behind the core open/render/watch/repair milestone; scene navigation, Neovim following, and PDF export were explicitly added after that milestone. |

Revisit only after evidence: font metrics/margins from visual fixtures, exact parser/work budgets, debounce values from editor tests, and minimum supported Go release from the actual build. These are implementation refinements, not unanswered product requirements.

## 11. Implementation record — 2026-11-30

The native shell/launcher, source-preserving parser, offline measured layout, live watch pipeline, repair/reading UI, diagnostic runner, and packaging are implemented. This records shipped functionality, not a blanket claim that every manual release gate above has passed.

Implementation refinements established by tests:

- Go 1.26.5, fsnotify 1.9.0, and x/sys 0.13.0 are pinned; Courier Prime 3.018 files are identified by SHA-256.
- macOS fsnotify follows symlinks and can miss replacement of an already-known alias. A shared raw kqueue directory listener supplements it with event-triggered path metadata comparisons; there is no idle file polling. Grandparent recovery watches use raw directory events to avoid opening every neighboring file.
- Reads use nonblocking open before checking regular-file type, so a FIFO cannot occupy a render worker indefinitely. Snapshot identity is checked against both selected and resolved paths.
- Measured prefix splitting handles oversized action/speech/dual/title blocks without recursive page-budget shrinkage. Original-byte diagnostics map to UTF-16 display offsets across page fragments.
- Warnings are conservative: unfinished dialogue parentheticals are implemented; speculative unmatched-emphasis warnings remain withheld. Unknown title metadata stays available in Source.
- Native callbacks queue controller work off the AppKit thread; repeated zoom layout notifications cannot overwrite the last-good source snapshot.

See [README.md](README.md) for executable commands and [docs/validation.md](docs/validation.md) for actual evidence, timings, and remaining manual/platform checks.
