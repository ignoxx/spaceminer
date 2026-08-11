//go:build js && wasm

package uiprototype

import (
	"syscall/js"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

var (
	lastCapturePixels []byte
	lastCaptureWidth  int
	lastCaptureHeight int
	lastCaptureAt     time.Time
	captureRequestFn  = js.FuncOf(func(this js.Value, args []js.Value) any {
		if len(lastCapturePixels) == 0 {
			return nil
		}
		array := js.Global().Get("Uint8ClampedArray").New(len(lastCapturePixels))
		js.CopyBytesToJS(array, lastCapturePixels)
		result := js.Global().Get("Object").New()
		result.Set("pixels", array)
		result.Set("width", lastCaptureWidth)
		result.Set("height", lastCaptureHeight)
		return result
	})
)

func init() { js.Global().Set("spaceminerCaptureFrame", captureRequestFn) }

func captureRenderedFrame(screen *ebiten.Image) {
	if time.Since(lastCaptureAt) < 250*time.Millisecond {
		return
	}
	bounds := screen.Bounds()
	needed := 4 * bounds.Dx() * bounds.Dy()
	if len(lastCapturePixels) != needed {
		lastCapturePixels = make([]byte, needed)
	}
	screen.ReadPixels(lastCapturePixels)
	lastCaptureWidth, lastCaptureHeight = bounds.Dx(), bounds.Dy()
	lastCaptureAt = time.Now()
}
