package uiprototype

import (
	"image"
	"image/color"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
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
	a.drawStyledButton(screen, bounds, label, choose(selected, buttonPrimary, buttonSecondary), a.pointerState(bounds, selected, disabled))
}

func (a *App) drawToggle(screen *ebiten.Image, bounds rect, on bool) {
	progress := a.animate(motionKey("toggle", bounds), choose(on, float32(1), float32(0)), theme.Motion.Toggle)
	track, knob := toggleGeometryProgress(bounds, progress)
	a.fillPill(screen, track, mixColor(theme.SurfaceInteractive, theme.AccentSoft, progress))
	drawRoundedStroke(screen, track, track.h/2, theme.BorderWidth, mixColor(theme.Border, theme.Accent, progress), float32(a.renderScale))
	// A deliberately horizontal pill (not a square/rectangular thumb) gives
	// motion and position back to the control without changing its footprint.
	a.fillPill(screen, knob, mixColor(theme.TextMuted, theme.Accent, progress))
}

func toggleGeometry(bounds rect, on bool) (track, knob rect) {
	return toggleGeometryProgress(bounds, choose(on, float32(1), float32(0)))
}

func toggleGeometryProgress(bounds rect, progress float32) (track, knob rect) {
	// State never participates in sizing: only the inner pill's horizontal
	// position and colours change. Keeping this helper pure makes that invariant
	// testable and prevents the on state from appearing larger.
	track = rect{bounds.x, bounds.y, bounds.w, bounds.h}
	progress = max(float32(0), min(float32(1), progress))
	knobWidth := track.w * 20 / 46
	knobHeight := track.h * 8 / 18
	horizontalInset := track.w * 4 / 46
	knobX := track.x + horizontalInset + (track.w-knobWidth-2*horizontalInset)*progress
	knob = rect{knobX, track.y + (track.h-knobHeight)/2, knobWidth, knobHeight}
	return track, knob
}

func (a *App) drawInfoButton(screen *ebiten.Image, bounds rect, tooltip string) {
	centerX, centerY := bounds.x+bounds.w/2, bounds.y+bounds.h/2
	a.fillCircle(screen, centerX, centerY, bounds.w/2, theme.CanvasRaised, true)
	a.drawIcon(screen, bounds, iconInfo, theme.TextMuted)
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
		// This deliberately uses an opaque surface. Ebitengine has no cheap
		// backdrop-filter equivalent, and legibility is more important than a
		// simulated translucent blur in this lightweight immediate UI.
		a.drawSurface(screen, popup, surfaceStyle{Fill: theme.SurfaceRaised, Border: theme.Accent, Radius: theme.RadiusControl, Shadow: true, BorderSize: theme.FocusWidth})
		a.labelVerticallyCentered(screen, overlay.text, rect{popup.x + 10, popup.y, popup.w - 20, popup.h}, .68, theme.Text)
	}
}

func (a *App) tooltipReady(id string, bounds rect) bool {
	x, y := a.cursorPosition()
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
	a.drawSurface(screen, box, surfaceStyle{Fill: choose(checked, theme.AccentSoft, theme.CanvasRaised), Border: choose(checked, theme.Accent, theme.Border), Radius: theme.RadiusSmall, BorderSize: theme.FocusWidth})
	if checked {
		a.drawIcon(screen, box, iconCheck, theme.Text)
	}
	labelBounds := rect{box.x + 36, bounds.y, bounds.w - 36, bounds.h}
	a.labelRoleVerticallyCentered(screen, label, labelBounds, typeLabel, theme.Text)
	if info != "" {
		labelWidth, _ := a.labelRoleMeasure(label, typeLabel)
		a.drawInfoButton(screen, rect{labelBounds.x + float32(labelWidth) + 9, bounds.y + (bounds.h-18)/2, 18, 18}, info)
	}
}

func (a *App) drawTextField(screen *ebiten.Image, bounds rect, spec textFieldSpec) {
	focus := a.animate(motionKey("field-focus", bounds), choose(spec.Focused, float32(1), float32(0)), theme.Motion.Focus)
	a.drawSurface(screen, bounds, surfaceStyle{
		Fill:       mixColor(theme.SurfaceInteractive, theme.SurfaceHover, focus*.18),
		Border:     mixColor(theme.BorderQuiet, theme.Accent, focus),
		Radius:     theme.RadiusControl,
		Glow:       focus > .01,
		EdgeLight:  focus > .01,
		BorderSize: theme.BorderWidth + (theme.FocusWidth-theme.BorderWidth)*focus,
	})
	s := a.renderScale
	clipBounds := image.Rect(int(math.Ceil(float64(bounds.x)*s))+1, int(math.Ceil(float64(bounds.y)*s))+1, int(math.Floor(float64(bounds.x+bounds.w)*s))-1, int(math.Floor(float64(bounds.y+bounds.h)*s))-1)
	contentScreen := screen.SubImage(clipBounds).(*ebiten.Image)
	content := rect{bounds.x + theme.PaddingControl, bounds.y, bounds.w - 2*theme.PaddingControl, bounds.h}
	x := content.x
	if spec.InlineLabel != "" {
		a.labelRoleVerticallyCentered(contentScreen, spec.InlineLabel, rect{x, content.y, content.w, content.h}, typeLabel, mixColor(theme.TextMuted, theme.Accent, .45))
		labelWidth, _ := a.labelRoleMeasure(spec.InlineLabel, typeLabel)
		x += float32(labelWidth) + theme.PaddingSmall
	}
	value := spec.Value
	clr := theme.Text
	if value == "" {
		value, clr = spec.Placeholder, theme.TextMuted
	}
	valueBounds := rect{x, content.y, content.x + content.w - x, content.h}
	displayX := a.textFieldDisplayX(spec.Value, x, valueBounds.w-5, typeBody, spec.Focused)
	// Snap inward, never outward: truncating a fractional responsive coordinate
	// exposed a one-pixel column of value text beside both fade seals.
	valueClipRect := image.Rect(
		int(math.Ceil(float64(valueBounds.x)*s)),
		int(math.Ceil(float64(bounds.y)*s))+1,
		int(math.Floor(float64(bounds.x+bounds.w)*s))-1,
		int(math.Floor(float64(bounds.y+bounds.h)*s))-1,
	)
	valueScreen := screen.SubImage(valueClipRect).(*ebiten.Image)
	if spec.Focused && a.hasSelection() && spec.Value != "" {
		start, end := a.selection()
		runes := []rune(spec.Value)
		prefixWidth, _ := a.labelRoleMeasure(string(runes[:start]), typeBody)
		selectionWidth, valueHeight := a.labelRoleMeasure(string(runes[start:end]), typeBody)
		highlight := rect{displayX + float32(prefixWidth) - 1, content.y + (content.h-float32(valueHeight))/2 - 2, float32(selectionWidth) + 2, float32(valueHeight) + 4}
		a.fillOn(valueScreen, highlight, theme.Selection)
	}
	valueBounds.x = displayX
	a.labelRoleVerticallyCentered(valueScreen, value, valueBounds, typeBody, clr)
	// The overflow cue belongs to the field edge, not the text inset. Keeping
	// it flush with the inner border makes it read as clipped continuation
	// instead of a detached rectangle floating over the value.
	visibleLeft := float32(valueClipRect.Min.X) / float32(s)
	visibleRight := float32(valueClipRect.Max.X) / float32(s)
	if spec.Value != "" && a.textFieldHasRightOverflow(spec.Value, displayX, visibleRight, typeBody) {
		a.drawTextFieldRightFade(valueScreen, visibleRight, bounds.y+2, bounds.h-4)
	}
	if spec.Value != "" && displayX < x-1 {
		a.drawTextFieldLeftFade(valueScreen, visibleLeft, bounds.y+2, bounds.h-4)
	}
	if spec.Focused && !a.hasSelection() && a.caretVisible() {
		runes := []rune(spec.Value)
		cursor := max(0, min(a.cursorRune, len(runes)))
		valueWidth, _ := a.labelRoleMeasure(string(runes[:cursor]), typeBody)
		a.fillOn(valueScreen, rect{displayX + float32(valueWidth) + 1, bounds.y + 9, 1, bounds.h - 18}, theme.Accent)
	}
}

func (a *App) drawTextFieldLeftFade(screen *ebiten.Image, left, y, height float32) {
	const fadeWidth = float32(textFieldFadeWidth)
	for i := 0; i < int(fadeWidth); i++ {
		alpha := textFieldFadeAlpha(i, int(fadeWidth), true)
		a.fillOn(screen, rect{left + float32(i), y, 1, height}, color.RGBA{
			R: uint8(uint16(theme.SurfaceInteractive.R) * uint16(alpha) / 255),
			G: uint8(uint16(theme.SurfaceInteractive.G) * uint16(alpha) / 255),
			B: uint8(uint16(theme.SurfaceInteractive.B) * uint16(alpha) / 255),
			A: alpha,
		})
	}
	// Draw the seal last and overlap the gradient by a pixel. This guarantees
	// there is no fractional raster seam at responsive widths.
	a.fillOn(screen, rect{left - 1, y, textFieldFadeSealWidth + 2, height}, theme.SurfaceInteractive)
}

func (a *App) textFieldHasRightOverflow(value string, displayX, visibleRight float32, role typeRole) bool {
	width, _ := a.labelRoleMeasure(value, role)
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
			R: uint8(uint16(theme.SurfaceInteractive.R) * uint16(alpha) / 255),
			G: uint8(uint16(theme.SurfaceInteractive.G) * uint16(alpha) / 255),
			B: uint8(uint16(theme.SurfaceInteractive.B) * uint16(alpha) / 255),
			A: alpha,
		})
	}
	a.fillOn(screen, rect{right - textFieldFadeSealWidth - 1, y, textFieldFadeSealWidth + 2, height}, theme.SurfaceInteractive)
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
	contentX := a.textFieldContentX(bounds, inlineLabel)
	displayX := a.textFieldDisplayX(value, contentX, bounds.x+bounds.w-theme.PaddingControl-contentX-5, typeBody, a.focusedField == fieldID)
	a.textFields = append(a.textFields, textFieldHit{
		bounds: bounds, valueBounds: rect{contentX, bounds.y, bounds.x + bounds.w - theme.PaddingControl - contentX, bounds.h},
		fieldID: fieldID, displayX: displayX, role: typeBody,
	})
}

func (a *App) textFieldContentX(bounds rect, inlineLabel string) float32 {
	x := bounds.x + theme.PaddingControl
	if inlineLabel != "" {
		width, _ := a.labelRoleMeasure(inlineLabel, typeLabel)
		x += float32(width) + theme.PaddingSmall
	}
	return x
}

func (a *App) textFieldDisplayX(value string, startX, availableWidth float32, role typeRole, focused bool) float32 {
	if !focused || value == "" {
		return startX
	}
	runes := []rune(value)
	cursor := max(0, min(a.cursorRune, len(runes)))
	caretWidth, _ := a.labelRoleMeasure(string(runes[:cursor]), role)
	if float32(caretWidth) <= availableWidth {
		return startX
	}
	return startX - (float32(caretWidth) - availableWidth)
}
