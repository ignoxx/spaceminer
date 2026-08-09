package ebitenapp

import "testing"

func TestScrollStateClampsAfterResizeAndInput(t *testing.T) {
	var state scrollState
	state.Set(1000, 300)
	state.Scroll(500)
	if got := state.Offset(); got != 500 {
		t.Fatalf("offset after scroll = %.1f, want 500", got)
	}
	state.Scroll(900)
	if got := state.Offset(); got != 700 {
		t.Fatalf("offset at end = %.1f, want 700", got)
	}
	state.Scroll(-900)
	if got := state.Offset(); got != 0 {
		t.Fatalf("offset at start = %.1f, want 0", got)
	}
	state.Scroll(250)
	state.Set(400, 300)
	if got := state.Offset(); got != 100 {
		t.Fatalf("offset after content shrink = %.1f, want 100", got)
	}
}

func TestScrollStatePageUsesViewportAndReportsOverflow(t *testing.T) {
	var state scrollState
	state.Set(900, 300)
	if !state.NeedsScroll() {
		t.Fatal("scroll state did not report overflow")
	}
	state.Page(1)
	if got := state.Offset(); got != 246 {
		t.Fatalf("page down = %.1f, want 246", got)
	}
	state.Page(-1)
	if got := state.Offset(); got != 0 {
		t.Fatalf("page up = %.1f, want 0", got)
	}
	state.Set(300, 300)
	if state.NeedsScroll() || state.Offset() != 0 {
		t.Fatalf("equal content/viewport should be at rest: %+v", state)
	}
}
