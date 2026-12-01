package main

import (
	"fmt"
	"os"
	"runtime"
	"sync"

	"github.com/oxenmentalist/king-of-fountains/internal/app"
	"github.com/oxenmentalist/king-of-fountains/internal/follow"
	"github.com/oxenmentalist/king-of-fountains/internal/native"
	"github.com/oxenmentalist/king-of-fountains/internal/render"
)

type nativeUI struct{}

func (nativeUI) Show(id uint64, path string)                { native.Show(id, path) }
func (nativeUI) Focus(id uint64)                            { native.Focus(id) }
func (nativeUI) Follow(id uint64, line int)                 { native.Follow(id, line) }
func (nativeUI) Unchanged(id, revision uint64)              { native.Unchanged(id, revision) }
func (nativeUI) Close(id uint64)                            { native.Close(id) }
func (nativeUI) Begin(id, revision uint64)                  { native.Begin(id, revision) }
func (nativeUI) Update(id, revision uint64, payload string) { native.Update(id, revision, payload) }
func (nativeUI) Status(id, revision uint64, message string) { native.Status(id, revision, message) }
func (nativeUI) Error(id, revision uint64, message string)  { native.Error(id, revision, message) }
func main() {
	runtime.LockOSThread()
	controller := app.New(nativeUI{})
	defer controller.Shutdown()
	bridge, err := follow.Listen(controller.Follow)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Neovim follow unavailable:", err)
	} else {
		defer bridge.Close()
	}
	handle := func(event native.Event) {
		switch event.Kind {
		case "ready":
			for _, path := range os.Args[1:] {
				if path != "--" {
					controller.Open(path)
				}
			}
		case "open":
			controller.Open(event.Value)
		case "closed":
			controller.Close(event.ID)
		case "reload":
			controller.Reload(event.ID)
		case "activated":
			controller.Activate()
		case "loaded":
			controller.Loaded(event.ID, event.Token)
		case "renderer-reset":
			controller.RendererReset(event.ID)
		case "error":
			controller.LayoutError(event.ID, event.Token, event.Value)
		}
	}
	// The AppKit callback only copies and queues events. Path resolution, opening,
	// and controller locks stay off the native main thread, in arrival order.
	var queueMu sync.Mutex
	var queue []native.Event
	wake, stop, done := make(chan struct{}, 1), make(chan struct{}), make(chan struct{})
	native.Handler = func(event native.Event) {
		queueMu.Lock()
		queue = append(queue, event)
		queueMu.Unlock()
		select {
		case wake <- struct{}{}:
		default:
		}
	}
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			case <-wake:
				queueMu.Lock()
				batch := queue
				queue = nil
				queueMu.Unlock()
				for _, event := range batch {
					handle(event)
				}
			}
		}
	}()
	native.Run(render.Shell(), render.Script())
	close(stop)
	<-done
}
