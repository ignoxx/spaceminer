//go:build js && wasm

package uiprototype

import (
	"syscall/js"
)

var (
	browserEditor          js.Value
	browserEditorInput     js.Func
	browserEditorSelection js.Func
	browserEditorQueued    bool
	browserEditorValue     string
	browserEditorAnchor    int
	browserEditorCursor    int
	browserEditorAction    browserTextAction
	browserEditorMutation  bool
	browserEditorKeydown   js.Func
	browserExpectedValue   string
	browserExpectedStart   int
	browserExpectedEnd     int
	browserExpectedDir     string
	browserExpectedSelect  bool
	browserCanvas          js.Value
	browserCanvasMouseDown js.Func
	browserCanvasMouseMove js.Func
	browserCanvasMouseUp   js.Func
	browserPointerX        int
	browserPointerY        int
	browserPointerDown     bool
	browserPointerReleased bool
)

const browserOwnsTextEditing = true

func init() {
	document := js.Global().Get("document")
	browserEditor = document.Call("createElement", "textarea")
	browserEditor.Set("ariaLabel", "Spaceminer text field editor")
	browserEditor.Set("autocomplete", "off")
	browserEditor.Set("autocapitalize", "off")
	browserEditor.Set("spellcheck", false)
	style := browserEditor.Get("style")
	style.Set("position", "fixed")
	style.Set("left", "-10000px")
	style.Set("top", "0")
	style.Set("width", "1px")
	style.Set("height", "1px")
	style.Set("opacity", "0")
	document.Get("body").Call("appendChild", browserEditor)

	queueState := func(mutation bool) {
		rawValue := browserEditor.Get("value").String()
		start16 := browserEditor.Get("selectionStart").Int()
		end16 := browserEditor.Get("selectionEnd").Int()
		direction := browserEditor.Get("selectionDirection").String()
		browserEditorValue, start16, end16 = sanitizeSingleLineSelection(rawValue, start16, end16)
		if rawValue != browserEditorValue {
			browserEditor.Set("value", browserEditorValue)
			browserEditor.Call("setSelectionRange", start16, end16, direction)
		}
		start := utf16OffsetToRune(browserEditorValue, start16)
		end := utf16OffsetToRune(browserEditorValue, end16)
		if direction == "backward" {
			browserEditorAnchor, browserEditorCursor = end, start
		} else {
			browserEditorAnchor, browserEditorCursor = start, end
		}
		browserEditorQueued = true
		browserEditorMutation = mutation
	}
	browserEditorInput = js.FuncOf(func(js.Value, []js.Value) any { queueState(true); return nil })
	browserEditorSelection = js.FuncOf(func(js.Value, []js.Value) any {
		// setSelectionRange emits the same `select` event as a real keyboard
		// selection. Suppress only the exact state that Go just pushed; otherwise
		// Cmd/Ctrl+A and keyboard selection must flow back into the canvas.
		if browserExpectedSelect && browserSelectionMatches(
			browserEditor.Get("value").String(),
			browserEditor.Get("selectionStart").Int(),
			browserEditor.Get("selectionEnd").Int(),
			browserEditor.Get("selectionDirection").String(),
			browserExpectedValue, browserExpectedStart, browserExpectedEnd, browserExpectedDir) {
			browserExpectedSelect = false
			return nil
		}
		browserExpectedSelect = false
		queueState(false)
		return nil
	})
	browserEditor.Call("addEventListener", "input", browserEditorInput)
	browserEditor.Call("addEventListener", "select", browserEditorSelection)
	browserEditorKeydown = js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) == 0 {
			return nil
		}
		event := args[0]
		switch event.Get("key").String() {
		case "Enter":
			event.Call("preventDefault")
			queueState(false)
			browserEditorAction = browserTextSubmit
		case "Escape":
			event.Call("preventDefault")
			queueState(false)
			browserEditorAction = browserTextDismiss
		}
		return nil
	})
	browserEditor.Call("addEventListener", "keydown", browserEditorKeydown)
}

// Keep one real DOM editor focused for the complete lifetime of a canvas text
// field's focus. Browser selection and ClipboardEvents therefore retain the
// actual OS clipboard and modifier state across arbitrary Cmd/Ctrl sequences.
func setBrowserTextInputState(active bool, value string, anchor, cursor int) {
	if !active {
		if browserEditor.Equal(js.Global().Get("document").Get("activeElement")) {
			browserEditor.Call("blur")
		}
		return
	}
	if browserEditor.Get("value").String() != value {
		browserEditor.Set("value", value)
	}
	start, end := anchor, cursor
	direction := "forward"
	if start > end {
		start, end, direction = end, start, "backward"
	}
	start16, end16 := runeIndexToUTF16(value, start), runeIndexToUTF16(value, end)
	if browserEditor.Get("selectionStart").Int() != start16 ||
		browserEditor.Get("selectionEnd").Int() != end16 ||
		browserEditor.Get("selectionDirection").String() != direction {
		browserExpectedValue = value
		browserExpectedStart, browserExpectedEnd = start16, end16
		browserExpectedDir = direction
		browserExpectedSelect = true
		browserEditor.Call("setSelectionRange", start16, end16, direction)
	}
	if !browserEditor.Equal(js.Global().Get("document").Get("activeElement")) {
		browserEditor.Call("focus", map[string]any{"preventScroll": true})
	}
	ensureBrowserCanvasMouseGuard()
}

// Ebitengine's canvas normally takes DOM focus during mousedown. While a text
// field is active that would steal focus from the real textarea between the
// press and subsequent drag/key events, disabling native selection, arrows,
// and clipboard shortcuts. Keep the textarea focused; Ebitengine still
// receives the mouse event and owns the rendered pointer selection.
func ensureBrowserCanvasMouseGuard() {
	canvas := js.Global().Get("document").Call("querySelector", "canvas")
	if canvas.IsNull() || canvas.IsUndefined() || (!browserCanvas.IsUndefined() && browserCanvas.Equal(canvas)) {
		return
	}
	browserCanvas = canvas
	updatePointer := func(event js.Value) {
		bounds := browserCanvas.Call("getBoundingClientRect")
		width, height := bounds.Get("width").Float(), bounds.Get("height").Float()
		if width <= 0 || height <= 0 {
			return
		}
		browserPointerX = int((event.Get("clientX").Float() - bounds.Get("left").Float()) * float64(browserCanvas.Get("width").Int()) / width)
		browserPointerY = int((event.Get("clientY").Float() - bounds.Get("top").Float()) * float64(browserCanvas.Get("height").Int()) / height)
	}
	browserCanvasMouseDown = js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) > 0 && !browserEditor.IsUndefined() &&
			browserEditor.Equal(js.Global().Get("document").Get("activeElement")) {
			args[0].Call("preventDefault")
		}
		if len(args) > 0 && args[0].Get("button").Int() == 0 {
			updatePointer(args[0])
			browserPointerDown = true
			browserPointerReleased = false
		}
		return nil
	})
	browserCanvasMouseMove = js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) > 0 && browserPointerDown {
			updatePointer(args[0])
		}
		return nil
	})
	browserCanvasMouseUp = js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) > 0 && browserPointerDown && args[0].Get("button").Int() == 0 {
			updatePointer(args[0])
			browserPointerDown = false
			browserPointerReleased = true
		}
		return nil
	})
	canvas.Call("addEventListener", "mousedown", browserCanvasMouseDown)
	js.Global().Call("addEventListener", "mousemove", browserCanvasMouseMove)
	js.Global().Call("addEventListener", "mouseup", browserCanvasMouseUp)
}

func browserTextPointerState() (x, y int, down, released bool) {
	released = browserPointerReleased
	browserPointerReleased = false
	return browserPointerX, browserPointerY, browserPointerDown, released
}

func nextBrowserTextInputState() (string, int, int, browserTextAction, bool, bool) {
	if !browserEditorQueued {
		return "", 0, 0, browserTextNone, false, false
	}
	browserEditorQueued = false
	action := browserEditorAction
	browserEditorAction = browserTextNone
	mutation := browserEditorMutation
	browserEditorMutation = false
	return browserEditorValue, browserEditorAnchor, browserEditorCursor, action, mutation, true
}

// Browser text editing owns these operations in WASM. They remain only for
// the native fallback path in App.Update.
func pastedText() string              { return "" }
func copyTextToClipboard(string) bool { return false }
