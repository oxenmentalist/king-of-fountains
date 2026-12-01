# Validation

## Navigation, Neovim, and PDF update — December 1, 2026

Scene navigation, saved-buffer Neovim following, and PDF export are implemented.
[Feature validation results](feature-validation-results.json) retain the assertion
names and outcomes separately from the original release evidence below.

- `make test` and `make race` passed, including the local follow bridge's request validation, private socket lifecycle, alias matching, and unchanged-source revision handling.
- Headless Neovim 0.12.4 tests passed for debounce, exact arguments, unsaved-buffer gating, pause/resume, and unavailable executables.
- The actual AppKit/WKWebView suite passed 64 assertions with captures: collapsible outline and page navigation, keyboard focus across reload/deletion, cursor following and pause/resume, current-revision export, Letter page dimensions, complete long dual dialogue, source protection, save errors, and view preservation.
- The native live-watch suite passed 28 assertions, including cursor updates routed through a file alias and following after an insertion changes scene positions. All twelve direct/atomic-save checks passed.
- Final Light/Dark and narrow-window captures were inspected. A separate review accepted the existing visual design and identified an outline focus regression, fixed with native regression coverage.
- PDF pages 1, 2, 3, and 8 were rendered and inspected: title, scene numbers, Unicode/emphasis, both dialogue columns, and final content. Output is black on white with no inspector, issue, or find decorations.
- `make package` passed: app/launcher build, icon export, plist validation, ad-hoc signing verification, and ZIP creation. The release now includes the Neovim Lua module and setup guide.

The Neovim integration intentionally follows saved source; it pauses while the
buffer is modified. The integration was tested headlessly with job argument
capture, alongside separate socket round trips and controller-to-native follow
checks; a human terminal-to-app editing session was not manually certified.
Some system font fallback glyphs in PDF text use Unicode compatibility forms
(for example, `日` may extract as `⽇`). Glyph appearance is preserved; raw Unicode
identity and exact search behavior can vary between PDF readers. The PDF check
retains raw text and verifies normalized text separately.

The native save dialog, manual VoiceOver use, Intel, and macOS 13 remain unverified.
Native checks and packaging required normal macOS host access: sandboxed AppKit
could not connect to window services, and sandboxed iconutil rejected the icon set.
Those checks passed after rerunning with host access.

## Original release evidence — November 30, 2026

The local native app is implemented and packaged. The automated functional gates below passed. This is a personal-use prototype, with latency and manual/platform checks still outstanding; it is not a claim that every release gate in plan.md has been completed.

## Environment and artifacts

- Apple M3 Pro (12 cores), 36 GB RAM; macOS 26.6.2, build 25G83.
- Go 1.26.5, darwin/arm64; Apple Command Line Tools clang 21.0.0.
- Deployment target: macOS 13.0. Intel and macOS 13 were not tested.
- Courier Prime 3.018, four unmodified embedded faces. Exact SHA-256 identities are in [font provenance](../internal/render/fonts/README.md).
- Runnable app: `build/KING OF FOUNTAINS.app`; launcher: `build/kof`; ZIP: `dist/king-of-fountains-0.1.0-arm64.zip`.
- Durable machine-readable results: [validation-results.json](validation-results.json). The full reports and native screenshots are generated under ignored `build/native-*` and can be reproduced with `kof-check`.

## Automated evidence

| Check | Result |
| --- | --- |
| `make test` | Passed: parser/golden ranges, Unicode/BOM/newlines, recovery, escaped output, font embedding, launcher paths, sessions, real filesystem watches |
| `make race` | Passed for Go-owned parser, renderer, sessions and watcher |
| `make fuzz` | Passed 10-second bounded run, 138,515 executions; earlier parser spike also passed roughly 699,000 executions over 15 seconds |
| Native WKWebView stress suite | 30 assertions passed |
| Native live-watch suite | 25 assertions passed through the actual controller, parser, renderer, and WebKit |
| Missing font test | Passed: visible error instead of silent fallback pagination |
| Native resource lifecycle | Window close/disposal observed; Go watch subscription/refcount cleanup tested |
| UI mechanical detector | No findings in renderer CSS/JS/Go |
| `make package` | App/launcher build, plist lint, icon export, ad-hoc signature verification, and ZIP succeeded |
| Project-local install/CLI smoke | Installer succeeded in an isolated prefix under `build/`; launcher opened the demo via macOS |

The native suite exercises actual AppKit and WKWebView, not a browser approximation. Checks cover physical page geometry, no overflowing content, title metadata, long dual dialogue, both columns' complete text across page splits, hidden author material, literal HTML/script input, all four fonts, repair/diagnostic revisions, cross-emphasis find, scoped Select All, zoom/resizing/theme invariance, selection and reading position after edits above the viewport, empty files, late-revision rejection, and native disposal.

The live-watch suite covers twelve alternating direct/atomic writes, missing-file stale view, recreation, stable empty input, malformed markup repaired externally, symlink retargeting, normalized-path deduplication, and cleanup. Go tests additionally cover burst coalescing, continuous-write maximum delay, invalid UTF-8/binary/oversized input, FIFO rejection, changing revision order, close during parse, renderer restart, repeated zoom notifications, watcher rearm, and pending symlink-change preservation. Eight repeated race-enabled runs of the core symlink/revision/close tests passed during review.

Source files are opened read-only. Tests compare original bytes, permissions, and modification time after reads. No screenplay is used as executable HTML, a resource URL, or a shell argument string; document-origin networking is denied by CSP and navigation controls. Network isolation is tested structurally and through inert-content native checks, not with packet capture.

## Measured timings

These are observations from this machine, not guarantees. Small samples and concurrent machine load affect latency.

| Measurement | Result |
| --- | --- |
| 8,294-byte original multi-element fixture after WebKit readiness | 88 ms, 11 pages |
| 126,014-byte dual dialogue | 216 ms, 47 pages, both columns preserved |
| 14,094-byte oversized title/contact metadata | 11 ms, 7 pages, no overflow |
| 256,039-byte initial end-to-end open | 2,418 ms, 168 pages |
| Initial open checkpoints | Open returned in 0.064 ms; native window at 198 ms; WebKit ready at 266 ms |
| 12 alternating direct/atomic saves of 256,049 bytes | Latest p95 719 ms; most samples 432–464 ms |
| Earlier 12-save runs | p95 445 ms and 456 ms |
| 1,049,274-byte synthetic stress script | 12.06 s, 919 pages; completed without overflow, yielding during layout |
| 30-second native-process idle CPU | 0.096% |
| Native-process peak resident memory in small-fixture idle run | 116,244,480 bytes (about 111 MiB) |

The first-render goal of under 1 second for 250 KiB and save-to-visible p95 under 500 ms are **not consistently met**. Further profiling/optimization of initial large-document layout and tail latency remains. Stress work is finite and yields, but the 1 MiB case is visibly slower. Idle CPU and RSS above measure the native diagnostic process only; separately hosted WebKit processes are excluded, so these are not total application resource measurements.

## Visual verification

Actual WKWebView captures were inspected at desktop and narrow sizes in Light and Dark appearance. They show Letter geometry, Courier Prime, scene numbers, dialogue/dual dialogue, lyrics, transitions, Unicode fallback, and inert literal markup. Zoom and resize retained page/text identity in automated checks. Page surfaces, diagnostic/focus colors, and selection styles follow the plan's palette.

A final attempt to inspect the installed bundle with the computer-use connector failed with an expired continuation error. That attempt supplies no manual interaction evidence; the successful native harness, screenshots, installer, and launcher smoke tests are the evidence used here.

## Remaining release checks and limits

- Human VoiceOver use, full keyboard-only repair flow, and macOS menu/editor-chooser interaction have not been manually certified. Native accessible labels and HTML semantics are implemented; programmatic selection/find/inspector checks pass.
- Two real editor applications with different save strategies were not manually exercised. Direct and atomic filesystem saves are covered end to end.
- Finder Open With, dragging onto a window, and the editor chooser are implemented; Finder/drag-and-drop were not manually checked. CLI handoff through macOS was exercised.
- Clean-user installation and Intel/macOS 13 compatibility remain unverified. The installer smoke used a project-local prefix in the current user session.
- An official sample PDF side-by-side comparison was not performed. Original fixtures cover the official syntax families; page-count parity with other software is deliberately not promised.
- Network/provider-backed filesystems, sleep/wake under actual suspended hardware, physical watch overflow, permission revocation from another user, and WebKit-process crash recovery were not all induced manually. Recovery paths and selected synthetic fault cases are tested.
- Not Developer ID signed or notarized. Professional continuation marks, an integrated editor, and cloud features are not included. PDF export was added in the December 1 update above.

## Reproduce

```sh
make test
make race
make fuzz
make check
./build/kof-check --stress --snapshot build/native-final.png
./build/kof-check --live-watch
./build/kof-check --missing-fonts
./build/kof-check --fixture testdata/integration/the-last-fountain.fountain --idle-seconds 30
make package
```

Run native commands in a graphical macOS session with access to window services. Sandboxed native launches could not reach WindowServer/LaunchServices; iconutil also rejected a valid icon set inside that sandbox. Both succeeded when run with normal host access. No permission rejection remains outstanding.
