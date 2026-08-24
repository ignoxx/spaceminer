package ebitenapp

import (
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// galleryTheme is the single production visual vocabulary.  These values are
// deliberately identical to the accepted component-gallery theme; connected
// client screens must use these semantic roles instead of legacy palettes.
type galleryThemeSpec struct {
	Canvas, CanvasRaised                          color.RGBA
	Surface, SurfaceRaised, SurfaceInteractive    color.RGBA
	SurfaceHover, SurfacePressed, SurfaceDisabled color.RGBA
	Border, BorderQuiet, Highlight                color.RGBA
	Text, TextMuted, TextDisabled                 color.RGBA
	Accent, AccentSoft, Warning, Danger           color.RGBA
	Selection, Shadow, Glow                       color.RGBA
}

var galleryTheme = galleryThemeSpec{
	Canvas: color.RGBA{5, 12, 18, 255}, CanvasRaised: color.RGBA{7, 19, 27, 255},
	Surface: color.RGBA{10, 25, 33, 242}, SurfaceRaised: color.RGBA{13, 31, 40, 248},
	SurfaceInteractive: color.RGBA{15, 35, 44, 246}, SurfaceHover: color.RGBA{19, 47, 57, 250},
	SurfacePressed: color.RGBA{22, 62, 72, 252}, SurfaceDisabled: color.RGBA{13, 27, 34, 235},
	Border: color.RGBA{61, 103, 116, 210}, BorderQuiet: color.RGBA{28, 57, 67, 178},
	Highlight: color.RGBA{161, 228, 236, 155}, Text: color.RGBA{226, 239, 243, 255},
	TextMuted: color.RGBA{137, 163, 172, 255}, TextDisabled: color.RGBA{79, 102, 111, 255},
	Accent: color.RGBA{77, 211, 222, 255}, AccentSoft: color.RGBA{15, 59, 68, 250},
	Warning: color.RGBA{231, 166, 77, 255}, Danger: color.RGBA{235, 91, 105, 255},
	Selection: color.RGBA{28, 83, 96, 255}, Shadow: color.RGBA{0, 4, 8, 145},
	Glow: color.RGBA{57, 215, 231, 42},
}

type galleryTypeRole uint8

const (
	galleryDisplay galleryTypeRole = iota
	galleryTitle
	galleryHeading
	galleryBody
	galleryLabel
	galleryCaption
	galleryMono
)

type galleryTypeStyle struct {
	scale  float64
	weight int
}

var galleryTypes = map[galleryTypeRole]galleryTypeStyle{
	galleryDisplay: {1.35, 600}, galleryTitle: {1.15, 580}, galleryHeading: {1, 540},
	galleryBody: {.82, 450}, galleryLabel: {.76, 500}, galleryCaption: {.72, 430}, galleryMono: {.72, 520},
}

func galleryTextSprite(value string, role galleryTypeRole, textScale float64) *ebiten.Image {
	style := galleryTypes[role]
	// The legacy renderer's scale is based on 14 px.  The gallery is based on
	// 17 px, so convert once here and retain its exact role sizes and weights.
	return activeTextSprites.getWeighted(value, activeFontRuntime, 17.0/14.0*style.scale*textScale, style.weight)
}

func galleryMeasure(value string, role galleryTypeRole, textScale float64) (float64, float64) {
	sprite := galleryTextSprite(value, role, textScale)
	return float64(sprite.Bounds().Dx()) / textSupersample, float64(sprite.Bounds().Dy()) / textSupersample
}

func galleryText(screen *ebiten.Image, value string, x, y float32, role galleryTypeRole, textScale float64, clr color.RGBA) {
	if value == "" || clr.A == 0 {
		return
	}
	drawTextSprite(screen, galleryTextSprite(value, role, textScale), float64(x), float64(y), clr)
}

func galleryTextCentered(screen *ebiten.Image, value string, bounds rectangle, role galleryTypeRole, textScale float64, clr color.RGBA) {
	w, h := galleryMeasure(value, role, textScale)
	galleryText(screen, value, bounds.x+(bounds.width-float32(w))/2, bounds.y+(bounds.height-float32(h))/2, role, textScale, clr)
}

func galleryTextVCenter(screen *ebiten.Image, value string, bounds rectangle, role galleryTypeRole, textScale float64, clr color.RGBA) {
	_, h := galleryMeasure(value, role, textScale)
	galleryText(screen, value, bounds.x, bounds.y+(bounds.height-float32(h))/2, role, textScale, clr)
}

func galleryTextRightVCenter(screen *ebiten.Image, value string, bounds rectangle, role galleryTypeRole, textScale float64, clr color.RGBA) {
	w, h := galleryMeasure(value, role, textScale)
	galleryText(screen, value, bounds.x+bounds.width-float32(w), bounds.y+(bounds.height-float32(h))/2, role, textScale, clr)
}

// drawGalleryWorldLabel keeps every entity label on the same gallery type
// system while centering it on the authored world object rather than on a UI
// panel. The width cap prevents missing-asset names or player titles from
// colliding with nearby world affordances.
func drawGalleryWorldLabel(screen *ebiten.Image, value string, centerX, y, maxWidth float32, role galleryTypeRole, textScale float64, clr color.RGBA) {
	value = galleryFitText(value, maxWidth, role, textScale)
	if value == "" {
		return
	}
	w, _ := galleryMeasure(value, role, textScale)
	galleryText(screen, value, centerX-float32(w)/2, y, role, textScale, clr)
}

func galleryFitText(value string, boundsWidth float32, role galleryTypeRole, textScale float64) string {
	if w, _ := galleryMeasure(value, role, textScale); float32(w) <= boundsWidth {
		return value
	}
	runes := []rune(strings.TrimSpace(value))
	for len(runes) > 0 {
		runes = runes[:len(runes)-1]
		candidate := strings.TrimSpace(string(runes)) + "…"
		if w, _ := galleryMeasure(candidate, role, textScale); float32(w) <= boundsWidth {
			return candidate
		}
	}
	return ""
}

// galleryFitTextTail keeps the active end of editable text visible. This is
// intentionally separate from galleryFitText: labels need their beginning,
// while a composer needs its latest characters and caret.
func galleryFitTextTail(value string, boundsWidth float32, role galleryTypeRole, textScale float64) string {
	if w, _ := galleryMeasure(value, role, textScale); float32(w) <= boundsWidth {
		return value
	}
	runes := []rune(strings.TrimSpace(value))
	for len(runes) > 0 {
		runes = runes[1:]
		candidate := "…" + strings.TrimSpace(string(runes))
		if w, _ := galleryMeasure(candidate, role, textScale); float32(w) <= boundsWidth {
			return candidate
		}
	}
	return ""
}

type gallerySurfaceStyle struct {
	fill, border            color.RGBA
	radius                  float32
	shadow, glow, edgeLight bool
}

func galleryPanelSurface() gallerySurfaceStyle {
	return gallerySurfaceStyle{galleryTheme.Surface, galleryTheme.BorderQuiet, 12, true, false, true}
}
func galleryCardSurface() gallerySurfaceStyle {
	return gallerySurfaceStyle{galleryTheme.SurfaceRaised, galleryTheme.BorderQuiet, 9, true, false, false}
}
func galleryControlSurface(fill, border color.RGBA) gallerySurfaceStyle {
	return gallerySurfaceStyle{fill, border, 7, false, false, false}
}

func drawGallerySurface(screen *ebiten.Image, r rectangle, style gallerySurfaceStyle) {
	if style.glow {
		for step := 3; step >= 1; step-- {
			e := float32(step)
			glow := galleryTheme.Glow
			glow.A = uint8(int(glow.A) / (step + 1))
			adaptiveFillRounded(screen, rectangle{r.x - e, r.y - e, r.width + 2*e, r.height + 2*e}, style.radius+e, glow)
		}
	}
	if style.shadow {
		for step := 3; step >= 1; step-- {
			e := float32(step)
			shadow := galleryTheme.Shadow
			shadow.A = uint8(int(shadow.A) / (step + 1))
			adaptiveFillRounded(screen, rectangle{r.x - e, r.y + 4 - e/2, r.width + 2*e, r.height + 2*e}, style.radius+e, shadow)
		}
	}
	// Reproduce the gallery shader's restrained top rim with a second clipped
	// stroke; all geometry remains in the shared surface primitive.
	adaptiveFillRounded(screen, r, style.radius, style.fill)
	adaptiveStrokeRounded(screen, r, style.radius, 1, style.border)
	if style.edgeLight {
		top := galleryTheme.Highlight
		top.A = 58
		vector.StrokeLine(screen, r.x+style.radius, r.y+.5, r.x+r.width-style.radius, r.y+.5, 1, top, true)
	}
}

func drawGalleryDim(screen *ebiten.Image, width, height float32) {
	vector.FillRect(screen, 0, 0, width, height, color.RGBA{2, 8, 12, 132}, false)
}

type galleryButtonVariant uint8

const (
	galleryButtonSecondary galleryButtonVariant = iota
	galleryButtonPrimary
	galleryButtonQuiet
	galleryButtonDanger
)

func galleryPointerState(r rectangle) (bool, bool) {
	x, y := ebiten.CursorPosition()
	hover := r.contains(float32(x), float32(y))
	return hover, hover && ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
}

func drawGalleryButton(screen *ebiten.Image, r rectangle, label string, variant galleryButtonVariant, enabled, selected bool, textScale float64) {
	hover, pressed := galleryPointerState(r)
	fill, border, ink := galleryTheme.SurfaceInteractive, galleryTheme.BorderQuiet, galleryTheme.Text
	switch variant {
	case galleryButtonPrimary:
		fill, border = galleryTheme.AccentSoft, galleryTheme.Accent
	case galleryButtonQuiet:
		fill = galleryTheme.CanvasRaised
	case galleryButtonDanger:
		fill, border = adaptiveMix(galleryTheme.SurfaceInteractive, galleryTheme.Danger, .14), galleryTheme.Danger
	}
	if selected && variant != galleryButtonPrimary {
		fill, border = galleryTheme.AccentSoft, galleryTheme.Accent
	}
	if !enabled {
		fill, border, ink = galleryTheme.SurfaceDisabled, galleryTheme.BorderQuiet, galleryTheme.TextDisabled
	} else if pressed {
		fill, border = galleryTheme.SurfacePressed, galleryTheme.Accent
	} else if hover {
		fill, border = adaptiveMix(fill, galleryTheme.SurfaceHover, .72), galleryTheme.Border
	}
	drawGallerySurface(screen, r, galleryControlSurface(fill, border))
	label = galleryFitText(label, r.width-20, galleryLabel, textScale)
	galleryTextCentered(screen, label, r, galleryLabel, textScale, ink)
}

func drawGalleryIconButton(screen *ebiten.Image, r rectangle, icon adaptiveIcon, selected, enabled bool) {
	hover, pressed := galleryPointerState(r)
	fill, border, ink := galleryTheme.SurfaceInteractive, galleryTheme.BorderQuiet, galleryTheme.Text
	if selected {
		fill, border, ink = galleryTheme.AccentSoft, galleryTheme.Accent, galleryTheme.Accent
	}
	if !enabled {
		fill, ink = galleryTheme.SurfaceDisabled, galleryTheme.TextDisabled
	} else if pressed {
		fill, border = galleryTheme.SurfacePressed, galleryTheme.Accent
	} else if hover {
		fill, border = galleryTheme.SurfaceHover, galleryTheme.Border
	}
	drawGallerySurface(screen, r, galleryControlSurface(fill, border))
	drawAdaptiveIcon(screen, rectangle{r.x + 8, r.y + 8, r.width - 16, r.height - 16}, icon, ink)
}

func drawGalleryListRow(screen *ebiten.Image, r rectangle, label, value string, selected bool, marker color.RGBA, textScale float64) {
	fill, border := galleryTheme.CanvasRaised, galleryTheme.BorderQuiet
	if selected {
		fill, border = adaptiveMix(galleryTheme.SurfaceInteractive, galleryTheme.AccentSoft, .48), galleryTheme.Border
	}
	drawGallerySurface(screen, r, gallerySurfaceStyle{fill: fill, border: border, radius: 4})
	if selected {
		drawAdaptivePill(screen, rectangle{r.x + 5, r.y + 7, 3, r.height - 14}, marker)
	}
	valueW, _ := galleryMeasure(value, galleryCaption, textScale)
	galleryTextVCenter(screen, galleryFitText(label, r.width-float32(valueW)-42, galleryCaption, textScale), rectangle{r.x + 13, r.y, r.width - float32(valueW) - 34, r.height}, galleryCaption, textScale, func() color.RGBA {
		if selected {
			return galleryTheme.Text
		}
		return galleryTheme.TextMuted
	}())
	galleryTextRightVCenter(screen, value, rectangle{r.x + r.width - float32(valueW) - 12, r.y, float32(valueW), r.height}, galleryCaption, textScale, galleryTheme.TextMuted)
}

func drawGalleryMeter(screen *ebiten.Image, r rectangle, label, value string, amount float32, tone color.RGBA, compact bool, textScale float64) {
	amount = max(float32(0), min(float32(1), amount))
	height := float32(10)
	if compact {
		height = 7
	}
	labelH := float32(0)
	valueH := float32(0)
	_, measuredLabelH := galleryMeasure(label, galleryCaption, textScale)
	_, measuredValueH := galleryMeasure(value, galleryMono, textScale)
	labelH, valueH = float32(measuredLabelH), float32(measuredValueH)
	headerH := min(r.height-height-3, max(labelH, valueH)+2)
	header := rectangle{r.x, r.y, r.width, max(0, headerH)}
	valueW, _ := galleryMeasure(value, galleryMono, textScale)
	valueArea := min(r.width*.48, float32(valueW))
	galleryTextVCenter(screen, galleryFitText(label, max(0, r.width-valueArea-8), galleryCaption, textScale), rectangle{header.x, header.y, max(0, header.width-valueArea-8), header.height}, galleryCaption, textScale, galleryTheme.TextMuted)
	galleryTextRightVCenter(screen, galleryFitText(value, valueArea, galleryMono, textScale), rectangle{r.x + r.width - valueArea, header.y, valueArea, header.height}, galleryMono, textScale, galleryTheme.Text)
	y := r.y + r.height - height
	drawAdaptivePill(screen, rectangle{r.x, y, r.width, height}, galleryTheme.CanvasRaised)
	if amount > 0 {
		drawAdaptivePill(screen, rectangle{r.x, y, max(height, r.width*amount), height}, tone)
	}
}

func drawGalleryNavigation(screen *ebiten.Image, r rectangle, label string, icon adaptiveIcon, selected bool, textScale float64) {
	fill, border := galleryTheme.CanvasRaised, galleryTheme.BorderQuiet
	if selected {
		fill, border = galleryTheme.SurfaceInteractive, galleryTheme.Border
	}
	hover, pressed := galleryPointerState(r)
	if pressed {
		fill, border = galleryTheme.SurfacePressed, galleryTheme.Accent
	} else if hover {
		fill, border = galleryTheme.SurfaceHover, galleryTheme.Border
	}
	drawGallerySurface(screen, r, galleryControlSurface(fill, border))
	drawAdaptiveIcon(screen, rectangle{r.x + 8, r.y, 30, r.height}, icon, func() color.RGBA {
		if selected {
			return galleryTheme.Accent
		}
		return galleryTheme.Text
	}())
	galleryTextVCenter(screen, galleryFitText(label, r.width-49, galleryLabel, textScale), rectangle{r.x + 39, r.y, r.width - 47, r.height}, galleryLabel, textScale, func() color.RGBA {
		if selected {
			return galleryTheme.Text
		}
		return galleryTheme.TextMuted
	}())
}

type galleryMotionValue struct {
	value   float32
	updated time.Time
}

func (g *game) galleryAnimate(key string, target float32, duration time.Duration, now time.Time) float32 {
	if duration <= 0 {
		return target
	}
	if g.galleryMotion == nil {
		g.galleryMotion = make(map[string]galleryMotionValue)
	}
	state, exists := g.galleryMotion[key]
	if !exists {
		state = galleryMotionValue{value: target, updated: now}
	}
	delta := now.Sub(state.updated)
	if delta < 0 {
		delta = 0
	}
	if delta > 100*time.Millisecond {
		delta = 100 * time.Millisecond
	}
	t := float32(1 - math.Exp(-5*float64(delta)/float64(duration)))
	state.value += (target - state.value) * t
	if math.Abs(float64(target-state.value)) < .002 {
		state.value = target
	}
	state.updated = now
	g.galleryMotion[key] = state
	return state.value
}

func drawGalleryToggle(screen *ebiten.Image, r rectangle, progress float32, hovered bool) {
	r, knob := galleryToggleGeometry(r, progress)
	progress = max(float32(0), min(float32(1), progress))
	fill := adaptiveMix(galleryTheme.SurfaceInteractive, galleryTheme.AccentSoft, progress)
	border := adaptiveMix(galleryTheme.BorderQuiet, galleryTheme.Accent, progress)
	if hovered {
		border = adaptiveMix(border, galleryTheme.Highlight, .3)
	}
	drawAdaptivePill(screen, r, fill)
	adaptiveStrokeRounded(screen, r, r.height/2, 1, border)
	drawAdaptivePill(screen, knob, adaptiveMix(galleryTheme.TextMuted, galleryTheme.Accent, progress))
}

func galleryToggleGeometry(r rectangle, progress float32) (rectangle, rectangle) {
	progress = max(float32(0), min(float32(1), progress))
	knobWidth := r.width * 20 / 46
	knobHeight := r.height * 8 / 18
	inset := r.width * 4 / 46
	x := r.x + inset + (r.width-knobWidth-2*inset)*progress
	return r, rectangle{x: x, y: r.y + (r.height-knobHeight)/2, width: knobWidth, height: knobHeight}
}

func drawGallerySlider(screen *ebiten.Image, r rectangle, amount float32, hovered bool) {
	amount = max(float32(0), min(float32(1), amount))
	// The empty portion is an authored state, not a hover affordance. Keep it
	// visibly distinct from the containing tile at every value, including 0%.
	drawAdaptivePill(screen, r, galleryMix(galleryTheme.Border, galleryTheme.TextMuted, .22))
	drawAdaptivePill(screen, rectangle{x: r.x, y: r.y, width: max(r.height, r.width*amount), height: r.height}, galleryTheme.Accent)
	handleX := r.x + r.width*amount
	handleFill := galleryTheme.SurfaceRaised
	if hovered {
		handleFill = galleryTheme.SurfaceHover
	}
	vector.FillCircle(screen, handleX, r.y+r.height/2, 7, handleFill, true)
	vector.StrokeCircle(screen, handleX, r.y+r.height/2, 6.5, 1.5, galleryTheme.Accent, true)
}

func gallerySegmentIndexAt(r rectangle, count int, x, y float32) (int, bool) {
	if count <= 0 || r.width <= 0 || !r.contains(x, y) {
		return 0, false
	}
	index := int((x - r.x) / (r.width / float32(count)))
	return min(max(0, index), count-1), true
}

func drawGallerySegmented(screen *ebiten.Image, r rectangle, labels []string, selected int, textScale float64) {
	if len(labels) == 0 {
		return
	}
	drawGallerySurface(screen, r, galleryControlSurface(galleryTheme.CanvasRaised, galleryTheme.BorderQuiet))
	w := r.width / float32(len(labels))
	for i, label := range labels {
		segment := rectangle{r.x + float32(i)*w, r.y, w, r.height}
		if i == selected {
			drawGallerySurface(screen, rectangle{segment.x + 3, segment.y + 3, segment.width - 6, segment.height - 6}, gallerySurfaceStyle{fill: galleryTheme.AccentSoft, border: galleryTheme.Accent, radius: 4})
		}
		if i > 0 {
			vector.StrokeLine(screen, segment.x, r.y+8, segment.x, r.y+r.height-8, 1, galleryTheme.BorderQuiet, true)
		}
		clr := galleryTheme.TextMuted
		if i == selected {
			clr = galleryTheme.Text
		}
		galleryTextCentered(screen, galleryFitText(label, segment.width-12, galleryLabel, textScale), segment, galleryLabel, textScale, clr)
	}
}

func galleryMix(a, b color.RGBA, amount float32) color.RGBA { return adaptiveMix(a, b, amount) }
