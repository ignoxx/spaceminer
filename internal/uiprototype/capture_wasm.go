//go:build js && wasm

package uiprototype

import (
	"syscall/js"

	"github.com/hajimehoshi/ebiten/v2"
)

var (
	lastCapturePixels []byte
	lastCaptureWidth  int
	lastCaptureHeight int
	captureRequested  bool
	captureReady      bool
	captureRequestFn  = js.FuncOf(func(this js.Value, args []js.Value) any {
		if !captureReady || len(lastCapturePixels) == 0 {
			captureRequested = true
			return nil
		}
		array := js.Global().Get("Uint8ClampedArray").New(len(lastCapturePixels))
		js.CopyBytesToJS(array, lastCapturePixels)
		result := js.Global().Get("Object").New()
		result.Set("pixels", array)
		result.Set("width", lastCaptureWidth)
		result.Set("height", lastCaptureHeight)
		captureReady = false
		return result
	})
)

func init() { js.Global().Set("spaceminerCaptureFrame", captureRequestFn) }

func captureRenderedFrame(screen *ebiten.Image) {
	if !captureRequested || captureReady {
		return
	}
	bounds := screen.Bounds()
	needed := 4 * bounds.Dx() * bounds.Dy()
	if len(lastCapturePixels) != needed {
		lastCapturePixels = make([]byte, needed)
	}
	screen.ReadPixels(lastCapturePixels)
	lastCaptureWidth, lastCaptureHeight = bounds.Dx(), bounds.Dy()
	captureRequested = false
	captureReady = true
}
