// Package native is the copied-data boundary to AppKit and WebKit.
// Boundary patterns adapted from King of Lunch (MIT, copyright 2026 oxenmentalist).
package native

/*
#cgo CFLAGS: -mmacosx-version-min=13.0 -x objective-c -fobjc-arc
#cgo LDFLAGS: -mmacosx-version-min=13.0 -framework AppKit -framework WebKit -framework UniformTypeIdentifiers -framework PDFKit
#include <stdlib.h>
#include "native.h"
*/
import "C"

import "unsafe"

type Event struct {
	Kind  string
	ID    uint64
	Value string
	Token uint64
}

// Handler is installed before Run. It executes on the AppKit main thread and
// must enqueue expensive work rather than waiting for it.
var Handler func(Event)

//export goNativeEvent
func goNativeEvent(kind *C.char, id C.uint64_t, value *C.char, token C.uint64_t) {
	if Handler != nil {
		Handler(Event{C.GoString(kind), uint64(id), C.GoString(value), uint64(token)})
	}
}
func withString(s string, f func(*C.char)) { p := C.CString(s); defer C.free(unsafe.Pointer(p)); f(p) }

// Run must be called on the locked main OS thread.
func Run(html, script string) {
	withString(html, func(h *C.char) { withString(script, func(s *C.char) { C.kof_run(h, s) }) })
}
func Show(id uint64, path string) {
	withString(path, func(p *C.char) { C.kof_show(C.uint64_t(id), p) })
}
func Focus(id uint64)               { C.kof_focus(C.uint64_t(id)) }
func Begin(id, revision uint64)     { C.kof_begin(C.uint64_t(id), C.uint64_t(revision)) }
func Unchanged(id, revision uint64) { C.kof_unchanged(C.uint64_t(id), C.uint64_t(revision)) }
func Update(id, revision uint64, payload string) {
	withString(payload, func(p *C.char) { C.kof_update(C.uint64_t(id), C.uint64_t(revision), p) })
}
func Status(id, revision uint64, message string) {
	withString(message, func(p *C.char) { C.kof_status(C.uint64_t(id), C.uint64_t(revision), p) })
}
func Error(id, revision uint64, message string) { Status(id, revision, message) }
func Evaluate(id, token uint64, script string) {
	withString(script, func(p *C.char) { C.kof_evaluate(C.uint64_t(id), C.uint64_t(token), p) })
}
func Action(id uint64, action string) {
	withString(action, func(p *C.char) { C.kof_action(C.uint64_t(id), p) })
}
func Snapshot(id, token uint64, path string) {
	withString(path, func(p *C.char) { C.kof_snapshot(C.uint64_t(id), C.uint64_t(token), p) })
}

// ExportPDF exports the current completed layout without changing the visible reader.
// Completion is reported as a "pdf" event with the destination path or an error.
func ExportPDF(id, token uint64, path string) {
	withString(path, func(p *C.char) { C.kof_export_pdf(C.uint64_t(id), C.uint64_t(token), p) })
}

// InspectPDF reports page sizes and extracted text for the native diagnostic runner.
func InspectPDF(token uint64, path string) {
	withString(path, func(p *C.char) { C.kof_inspect_pdf(C.uint64_t(token), p) })
}

// Follow updates the cursor location without activating or raising the reader.
func Follow(id uint64, line int)          { C.kof_follow(C.uint64_t(id), C.int(line)) }
func Resize(id uint64, width, height int) { C.kof_resize(C.uint64_t(id), C.int(width), C.int(height)) }
func Stop()                               { C.kof_stop() }
func Close(id uint64)                     { Action(id, "close") }
