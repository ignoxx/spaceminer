package uiprototype

import (
	"image"
	"image/color"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

type textFieldSpec struct {
	InlineLabel string
	Value       string
	Placeholder string
	Focused     bool
}

const (
	textFieldFadeWidth     = 48
	textFieldFadeSealWidth = 12
)

type tooltipOverlay struct {
	bounds rect
	text   string
}

func (a *App) drawButton(screen *ebiten.Image, bounds rect, label string, selected bool) {
	a.drawButtonState(screen, bounds, label, selected, false)
}

func (a *App) drawButtonState(screen *ebiten.Image, bounds rect, label string, selected, disabled bool) {
	x, y := ebiten.CursorPosition()
	hovered := !disabled && bounds.contains(x, y)
	pressed := hovered && ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
	fill := choose(selected, accent, panelAlt)
	labelColor := choose(selected, background, primary)
	if disabled {
		fill = color.RGBA{R: 23, G: 31, B: 40, A: 255}
		labelColor = muted
	}
	if hovered && !selected {
		fill = color.RGBA{R: 34, G: 57, B: 70, A: 255}
	}
	if pressed {
		fill = accent
		labelColor = background
	}
	a.fillOn(screen, bounds, fill)
	a.labelCentered(screen, label, bounds, .76, labelColor)
}

func (a *App) drawToggle(screen *ebiten.Image, bounds rect, on bool) {
	track, knob := toggleGeometry(bounds, on)
	a.fillPill(screen, track, choose(on, accent, panelAlt))
	// A deliberately horizontal pill (not a square/rectangular thumb) gives
	// motion and position back to the control without changing its footprint.
	a.fillPill(screen, knob, choose(on, background, muted))
}

func toggleGeometry(bounds rect, on bool) (track, knob rect) {
	// State never participates in sizing: only the inner pill's horizontal
	// position and colours change. Keeping this helper pure makes that invariant
	// testable and prevents the on state from appearing larger.
	track = rect{bounds.x, bounds.y, 46, 18}
	knobX := track.x + 4
	if on {
		knobX = track.x + track.w - 20 - 4
	}
	knob = rect{knobX, track.y + 5, 20, 8}
	return track, knob
}

func (a *App) drawInfoButton(screen *ebiten.Image, bounds rect, tooltip string) {
	centerX, centerY := bounds.x+bounds.w/2, bounds.y+bounds.h/2
	vector.FillCircle(screen, centerX, centerY, bounds.w/2, color.RGBA{R: 13, G: 21, B: 30, A: 255}, true)
	vector.StrokeCircle(screen, centerX, centerY, bounds.w/2-.75, 1.5, line, true)
	a.labelCentered(screen, "i", bounds, .68, muted)
	if tooltip == "" || !a.tooltipReady(tooltip, bounds) {
		return
	}
	a.tooltips = append(a.tooltips, tooltipOverlay{rect{bounds.x + bounds.w + 8, bounds.y - 8, 218, 42}, tooltip})
}

func (a *App) drawTooltipOverlays(screen *ebiten.Image) {
	for _, overlay := range a.tooltips {
		popup := overlay.bounds
		popup.x = min(popup.x, float32(a.width)-popup.w-8)
		popup.y = max(8, min(popup.y, float32(a.height)-popup.h-8))
		shadow := rect{popup.x + 3, popup.y + 4, popup.w, popup.h}
		a.fillOn(screen, shadow, color.RGBA{R: 0, G: 0, B: 0, A: 210})
		// This deliberately uses an opaque surface. Ebitengine has no cheap
		// backdrop-filter equivalent, and legibility is more important than a
		// simulated translucent blur in this lightweight immediate UI.
		a.fillOn(screen, popup, color.RGBA{R: 20, G: 34, B: 46, A: 255})
		vector.StrokeRect(screen, popup.x, popup.y, popup.w, popup.h, 1.5, accent, false)
		a.labelVerticallyCentered(screen, overlay.text, rect{popup.x + 10, popup.y, popup.w - 20, popup.h}, .68, primary)
	}
}

func (a *App) tooltipReady(id string, bounds rect) bool {
	x, y := ebiten.CursorPosition()
	if !bounds.contains(x, y) {
		if a.hoverTarget == id {
			a.hoverTarget = ""
		}
		return false
	}
	if a.hoverTarget != id {
		a.hoverTarget, a.hoverStarted = id, time.Now()
		return false
	}
	return time.Since(a.hoverStarted) >= 200*time.Millisecond
}

func (a *App) drawCheckbox(screen *ebiten.Image, bounds rect, label string, checked bool, info string) {
	box := rect{bounds.x, bounds.y + (bounds.h-24)/2, 24, 24}
	a.fillOn(screen, box, choose(checked, accent, color.RGBA{R: 13, G: 21, B: 30, A: 255}))
	vector.StrokeRect(screen, box.x, box.y, box.w, box.h, 1.5, choose(checked, accent, line), true)
	if checked {
		vector.StrokeLine(screen, box.x+5, box.y+12, box.x+10, box.y+17, 2.2, background, true)
		vector.StrokeLine(screen, box.x+10, box.y+17, box.x+19, box.y+7, 2.2, background, true)
	}
	labelBounds := rect{box.x + 36, bounds.y, bounds.w - 36, bounds.h}
	a.labelVerticallyCentered(screen, label, labelBounds, .78, primary)
	if info != "" {
		labelWidth, _ := a.labelMeasure(label, .78)
		a.drawInfoButton(screen, rect{labelBounds.x + float32(labelWidth) + 9, bounds.y + (bounds.h-18)/2, 18, 18}, info)
	}
}

func (a *App) drawTextField(screen *ebiten.Image, bounds rect, spec textFieldSpec) {
	const textScale = .74
	a.fillOn(screen, bounds, panelAlt)
	vector.StrokeRect(screen, bounds.x, bounds.y, bounds.w, bounds.h, 1, choose(spec.Focused, accent, line), false)
	clipBounds := image.Rect(int(bounds.x)+1, int(bounds.y)+1, int(bounds.x+bounds.w)-1, int(bounds.y+bounds.h)-1)
	contentScreen := screen.SubImage(clipBounds).(*ebiten.Image)
	content := rect{bounds.x + 12, bounds.y, bounds.w - 24, bounds.h}
	x := content.x
	if spec.InlineLabel != "" {
		a.labelVerticallyCentered(contentScreen, spec.InlineLabel, rect{x, content.y, content.w, content.h}, textScale, accent)
		labelWidth, _ := a.labelMeasure(spec.InlineLabel, textScale)
		x += float32(labelWidth) + 10
	}
	value := spec.Value
	clr := primary
	if value == "" {
		value, clr = spec.Placeholder, muted
	}
	valueBounds := rect{x, content.y, content.x + content.w - x, content.h}
	displayX := a.textFieldDisplayX(spec.Value, x, valueBounds.w-5, textScale, spec.Focused)
	// Snap inward, never outward: truncating a fractional responsive coordinate
	// exposed a one-pixel column of value text beside both fade seals.
	valueClipRect := image.Rect(
		int(math.Ceil(float64(valueBounds.x))),
		int(math.Ceil(float64(bounds.y)))+1,
		int(math.Floor(float64(bounds.x+bounds.w)))-1,
		int(math.Floor(float64(bounds.y+bounds.h)))-1,
	)
	valueScreen := screen.SubImage(valueClipRect).(*ebiten.Image)
	if spec.Focused && a.hasSelection() && spec.Value != "" {
		start, end := a.selection()
		runes := []rune(spec.Value)
		prefixWidth, _ := a.labelMeasure(string(runes[:start]), textScale)
		selectionWidth, valueHeight := a.labelMeasure(string(runes[start:end]), textScale)
		highlight := rect{displayX + float32(prefixWidth) - 1, content.y + (content.h-float32(valueHeight))/2 - 2, float32(selectionWidth) + 2, float32(valueHeight) + 4}
		a.fillOn(valueScreen, highlight, color.RGBA{R: 38, G: 91, B: 108, A: 255})
	}
	valueBounds.x = displayX
	a.labelVerticallyCentered(valueScreen, value, valueBounds, textScale, clr)
	// The overflow cue belongs to the field edge, not the text inset. Keeping
	// it flush with the inner border makes it read as clipped continuation
	// instead of a detached rectangle floating over the value.
	visibleLeft := float32(valueClipRect.Min.X)
	visibleRight := float32(valueClipRect.Max.X)
	if spec.Value != "" && a.textFieldHasRightOverflow(spec.Value, displayX, visibleRight, textScale) {
		a.drawTextFieldRightFade(valueScreen, visibleRight, bounds.y+2, bounds.h-4)
	}
	if spec.Value != "" && displayX < x-1 {
		a.drawTextFieldLeftFade(valueScreen, visibleLeft, bounds.y+2, bounds.h-4)
	}
	if spec.Focused && !a.hasSelection() && a.caretVisible() {
		runes := []rune(spec.Value)
		cursor := max(0, min(a.cursorRune, len(runes)))
		valueWidth, _ := a.labelMeasure(string(runes[:cursor]), textScale)
		vector.FillRect(valueScreen, displayX+float32(valueWidth)+1, bounds.y+9, 1, bounds.h-18, accent, false)
	}
}

func (a *App) drawTextFieldLeftFade(screen *ebiten.Image, left, y, height float32) {
	const fadeWidth = float32(textFieldFadeWidth)
	for i := 0; i < int(fadeWidth); i++ {
		alpha := textFieldFadeAlpha(i, int(fadeWidth), true)
		a.fillOn(screen, rect{left + float32(i), y, 1, height}, color.RGBA{
			R: uint8(uint16(panelAlt.R) * uint16(alpha) / 255),
			G: uint8(uint16(panelAlt.G) * uint16(alpha) / 255),
			B: uint8(uint16(panelAlt.B) * uint16(alpha) / 255),
			A: alpha,
		})
	}
	// Draw the seal last and overlap the gradient by a pixel. This guarantees
	// there is no fractional raster seam at responsive widths.
	a.fillOn(screen, rect{left - 1, y, textFieldFadeSealWidth + 2, height}, panelAlt)
}

func (a *App) textFieldHasRightOverflow(value string, displayX, visibleRight float32, scale float64) bool {
	width, _ := a.labelMeasure(value, scale)
	return displayX+float32(width) > visibleRight+1
}

func (a *App) drawTextFieldRightFade(screen *ebiten.Image, right, y, height float32) {
	// Wide enough that a glyph cannot flash through at fractional responsive
	// widths, while still reading as a quiet edge cue rather than a block.
	const fadeWidth = float32(textFieldFadeWidth)
	// A small stepped alpha gradient is deterministic on both native and WASM,
	// stays clipped by the field SubImage, and keeps the cue deliberately quiet.
	for i := 0; i < int(fadeWidth); i++ {
		alpha := textFieldFadeAlpha(i, int(fadeWidth), false)
		// color.RGBA stores premultiplied channels. Scaling them with alpha
		// prevents the low-alpha edge from producing an unintended bright bar.
		a.fillOn(screen, rect{right - fadeWidth + float32(i), y, 1, height}, color.RGBA{
			R: uint8(uint16(panelAlt.R) * uint16(alpha) / 255),
			G: uint8(uint16(panelAlt.G) * uint16(alpha) / 255),
			B: uint8(uint16(panelAlt.B) * uint16(alpha) / 255),
			A: alpha,
		})
	}
	a.fillOn(screen, rect{right - textFieldFadeSealWidth - 1, y, textFieldFadeSealWidth + 2, height}, panelAlt)
}

func textFieldFadeAlpha(column, width int, left bool) uint8 {
	distanceFromEdge := column
	if !left {
		distanceFromEdge = width - 1 - column
	}
	if distanceFromEdge < textFieldFadeSealWidth {
		return 255
	}
	gradientWidth := max(1, width-textFieldFadeSealWidth)
	t := 1 - float32(distanceFromEdge-textFieldFadeSealWidth+1)/float32(gradientWidth)
	t = max(float32(0), min(float32(1), t))
	return uint8(t * t * 248)
}

func (a *App) drawEditableTextField(screen *ebiten.Image, bounds rect, fieldID int, inlineLabel, placeholder string) {
	value := a.chatValue
	if fieldID != fieldChat {
		value = a.fieldValues[fieldID]
	}
	a.drawTextField(screen, bounds, textFieldSpec{
		InlineLabel: inlineLabel,
		Value:       value,
		Placeholder: placeholder,
		Focused:     a.focusedField == fieldID,
	})
	contentX := a.textFieldContentX(bounds, inlineLabel, .74)
	displayX := a.textFieldDisplayX(value, contentX, bounds.x+bounds.w-12-contentX-5, .74, a.focusedField == fieldID)
	a.textFields = append(a.textFields, textFieldHit{
		bounds: bounds, valueBounds: rect{contentX, bounds.y, bounds.x + bounds.w - 12 - contentX, bounds.h},
		fieldID: fieldID, displayX: displayX, scale: .74,
	})
}

func (a *App) textFieldContentX(bounds rect, inlineLabel string, scale float64) float32 {
	x := bounds.x + 12
	if inlineLabel != "" {
		width, _ := a.labelMeasure(inlineLabel, scale)
		x += float32(width) + 10
	}
	return x
}

func (a *App) textFieldDisplayX(value string, startX, availableWidth float32, scale float64, focused bool) float32 {
	if !focused || value == "" {
		return startX
	}
	runes := []rune(value)
	cursor := max(0, min(a.cursorRune, len(runes)))
	caretWidth, _ := a.labelMeasure(string(runes[:cursor]), scale)
	if float32(caretWidth) <= availableWidth {
		return startX
	}
	return startX - (float32(caretWidth) - availableWidth)
}
