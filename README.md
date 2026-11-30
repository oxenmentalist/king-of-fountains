<p align="center">
  <img src="assets/king-of-fountains-logo.png" alt="KING OF FOUNTAINS — a crowned fountain pen with teal water jets" width="440">
</p>

# KING OF FOUNTAINS

A lightweight, local Fountain screenplay viewer for macOS. Open a script, see it laid out as a screenplay, and watch the preview follow saves from your favorite editor.

**Status: planning.** This repository contains the implementation plan and visual identity. The application, launcher, and build commands have not been implemented yet.

## The intended experience

1. Open a `.fountain` file from Finder, the Open dialog, or the planned `kof` launcher.
2. Read properly formatted screenplay pages, including title pages, character cues, dialogue, and dual dialogue.
3. Edit and save in your usual editor. The preview updates automatically while preserving your place and zoom.
4. Repair highlighted markup problems using precise source locations and an **Open in editor…** action. Problems clear on the next successful reload.

Planned command-line interface — not available yet:

```sh
kof screenplay.fountain
kof "drafts/The Last Fountain.fountain"
kof -- -untitled.fountain
```

Fountain is deliberately forgiving. Unrecognized text remains visible, usually as action. Vermilion underlines, gutter icons, and an issue list identify broken explicit markup; amber warnings identify likely mistakes. Every issue includes source lines and a repair suggestion. Color is never the only signal. See the [official syntax and error handling](https://fountain.io/syntax/).

## A sibling to King of Lunch

The planned stack follows [King of Lunch](https://github.com/oxenmentalist/king-of-lunch): Go, a thin Objective-C/cgo bridge to AppKit, and the system WebKit renderer. Kanagawa Wave and Lotus themes, native menus, selectable text, and keyboard navigation keep the same restrained feel. Fountain parsing, screenplay layout, continuous file watching, and repair diagnostics are specific to this app.

Target: **macOS 13+**. Initial validation will target Apple silicon. The build will require Go and Apple Command Line Tools; the packaged app will read offline without a bundled browser engine or Node.js. Exact build prerequisites and Intel validation will be documented when implementation exists.

The logo shares King of Lunch's gold, ivory lettering, and bold outline, but uses a crowned pen nib and teal fountain silhouette. The artwork is an original generated companion mark. Its provenance and generation prompt are recorded in [assets/README.md](assets/README.md).

## Start here

- [Implementation plan](plan.md): scope, architecture, rendering contract, diagnostics, live reload, milestones, and acceptance tests.
- [Primary logo](assets/king-of-fountains-logo.png): transparent PNG used above.
- [.gitignore](.gitignore): Go/macOS build outputs, temporary files, and local signing material.

The first implementation milestone is a small native shell that opens a local file, followed by a source-preserving parser and a real WebKit layout prototype. There is no installer or runnable app in this planning repository.
