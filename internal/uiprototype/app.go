package uiprototype

import (
	"fmt"
	"image/color"
	"math"
	"runtime"
	"sort"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	text "github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const referenceWidth, referenceHeight = 2560, 1440

type rect struct{ x, y, w, h float32 }

const (
	fieldWaypoint = iota
	fieldName
	fieldUnlabelled
	fieldChat
)

func (r rect) contains(x, y int) bool {
	return float32(x) >= r.x && float32(x) <= r.x+r.w && float32(y) >= r.y && float32(y) <= r.y+r.h
}

type App struct {
	width, height       int
	outsideWidth        int
	outsideHeight       int
	renderScale         float64
	screen              *ebiten.Image
	renderSurface       *ebiten.Image
	backdropSurface     *ebiten.Image
	backdropReduced     bool
	category            int
	preset              int
	uiScale             float64
	textScale           float64
	presentationScale   float32
	showBounds          bool
	buttons             []hit
	modalButtons        []hit
	tooltips            []tooltipOverlay
	sliders             []sliderHit
	textFields          []textFieldHit
	scrollBounds        rect
	scrollTrack         rect
	sliderDrag          int
	scrollDrag          bool
	scrollGrabY         float32
	textPointerDrag     bool
	textPointerField    int
	pointerX            int
	pointerY            int
	pointerDown         bool
	pointerValid        bool
	lastTextClick       time.Time
	lastTextClickField  int
	lastTextClickX      int
	lastTextClickY      int
	focusedField        int
	cursorRune          int
	selectionAnchor     int
	caretBlinkStarted   time.Time
	fieldValues         [3]string
	chatValue           string
	queuedPaste         string // deterministic bridge seam; empty in normal runtime
	toggles             [2]bool
	checks              [2]bool
	radio               int
	segment             int
	sliderValues        [2]float32
	stepperValues       [2]int
	tab                 int
	navStep             int
	page                int
	selectedCard        int
	selectedRow         int
	scrollOffset        int
	collapsed           bool
	popoverOpen         bool
	popoverBounds       rect
	popoverChoice       int
	modalOpen           bool
	notices             [2]bool
	feedback            string
	navigationFeedback  string
	shortcutFeedback    string
	loadingFrame        int
	frame               uint64
	motion              map[uint64]motionValue
	hoverTarget         string
	hoverStarted        time.Time
	returningFrames     int
	textCaretLayouts    [fieldChat + 1]textCaretLayout
	view                prototypeView
	showLabControls     bool
	expeditionScenario  ExpeditionScenario
	expedition          ExpeditionState
	expeditionOverlay   expeditionOverlay
	legacyMinimap       bool
	chatExpanded        bool
	uiRegions           []rect
	worldHits           []hit
	gestureOwner        pointerGestureOwner
	worldDestination    [2]float32
	hasWorldDestination bool
}

type hit struct {
	bounds rect
	action func()
}

type sliderHit struct {
	bounds rect
	index  int
}

type textFieldHit struct {
	bounds, valueBounds rect
	fieldID             int
	displayX            float32
	role                typeRole
}

type textCaretLayout struct {
	value       string
	textScale   float64
	renderScale float64
	role        typeRole
	positions   []float32
}

func New(width, height, categoryIndex, presetIndex int) *App {
	return &App{
		width:              width,
		height:             height,
		outsideWidth:       width,
		outsideHeight:      height,
		renderScale:        1,
		category:           max(0, min(categoryIndex, len(categories)-1)),
		preset:             max(0, min(presetIndex, len(presets)-1)),
		uiScale:            1,
		textScale:          1,
		presentationScale:  1,
		sliderDrag:         -1,
		textPointerField:   -1,
		lastTextClickField: -1,
		focusedField:       -1,
		caretBlinkStarted:  time.Now(),
		fieldValues:        [3]string{"Crystal approach", "", ""},
		toggles:            [2]bool{true, false},
		checks:             [2]bool{true, false},
		sliderValues:       [2]float32{.58, .76},
		stepperValues:      [2]int{100, 16},
		page:               2,
		notices:            [2]bool{true, true},
		view:               prototypeViewGallery,
		showLabControls:    true,
		expeditionScenario: ExpeditionNormal,
		expedition:         NewExpeditionState(ExpeditionNormal),
	}
}

func (a *App) Layout(outsideWidth, outsideHeight int) (int, int) {
	a.outsideWidth, a.outsideHeight = max(800, outsideWidth), max(450, outsideHeight)
	a.width, a.height = a.outsideWidth, a.outsideHeight
	return a.width, a.height
}

// LayoutF renders at the monitor's physical resolution while preserving CSS /
// desktop points as the component coordinate system. Draw then applies one
// scale transform, so the browser no longer magnifies a low-resolution UI.
func (a *App) LayoutF(outsideWidth, outsideHeight float64) (float64, float64) {
	a.outsideWidth, a.outsideHeight = max(800, int(math.Round(outsideWidth))), max(450, int(math.Round(outsideHeight)))
	a.renderScale = max(1, ebiten.Monitor().DeviceScaleFactor())
	a.width, a.height = a.outsideWidth, a.outsideHeight
	return float64(a.outsideWidth) * a.renderScale, float64(a.outsideHeight) * a.renderScale
}

func (a *App) Update() error {
	a.frame++
	a.pruneMotion()
	a.loadingFrame = (a.loadingFrame + 1) % 120
	a.updateExpeditionPresentation()
	defer func() {
		value := ""
		if a.focusedField >= 0 {
			value = *a.editValue()
		}
		setBrowserTextInputState(a.focusedField >= 0, value, a.selectionAnchor, a.cursorRune, a.outsideWidth, a.outsideHeight)
	}()
	previousFocus, previousCursor, previousAnchor := a.focusedField, a.cursorRune, a.selectionAnchor
	previousFields, previousChat := a.fieldValues, a.chatValue
	nativeX, nativeY := ebiten.CursorPosition()
	browserPointerX, browserPointerY, browserPointerJustPressed, browserPointerDown, browserPointerReleased := browserTextPointerState()
	_, _, browserPointerSeen := browserPointerPosition()
	browserPointerOwnsFrame := browserPointerSeen || browserPointerJustPressed || browserPointerDown || browserPointerReleased
	x, y := nativeX, nativeY
	pointerJustPressed := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
	pointerReleased := inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft)
	pointerDown := ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
	if browserPointerOwnsFrame {
		x, y = browserPointerX, browserPointerY
		pointerJustPressed = browserPointerJustPressed
		pointerReleased = browserPointerReleased
		pointerDown = browserPointerDown
	}
	a.pointerX, a.pointerY = x, y
	a.pointerDown, a.pointerValid = pointerDown, true
	textPointerReleased := false
	if pointerJustPressed {
		if a.view == prototypeViewExpedition {
			a.handleExpeditionPointerPress(x, y)
		} else {
			a.handlePointerPress(x, y)
		}
	}
	if pointerDown && a.sliderDrag >= 0 {
		for _, slider := range a.sliders {
			if slider.index == a.sliderDrag {
				a.setSlider(slider, x)
			}
		}
	}
	if pointerDown && a.scrollDrag {
		a.setScrollFromThumb(float32(y) - a.scrollGrabY)
	}
	if a.textPointerDrag && pointerDown {
		for _, field := range a.textFields {
			if field.fieldID == a.textPointerField {
				a.cursorRune = a.textRuneAtX(field.fieldID, *a.editValue(), field.displayX, field.role, x)
				break
			}
		}
	}
	if a.view == prototypeViewExpedition && a.gestureOwner == pointerOwnerWorld && pointerDown {
		a.setWorldDestination(x, y)
	}
	if pointerReleased {
		a.sliderDrag = -1
		a.scrollDrag = false
		textPointerReleased = a.textPointerDrag
		a.textPointerDrag = false
		if a.view == prototypeViewExpedition && a.gestureOwner == pointerOwnerWorld {
			a.setWorldDestination(x, y)
		}
		a.gestureOwner = pointerOwnerNone
	}
	if a.scrollBounds.contains(x, y) {
		_, wheelY := ebiten.Wheel()
		if wheelY != 0 {
			a.scrollOffset = max(0, min(2, a.scrollOffset-int(wheelY)))
		}
	}
	if a.focusedField >= 0 {
		value := a.editValue()
		browserValue, anchor, cursor, browserAction, browserMutation, browserChanged := nextBrowserTextInputState()
		if browserChanged {
			*value = browserValue
			// While the canvas owns a pointer drag, the DOM editor can still
			// report the selection from the preceding frame. Applying that stale
			// snapshot here used to collapse every drag back to its click point.
			// The value remains browser-owned, but the active pointer selection is
			// mirrored back to the DOM by setBrowserTextInputState below.
			a.applyBrowserSelectionSnapshot(anchor, cursor, a.textPointerDrag || textPointerReleased, browserMutation)
		}
		a.clampTextSelection(value)
		if browserAction == browserTextSubmit {
			if a.focusedField == fieldChat && a.chatValue != "" {
				a.feedback = "Sent: " + a.chatValue
				a.chatValue = ""
			}
			a.focusedField = -1
		} else if browserAction == browserTextDismiss {
			a.focusedField = -1
			a.feedback = "Overlay closed"
		}
		modifier := ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
		shift := ebiten.IsKeyPressed(ebiten.KeyShift)
		if !browserOwnsTextEditing && modifier && inpututil.IsKeyJustPressed(ebiten.KeyA) {
			a.selectionAnchor, a.cursorRune = 0, len([]rune(*value))
		}
		if !browserOwnsTextEditing && modifier && inpututil.IsKeyJustPressed(ebiten.KeyC) && a.hasSelection() {
			if copyTextToClipboard(a.selectedText(*value)) {
				a.feedback = "Selected text copied"
			} else if runtime.GOOS != "js" {
				a.feedback = "Copy is available in the browser prototype"
			}
		}
		if !browserOwnsTextEditing && modifier && inpututil.IsKeyJustPressed(ebiten.KeyX) && a.hasSelection() {
			if copyTextToClipboard(a.selectedText(*value)) {
				*value = a.replaceSelection(*value, "")
				a.feedback = "Selected text cut"
			} else if runtime.GOOS != "js" {
				a.feedback = "Cut is available in the browser prototype"
			}
		}
		if !browserOwnsTextEditing {
			if pasted := a.consumePastedText(); pasted != "" {
				*value = a.replaceSelection(*value, pasted)
			}
		}
		chars := ebiten.AppendInputChars(nil)
		if !browserOwnsTextEditing && len(chars) > 0 && !modifier {
			*value = a.replaceSelection(*value, string(chars))
		}
		if !browserOwnsTextEditing && (keyRepeating(ebiten.KeyBackspace) || keyRepeating(ebiten.KeyDelete)) {
			*value = a.deleteAtCursor(*value, ebiten.IsKeyPressed(ebiten.KeyDelete))
		}
		if !browserOwnsTextEditing && inpututil.IsKeyJustPressed(ebiten.KeyLeft) {
			a.moveCursor(-1, shift, len([]rune(*value)))
		}
		if !browserOwnsTextEditing && inpututil.IsKeyJustPressed(ebiten.KeyRight) {
			a.moveCursor(1, shift, len([]rune(*value)))
		}
		if !browserOwnsTextEditing && inpututil.IsKeyJustPressed(ebiten.KeyHome) {
			a.setCursor(0, shift)
		}
		if !browserOwnsTextEditing && inpututil.IsKeyJustPressed(ebiten.KeyEnd) {
			a.setCursor(len([]rune(*value)), shift)
		}
		if !browserOwnsTextEditing && inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
			if a.focusedField == fieldChat && a.chatValue != "" {
				a.feedback = "Sent: " + a.chatValue
				a.chatValue = ""
			}
			a.focusedField = -1
		}
	}
	if a.view == prototypeViewGallery && !a.modalOpen && a.focusedField < 0 && inpututil.IsKeyJustPressed(ebiten.KeyLeft) {
		a.category = (a.category - 1 + len(categories)) % len(categories)
	}
	if a.view == prototypeViewGallery && !a.modalOpen && a.focusedField < 0 && inpututil.IsKeyJustPressed(ebiten.KeyRight) {
		a.category = (a.category + 1) % len(categories)
	}
	if !a.modalOpen && a.focusedField < 0 && inpututil.IsKeyJustPressed(ebiten.KeyM) {
		if a.view == prototypeViewExpedition {
			a.expeditionOverlay = expeditionOverlayMap
			a.chatExpanded = false
		} else {
			a.shortcutFeedback = "M · World map shortcut pressed"
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		if a.view == prototypeViewExpedition {
			a.escapeExpeditionSurface()
		}
		wasModal := a.modalOpen
		a.modalOpen = false
		a.popoverOpen = false
		a.focusedField = -1
		if a.view == prototypeViewExpedition {
			a.shortcutFeedback = ""
		} else if wasModal {
			a.shortcutFeedback = "Esc · Modal dismissed"
		} else {
			a.shortcutFeedback = "Esc · Close shortcut pressed"
		}
	}
	if previousFocus != a.focusedField || previousCursor != a.cursorRune || previousAnchor != a.selectionAnchor ||
		previousFields != a.fieldValues || previousChat != a.chatValue {
		a.caretBlinkStarted = time.Now()
	}
	return nil
}

const returningArrivalFrames = 300

// updateExpeditionPresentation advances the offline return flight. Only the
// station route arrives; destination routes stay underway until the player
// interrupts them, because the prototype owns no arrival simulation for them.
func (a *App) updateExpeditionPresentation() {
	if !a.expedition.Returning {
		a.returningFrames = 0
		return
	}
	a.returningFrames++
	if a.returningFrames >= returningArrivalFrames && a.expedition.RouteLabel == "" {
		a.expedition.ConfirmDocked()
	}
}

func (a *App) handlePointerPress(x, y int) bool {
	if a.modalOpen {
		for i := len(a.modalButtons) - 1; i >= 0; i-- {
			if a.modalButtons[i].bounds.contains(x, y) {
				a.modalButtons[i].action()
				break
			}
		}
		return true
	}
	// A field explicitly restores focus through its hit action below. Any
	// other click behaves like a conventional desktop field and blurs it.
	a.focusedField = -1
	if a.popoverOpen && !a.popoverBounds.contains(x, y) {
		a.popoverOpen = false
	}
	a.sliderDrag = -1
	a.textPointerDrag = false
	for _, field := range a.textFields {
		if !field.bounds.contains(x, y) {
			continue
		}
		a.focusedField = field.fieldID
		position := a.textRuneAtX(field.fieldID, *a.editValue(), field.displayX, field.role, x)
		doubleClick := isTextDoubleClick(field.fieldID, x, y, a.lastTextClickField,
			a.lastTextClickX, a.lastTextClickY, time.Since(a.lastTextClick))
		if doubleClick {
			a.selectionAnchor, a.cursorRune = 0, len([]rune(*a.editValue()))
		} else {
			a.cursorRune, a.selectionAnchor = position, position
			a.textPointerDrag, a.textPointerField = true, field.fieldID
		}
		a.lastTextClick, a.lastTextClickField = time.Now(), field.fieldID
		a.lastTextClickX, a.lastTextClickY = x, y
		return true
	}
	if a.scrollTrack.contains(x, y) {
		thumb := a.scrollThumb()
		if thumb.contains(x, y) {
			a.scrollDrag = true
			a.scrollGrabY = float32(y) - thumb.y
		} else {
			a.scrollOffset = scrollPageOffset(a.scrollOffset, float32(y), thumb, 2)
		}
		return true
	}
	for _, slider := range a.sliders {
		if slider.bounds.contains(x, y) {
			a.sliderDrag = slider.index
			a.setSlider(slider, x)
			return true
		}
	}
	for i := len(a.buttons) - 1; i >= 0; i-- {
		if a.buttons[i].bounds.contains(x, y) {
			a.buttons[i].action()
			return true
		}
	}
	return false
}

func (a *App) applyBrowserSelectionSnapshot(anchor, cursor int, canvasOwnsSelection, browserMutation bool) {
	// Browser input events are authoritative value mutations. Their selection
	// is the post-edit caret/selection and must be accepted immediately; keeping
	// an older canvas caret here makes consecutive input appear in reverse.
	if canvasOwnsSelection && !browserMutation {
		return
	}
	a.selectionAnchor, a.cursorRune = anchor, cursor
}

func (a *App) consumePastedText() string {
	if a.queuedPaste != "" {
		value := a.queuedPaste
		a.queuedPaste = ""
		return value
	}
	return pastedText()
}

// SetInputEvidence configures a deterministic editor state for reproducible
// component-gallery captures. It does not simulate or claim an OS clipboard
// gesture; runtime paste still enters through the browser bridge above.
func (a *App) SetInputEvidence(value string) {
	a.category = 5
	a.fieldValues[fieldWaypoint] = value
	a.focusedField = fieldWaypoint
	a.selectionAnchor = 0
	a.cursorRune = len([]rune(value))
	a.caretBlinkStarted = time.Now()
}

// SetAuditEvidence selects deterministic interaction states whose behavior is
// otherwise only visible during a pointer or keyboard gesture.
func (a *App) SetAuditEvidence(value string) {
	switch value {
	case "stepper-limits":
		a.category = 2
		a.stepperValues = [2]int{150, 12}
	case "pagination-first":
		a.category = 3
		a.page = 1
		a.shortcutFeedback = "M · World map shortcut pressed"
	case "modal-open":
		a.category = 5
		a.modalOpen = true
		a.popoverOpen = false
		a.focusedField = -1
	case "unlabeled-overflow":
		a.category = 5
		a.fieldValues[fieldUnlabelled] = "Outer-rim rendezvous beyond the charted approach corridor and through the silent crystal belt"
		a.focusedField = -1
	case "drag-selection":
		a.category = 5
		a.fieldValues[fieldWaypoint] = "Crystal approach corridor"
		a.focusedField = fieldWaypoint
		a.selectionAnchor, a.cursorRune = 2, 18
	}
}

const caretBlinkHalfPeriod = 530 * time.Millisecond

func caretVisibleAt(elapsed time.Duration) bool {
	if elapsed < 0 {
		return true
	}
	return (elapsed/caretBlinkHalfPeriod)%2 == 0
}

func (a *App) caretVisible() bool {
	return caretVisibleAt(time.Since(a.caretBlinkStarted))
}

func keyRepeating(key ebiten.Key) bool {
	return repeatingAtDuration(inpututil.KeyPressDuration(key))
}

func repeatingAtDuration(d int) bool {
	// Ebitengine updates at 60 Hz. Twelve frames gives the deliberate but still
	// responsive ~200 ms pause users expect before a held deletion repeats.
	return d == 1 || (d >= 12 && (d-12)%2 == 0)
}

// These small pure helpers remain useful for testing the two most important
// editing invariants independently from Ebitengine's input state.
func deleteText(value string, selectionAll bool) string {
	if selectionAll {
		return ""
	}
	runes := []rune(value)
	if len(runes) == 0 {
		return value
	}
	return string(runes[:len(runes)-1])
}

func insertText(value, inserted string, selectionAll bool) string {
	if selectionAll {
		return inserted
	}
	return value + inserted
}

func (a *App) hasSelection() bool { return a.cursorRune != a.selectionAnchor }

func (a *App) selection() (int, int) {
	return min(a.cursorRune, a.selectionAnchor), max(a.cursorRune, a.selectionAnchor)
}

func (a *App) selectedText(value string) string {
	r := []rune(value)
	start, end := a.selection()
	return string(r[start:end])
}

func (a *App) clampTextSelection(value *string) {
	n := len([]rune(*value))
	a.cursorRune = max(0, min(a.cursorRune, n))
	a.selectionAnchor = max(0, min(a.selectionAnchor, n))
}

func (a *App) replaceSelection(value, inserted string) string {
	r := []rune(value)
	start, end := a.selection()
	in := []rune(inserted)
	r = append(append(append([]rune{}, r[:start]...), in...), r[end:]...)
	a.cursorRune = start + len(in)
	a.selectionAnchor = a.cursorRune
	return string(r)
}

func (a *App) deleteAtCursor(value string, forward bool) string {
	if a.hasSelection() {
		return a.replaceSelection(value, "")
	}
	r := []rune(value)
	if forward && a.cursorRune < len(r) {
		a.selectionAnchor = a.cursorRune + 1
		return a.replaceSelection(value, "")
	}
	if !forward && a.cursorRune > 0 {
		a.selectionAnchor = a.cursorRune - 1
		return a.replaceSelection(value, "")
	}
	return value
}

func (a *App) setCursor(position int, extend bool) {
	if !extend {
		a.selectionAnchor = position
	}
	a.cursorRune = position
}

func (a *App) moveCursor(delta int, extend bool, runeCount int) {
	a.setCursor(max(0, min(runeCount, a.cursorRune+delta)), extend)
}

func (a *App) editValue() *string {
	if a.focusedField == fieldChat {
		return &a.chatValue
	}
	return &a.fieldValues[max(0, min(a.focusedField, len(a.fieldValues)-1))]
}

func (a *App) textRuneAtX(fieldID int, value string, displayX float32, role typeRole, mouseX int) int {
	positions := a.textCaretPositions(fieldID, value, role)
	target := float32(mouseX) - displayX
	// Caret stops are monotonically increasing for the single-line LTR text
	// used by this prototype. Binary search keeps pointer-drag hit testing
	// responsive even when users paste very long values.
	index := sort.Search(len(positions), func(i int) bool { return positions[i] >= target })
	if index <= 0 {
		return 0
	}
	if index >= len(positions) {
		return len(positions) - 1
	}
	if target-positions[index-1] <= positions[index]-target {
		return index - 1
	}
	return index
}

func (a *App) textCaretPositions(fieldID int, value string, role typeRole) []float32 {
	fieldID = max(0, min(fieldID, len(a.textCaretLayouts)-1))
	entry := &a.textCaretLayouts[fieldID]
	if entry.value == value && entry.textScale == a.textScale &&
		entry.renderScale == a.renderScale && entry.role == role && len(entry.positions) > 0 {
		return entry.positions
	}
	runes := []rune(value)
	positions := make([]float32, len(runes)+1)
	for i := 1; i <= len(runes); i++ {
		width, _ := a.labelRoleMeasure(string(runes[:i]), role)
		positions[i] = float32(width)
	}
	*entry = textCaretLayout{
		value: value, textScale: a.textScale, renderScale: a.renderScale,
		role: role, positions: positions,
	}
	return positions
}

func absFloat(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func isTextDoubleClick(fieldID, x, y, previousFieldID, previousX, previousY int, elapsed time.Duration) bool {
	return fieldID == previousFieldID && elapsed <= 350*time.Millisecond &&
		absInt(x-previousX) <= 5 && absInt(y-previousY) <= 5
}

func (a *App) setSlider(slider sliderHit, x int) {
	a.sliderValues[slider.index] = max(float32(0), min(float32(1), (float32(x)-slider.bounds.x)/slider.bounds.w))
}

func scrollOffsetForThumb(trackY, thumbY, trackHeight, thumbHeight float32, maxOffset int) int {
	travel := trackHeight - thumbHeight
	if travel <= 0 || maxOffset <= 0 {
		return 0
	}
	ratio := max(float32(0), min(float32(1), (thumbY-trackY)/travel))
	return int(ratio*float32(maxOffset) + .5)
}

func (a *App) scrollThumb() rect {
	const thumbHeight = float32(31)
	travel := a.scrollTrack.h - thumbHeight
	y := a.scrollTrack.y
	if travel > 0 {
		y += travel * float32(a.scrollOffset) / 2
	}
	return rect{a.scrollTrack.x, y, a.scrollTrack.w, thumbHeight}
}

func (a *App) setScrollFromThumb(y float32) {
	a.scrollOffset = scrollOffsetForThumb(a.scrollTrack.y, y, a.scrollTrack.h, 31, 2)
}

func scrollPageOffset(current int, pointerY float32, thumb rect, maxOffset int) int {
	if pointerY < thumb.y {
		return max(0, current-1)
	}
	if pointerY > thumb.y+thumb.h {
		return min(maxOffset, current+1)
	}
	return current
}

func (a *App) Draw(screen *ebiten.Image) {
	output := screen
	bounds := output.Bounds()
	if a.renderSurface == nil || a.renderSurface.Bounds().Dx() != bounds.Dx() || a.renderSurface.Bounds().Dy() != bounds.Dy() {
		if a.renderSurface != nil {
			a.renderSurface.Deallocate()
		}
		a.renderSurface = ebiten.NewImage(bounds.Dx(), bounds.Dy())
	}
	screen = a.renderSurface
	a.screen = screen
	defer func() {
		captureRenderedFrame(screen)
		output.DrawImage(screen, nil)
		a.screen = nil
	}()
	a.drawCanvasBackdrop(screen)
	a.buttons = a.buttons[:0]
	a.modalButtons = a.modalButtons[:0]
	a.tooltips = a.tooltips[:0]
	a.sliders = a.sliders[:0]
	a.textFields = a.textFields[:0]
	a.uiRegions = a.uiRegions[:0]
	a.worldHits = a.worldHits[:0]
	a.scrollBounds = rect{}
	a.scrollTrack = rect{}
	a.popoverBounds = rect{}
	if a.view == prototypeViewExpedition {
		a.drawExpeditionScreen(screen)
		a.drawTooltipOverlays(screen)
		return
	}
	s := float32(math.Min(float64(a.outsideWidth)/referenceWidth, float64(a.outsideHeight)/referenceHeight) * a.uiScale)
	s = max(.52, s)
	// Keep the navigation rail wide enough for its actual contents when the
	// reference canvas scales down. Text scale is intentionally independent of
	// UI scale, so a purely proportional rail can otherwise shrink underneath
	// its labels.
	sidebarWidth := max(300*s, a.sidebarMinimumWidth())
	left := rect{28, 28, sidebarWidth, float32(a.outsideHeight) - 56}
	// The title and subtitle have fixed semantic type roles, so the header must
	// retain their measured breathing room when the layout scale reaches its
	// compact floor.
	top := rect{left.x + left.w + 18, 28, float32(a.outsideWidth) - left.x - left.w - 46, max(68, 92*s)}
	content := rect{top.x, top.y + top.h + 18, top.w, float32(a.outsideHeight) - top.y - top.h - 46}

	a.drawSurface(screen, left, panelSurface())
	a.labelRole(screen, "UI PROTOTYPE", left.x+18, left.y+18, typeTitle, theme.Accent)
	a.labelRole(screen, "COMPONENT GALLERY", left.x+18, left.y+46, typeLabel, theme.TextMuted)
	y := left.y + 86
	navRowHeight := a.sidebarRowHeight(s)
	for i, c := range categories {
		r := rect{left.x + 10, y, left.w - 20, navRowHeight}
		selected := i == a.category
		if selected {
			a.drawSurface(screen, r, controlSurface(mixColor(theme.SurfaceInteractive, theme.AccentSoft, .45), theme.BorderQuiet))
			a.fillPill(screen, rect{r.x + 6, r.y + 7, 3, r.h - 14}, theme.Accent)
		}
		// Use the same measured centering primitive for selected and unselected
		// rows. Raw scale-derived baselines visibly drift at compact viewports.
		a.labelRoleVerticallyCentered(screen, c.name, rect{r.x + 14, r.y, r.w - 28, r.h}, typeBody, choose(selected, theme.Text, theme.TextMuted))
		idx := i
		a.click(r, func() { a.category = idx })
		y += r.h + 5
	}

	a.drawSurface(screen, top, panelSurface())
	a.labelRole(screen, categories[a.category].name, top.x+18, top.y+14, typeDisplay, theme.Text)
	a.labelRole(screen, "Quiet cockpit glass · themeable component system", top.x+18, top.y+50, typeBody, theme.TextMuted)
	right := top.x + top.w - 18
	viewportLabel := fmt.Sprintf("VIEWPORT  %d × %d · %.1f×", a.outsideWidth, a.outsideHeight, a.renderScale)
	viewportTextWidth, _ := a.labelMeasure(viewportLabel, .68)
	viewportWidth := max(156*s, float32(viewportTextWidth)+20)
	viewport := rect{right - viewportWidth, top.y + 18, viewportWidth, 42 * s}
	a.drawSurface(screen, viewport, controlSurface(theme.CanvasRaised, theme.BorderQuiet))
	a.labelCentered(screen, viewportLabel, viewport, .68, theme.TextMuted)
	right = viewport.x - 8*s
	placeControl := func(width float32, value string, fn func()) {
		bounds := rect{right - width*s, top.y + 18, width * s, 42 * s}
		a.control(screen, bounds, value, fn)
		right = bounds.x - 8*s
	}
	placeControl(62, "T +", func() { a.textScale = min(1.4, a.textScale+.1) })
	placeControl(62, "T −", func() { a.textScale = max(.8, a.textScale-.1) })
	placeControl(92, "Bounds", func() { a.showBounds = !a.showBounds })
	placeControl(72, "UI +", func() { a.uiScale = min(1.5, a.uiScale+.1) })
	placeControl(72, "UI −", func() { a.uiScale = max(.75, a.uiScale-.1) })
	placeControl(126, "Expedition", func() { a.view = prototypeViewExpedition })

	a.drawSurface(screen, content, surfaceStyle{Fill: theme.CanvasRaised, Border: theme.BorderQuiet, Radius: theme.RadiusPanel})
	a.drawGallery(screen, content, s)
	if a.showBounds {
		a.strokeRect(screen, content, 1, theme.Warning, false)
		a.label(screen, fmt.Sprintf("viewport %d×%d · reference %d×%d · UI %.0f%% · DPR %.1f×", a.outsideWidth, a.outsideHeight, referenceWidth, referenceHeight, a.uiScale*100, a.renderScale), content.x+12, content.y+content.h-22, .78, theme.Warning)
	}
	a.drawTooltipOverlays(screen)
}

func (a *App) sidebarRowHeight(scale float32) float32 {
	_, textHeight := a.labelMeasure("Inputs & overlays", .88)
	return max(40*scale, float32(textHeight)+12)
}

func (a *App) sidebarMinimumWidth() float32 {
	const (
		headingHorizontalPadding = 18
		navOuterPadding          = 10
		navLabelInset            = 14
		navTrailingPadding       = 14
	)

	minimum := float32(0)
	for _, heading := range []struct {
		value string
		scale float64
	}{
		{"UI PROTOTYPE", 1.25},
		{"COMPONENT GALLERY", .85},
	} {
		width, _ := a.labelMeasure(heading.value, heading.scale)
		minimum = max(minimum, float32(width)+2*headingHorizontalPadding)
	}
	for _, category := range categories {
		width, _ := a.labelMeasure(category.name, .88)
		minimum = max(minimum, float32(width)+2*navOuterPadding+navLabelInset+navTrailingPadding)
	}
	return minimum
}

func choose[T any](condition bool, yes, no T) T {
	if condition {
		return yes
	}
	return no
}

func (a *App) click(r rect, fn func()) { a.buttons = append(a.buttons, hit{r, fn}) }

func (a *App) clickModal(r rect, fn func()) { a.modalButtons = append(a.modalButtons, hit{r, fn}) }

func (a *App) fill(r rect, c color.RGBA) { a.fillOn(a.screen, r, c) }

func (a *App) control(screen *ebiten.Image, r rect, value string, fn func()) {
	a.drawSurface(screen, r, controlSurface(theme.SurfaceInteractive, theme.BorderQuiet))
	a.labelCentered(screen, value, r, .78, theme.Text)
	a.click(r, fn)
}

func (a *App) labelFace(scale float64) *text.GoTextFace {
	return uiTypography.face(theme.FontBaseSize, a.textScale, legacyTextStyle(scale))
}

func legacyTextStyle(scale float64) typeStyle {
	weight := float32(450)
	switch {
	case scale >= 1.2:
		weight = 600
	case scale >= .88:
		weight = 560
	case scale >= .76:
		weight = 500
	}
	return typeStyle{Scale: scale, Weight: weight}
}

func (a *App) label(screen *ebiten.Image, value string, x, y float32, scale float64, c color.RGBA) {
	a.drawText(screen, value, x, y, a.labelFace(scale*a.renderScale), c)
}

func (a *App) labelRole(screen *ebiten.Image, value string, x, y float32, role typeRole, c color.RGBA) {
	a.drawText(screen, value, x, y, uiTypography.face(theme.FontBaseSize, a.textScale*a.renderScale, uiTypography.Roles[role]), c)
}

func (a *App) drawText(screen *ebiten.Image, value string, x, y float32, face *text.GoTextFace, c color.RGBA) {
	op := &text.DrawOptions{}
	// Fractional glyph origins make otherwise good fonts look soft, especially
	// when the WASM canvas is CSS-scaled. Geometry may stay fluid; text lands on
	// physical logical pixels.
	op.GeoM.Translate(math.Round(float64(x)*a.renderScale), math.Round(float64(y)*a.renderScale))
	op.ColorScale.ScaleWithColor(c)
	text.Draw(screen, value, face, op)
}

func (a *App) labelRoleMeasure(value string, role typeRole) (float64, float64) {
	w, h := text.Measure(value, uiTypography.face(theme.FontBaseSize, a.textScale*a.renderScale, uiTypography.Roles[role]), 0)
	return w / a.renderScale, h / a.renderScale
}

func (a *App) labelRoleVerticallyCentered(screen *ebiten.Image, value string, bounds rect, role typeRole, c color.RGBA) {
	_, height := a.labelRoleMeasure(value, role)
	a.labelRole(screen, value, bounds.x, bounds.y+(bounds.h-float32(height))/2, role, c)
}

func (a *App) labelRoleCentered(screen *ebiten.Image, value string, bounds rect, role typeRole, c color.RGBA) {
	width, height := a.labelRoleMeasure(value, role)
	a.labelRole(screen, value, bounds.x+(bounds.w-float32(width))/2, bounds.y+(bounds.h-float32(height))/2, role, c)
}

func (a *App) labelRoleRightVerticallyCentered(screen *ebiten.Image, value string, bounds rect, role typeRole, c color.RGBA) {
	width, height := a.labelRoleMeasure(value, role)
	a.labelRole(screen, value, bounds.x+bounds.w-float32(width), bounds.y+(bounds.h-float32(height))/2, role, c)
}

func (a *App) labelCentered(screen *ebiten.Image, value string, bounds rect, scale float64, c color.RGBA) {
	width, height := a.labelMeasure(value, scale)
	a.label(
		screen,
		value,
		bounds.x+(bounds.w-float32(width))/2,
		bounds.y+(bounds.h-float32(height))/2,
		scale,
		c,
	)
}

func (a *App) labelVerticallyCentered(screen *ebiten.Image, value string, bounds rect, scale float64, c color.RGBA) {
	_, height := a.labelMeasure(value, scale)
	a.label(screen, value, bounds.x, bounds.y+(bounds.h-float32(height))/2, scale, c)
}

func (a *App) labelRight(screen *ebiten.Image, value string, right, y float32, scale float64, c color.RGBA) {
	width, _ := a.labelMeasure(value, scale)
	a.label(screen, value, right-float32(width), y, scale, c)
}

func (a *App) labelRightVerticallyCentered(screen *ebiten.Image, value string, bounds rect, scale float64, c color.RGBA) {
	width, height := a.labelMeasure(value, scale)
	a.label(screen, value, bounds.x+bounds.w-float32(width), bounds.y+(bounds.h-float32(height))/2, scale, c)
}

func (a *App) labelMeasure(value string, scale float64) (float64, float64) {
	w, h := text.Measure(value, a.labelFace(scale*a.renderScale), 0)
	return w / a.renderScale, h / a.renderScale
}

func (a *App) fillOn(screen *ebiten.Image, r rect, c color.RGBA) {
	vector.FillRect(screen, r.x*float32(a.renderScale), r.y*float32(a.renderScale), r.w*float32(a.renderScale), r.h*float32(a.renderScale), c, false)
}

func (a *App) cursorPosition() (int, int) {
	if a.pointerValid {
		return a.pointerX, a.pointerY
	}
	// Native builds use Ebitengine directly. WASM uses the browser Pointer Event
	// bridge above because LayoutF cursor coordinates follow backing-canvas
	// pixels while component hit boxes deliberately remain CSS/logical pixels.
	return ebiten.CursorPosition()
}

func (a *App) strokeRect(screen *ebiten.Image, r rect, width float32, c color.RGBA, antialias bool) {
	s := float32(a.renderScale)
	vector.StrokeRect(screen, r.x*s, r.y*s, r.w*s, r.h*s, width*s, c, antialias)
}

func (a *App) fillCircle(screen *ebiten.Image, x, y, radius float32, c color.RGBA, antialias bool) {
	s := float32(a.renderScale)
	vector.FillCircle(screen, x*s, y*s, radius*s, c, antialias)
}

func (a *App) strokeCircle(screen *ebiten.Image, x, y, radius, width float32, c color.RGBA, antialias bool) {
	s := float32(a.renderScale)
	vector.StrokeCircle(screen, x*s, y*s, radius*s, width*s, c, antialias)
}

func (a *App) strokeLine(screen *ebiten.Image, x1, y1, x2, y2, width float32, c color.RGBA, antialias bool) {
	s := float32(a.renderScale)
	vector.StrokeLine(screen, x1*s, y1*s, x2*s, y2*s, width*s, c, antialias)
}
