package ebitenapp

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// adaptiveIcon is the small shared icon vocabulary used by the connected
// flight interface. New game screens should extend this registry instead of
// drawing one-off symbols at their call sites.
type adaptiveIcon uint8

const (
	adaptiveIconEnergy adaptiveIcon = iota
	adaptiveIconCargo
	adaptiveIconHull
	adaptiveIconRadiation
	adaptiveIconChat
	adaptiveIconMap
	adaptiveIconSettings
	adaptiveIconMine
	adaptiveIconStop
	adaptiveIconStation
	adaptiveIconClose
	adaptiveIconSend
	adaptiveIconShip
	adaptiveIconProfile
	adaptiveIconTrophy
	adaptiveIconCredit
	adaptiveIconPin
	adaptiveIconTarget
)

type adaptiveVitalSpec struct {
	Icon         adaptiveIcon
	Label, Value string
	Amount       float32
	Tone         color.RGBA
	Emphasized   bool
}

type adaptiveActionVariant uint8

const (
	adaptiveActionPrimary adaptiveActionVariant = iota
	adaptiveActionQuiet
	adaptiveActionWarning
)

func adaptiveMix(a, b color.RGBA, amount float32) color.RGBA {
	amount = max(float32(0), min(float32(1), amount))
	mix := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*amount) }
	return color.RGBA{R: mix(a.R, b.R), G: mix(a.G, b.G), B: mix(a.B, b.B), A: mix(a.A, b.A)}
}

func adaptiveRoundedPath(r rectangle, radius float32) *vector.Path {
	radius = max(0, min(radius, min(r.width, r.height)/2))
	const k = float32(.55228475)
	p := &vector.Path{}
	p.MoveTo(r.x+radius, r.y)
	p.LineTo(r.x+r.width-radius, r.y)
	p.CubicTo(r.x+r.width-radius+k*radius, r.y, r.x+r.width, r.y+radius-k*radius, r.x+r.width, r.y+radius)
	p.LineTo(r.x+r.width, r.y+r.height-radius)
	p.CubicTo(r.x+r.width, r.y+r.height-radius+k*radius, r.x+r.width-radius+k*radius, r.y+r.height, r.x+r.width-radius, r.y+r.height)
	p.LineTo(r.x+radius, r.y+r.height)
	p.CubicTo(r.x+radius-k*radius, r.y+r.height, r.x, r.y+r.height-radius+k*radius, r.x, r.y+r.height-radius)
	p.LineTo(r.x, r.y+radius)
	p.CubicTo(r.x, r.y+radius-k*radius, r.x+radius-k*radius, r.y, r.x+radius, r.y)
	p.Close()
	return p
}

func adaptiveFillRounded(screen *ebiten.Image, r rectangle, radius float32, fill color.RGBA) {
	op := &vector.DrawPathOptions{AntiAlias: true}
	op.ColorScale.ScaleWithColor(fill)
	vector.FillPath(screen, adaptiveRoundedPath(r, radius), nil, op)
}

func adaptiveStrokeRounded(screen *ebiten.Image, r rectangle, radius, width float32, stroke color.RGBA) {
	if width <= 0 || stroke.A == 0 {
		return
	}
	op := &vector.DrawPathOptions{AntiAlias: true}
	op.ColorScale.ScaleWithColor(stroke)
	vector.StrokePath(screen, adaptiveRoundedPath(r, radius), &vector.StrokeOptions{Width: width, LineCap: vector.LineCapRound, LineJoin: vector.LineJoinRound}, op)
}

func drawAdaptiveSurface(screen *ebiten.Image, r rectangle, fill, border color.RGBA, radius float32, shadow bool) {
	if shadow {
		for i := 4; i >= 1; i-- {
			expand := float32(i)
			shadowColor := color.RGBA{R: 0, G: 2, B: 5, A: uint8(12 + (4-i)*7)}
			adaptiveFillRounded(screen, rectangle{x: r.x - expand, y: r.y + 3 - expand/2, width: r.width + expand*2, height: r.height + expand*2}, radius+expand, shadowColor)
		}
	}
	adaptiveFillRounded(screen, r, radius, fill)
	adaptiveStrokeRounded(screen, r, radius, 1, border)
}

func drawAdaptivePill(screen *ebiten.Image, r rectangle, fill color.RGBA) {
	adaptiveFillRounded(screen, r, r.height/2, fill)
}

func drawAdaptiveTextInRect(screen *ebiten.Image, value string, r rectangle, scale float64, clr color.RGBA, horizontal uiAlignment) {
	if value == "" {
		return
	}
	width, height := measureText(value, scale)
	x := float64(r.x)
	switch horizontal {
	case uiAlignCenter:
		x += (float64(r.width) - width) / 2
	case uiAlignEnd:
		x += float64(r.width) - width
	}
	y := float64(r.y) + (float64(r.height)-height)/2
	drawText(screen, value, x, y, scale, clr)
}

func drawAdaptiveVital(screen *ebiten.Image, r rectangle, spec adaptiveVitalSpec, p uiPalette, textScale float64) {
	amount := max(float32(0), min(float32(1), spec.Amount))
	tone := spec.Tone
	if tone.A == 0 {
		tone = p.cyan
	}
	icon := rectangle{x: r.x, y: r.y + (r.height-30)/2, width: 30, height: 30}
	drawAdaptiveIcon(screen, icon, spec.Icon, p.muted)
	content := rectangle{x: r.x + 38, y: r.y, width: r.width - 38, height: r.height}
	labelColor := p.muted
	if spec.Emphasized {
		labelColor = p.text
	}
	top := rectangle{x: content.x, y: content.y, width: content.width, height: 25}
	drawAdaptiveTextInRect(screen, spec.Label, rectangle{x: top.x, y: top.y, width: top.width * .56, height: top.height}, .72*textScale, labelColor, uiAlignStart)
	drawAdaptiveTextInRect(screen, spec.Value, top, .78*textScale, p.text, uiAlignEnd)
	track := rectangle{x: content.x, y: r.y + r.height - 5, width: content.width, height: 5}
	drawAdaptivePill(screen, track, color.RGBA{R: 5, G: 17, B: 23, A: 255})
	if amount > 0 {
		drawAdaptivePill(screen, rectangle{x: track.x, y: track.y, width: max(track.height, track.width*amount), height: track.height}, tone)
	}
}

func adaptiveFacetedPath(r rectangle, cut float32) *vector.Path {
	cut = min(cut, min(r.width/4, r.height/2))
	p := &vector.Path{}
	p.MoveTo(r.x+cut, r.y)
	p.LineTo(r.x+r.width-cut, r.y)
	p.LineTo(r.x+r.width, r.y+r.height/2)
	p.LineTo(r.x+r.width-cut, r.y+r.height)
	p.LineTo(r.x+cut, r.y+r.height)
	p.LineTo(r.x, r.y+r.height/2)
	p.Close()
	return p
}

func drawAdaptiveWorldAction(screen *ebiten.Image, r rectangle, icon adaptiveIcon, label string, variant adaptiveActionVariant, hovered, pressed bool, p uiPalette, textScale float64) {
	fill := color.RGBA{R: 12, G: 31, B: 39, A: 246}
	border, iconColor := p.cyanSoft, p.cyan
	switch variant {
	case adaptiveActionPrimary:
		fill = adaptiveMix(fill, color.RGBA{R: 20, G: 83, B: 91, A: 255}, .58)
		border = p.cyan
	case adaptiveActionWarning:
		fill = adaptiveMix(fill, p.amber, .14)
		border, iconColor = p.amber, p.amber
	}
	if hovered {
		fill = adaptiveMix(fill, color.RGBA{R: 30, G: 70, B: 78, A: 255}, .34)
		border = adaptiveMix(border, p.text, .22)
	}
	if pressed {
		fill = adaptiveMix(fill, p.cyanSoft, .48)
	}
	path := adaptiveFacetedPath(r, 13)
	fillOptions := &vector.DrawPathOptions{AntiAlias: true}
	fillOptions.ColorScale.ScaleWithColor(fill)
	vector.FillPath(screen, path, nil, fillOptions)
	strokeOptions := &vector.DrawPathOptions{AntiAlias: true}
	strokeOptions.ColorScale.ScaleWithColor(border)
	vector.StrokePath(screen, path, &vector.StrokeOptions{Width: 1.2, LineJoin: vector.LineJoinRound}, strokeOptions)
	drawAdaptiveIcon(screen, rectangle{x: r.x + 11, y: r.y, width: 34, height: r.height}, icon, iconColor)
	drawAdaptiveTextInRect(screen, label, rectangle{x: r.x + 41, y: r.y, width: r.width - 54, height: r.height}, .82*textScale, p.text, uiAlignCenter)
}

func drawAdaptiveIconButton(screen *ebiten.Image, r rectangle, icon adaptiveIcon, active, hovered, pressed bool, p uiPalette) {
	fill := color.RGBA{R: 10, G: 28, B: 36, A: 244}
	border, ink := color.RGBA{R: 25, G: 69, B: 79, A: 220}, p.text
	if active {
		fill = adaptiveMix(fill, p.cyanSoft, .42)
		border, ink = p.cyan, p.cyan
	}
	if hovered {
		fill = adaptiveMix(fill, color.RGBA{R: 24, G: 61, B: 70, A: 255}, .5)
		border = adaptiveMix(border, p.text, .18)
	}
	if pressed {
		fill = adaptiveMix(fill, p.cyanSoft, .54)
	}
	drawAdaptiveSurface(screen, r, fill, border, 8, true)
	drawAdaptiveIcon(screen, rectangle{x: r.x + 8, y: r.y + 8, width: r.width - 16, height: r.height - 16}, icon, ink)
}

// drawAdaptiveButton is the shared rectangular action primitive for adaptive
// workspaces. Measured text is optically centered and disabled actions retain
// their geometry without looking available.
func drawAdaptiveButton(screen *ebiten.Image, r rectangle, label string, variant adaptiveActionVariant, enabled, selected, hovered, pressed bool, p uiPalette, textScale float64) {
	fill := color.RGBA{R: 10, G: 27, B: 35, A: 248}
	border, ink := color.RGBA{R: 23, G: 61, B: 71, A: 230}, p.text
	switch variant {
	case adaptiveActionPrimary:
		fill = adaptiveMix(fill, color.RGBA{R: 18, G: 82, B: 91, A: 255}, .58)
		border = p.cyan
	case adaptiveActionWarning:
		fill = adaptiveMix(fill, p.amber, .13)
		border = p.amber
	}
	if selected {
		fill = adaptiveMix(fill, p.cyanSoft, .46)
		border = p.cyan
	}
	if enabled && hovered {
		fill = adaptiveMix(fill, color.RGBA{R: 28, G: 67, B: 76, A: 255}, .42)
		border = adaptiveMix(border, p.text, .2)
	}
	if enabled && pressed {
		fill = adaptiveMix(fill, p.cyanSoft, .52)
	}
	if !enabled {
		fill = adaptiveMix(fill, color.RGBA{R: 4, G: 12, B: 17, A: 255}, .42)
		border, ink = color.RGBA{R: 20, G: 46, B: 53, A: 210}, adaptiveMix(p.muted, p.panel, .28)
	}
	drawAdaptiveSurface(screen, r, fill, border, 8, false)
	drawAdaptiveTextInRect(screen, label, rectangle{x: r.x + 12, y: r.y, width: max(float32(0), r.width-24), height: r.height}, .78*textScale, ink, uiAlignCenter)
}

func drawAdaptiveIcon(screen *ebiten.Image, r rectangle, icon adaptiveIcon, clr color.RGBA) {
	cx, cy := r.x+r.width/2, r.y+r.height/2
	s := min(r.width, r.height) / 24
	line := max(float32(1.35), 1.7*s)
	switch icon {
	case adaptiveIconEnergy:
		p := &vector.Path{}
		p.MoveTo(cx+1*s, cy-10*s)
		p.LineTo(cx-5*s, cy+1*s)
		p.LineTo(cx, cy+1*s)
		p.LineTo(cx-2*s, cy+10*s)
		p.LineTo(cx+6*s, cy-2*s)
		p.LineTo(cx+1*s, cy-2*s)
		p.Close()
		op := &vector.DrawPathOptions{AntiAlias: true}
		op.ColorScale.ScaleWithColor(clr)
		vector.FillPath(screen, p, nil, op)
	case adaptiveIconCargo:
		p := &vector.Path{}
		p.MoveTo(cx, cy-8*s)
		p.LineTo(cx+7*s, cy-4*s)
		p.LineTo(cx+7*s, cy+5*s)
		p.LineTo(cx, cy+9*s)
		p.LineTo(cx-7*s, cy+5*s)
		p.LineTo(cx-7*s, cy-4*s)
		p.Close()
		op := &vector.DrawPathOptions{AntiAlias: true}
		op.ColorScale.ScaleWithColor(clr)
		vector.StrokePath(screen, p, &vector.StrokeOptions{Width: line, LineJoin: vector.LineJoinRound}, op)
		vector.StrokeLine(screen, cx-7*s, cy-4*s, cx, cy, line, clr, true)
		vector.StrokeLine(screen, cx+7*s, cy-4*s, cx, cy, line, clr, true)
		vector.StrokeLine(screen, cx, cy, cx, cy+9*s, line, clr, true)
	case adaptiveIconHull:
		p := &vector.Path{}
		p.MoveTo(cx, cy-10*s)
		p.LineTo(cx+8*s, cy-6*s)
		p.LineTo(cx+6*s, cy+4*s)
		p.LineTo(cx, cy+10*s)
		p.LineTo(cx-6*s, cy+4*s)
		p.LineTo(cx-8*s, cy-6*s)
		p.Close()
		op := &vector.DrawPathOptions{AntiAlias: true}
		op.ColorScale.ScaleWithColor(clr)
		vector.StrokePath(screen, p, &vector.StrokeOptions{Width: line, LineJoin: vector.LineJoinRound}, op)
	case adaptiveIconRadiation:
		vector.StrokeCircle(screen, cx, cy, 2.2*s, line, clr, true)
		for i := 0; i < 3; i++ {
			angle := float64(i)*2*math.Pi/3 - math.Pi/2
			x, y := cx+7*s*float32(math.Cos(angle)), cy+7*s*float32(math.Sin(angle))
			vector.StrokeCircle(screen, x, y, 3.3*s, line, clr, true)
		}
	case adaptiveIconChat:
		adaptiveStrokeRounded(screen, rectangle{x: cx - 9*s, y: cy - 7*s, width: 18 * s, height: 13 * s}, 3*s, line, clr)
		vector.StrokeLine(screen, cx-5*s, cy+6*s, cx-8*s, cy+10*s, line, clr, true)
		vector.StrokeLine(screen, cx-8*s, cy+10*s, cx, cy+6*s, line, clr, true)
	case adaptiveIconMap:
		vector.StrokeLine(screen, cx-10*s, cy-8*s, cx-3*s, cy-11*s, line, clr, true)
		vector.StrokeLine(screen, cx-3*s, cy-11*s, cx+4*s, cy-7*s, line, clr, true)
		vector.StrokeLine(screen, cx+4*s, cy-7*s, cx+10*s, cy-10*s, line, clr, true)
		vector.StrokeLine(screen, cx-10*s, cy-8*s, cx-10*s, cy+9*s, line, clr, true)
		vector.StrokeLine(screen, cx-10*s, cy+9*s, cx-3*s, cy+6*s, line, clr, true)
		vector.StrokeLine(screen, cx-3*s, cy+6*s, cx+4*s, cy+10*s, line, clr, true)
		vector.StrokeLine(screen, cx+4*s, cy+10*s, cx+10*s, cy+7*s, line, clr, true)
		vector.StrokeLine(screen, cx+10*s, cy+7*s, cx+10*s, cy-10*s, line, clr, true)
	case adaptiveIconSettings:
		vector.StrokeCircle(screen, cx, cy, 7*s, line, clr, true)
		vector.StrokeCircle(screen, cx, cy, 2.3*s, line, clr, true)
		for i := 0; i < 8; i++ {
			angle := float64(i) * math.Pi / 4
			vector.StrokeLine(screen, cx+8*s*float32(math.Cos(angle)), cy+8*s*float32(math.Sin(angle)), cx+11*s*float32(math.Cos(angle)), cy+11*s*float32(math.Sin(angle)), line, clr, true)
		}
	case adaptiveIconMine:
		vector.StrokeLine(screen, cx-8*s, cy+8*s, cx+7*s, cy-7*s, line, clr, true)
		vector.StrokeLine(screen, cx+2*s, cy-9*s, cx+9*s, cy-2*s, line, clr, true)
		vector.StrokeLine(screen, cx-10*s, cy+5*s, cx-5*s, cy+10*s, line, clr, true)
	case adaptiveIconStop:
		adaptiveFillRounded(screen, rectangle{x: cx - 5*s, y: cy - 5*s, width: 10 * s, height: 10 * s}, 2*s, clr)
	case adaptiveIconStation:
		vector.StrokeCircle(screen, cx, cy, 8*s, line, clr, true)
		vector.StrokeCircle(screen, cx, cy, 3*s, line, clr, true)
		vector.StrokeLine(screen, cx-11*s, cy, cx+11*s, cy, line, clr, true)
		vector.StrokeLine(screen, cx, cy-11*s, cx, cy+11*s, line, clr, true)
	case adaptiveIconClose:
		vector.StrokeLine(screen, cx-7*s, cy-7*s, cx+7*s, cy+7*s, line, clr, true)
		vector.StrokeLine(screen, cx+7*s, cy-7*s, cx-7*s, cy+7*s, line, clr, true)
	case adaptiveIconSend:
		p := &vector.Path{}
		p.MoveTo(cx-9*s, cy-7*s)
		p.LineTo(cx+10*s, cy)
		p.LineTo(cx-9*s, cy+7*s)
		p.LineTo(cx-4*s, cy)
		p.Close()
		op := &vector.DrawPathOptions{AntiAlias: true}
		op.ColorScale.ScaleWithColor(clr)
		vector.StrokePath(screen, p, &vector.StrokeOptions{Width: line, LineJoin: vector.LineJoinRound}, op)
	case adaptiveIconShip:
		p := &vector.Path{}
		p.MoveTo(cx, cy-10*s)
		p.LineTo(cx+5*s, cy+3*s)
		p.LineTo(cx+9*s, cy+8*s)
		p.LineTo(cx+2*s, cy+6*s)
		p.LineTo(cx, cy+10*s)
		p.LineTo(cx-2*s, cy+6*s)
		p.LineTo(cx-9*s, cy+8*s)
		p.LineTo(cx-5*s, cy+3*s)
		p.Close()
		op := &vector.DrawPathOptions{AntiAlias: true}
		op.ColorScale.ScaleWithColor(clr)
		vector.StrokePath(screen, p, &vector.StrokeOptions{Width: line, LineJoin: vector.LineJoinRound}, op)
	case adaptiveIconProfile:
		vector.StrokeCircle(screen, cx, cy-5*s, 4*s, line, clr, true)
		p := &vector.Path{}
		p.MoveTo(cx-8*s, cy+9*s)
		p.CubicTo(cx-7*s, cy+1*s, cx+7*s, cy+1*s, cx+8*s, cy+9*s)
		op := &vector.DrawPathOptions{AntiAlias: true}
		op.ColorScale.ScaleWithColor(clr)
		vector.StrokePath(screen, p, &vector.StrokeOptions{Width: line, LineCap: vector.LineCapRound}, op)
	case adaptiveIconTrophy:
		adaptiveStrokeRounded(screen, rectangle{x: cx - 6*s, y: cy - 9*s, width: 12 * s, height: 10 * s}, 2*s, line, clr)
		vector.StrokeLine(screen, cx, cy+1*s, cx, cy+7*s, line, clr, true)
		vector.StrokeLine(screen, cx-5*s, cy+9*s, cx+5*s, cy+9*s, line, clr, true)
		vector.StrokeLine(screen, cx-6*s, cy-6*s, cx-10*s, cy-5*s, line, clr, true)
		vector.StrokeLine(screen, cx+6*s, cy-6*s, cx+10*s, cy-5*s, line, clr, true)
	case adaptiveIconCredit:
		p := &vector.Path{}
		for i := 0; i < 6; i++ {
			angle := -math.Pi/2 + float64(i)*math.Pi/3
			x, y := cx+9*s*float32(math.Cos(angle)), cy+9*s*float32(math.Sin(angle))
			if i == 0 {
				p.MoveTo(x, y)
			} else {
				p.LineTo(x, y)
			}
		}
		p.Close()
		op := &vector.DrawPathOptions{AntiAlias: true}
		op.ColorScale.ScaleWithColor(clr)
		vector.StrokePath(screen, p, &vector.StrokeOptions{Width: line, LineJoin: vector.LineJoinRound}, op)
		vector.FillCircle(screen, cx, cy, 2.2*s, clr, true)
	case adaptiveIconPin:
		vector.StrokeCircle(screen, cx, cy-4*s, 6*s, line, clr, true)
		vector.StrokeLine(screen, cx-4*s, cy, cx, cy+10*s, line, clr, true)
		vector.StrokeLine(screen, cx+4*s, cy, cx, cy+10*s, line, clr, true)
	case adaptiveIconTarget:
		vector.StrokeCircle(screen, cx, cy, 8*s, line, clr, true)
		vector.StrokeLine(screen, cx-11*s, cy, cx-5*s, cy, line, clr, true)
		vector.StrokeLine(screen, cx+5*s, cy, cx+11*s, cy, line, clr, true)
		vector.StrokeLine(screen, cx, cy-11*s, cx, cy-5*s, line, clr, true)
		vector.StrokeLine(screen, cx, cy+5*s, cx, cy+11*s, line, clr, true)
	}
}
