//go:build !js

package uiprototype

// Ebitengine 2.9 does not expose its internal native clipboard through its
// public API. The browser build supplies the production prototype bridge.
func copyTextToClipboard(string) bool { return false }

func pastedText() string { return "" }

func setBrowserTextInputState(bool, string, int, int, int, int) {}

func nextBrowserTextInputState() (string, int, int, browserTextAction, bool, bool) {
	return "", 0, 0, browserTextNone, false, false
}

const browserOwnsTextEditing = false

func browserTextPointerState() (int, int, bool, bool, bool) { return 0, 0, false, false, false }

func browserPointerPosition() (int, int, bool) { return 0, 0, false }
