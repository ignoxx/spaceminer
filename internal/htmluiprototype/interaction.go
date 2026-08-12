package htmluiprototype

import (
	"math"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	text "github.com/hajimehoshi/ebiten/v2/text/v2"
)

type Interaction struct {
	Hovered, Active, Focused *Node
	Selection                Selection
	Renderer                 *Renderer
	lastClick                time.Time
	lastClicked              *Node
	rangeDrag                *Node
}

func NewInteraction(renderer *Renderer) *Interaction { return &Interaction{Renderer: renderer} }

func (i *Interaction) PseudoState() PseudoState {
	return PseudoState{Hovered: i.Hovered, Active: i.Active, Focused: i.Focused}
}

// Update applies browser-like pointer, focus, keyboard, input, checkbox, range,
// and select behavior. It returns true when styles or layout may need a refresh.
func (i *Interaction) Update(doc *Document, dispatch func(string, *Node)) bool {
	changed := false
	x, y := ebiten.CursorPosition()
	hovered := hitTest(doc, float32(x), float32(y))
	if hovered != i.Hovered {
		i.Hovered, changed = hovered, true
	}
	cursor := ebiten.CursorShapeDefault
	if control := interactiveAncestor(i.Hovered); control != nil {
		if control.HasAttr("disabled") {
			cursor = ebiten.CursorShapeNotAllowed
		} else if control.Style.Cursor == "text" {
			cursor = ebiten.CursorShapeText
		} else {
			cursor = ebiten.CursorShapePointer
		}
	}
	ebiten.SetCursorShape(cursor)
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		i.Active = i.Hovered
		changed = true
		if i.Active != nil && i.Active.Focusable() {
			i.setFocus(i.Active)
			changed = true
		} else if interactiveAncestor(i.Active) == nil {
			i.setFocus(nil)
			changed = true
		}
		if control := interactiveAncestor(i.Active); control != nil {
			if control.Tag == "input" {
				switch control.Attr("type") {
				case "range":
					i.rangeDrag = control
					i.setRangeFromPointer(control, float32(x))
					changed = true
				case "checkbox":
				default:
					i.setCaretFromPointer(control, float32(x))
					changed = true
				}
			}
		}
	}
	if i.rangeDrag != nil && ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		i.setRangeFromPointer(i.rangeDrag, float32(x))
		changed = true
	}
	if inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft) {
		active := interactiveAncestor(i.Active)
		released := interactiveAncestor(i.Hovered)
		if active != nil && active == released && !active.HasAttr("disabled") {
			changed = i.activate(active, dispatch) || changed
		}
		i.Active, i.rangeDrag = nil, nil
		changed = true
	}
	if i.Hovered != nil {
		_, wheelY := ebiten.Wheel()
		if wheelY != 0 {
			for node := i.Hovered; node != nil; node = node.Parent {
				if node.Style.OverflowY != overflowAuto {
					continue
				}
				maximum := scrollMaximum(node)
				node.ScrollY = max(float32(0), min(maximum, node.ScrollY-float32(wheelY)*36))
				changed = true
				break
			}
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyTab) {
		i.moveFocus(doc, choose(ebiten.IsKeyPressed(ebiten.KeyShift), -1, 1))
		changed = true
	}
	if i.Focused != nil {
		if i.Focused.Tag == "input" && i.Focused.Attr("type") != "checkbox" && i.Focused.Attr("type") != "range" {
			changed = i.updateTextInput(i.Focused, dispatch) || changed
		}
		if i.Focused.Tag == "select" && (inpututil.IsKeyJustPressed(ebiten.KeyDown) || inpututil.IsKeyJustPressed(ebiten.KeyRight)) {
			i.cycleSelect(i.Focused, 1)
			changed = true
		}
		if i.Focused.Tag == "select" && (inpututil.IsKeyJustPressed(ebiten.KeyUp) || inpututil.IsKeyJustPressed(ebiten.KeyLeft)) {
			i.cycleSelect(i.Focused, -1)
			changed = true
		}
		if (i.Focused.Tag == "button" || i.Focused.Attr("type") == "checkbox") && (inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace)) {
			changed = i.activate(i.Focused, dispatch) || changed
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) && i.Focused != nil {
		i.setFocus(nil)
		changed = true
	}
	if i.Renderer != nil {
		i.Renderer.Focused, i.Renderer.Selection = i.Focused, i.Selection
	}
	return changed
}

func (i *Interaction) setFocus(node *Node) {
	i.Focused = node
	value := ""
	if node != nil {
		value = node.Attr("value")
	}
	i.Selection = Selection{Anchor: utf8.RuneCountInString(value), Caret: utf8.RuneCountInString(value)}
}

func (i *Interaction) moveFocus(doc *Document, delta int) {
	var focusable []*Node
	for _, node := range doc.Nodes {
		if node.Focusable() {
			focusable = append(focusable, node)
		}
	}
	if len(focusable) == 0 {
		i.setFocus(nil)
		return
	}
	index := slices.Index(focusable, i.Focused)
	if index < 0 {
		if delta > 0 {
			index = -1
		} else {
			index = 0
		}
	}
	index = (index + delta + len(focusable)) % len(focusable)
	i.setFocus(focusable[index])
}

func (i *Interaction) activate(node *Node, dispatch func(string, *Node)) bool {
	if node == nil || node.HasAttr("disabled") {
		return false
	}
	if node.Tag == "input" && node.Attr("type") == "checkbox" {
		if node.HasAttr("checked") {
			delete(node.Attrs, "checked")
		} else {
			node.SetAttr("checked", "")
		}
	}
	if node.Tag == "select" {
		i.cycleSelect(node, 1)
	}
	if action := node.Attr("data-action"); action != "" && dispatch != nil {
		dispatch(action, node)
	}
	return true
}

func (i *Interaction) updateTextInput(node *Node, dispatch func(string, *Node)) bool {
	value := []rune(node.Attr("value"))
	changed := false
	submit := false
	modifier := ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
	shift := ebiten.IsKeyPressed(ebiten.KeyShift)
	if modifier && inpututil.IsKeyJustPressed(ebiten.KeyA) {
		i.Selection.Anchor, i.Selection.Caret = 0, len(value)
		return true
	}
	if chars := ebiten.AppendInputChars(nil); len(chars) > 0 && !modifier {
		value = replaceRunes(value, i.Selection, chars)
		i.Selection.Caret = min(i.Selection.Anchor, i.Selection.Caret) + len(chars)
		i.Selection.Anchor = i.Selection.Caret
		changed = true
	}
	if keyRepeats(ebiten.KeyBackspace) {
		value, i.Selection = deleteRunes(value, i.Selection, false)
		changed = true
	}
	if keyRepeats(ebiten.KeyDelete) {
		value, i.Selection = deleteRunes(value, i.Selection, true)
		changed = true
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyLeft) {
		i.moveCaret(-1, shift, len(value))
		changed = true
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyRight) {
		i.moveCaret(1, shift, len(value))
		changed = true
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyHome) {
		i.setCaret(0, shift)
		changed = true
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnd) {
		i.setCaret(len(value), shift)
		changed = true
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
		submit = true
		changed = true
	}
	if changed {
		node.SetAttr("value", string(value))
		node.Text = string(value)
	}
	if submit {
		if action := node.Attr("data-submit"); action != "" && dispatch != nil {
			dispatch(action, node)
		}
	}
	return changed
}

func replaceRunes(value []rune, selection Selection, inserted []rune) []rune {
	start, end := orderedSelection(selection)
	result := append([]rune{}, value[:start]...)
	result = append(result, inserted...)
	return append(result, value[end:]...)
}
func deleteRunes(value []rune, selection Selection, forward bool) ([]rune, Selection) {
	start, end := orderedSelection(selection)
	if start == end {
		if forward && end < len(value) {
			end++
		} else if !forward && start > 0 {
			start--
		} else {
			return value, selection
		}
	}
	value = append(append([]rune{}, value[:start]...), value[end:]...)
	return value, Selection{Anchor: start, Caret: start}
}
func orderedSelection(selection Selection) (int, int) {
	return min(selection.Anchor, selection.Caret), max(selection.Anchor, selection.Caret)
}
func (i *Interaction) setCaret(value int, extend bool) {
	if !extend {
		i.Selection.Anchor = value
	}
	i.Selection.Caret = value
}
func (i *Interaction) moveCaret(delta int, extend bool, length int) {
	i.setCaret(max(0, min(length, i.Selection.Caret+delta)), extend)
}

func (i *Interaction) setCaretFromPointer(node *Node, pointerX float32) {
	if i.Renderer == nil {
		return
	}
	value := []rune(node.Attr("value"))
	face := i.Renderer.Fonts.face(node, i.Renderer.fontSize(node))
	x := node.Box.ContentX
	nearest, distance := 0, float32(math.MaxFloat32)
	for index := 0; index <= len(value); index++ {
		width := float32(text.Advance(string(value[:index]), face)) + float32(index)*i.Renderer.letterSpacingValue(node)
		current := abs(pointerX - (x + width))
		if current < distance {
			nearest, distance = index, current
		}
	}
	now := time.Now()
	if i.lastClicked == node && now.Sub(i.lastClick) <= 350*time.Millisecond {
		i.Selection = Selection{Anchor: 0, Caret: len(value)}
	} else {
		i.Selection = Selection{Anchor: nearest, Caret: nearest}
	}
	i.lastClicked, i.lastClick = node, now
}

func (i *Interaction) setRangeFromPointer(node *Node, pointerX float32) {
	minimum, _ := strconv.ParseFloat(node.Attr("min"), 64)
	maximum, err := strconv.ParseFloat(node.Attr("max"), 64)
	if err != nil || maximum <= minimum {
		maximum = minimum + 100
	}
	ratio := max(0, min(1, float64((pointerX-node.Box.X)/max(float32(1), node.Box.W))))
	step, err := strconv.ParseFloat(node.Attr("step"), 64)
	if err != nil || step <= 0 {
		step = 1
	}
	value := minimum + ratio*(maximum-minimum)
	value = math.Round(value/step) * step
	node.SetAttr("value", strconv.FormatFloat(value, 'f', -1, 64))
}

func (i *Interaction) cycleSelect(node *Node, delta int) {
	var options []*Node
	for _, child := range node.Children {
		if child.Tag == "option" {
			options = append(options, child)
		}
	}
	if len(options) == 0 {
		return
	}
	index := 0
	for candidate, option := range options {
		if option.Attr("value") == node.Attr("value") || option.HasAttr("selected") {
			index = candidate
			break
		}
	}
	index = (index + delta + len(options)) % len(options)
	node.SetAttr("value", options[index].Attr("value"))
}

func hitTest(doc *Document, x, y float32) *Node {
	var result *Node
	for _, node := range doc.Nodes {
		if node.Kind != elementNode || node.Tag == "body" || !node.effectivelyVisible() || !node.Style.PointerEvents || !node.Box.Contains(x, y) {
			continue
		}
		result = node
	}
	return result
}

func interactiveAncestor(node *Node) *Node {
	for current := node; current != nil; current = current.Parent {
		if current.Focusable() || current.Attr("data-action") != "" {
			return current
		}
	}
	return nil
}
func scrollMaximum(node *Node) float32 {
	bottom := node.Box.ContentY
	for _, child := range node.Children {
		bottom = max(bottom, child.Box.Y+child.Box.H)
	}
	return max(float32(0), bottom-node.Box.ContentY-node.Box.ContentH)
}
func keyRepeats(key ebiten.Key) bool {
	duration := inpututil.KeyPressDuration(key)
	return duration == 1 || (duration >= 18 && (duration-18)%2 == 0)
}
func abs(value float32) float32 {
	if value < 0 {
		return -value
	}
	return value
}
