package uiprototype

import (
	"math"
	"strings"
	"unicode/utf16"
)

func clientPointToLogical(clientX, clientY, left, top, clientWidth, clientHeight float64, logicalWidth, logicalHeight int) (int, int) {
	if clientWidth <= 0 || clientHeight <= 0 || logicalWidth <= 0 || logicalHeight <= 0 {
		return 0, 0
	}
	return int(math.Round((clientX - left) * float64(logicalWidth) / clientWidth)),
		int(math.Round((clientY - top) * float64(logicalHeight) / clientHeight))
}

func coalesceBrowserMutation(current, next bool) bool { return current || next }

type browserTextAction uint8

const (
	browserTextNone browserTextAction = iota
	browserTextSubmit
	browserTextDismiss
)

func runeIndexToUTF16(value string, index int) int {
	runes := []rune(value)
	index = max(0, min(index, len(runes)))
	return len(utf16.Encode(runes[:index]))
}

func utf16OffsetToRune(value string, offset int) int {
	units := utf16.Encode([]rune(value))
	offset = max(0, min(offset, len(units)))
	return len(utf16.Decode(units[:offset]))
}

func sanitizeSingleLine(value string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(value)
}

func sanitizeSingleLineSelection(value string, start, end int) (string, int, int) {
	// CR and LF each become one space, preserving UTF-16 offsets captured from
	// the browser before assigning the sanitized value back to the textarea.
	return sanitizeSingleLine(value), start, end
}

func browserSelectionMatches(value string, start, end int, direction, expectedValue string, expectedStart, expectedEnd int, expectedDirection string) bool {
	return value == expectedValue && start == expectedStart && end == expectedEnd && direction == expectedDirection
}
