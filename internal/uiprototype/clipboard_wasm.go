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
	browserEditorKeyup     js.Func
	browserWindowKeydown   js.Func
	browserWindowKeyup     js.Func
	browserExpectedValue   string
	browserExpectedStart   int
	browserExpectedEnd     int
	browserExpectedDir     string
	browserExpectedSelect  bool
	browserCanvas          js.Value
	browserCanvasMouseDown js.Func
	browserCanvasMouseMove js.Func
	browserCanvasMouseUp   js.Func
	browserCanvasCancel    js.Func
	browserCanvasLeave     js.Func
	browserCanvasLost      js.Func
	browserWindowBlur      js.Func
	browserVisibility      js.Func
	browserPointerX        int
	browserPointerY        int
	browserPointerJustDown bool
	browserPointerDown     bool
	browserPointerReleased bool
	browserPointerSeen     bool
	browserPointerID       int
	browserLogicalWidth    int
	browserLogicalHeight   int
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
		browserEditorMutation = coalesceBrowserMutation(browserEditorMutation, mutation)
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
		// The textarea owns the complete editing session. Do not let Ebitengine's
		// window-level keyboard listener cancel the browser defaults for
		// Cmd/Ctrl+A/C/X/V, arrows, deletion, or ordinary character input.
		event.Call("stopPropagation")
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
	browserEditorKeyup = js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) > 0 {
			args[0].Call("stopPropagation")
		}
		return nil
	})
	browserEditor.Call("addEventListener", "keyup", browserEditorKeyup)

	// Ebitengine owns canvas keyboard events and cancels their browser defaults.
	// Install this guard before RunGame creates those handlers, and intercept
	// only an active editor session. stopImmediatePropagation does not cancel the
	// textarea's native default editing action; preventDefault is reserved for
	// Enter and Escape, which the prototype handles explicitly.
	browserWindowKeydown = js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) == 0 || !browserEditor.Equal(document.Get("activeElement")) {
			return nil
		}
		event := args[0]
		event.Call("stopImmediatePropagation")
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
	browserWindowKeyup = js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) > 0 && browserEditor.Equal(document.Get("activeElement")) {
			args[0].Call("stopImmediatePropagation")
		}
		return nil
	})
	js.Global().Call("addEventListener", "keydown", browserWindowKeydown, true)
	js.Global().Call("addEventListener", "keyup", browserWindowKeyup, true)
}

// Keep one real DOM editor focused for the complete lifetime of a canvas text
// field's focus. Browser selection and ClipboardEvents therefore retain the
// actual OS clipboard and modifier state across arbitrary Cmd/Ctrl sequences.
func setBrowserTextInputState(active bool, value string, anchor, cursor, logicalWidth, logicalHeight int) {
	browserLogicalWidth, browserLogicalHeight = logicalWidth, logicalHeight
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
		logicalWidth, logicalHeight := browserLogicalWidth, browserLogicalHeight
		if logicalWidth <= 0 || logicalHeight <= 0 {
			logicalWidth, logicalHeight = int(width), int(height)
		}
		browserPointerX, browserPointerY = clientPointToLogical(
			event.Get("clientX").Float(), event.Get("clientY").Float(),
			bounds.Get("left").Float(), bounds.Get("top").Float(), width, height,
			logicalWidth, logicalHeight,
		)
		browserPointerSeen = true
	}
	browserCanvasMouseDown = js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) > 0 && !browserEditor.IsUndefined() &&
			browserEditor.Equal(js.Global().Get("document").Get("activeElement")) {
			args[0].Call("preventDefault")
		}
		if len(args) > 0 && args[0].Get("button").Int() == 0 {
			updatePointer(args[0])
			browserPointerID = args[0].Get("pointerId").Int()
			browserPointerJustDown = true
			browserPointerDown = true
			browserPointerReleased = false
			trySetPointerCapture(browserCanvas, browserPointerID)
		}
		return nil
	})
	browserCanvasMouseMove = js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) > 0 && (!browserPointerDown || args[0].Get("pointerId").Int() == browserPointerID) {
			updatePointer(args[0])
		}
		return nil
	})
	browserCanvasMouseUp = js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) > 0 && browserPointerDown && args[0].Get("pointerId").Int() == browserPointerID {
			updatePointer(args[0])
			browserPointerDown = false
			browserPointerReleased = true
		}
		return nil
	})
	cancelPointer := func() {
		// A cancellation before the next game tick must not leak a deferred
		// press into a later frame. If Update has already observed the press,
		// retain one release edge so every drag owner can terminate cleanly.
		browserPointerReleased = browserPointerReleased || (browserPointerDown && !browserPointerJustDown)
		browserPointerJustDown = false
		browserPointerDown = false
		// Keep the browser bridge authoritative after it has observed input, but
		// move its snapshot explicitly outside every control. Falling back to
		// Ebitengine here can resurrect its last in-canvas cursor position and
		// leave a hover visually stuck while the tab or window is inactive.
		browserPointerX, browserPointerY = -1, -1
		browserPointerSeen = true
	}
	browserCanvasCancel = js.FuncOf(func(_ js.Value, _ []js.Value) any { cancelPointer(); return nil })
	browserCanvasLeave = js.FuncOf(func(_ js.Value, _ []js.Value) any {
		// Pointer capture deliberately keeps an in-progress drag alive outside
		// the canvas. With no active gesture, however, a leave must clear the
		// browser position so a control cannot remain visually hovered forever.
		if !browserPointerDown {
			browserPointerX, browserPointerY = -1, -1
			browserPointerSeen = true
		}
		return nil
	})
	browserCanvasLost = js.FuncOf(func(_ js.Value, _ []js.Value) any {
		// Browsers fire lostpointercapture after an ordinary pointerup too. In
		// that case the release handler has already completed the gesture and
		// the current hover remains valid. Only an unexpected mid-drag loss is a
		// cancellation.
		if browserPointerDown {
			cancelPointer()
		}
		return nil
	})
	browserWindowBlur = js.FuncOf(func(_ js.Value, _ []js.Value) any { cancelPointer(); return nil })
	browserVisibility = js.FuncOf(func(_ js.Value, _ []js.Value) any {
		if js.Global().Get("document").Get("hidden").Bool() {
			cancelPointer()
		}
		return nil
	})
	canvas.Call("addEventListener", "pointerdown", browserCanvasMouseDown)
	canvas.Call("addEventListener", "pointermove", browserCanvasMouseMove)
	canvas.Call("addEventListener", "pointerup", browserCanvasMouseUp)
	canvas.Call("addEventListener", "pointercancel", browserCanvasCancel)
	canvas.Call("addEventListener", "pointerleave", browserCanvasLeave)
	canvas.Call("addEventListener", "lostpointercapture", browserCanvasLost)
	canvas.Call("addEventListener", "keydown", browserWindowKeydown, true)
	canvas.Call("addEventListener", "keyup", browserWindowKeyup, true)
	js.Global().Call("addEventListener", "blur", browserWindowBlur)
	js.Global().Get("document").Call("addEventListener", "visibilitychange", browserVisibility)
}

func trySetPointerCapture(canvas js.Value, pointerID int) {
	// Synthetic browser tooling and a disappearing canvas can reject capture;
	// pointer selection should continue within bounds without crashing WASM.
	defer func() { _ = recover() }()
	canvas.Call("setPointerCapture", pointerID)
}

func browserTextPointerState() (x, y int, justPressed, down, released bool) {
	ensureBrowserCanvasMouseGuard()
	justPressed = browserPointerJustDown
	browserPointerJustDown = false
	released = browserPointerReleased
	browserPointerReleased = false
	return browserPointerX, browserPointerY, justPressed, browserPointerDown, released
}

func browserPointerPosition() (x, y int, ok bool) {
	return browserPointerX, browserPointerY, browserPointerSeen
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
