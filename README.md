<p align="center">
  <img src="assets/king-of-fountains-logo.png" alt="KING OF FOUNTAINS — a crowned fountain pen with teal water jets" width="360">
</p>

# KING OF FOUNTAINS

A small, read-only Fountain screenplay viewer for macOS. Open a local script, read paginated screenplay pages, edit in your favorite editor, and see saved changes appear automatically.

The app uses Go, native AppKit windows and menus, and the system WebKit renderer. It runs offline, bundles Courier Prime, and never rewrites screenplay files. No network server, account, Node.js, or separately installed runtime is needed to run the packaged app.

## Run the release ZIP

Extract the ZIP and open **KING OF FOUNTAINS.app**, or run the adjacent launcher with `./kof path/to/script.fountain`. Move the app to your Applications folder if desired. No Go installation is needed. The following build commands are for a source checkout.

## Build and run

Requires macOS 13+, Apple Command Line Tools (`xcode-select --install`), and Go. The repository selects Go 1.26.5. Apple silicon is tested; Intel and macOS 13 itself have not been validated. See [validation results](docs/validation.md) for the tested machine and limits.

```sh
make build
open "build/KING OF FOUNTAINS.app"
./build/kof testdata/integration/the-last-fountain.fountain
./build/kof "drafts/The Last Fountain.fountain"
./build/kof -- -untitled.fountain
```

`build/KING OF FOUNTAINS.app` and `build/kof` are the runnable deliverables. The launcher uses exact argument passing, so spaces and Unicode are supported. Use `--` for a filename that starts with a dash.

To install for your user:

```sh
make install
# Defaults: ~/Applications/KING OF FOUNTAINS.app and ~/.local/bin/kof
# Add ~/.local/bin to your shell's PATH if needed.
```

Custom locations are supported with `make install APP_DIR="…" BIN_DIR="…"`. The installer writes a small `kof.app-path` sidecar beside the launcher. It does not change default file associations. Finder **Open With**, the app's **Open…** dialog, and dropping a file on a document window also work. Explicitly selected plain-text scripts are accepted; the bundle registers only `.fountain`.

To create a distributable local ZIP:

```sh
make package
```

The ZIP in `dist/` contains the app, launcher, README, and licenses. Builds are ad-hoc signed for personal use, not Developer ID signed or notarized. The native diagnostic runner is excluded.

## Navigate, follow, and share

**View → Scene Outline** (Cmd-Shift-O) opens a scene sidebar. Click a scene to jump to its screenplay page, or collapse Fountain sections to focus on part of the draft. The outline shows scene numbers and page references, highlights the scene at the top of the reader, and preserves collapsed sections across reloads. Use arrow keys to move through the outline and expand or collapse sections. In a narrow window, choosing a scene closes the sidebar.

The optional [Neovim integration](docs/neovim.md) follows the scene containing your cursor without taking focus from the editor. It sends only a saved file’s path and line through a private local socket. Unsaved buffers pause updates until saved. **View → Follow Neovim** pauses or resumes following in the viewer. The Lua integration and setup guide are included in the release ZIP.

**File → Export PDF…** (Cmd-Shift-E) saves the completed draft as a separate PDF. Export uses the current pagination, with a title page when present, US Letter pages, black text on white, selectable text, and embedded fonts. Notes, sections, synopses, source inspector, issue marks, and find highlights are excluded. Export waits for the current source revision to finish loading and keeps the reader’s theme, zoom, and position.

## Read, edit, repair

One normalized file opens in one native window. The viewer follows direct writes, atomic replacement saves, deletion/recreation, and symlink retargeting on local filesystems. Missing, unreadable, oversized, invalid UTF-8, or failed layouts retain the previous completed view and display a persistent explanation. A stable empty file is valid.

Use **Open in Editor** to choose your editor application. The choice is remembered, and **Choose Editor…** changes it. The app opens the file through macOS without shell interpolation. Generic editors may not support line jumping; the inspector's **Copy location** copies `path:line:column`.

The **Issues** control opens a docked inspector with exact source lines, Unicode-aware line/column positions, marked problem ranges, and manual repair suggestions. **Source** exposes the original file, including notes, boneyards, sections, and synopses. Fix the source externally and save; the screenplay and diagnostics update together.

Fountain is permissive. Unrecognized prose remains action, unclosed explicit constructs remain visible, and diagnostics are deliberately conservative. The initial warning rule detects unfinished dialogue parentheticals; there is no speculative emphasis, spelling, or story lint.

| Shortcut | Action |
| --- | --- |
| Cmd-O | Open |
| Cmd-R | Reload immediately |
| Cmd-E | Open in chosen editor |
| Cmd-Shift-O | Show / hide scene outline |
| Cmd-Shift-E | Export PDF |
| Cmd-F / Cmd-G / Cmd-Shift-G | Find / next / previous |
| Cmd-+ / Cmd-- / Cmd-0 | Zoom in / out / actual size |
| Cmd-9 | Fit width |
| Cmd-I / Cmd-U | Issues / source |
| Cmd-Option-] / Cmd-Option-[ | Next / previous issue |
| `gg` / `G` | Beginning / end |
| Ctrl-U / Ctrl-D | Half-page up / down |

System appearance is the default; **View → Appearance** persists a Light or Dark override across windows. Text remains selectable. Zoom scales complete pages from 50% to 200%; resizing and theme changes do not alter line breaks or page count.

## Screenplay layout and limits

All official Fountain element families are interpreted, including title metadata, forced elements, scene numbers, dual dialogue, lyrics, inline emphasis, and hidden author material. Output follows the explicit page policy in [plan.md](plan.md): US Letter, Courier Prime 12 pt, conventional margins, measured automatic pagination, and authored page breaks. Long action, speech, dual dialogue, and metadata split into complete page fragments.

Page counts can differ from other screenplay software. The app adds no automatic `(MORE)` or `(CONT'D)` marks. It does not edit, send jobs to a printer, or import Final Draft files. Some system fallback glyphs in PDFs extract as Unicode compatibility forms; visual appearance is preserved, but exact text matching may need Unicode normalization.

Local filesystems are the supported watch target. Network shares and provider-backed placeholders may require manual reload. Limits are 8 MiB input, 150,000 source lines/nodes, 50,000 top-level blocks, 10,000 issues, 32 MiB rendered markup, 5,000 pages, and bounded parsing/layout work. Input that exceeds a limit produces a visible failure instead of replacing the last view. Unsupported Unicode glyphs use measured system font fallback.

## Validation and development

```sh
make test    # Go unit, golden, integration, and launcher tests
make race    # Go pipeline/parser/renderer/follow bridge race checks
make fuzz    # Bounded parser fuzzing
make check   # Actual AppKit/WKWebView integration checks; graphical session required
make package # Build, icon export, signing verification, ZIP
NVIM_LOG_FILE=/dev/null nvim --headless -u NONE -i NONE -l integrations/neovim/test.lua # Optional integration check
```

For individual native measurements:

```sh
./build/kof-check --snapshot build/screenplay.png
./build/kof-check --fixture testdata/integration/the-last-fountain.fountain
./build/kof-check --stress
./build/kof-check --missing-fonts
./build/kof-check --live-watch
```

Native checks need access to macOS window services. A restricted execution sandbox can prevent them from starting; run them in a normal graphical terminal. Build caches stay in the ignored `.cache/` directory. Native timings and unverified manual release checks are recorded honestly in [docs/validation.md](docs/validation.md).

The architecture follows [King of Lunch](https://github.com/oxenmentalist/king-of-lunch), with original Fountain parsing, pagination, and watch/session code. The app is MIT licensed. Dependency, palette, and font notices are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md); artwork provenance is in [assets/README.md](assets/README.md).
