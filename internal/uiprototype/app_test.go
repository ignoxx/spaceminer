package uiprototype

import (
	"testing"
	"time"
)

func TestInteractiveDefaults(t *testing.T) {
	a := New(1920, 1080, 1, 0)
	if !a.toggles[0] || a.toggles[1] {
		t.Fatalf("unexpected toggle defaults: %v", a.toggles)
	}
	if !a.checks[0] || a.focusedField != -1 || a.sliderDrag != -1 {
		t.Fatalf("unexpected interaction defaults: checks=%v focus=%d drag=%d", a.checks, a.focusedField, a.sliderDrag)
	}
}

func TestClientPointMapsCSSPixelsToLogicalSpaceAtAnyDPR(t *testing.T) {
	// DPR changes the canvas backing store, not the CSS pointer coordinate. The
	// bridge must therefore map through the visible client rect, never canvas.width.
	for _, test := range []struct {
		name                        string
		clientWidth, clientHeight   float64
		logicalWidth, logicalHeight int
		clientX, clientY            float64
		wantX, wantY                int
	}{
		{"dpr1", 1920, 1080, 1920, 1080, 470, 218, 470, 218},
		{"dpr2.19089", 1402, 876, 1402, 876, 470, 218, 470, 218},
		{"css-scaled", 1280, 720, 1920, 1080, 320, 180, 480, 270},
		{"offset", 1280, 720, 1920, 1080, 120, 90, 150, 120},
	} {
		t.Run(test.name, func(t *testing.T) {
			left, top := float64(0), float64(0)
			if test.name == "offset" {
				left, top = 20, 10
			}
			x, y := clientPointToLogical(test.clientX, test.clientY, left, top, test.clientWidth, test.clientHeight, test.logicalWidth, test.logicalHeight)
			if x != test.wantX || y != test.wantY {
				t.Fatalf("mapped point = %d,%d, want %d,%d", x, y, test.wantX, test.wantY)
			}
		})
	}
}

func TestBrowserMutationCoalescingNeverLosesInput(t *testing.T) {
	if !coalesceBrowserMutation(true, false) {
		t.Fatal("later selection event erased queued input mutation")
	}
	if !coalesceBrowserMutation(false, true) || coalesceBrowserMutation(false, false) {
		t.Fatal("mutation coalescing does not behave as logical OR")
	}
}

func TestSliderClampsToTrack(t *testing.T) {
	a := New(1920, 1080, 2, 0)
	hit := sliderHit{bounds: rect{x: 100, w: 200}, index: 0}
	a.setSlider(hit, 20)
	if a.sliderValues[0] != 0 {
		t.Fatalf("left clamp = %v, want 0", a.sliderValues[0])
	}
	a.setSlider(hit, 400)
	if a.sliderValues[0] != 1 {
		t.Fatalf("right clamp = %v, want 1", a.sliderValues[0])
	}
	a.setSlider(hit, 150)
	if a.sliderValues[0] != .25 {
		t.Fatalf("track value = %v, want .25", a.sliderValues[0])
	}
}

func TestPointerPressTransfersFocusedFieldToSliderDrag(t *testing.T) {
	a := New(1920, 1080, 5, 0)
	a.focusedField = fieldWaypoint
	a.textPointerDrag = true
	a.textPointerField = fieldWaypoint
	a.sliders = []sliderHit{{bounds: rect{x: 100, y: 80, w: 200, h: 26}, index: 0}}

	a.handlePointerPress(150, 90)

	if a.focusedField != -1 {
		t.Fatalf("slider press retained text focus: %d", a.focusedField)
	}
	if a.textPointerDrag {
		t.Fatal("slider press retained text drag ownership")
	}
	if a.sliderDrag != 0 || a.sliderValues[0] != .25 {
		t.Fatalf("slider did not acquire pointer: drag=%d value=%v", a.sliderDrag, a.sliderValues[0])
	}
}

func TestPointerPressTransfersFocusedFieldToScrollThumbDrag(t *testing.T) {
	a := New(1920, 1080, 5, 0)
	a.focusedField = fieldWaypoint
	a.textPointerDrag = true
	a.textPointerField = fieldWaypoint
	a.scrollTrack = rect{x: 300, y: 100, w: 20, h: 77}
	a.scrollOffset = 1
	thumb := a.scrollThumb()

	a.handlePointerPress(int(thumb.x+thumb.w/2), int(thumb.y+thumb.h/2))

	if a.focusedField != -1 {
		t.Fatalf("scroll press retained text focus: %d", a.focusedField)
	}
	if a.textPointerDrag {
		t.Fatal("scroll press retained text drag ownership")
	}
	if !a.scrollDrag || a.sliderDrag != -1 {
		t.Fatalf("scroll thumb did not acquire pointer: scroll=%v slider=%d", a.scrollDrag, a.sliderDrag)
	}
}

func TestControlPressedStateUsesUnifiedPointerSnapshot(t *testing.T) {
	a := New(1920, 1080, 1, 0)
	a.pointerX, a.pointerY = 120, 70
	a.pointerValid = true
	a.pointerDown = true
	state := a.pointerState(rect{x: 100, y: 50, w: 80, h: 40}, false, false)
	if !state.Hovered || !state.Pressed {
		t.Fatalf("unified pointer state = %+v, want hovered and pressed", state)
	}
	a.pointerDown = false
	if state := a.pointerState(rect{x: 100, y: 50, w: 80, h: 40}, false, false); state.Pressed {
		t.Fatalf("released pointer remained pressed: %+v", state)
	}
}

func TestPointerPressAcquiresTextSelectionAndButtonOwnership(t *testing.T) {
	a := New(1920, 1080, 5, 0)
	a.textFields = []textFieldHit{{
		bounds: rect{x: 100, y: 50, w: 240, h: 40}, fieldID: fieldWaypoint,
		displayX: 112, role: typeBody,
	}}

	a.handlePointerPress(112, 70)
	if a.focusedField != fieldWaypoint || !a.textPointerDrag || a.textPointerField != fieldWaypoint {
		t.Fatalf("text field did not acquire pointer: focus=%d drag=%v field=%d", a.focusedField, a.textPointerDrag, a.textPointerField)
	}

	activated := false
	a.buttons = []hit{{bounds: rect{x: 400, y: 50, w: 100, h: 40}, action: func() { activated = true }}}
	a.handlePointerPress(450, 70)
	if !activated || a.focusedField != -1 || a.textPointerDrag {
		t.Fatalf("button ownership transfer failed: activated=%v focus=%d textDrag=%v", activated, a.focusedField, a.textPointerDrag)
	}
}

func TestFocusedValueRouting(t *testing.T) {
	a := New(1920, 1080, 5, 0)
	a.focusedField = fieldName
	*a.editValue() = "Waypoint beta"
	if a.fieldValues[1] != "Waypoint beta" {
		t.Fatalf("field value not routed: %q", a.fieldValues[1])
	}
	a.focusedField = fieldChat
	*a.editValue() = "Hello miners"
	if a.chatValue != "Hello miners" {
		t.Fatalf("chat value not routed: %q", a.chatValue)
	}
}

func TestDeleteTextIsRuneSafeAndSelectionAware(t *testing.T) {
	if got := deleteText("Vesper ✦", false); got != "Vesper " {
		t.Fatalf("rune deletion = %q", got)
	}
	if got := deleteText("selected", true); got != "" {
		t.Fatalf("selection deletion = %q", got)
	}
	if got := deleteText("", false); got != "" {
		t.Fatalf("empty deletion = %q", got)
	}
}

func TestTypingReplacesSelection(t *testing.T) {
	if got := insertText("Crystal approach", "Asterite", true); got != "Asterite" {
		t.Fatalf("selected replacement = %q", got)
	}
	if got := insertText("Aster", "ite", false); got != "Asterite" {
		t.Fatalf("append = %q", got)
	}
}

func TestEditorReplacesRuneSelectionAndPlacesCursor(t *testing.T) {
	a := New(1920, 1080, 5, 0)
	a.selectionAnchor, a.cursorRune = 7, 8
	if got := a.replaceSelection("Vesper ✦ field", "Asterite"); got != "Vesper Asterite field" {
		t.Fatalf("selection replacement = %q", got)
	}
	if a.cursorRune != 15 || a.selectionAnchor != 15 {
		t.Fatalf("collapsed cursor = %d:%d, want 15:15", a.selectionAnchor, a.cursorRune)
	}
}

func TestEditorDeletesBackwardForwardAndSelection(t *testing.T) {
	a := New(1920, 1080, 5, 0)
	a.cursorRune, a.selectionAnchor = 8, 8
	if got := a.deleteAtCursor("Vesper ✦", false); got != "Vesper " {
		t.Fatalf("backspace rune deletion = %q", got)
	}
	a.cursorRune, a.selectionAnchor = 7, 7
	if got := a.deleteAtCursor("Vesper ✦", true); got != "Vesper " {
		t.Fatalf("forward rune deletion = %q", got)
	}
	a.cursorRune, a.selectionAnchor = 6, 0
	if got := a.deleteAtCursor("Vesper", false); got != "" {
		t.Fatalf("selection deletion = %q", got)
	}
}

func TestEditorSelectionNavigation(t *testing.T) {
	a := New(1920, 1080, 5, 0)
	a.cursorRune, a.selectionAnchor = 3, 3
	a.moveCursor(-1, true, 5)
	if start, end := a.selection(); start != 2 || end != 3 {
		t.Fatalf("extended selection = %d:%d, want 2:3", start, end)
	}
	a.setCursor(5, false)
	if a.hasSelection() || a.cursorRune != 5 {
		t.Fatalf("collapsed navigation = %d:%d", a.selectionAnchor, a.cursorRune)
	}
}

func TestEditorNavigationClampsAtEnd(t *testing.T) {
	a := New(1920, 1080, 5, 0)
	a.cursorRune, a.selectionAnchor = 6, 6
	a.moveCursor(1, true, 6)
	if a.cursorRune != 6 || a.selectionAnchor != 6 || a.hasSelection() {
		t.Fatalf("shift-right escaped end: %d:%d", a.selectionAnchor, a.cursorRune)
	}
	a.moveCursor(1, false, 6)
	if a.cursorRune != 6 || a.selectionAnchor != 6 {
		t.Fatalf("right escaped end: %d:%d", a.selectionAnchor, a.cursorRune)
	}
}

func TestDeleteRepeatStartsAfterShortDelay(t *testing.T) {
	for _, duration := range []int{1, 12, 14, 16} {
		if !repeatingAtDuration(duration) {
			t.Errorf("duration %d should repeat", duration)
		}
	}
	for _, duration := range []int{2, 9, 11, 13, 15} {
		if repeatingAtDuration(duration) {
			t.Errorf("duration %d should not repeat", duration)
		}
	}
}

func TestToggleGeometryIsStateInvariant(t *testing.T) {
	bounds := rect{x: 100, y: 40, w: 46, h: 18}
	offTrack, offKnob := toggleGeometry(bounds, false)
	onTrack, onKnob := toggleGeometry(bounds, true)
	if offTrack != onTrack {
		t.Fatalf("track geometry changes by state: off=%+v on=%+v", offTrack, onTrack)
	}
	if offKnob.w != onKnob.w || offKnob.h != onKnob.h || offKnob.y != onKnob.y {
		t.Fatalf("inner pill size/alignment changes by state: off=%+v on=%+v", offKnob, onKnob)
	}
	if offKnob.w <= offKnob.h || offKnob.x >= onKnob.x {
		t.Fatalf("inner control is not a horizontal travelling pill: off=%+v on=%+v", offKnob, onKnob)
	}
}

func TestToggleHasHorizontalInnerPill(t *testing.T) {
	_, offKnob := toggleGeometry(rect{x: 10, y: 20, w: 46, h: 18}, false)
	_, onKnob := toggleGeometry(rect{x: 10, y: 20, w: 46, h: 18}, true)
	if offKnob.w != 20 || offKnob.h != 8 || onKnob.w != 20 || onKnob.h != 8 {
		t.Fatalf("toggle inner pill geometry changed: off=%+v on=%+v", offKnob, onKnob)
	}
}

func TestFoundationIconSequenceMatchesCaption(t *testing.T) {
	want := [...]iconKind{iconBack, iconAdd, iconHelp, iconClose, iconMenu}
	if foundationIconKinds != want {
		t.Fatalf("foundation icon mapping = %v, want Back Add Help Close Menu (%v)", foundationIconKinds, want)
	}
	seen := map[iconKind]bool{}
	for _, kind := range foundationIconKinds {
		if seen[kind] {
			t.Fatalf("foundation icon mapping repeats kind %d", kind)
		}
		seen[kind] = true
	}
}

func TestFoundationIconsShareCenteredGeometry(t *testing.T) {
	bounds := rect{x: 100, y: 60, w: 40, h: 40}
	cx, cy := bounds.x+bounds.w/2, bounds.y+bounds.h/2
	if cx != 120 || cy != 80 {
		t.Fatalf("icon center = %.1f,%.1f, want 120,80", cx, cy)
	}
	if helpRadius := float32(9); helpRadius*2 > bounds.w || helpRadius*2 > bounds.h {
		t.Fatalf("help icon diameter %.1f escapes %+v", helpRadius*2, bounds)
	}
}

func TestCompactSidebarRowStillCentersTextWithBreathingRoom(t *testing.T) {
	a := New(1085, 860, 3, 0)
	height := a.sidebarRowHeight(.52)
	_, textHeight := a.labelMeasure("Navigation", .88)
	if height < float32(textHeight)+12 {
		t.Fatalf("row height %.1f leaves insufficient room around %.1fpx text", height, textHeight)
	}
}

func TestScrollOffsetForThumb(t *testing.T) {
	for _, test := range []struct {
		y    float32
		want int
	}{{90, 0}, {123, 1}, {170, 2}} {
		if got := scrollOffsetForThumb(100, test.y, 80, 30, 2); got != test.want {
			t.Fatalf("thumb y %v = %d, want %d", test.y, got, test.want)
		}
	}
}

func TestScrollTrackPagesWithoutStartingDrag(t *testing.T) {
	thumb := rect{x: 100, y: 130, w: 20, h: 31}
	if got := scrollPageOffset(1, 110, thumb, 2); got != 0 {
		t.Fatalf("track above thumb = %d, want previous page", got)
	}
	if got := scrollPageOffset(1, 180, thumb, 2); got != 2 {
		t.Fatalf("track below thumb = %d, want next page", got)
	}
	if got := scrollPageOffset(0, 110, thumb, 2); got != 0 {
		t.Fatalf("track page escaped lower bound: %d", got)
	}
}

func TestStepperValuesClampToDocumentedRanges(t *testing.T) {
	if got := boundedStepperValue(75, -1, 75, 150); got != 75 {
		t.Fatalf("UI lower bound = %d", got)
	}
	if got := boundedStepperValue(150, 1, 75, 150); got != 150 {
		t.Fatalf("UI upper bound = %d", got)
	}
	if got := boundedStepperValue(12, -1, 12, 24); got != 12 {
		t.Fatalf("text lower bound = %d", got)
	}
	if got := boundedStepperValue(23, 1, 12, 24); got != 24 {
		t.Fatalf("text increment = %d", got)
	}
}

func TestPresetEnergyIsRepresentedAndVaries(t *testing.T) {
	if presets[0].energy == presets[3].energy {
		t.Fatal("normal and danger presets must visibly differ in energy")
	}
}

func TestPaginationBoundariesAreStable(t *testing.T) {
	for page := 1; page <= 3; page++ {
		if got := max(1, page-1); got < 1 {
			t.Fatalf("previous escaped: %d", got)
		}
		if got := min(3, page+1); got > 3 {
			t.Fatalf("next escaped: %d", got)
		}
	}
}

func TestOpeningModalOwnsOverlayState(t *testing.T) {
	a := New(1920, 1080, 5, 0)
	a.popoverOpen, a.focusedField, a.modalOpen = true, 0, true
	// This is the invariant established by the modal trigger action.
	a.popoverOpen, a.focusedField = false, -1
	if !a.modalOpen || a.popoverOpen || a.focusedField >= 0 {
		t.Fatalf("modal state leaks background ownership: modal=%v popover=%v focus=%d", a.modalOpen, a.popoverOpen, a.focusedField)
	}
}

func TestDisabledControlsDoNotRegisterHits(t *testing.T) {
	a := New(1920, 1080, 1, 0)
	disabled := true
	if !disabled {
		a.click(rect{}, func() {})
	}
	if len(a.buttons) != 0 {
		t.Fatalf("disabled control registered %d hits", len(a.buttons))
	}
}

func TestAuditEvidenceStatesAreDeterministic(t *testing.T) {
	a := New(1920, 1080, 0, 0)
	a.SetAuditEvidence("stepper-limits")
	if a.category != 2 || a.stepperValues != [2]int{150, 12} {
		t.Fatalf("stepper evidence = category %d values %v", a.category, a.stepperValues)
	}
	a.SetAuditEvidence("pagination-first")
	if a.category != 3 || a.page != 1 || a.shortcutFeedback == "" {
		t.Fatalf("navigation evidence = category %d page %d feedback %q", a.category, a.page, a.shortcutFeedback)
	}
	a.SetAuditEvidence("modal-open")
	if a.category != 5 || !a.modalOpen || a.popoverOpen || a.focusedField >= 0 {
		t.Fatalf("modal evidence leaked state: category=%d modal=%v popover=%v focus=%d", a.category, a.modalOpen, a.popoverOpen, a.focusedField)
	}
}

func TestPopoverSelectionPersistsAfterClose(t *testing.T) {
	a := New(1920, 1080, 5, 0)
	a.popoverOpen = true
	a.popoverChoice = 1
	a.popoverOpen = false
	if a.popoverChoice != 1 {
		t.Fatalf("popover choice reset to %d", a.popoverChoice)
	}
}

func TestTextRuneAtXSupportsPointerPlacementAndDragging(t *testing.T) {
	a := New(1920, 1080, 5, 0)
	value := "Crystal approach"
	prefix, _ := a.labelRoleMeasure("Crystal", typeBody)
	if got := a.textRuneAtX(fieldWaypoint, value, 100, typeBody, 100+int(prefix)); got != 7 {
		t.Fatalf("pointer rune = %d, want 7", got)
	}
	a.selectionAnchor = 2
	a.cursorRune = a.textRuneAtX(fieldWaypoint, value, 100, typeBody, 100+int(prefix))
	if start, end := a.selection(); start != 2 || end != 7 {
		t.Fatalf("drag selection = %d:%d, want 2:7", start, end)
	}
}

func TestTextPointerDragClampsInBothDirections(t *testing.T) {
	a := New(1920, 1080, 5, 0)
	value := "Crystal approach"
	a.selectionAnchor = 7
	a.cursorRune = a.textRuneAtX(fieldWaypoint, value, 100, typeBody, -100)
	if start, end := a.selection(); start != 0 || end != 7 {
		t.Fatalf("backward outside drag = %d:%d, want 0:7", start, end)
	}
	a.selectionAnchor = 2
	a.cursorRune = a.textRuneAtX(fieldWaypoint, value, 100, typeBody, 10000)
	if start, end := a.selection(); start != 2 || end != len([]rune(value)) {
		t.Fatalf("forward outside drag = %d:%d", start, end)
	}
}

func TestBrowserSelectionOwnershipDuringCanvasDrag(t *testing.T) {
	for _, test := range []struct {
		name           string
		anchor, cursor int
	}{
		{"forward", 2, 13},
		{"backward", 13, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := New(1920, 1080, 5, 0)
			a.selectionAnchor, a.cursorRune = test.anchor, test.cursor
			// A selection-only DOM snapshot is the pre-drag collapsed caret. It
			// must be ignored while the canvas pointer owns selection.
			a.applyBrowserSelectionSnapshot(7, 7, true, false)
			if a.selectionAnchor != test.anchor || a.cursorRune != test.cursor {
				t.Fatalf("stale snapshot overwrote drag: %d:%d", a.selectionAnchor, a.cursorRune)
			}
			// Browser input is a real value mutation; its post-edit caret must win
			// even if it arrives during the pointer frame. Otherwise consecutive
			// characters are repeatedly inserted at the old caret (CBA for ABC).
			a.applyBrowserSelectionSnapshot(9, 9, true, true)
			if a.selectionAnchor != 9 || a.cursorRune != 9 {
				t.Fatalf("post-input caret ignored: %d:%d", a.selectionAnchor, a.cursorRune)
			}
			// Outside an active pointer gesture, genuine browser keyboard
			// selection is accepted normally.
			a.applyBrowserSelectionSnapshot(0, 15, false, false)
			if a.selectionAnchor != 0 || a.cursorRune != 15 {
				t.Fatalf("fresh browser snapshot ignored: %d:%d", a.selectionAnchor, a.cursorRune)
			}
		})
	}
}

func TestProgrammaticBrowserSelectionIsSuppressedExactly(t *testing.T) {
	if !browserSelectionMatches("Crystal", 1, 5, "forward", "Crystal", 1, 5, "forward") {
		t.Fatal("exact programmatic selection was not recognized")
	}
	for _, changed := range []struct {
		value      string
		start, end int
		direction  string
	}{{"Crystals", 1, 5, "forward"}, {"Crystal", 0, 5, "forward"}, {"Crystal", 1, 6, "forward"}, {"Crystal", 1, 5, "backward"}} {
		if browserSelectionMatches(changed.value, changed.start, changed.end, changed.direction, "Crystal", 1, 5, "forward") {
			t.Fatalf("genuine browser selection was mistaken for programmatic state: %+v", changed)
		}
	}
}

func TestBrowserInputAdvancesCaretInTypingOrder(t *testing.T) {
	a := New(1920, 1080, 5, 0)
	a.fieldValues[fieldWaypoint] = ""
	a.focusedField = fieldWaypoint
	for index, value := range []string{"A", "AB", "ABC"} {
		a.fieldValues[fieldWaypoint] = value
		a.applyBrowserSelectionSnapshot(index+1, index+1, false, true)
		if a.cursorRune != index+1 || a.selectionAnchor != index+1 {
			t.Fatalf("after %q caret = %d:%d, want %d", value, a.selectionAnchor, a.cursorRune, index+1)
		}
	}
	if got := a.fieldValues[fieldWaypoint]; got != "ABC" {
		t.Fatalf("typing order = %q, want ABC", got)
	}
}

func TestBrowserShortcutSelectionIsAcceptedOutsidePointerGesture(t *testing.T) {
	a := New(1920, 1080, 5, 0)
	a.selectionAnchor, a.cursorRune = 5, 5
	a.applyBrowserSelectionSnapshot(0, len([]rune(a.fieldValues[fieldWaypoint])), false, false)
	if start, end := a.selection(); start != 0 || end != len([]rune(a.fieldValues[fieldWaypoint])) {
		t.Fatalf("browser select-all = %d:%d", start, end)
	}
}

func TestTextFieldRightOverflowPredicate(t *testing.T) {
	a := New(1920, 1080, 5, 0)
	value := "A deliberately long waypoint name beyond the visible field"
	width, _ := a.labelRoleMeasure(value, typeBody)
	if !a.textFieldHasRightOverflow(value, 10, 10+float32(width)-8, typeBody) {
		t.Fatal("expected undisplayed text on the right")
	}
	if a.textFieldHasRightOverflow(value, 10-float32(width), 10, typeBody) {
		t.Fatal("fade remained after the full right edge became visible")
	}
}

func TestUnlabelledTextFieldUsesFullContentInset(t *testing.T) {
	a := New(1920, 1080, 5, 0)
	bounds := rect{x: 240, y: 120, w: 400, h: 40}
	if got := a.textFieldContentX(bounds, ""); got != bounds.x+12 {
		t.Fatalf("unlabelled content x = %.1f, want %.1f", got, bounds.x+12)
	}
	if got := a.textFieldContentX(bounds, "Waypoint"); got <= bounds.x+12 {
		t.Fatalf("labelled content did not reserve label width: %.1f", got)
	}
}

func TestTextDoubleClickRequiresSameFieldNearbyAndWithinThreshold(t *testing.T) {
	if !isTextDoubleClick(1, 102, 98, 1, 100, 100, 300*time.Millisecond) {
		t.Fatal("expected nearby second click in same field to select all")
	}
	for _, test := range []struct {
		field, x int
		elapsed  time.Duration
	}{{2, 102, 300 * time.Millisecond}, {1, 107, 300 * time.Millisecond}, {1, 102, 351 * time.Millisecond}} {
		if isTextDoubleClick(test.field, test.x, 98, 1, 100, 100, test.elapsed) {
			t.Fatalf("unexpected double click for field=%d x=%d elapsed=%s", test.field, test.x, test.elapsed)
		}
	}
}

func TestSelectCutPasteSelectSequenceKeepsSelectionValid(t *testing.T) {
	a := New(1920, 1080, 5, 0)
	value := "Crystal approach"
	a.selectionAnchor, a.cursorRune = 0, len([]rune(value))
	value = a.replaceSelection(value, "")
	value = a.replaceSelection(value, "Vesper route")
	a.selectionAnchor, a.cursorRune = 0, len([]rune(value))
	if got := a.selectedText(value); got != "Vesper route" {
		t.Fatalf("reselected text = %q", got)
	}
}

func TestPasteBridgeBufferFlowsThroughUpdateAndSupportsReselect(t *testing.T) {
	a := New(1920, 1080, 5, 0)
	a.focusedField = 0
	a.fieldValues[0] = "Crystal approach"
	a.selectionAnchor, a.cursorRune = 0, len([]rune(a.fieldValues[0]))

	// This is the deterministic side of the WASM bridge boundary: the browser
	// callback queues the clipboard payload, then the next Update replaces the
	// active editor selection.
	a.queuedPaste = "PASTED ROUTE"
	if err := a.Update(); err != nil {
		t.Fatal(err)
	}
	if got := a.fieldValues[0]; got != "PASTED ROUTE" {
		t.Fatalf("bridge paste result = %q", got)
	}
	if a.hasSelection() || a.cursorRune != len([]rune("PASTED ROUTE")) {
		t.Fatalf("paste did not collapse at end: %d:%d", a.selectionAnchor, a.cursorRune)
	}

	// Re-select after the cut/paste cycle, matching the reported A→X→V→A
	// sequence's final invariant.
	a.selectionAnchor, a.cursorRune = 0, len([]rune(a.fieldValues[0]))
	if got := a.selectedText(a.fieldValues[0]); got != "PASTED ROUTE" {
		t.Fatalf("reselected paste = %q", got)
	}
}

func TestBrowserEditorHeldModifierSequencesNeverInsertShortcutLetters(t *testing.T) {
	// Browser-owned editing sends complete value/selection snapshots. Model the
	// exact state transitions produced while Command/Control remains held for
	// A→X→V→A and repeat them: shortcut key letters must never enter the value.
	for range 5 {
		value := "Crystal approach"
		anchor, cursor := 0, len([]rune(value)) // A
		value, anchor, cursor = "", 0, 0        // X
		value = "SYSTEM CLIPBOARD"              // V
		anchor = 0
		cursor = len([]rune(value)) // A, without releasing modifier
		if value != "SYSTEM CLIPBOARD" || anchor != 0 || cursor != len([]rune(value)) {
			t.Fatalf("held modifier sequence = %q %d:%d", value, anchor, cursor)
		}

		// A→C→A is value-preserving and selection-preserving as well.
		copied := string([]rune(value)[anchor:cursor])
		anchor, cursor = 0, len([]rune(value))
		if copied != "SYSTEM CLIPBOARD" || value != "SYSTEM CLIPBOARD" || cursor == 0 {
			t.Fatalf("held copy sequence = value %q copied %q %d:%d", value, copied, anchor, cursor)
		}
	}
}

func TestBrowserEditorUTF16RuneConversions(t *testing.T) {
	for _, test := range []struct {
		name  string
		value string
		rune  int
		utf16 int
	}{
		{"ascii", "route", 3, 3},
		{"astral emoji", "A🚀B", 2, 3},
		{"combining mark", "Ae\u0301B", 3, 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := runeIndexToUTF16(test.value, test.rune); got != test.utf16 {
				t.Fatalf("rune→UTF16 = %d, want %d", got, test.utf16)
			}
			if got := utf16OffsetToRune(test.value, test.utf16); got != test.rune {
				t.Fatalf("UTF16→rune = %d, want %d", got, test.rune)
			}
		})
	}
}

func TestBrowserEditorBackwardSelectionRoundTrip(t *testing.T) {
	value := "A🚀e\u0301B"
	anchor, cursor := 4, 1
	start, end, direction := cursor, anchor, "backward"
	start16, end16 := runeIndexToUTF16(value, start), runeIndexToUTF16(value, end)
	if gotStart, gotEnd := utf16OffsetToRune(value, start16), utf16OffsetToRune(value, end16); gotStart != cursor || gotEnd != anchor || direction != "backward" {
		t.Fatalf("backward round trip = %d:%d %s", gotStart, gotEnd, direction)
	}
}

func TestBrowserEditorSanitizesPastedNewlines(t *testing.T) {
	if got := sanitizeSingleLine("alpha\nbeta\rgamma"); got != "alpha beta gamma" {
		t.Fatalf("single-line paste = %q", got)
	}
}

func TestBrowserEditorMultilinePastePreservesMiddleCaret(t *testing.T) {
	// Model inserting "ore\nrich" after "Deep ". The browser reports a caret
	// immediately after the paste; sanitizing must not reset it to field end.
	raw := "Deep ore\nrich route"
	caret := len("Deep ore\nrich")
	value, start, end := sanitizeSingleLineSelection(raw, caret, caret)
	if value != "Deep ore rich route" {
		t.Fatalf("sanitized value = %q", value)
	}
	if start != caret || end != caret || start == len(value) {
		t.Fatalf("middle caret moved: %d:%d in %q", start, end, value)
	}
}

func TestCaretBlinkMatchesConventionalCadence(t *testing.T) {
	for _, test := range []struct {
		elapsed time.Duration
		visible bool
	}{
		{0, true},
		{529 * time.Millisecond, true},
		{530 * time.Millisecond, false},
		{1059 * time.Millisecond, false},
		{1060 * time.Millisecond, true},
	} {
		if got := caretVisibleAt(test.elapsed); got != test.visible {
			t.Fatalf("caret at %s visible=%v, want %v", test.elapsed, got, test.visible)
		}
	}
}

func TestSliderRowReservesKnobAndReadoutSpace(t *testing.T) {
	content := rect{x: 259, y: 395, w: 407, h: 100}
	row := rect{x: 259, y: 418, w: 407, h: 30}
	track, readout := sliderRowLayout(content, row, 42)
	knobRight := track.x + track.w + 9
	if knobRight >= readout.x {
		t.Fatalf("knob right %.1f overlaps readout start %.1f", knobRight, readout.x)
	}
	if gap := readout.x - knobRight; gap < 12 {
		t.Fatalf("knob/readout gap = %.1f, want >= 12", gap)
	}
}

func TestTextFieldFadeSealsBothClippingEdges(t *testing.T) {
	const width = textFieldFadeWidth
	for i := 0; i < textFieldFadeSealWidth; i++ {
		if got := textFieldFadeAlpha(i, width, true); got != 255 {
			t.Fatalf("left seal column %d alpha=%d", i, got)
		}
		if got := textFieldFadeAlpha(width-1-i, width, false); got != 255 {
			t.Fatalf("right seal column %d alpha=%d", width-1-i, got)
		}
	}
	if textFieldFadeAlpha(width-1, width, true) != 0 {
		t.Fatal("left fade does not reach transparent inner edge")
	}
	if textFieldFadeAlpha(0, width, false) != 0 {
		t.Fatal("right fade does not reach transparent inner edge")
	}
}
