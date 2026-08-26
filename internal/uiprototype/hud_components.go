package uiprototype

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

type vitalIndicatorSpec struct {
	Icon       iconKind
	Label      string
	Value      string
	Amount     float32
	Tone       color.RGBA
	Emphasized bool
}

type targetMarkerSpec struct {
	Name      string
	Detail    string
	HP        float64
	MaximumHP float64
	Tone      color.RGBA
}

type worldActionVariant uint8

const (
	worldActionPrimary worldActionVariant = iota
	worldActionQuiet
	worldActionWarning
)

// drawVitalIndicator is the shared compact status primitive used by both the
// component gallery and actual screens. It keeps the label, exact value, icon,
// and fill on one stable visual rhythm without requiring a separate card.
func (a *App) drawVitalIndicator(screen *ebiten.Image, bounds rect, spec vitalIndicatorSpec) {
	s := max(float32(.75), a.presentationScale)
	amount := max(float32(0), min(float32(1), spec.Amount))
	tone := spec.Tone
	if tone.A == 0 {
		tone = theme.Accent
	}
	iconSize := 30 * s
	iconBounds := rect{bounds.x, bounds.y + (bounds.h-iconSize)/2, iconSize, iconSize}
	a.drawIcon(screen, iconBounds, spec.Icon, choose(spec.Emphasized, tone, theme.TextMuted))
	contentInset := 38 * s
	content := rect{bounds.x + contentInset, bounds.y, bounds.w - contentInset, bounds.h}
	top := rect{content.x, content.y, content.w, 22 * s}
	labelColor := choose(spec.Emphasized, theme.Text, theme.TextMuted)
	valueColor := choose(spec.Emphasized, tone, theme.Text)
	labelWidth, _ := a.labelRoleMeasure(spec.Label, typeCaption)
	valueWidth, _ := a.labelRoleMeasure(spec.Value, typeLabel)
	if float32(labelWidth+valueWidth)+14*s > top.w {
		// At compact viewports with enlarged text, preserve the complete value
		// and unit by moving it onto a second optical row. Never let the two
		// strings touch or silently reduce the user's chosen text size.
		rowHeight := min(20*s, (bounds.h-theme.Components.CompactMeterTrackHeight*s)/2)
		a.labelRoleVerticallyCentered(screen, spec.Label, rect{content.x, content.y, content.w, rowHeight}, typeCaption, labelColor)
		a.labelRoleRightVerticallyCentered(screen, spec.Value, rect{content.x, content.y + rowHeight, content.w, rowHeight}, typeLabel, valueColor)
	} else {
		a.labelRoleVerticallyCentered(screen, spec.Label, rect{top.x, top.y, top.w * .58, top.h}, typeCaption, labelColor)
		a.labelRoleRightVerticallyCentered(screen, spec.Value, top, typeLabel, valueColor)
	}
	trackHeight := theme.Components.CompactMeterTrackHeight * s
	track := rect{content.x, bounds.y + bounds.h - trackHeight, content.w, trackHeight}
	a.fillPill(screen, track, theme.CanvasRaised)
	if amount > 0 {
		a.fillPill(screen, rect{track.x, track.y, max(track.h, track.w*amount), track.h}, tone)
	}
}

func facetedPath(bounds rect, cut, scale float32) vector.Path {
	bounds = rect{bounds.x * scale, bounds.y * scale, bounds.w * scale, bounds.h * scale}
	cut *= scale
	var path vector.Path
	path.MoveTo(bounds.x+cut, bounds.y)
	path.LineTo(bounds.x+bounds.w-cut, bounds.y)
	path.LineTo(bounds.x+bounds.w, bounds.y+bounds.h/2)
	path.LineTo(bounds.x+bounds.w-cut, bounds.y+bounds.h)
	path.LineTo(bounds.x+cut, bounds.y+bounds.h)
	path.LineTo(bounds.x, bounds.y+bounds.h/2)
	path.Close()
	return path
}

func (a *App) drawFacetedSurface(screen *ebiten.Image, bounds rect, fill, border color.RGBA, glow bool) {
	scale := float32(a.renderScale)
	presentationScale := max(float32(.75), a.presentationScale)
	if glow {
		expand := 2 * presentationScale
		outer := facetedPath(rect{bounds.x - expand, bounds.y - expand, bounds.w + 2*expand, bounds.h + 2*expand}, 15*presentationScale, scale)
		op := &vector.DrawPathOptions{AntiAlias: true}
		glowColor := premultipliedRGBA(theme.Glow.R, theme.Glow.G, theme.Glow.B, theme.Glow.A)
		glowColor.A = 54
		op.ColorScale.ScaleWithColor(glowColor)
		vector.FillPath(screen, &outer, nil, op)
	}
	path := facetedPath(bounds, 13*presentationScale, scale)
	fillOptions := &vector.DrawPathOptions{AntiAlias: true}
	fillOptions.ColorScale.ScaleWithColor(fill)
	vector.FillPath(screen, &path, nil, fillOptions)
	strokeOptions := &vector.DrawPathOptions{AntiAlias: true}
	strokeOptions.ColorScale.ScaleWithColor(border)
	vector.StrokePath(screen, &path, &vector.StrokeOptions{Width: theme.BorderWidth * scale, LineJoin: vector.LineJoinRound}, strokeOptions)
}

// drawWorldAction renders a world-anchored mouse action. The faceted silhouette
// distinguishes it from ordinary menus while preserving the same theme,
// typography, state animation, and icon registry as every gallery control.
func (a *App) drawWorldAction(screen *ebiten.Image, bounds rect, icon iconKind, label string, variant worldActionVariant, disabled bool) {
	s := max(float32(.75), a.presentationScale)
	state := a.pointerState(bounds, false, disabled)
	fill, border, content := theme.SurfaceInteractive, theme.Border, theme.Text
	switch variant {
	case worldActionPrimary:
		fill, border = mixColor(theme.SurfaceInteractive, theme.AccentSoft, .62), theme.Accent
	case worldActionWarning:
		fill, border = mixColor(theme.SurfaceInteractive, theme.Warning, .16), theme.Warning
	case worldActionQuiet:
		fill, border = theme.CanvasRaised, theme.BorderQuiet
	}
	if disabled {
		fill, border, content = theme.SurfaceDisabled, theme.BorderQuiet, theme.TextDisabled
	} else {
		hover := a.animate(motionKey("world-action-hover", bounds), choose(state.Hovered, float32(1), float32(0)), theme.Motion.Hover)
		press := a.animate(motionKey("world-action-press", bounds), choose(state.Pressed, float32(1), float32(0)), theme.Motion.Press)
		fill = mixColor(fill, theme.SurfaceHover, hover*.72)
		border = mixColor(border, theme.Highlight, hover*.55)
		fill = mixColor(fill, theme.SurfacePressed, press)
	}
	a.drawFacetedSurface(screen, bounds, fill, border, !disabled && variant == worldActionPrimary)
	a.drawIcon(screen, rect{bounds.x + 14*s, bounds.y, 34 * s, bounds.h}, icon, choose(disabled, theme.TextDisabled, choose(variant == worldActionWarning, theme.Warning, theme.Accent)))
	a.labelRoleCentered(screen, label, rect{bounds.x + 40*s, bounds.y, bounds.w - 54*s, bounds.h}, typeLabel, content)
}

// drawTargetMarker owns the common target bracket, identity, and asteroid HP
// presentation. Action buttons and status guidance remain separate so the
// marker never shows information the player cannot act on.
func (a *App) drawTargetMarker(screen *ebiten.Image, bounds rect, spec targetMarkerSpec) {
	s := max(float32(.75), a.presentationScale)
	tone := spec.Tone
	if tone.A == 0 {
		tone = theme.Accent
	}
	corner := 18 * s
	for _, line := range [][4]float32{
		{bounds.x, bounds.y + corner, bounds.x, bounds.y}, {bounds.x, bounds.y, bounds.x + corner, bounds.y},
		{bounds.x + bounds.w - corner, bounds.y, bounds.x + bounds.w, bounds.y}, {bounds.x + bounds.w, bounds.y, bounds.x + bounds.w, bounds.y + corner},
		{bounds.x, bounds.y + bounds.h - corner, bounds.x, bounds.y + bounds.h}, {bounds.x, bounds.y + bounds.h, bounds.x + corner, bounds.y + bounds.h},
		{bounds.x + bounds.w - corner, bounds.y + bounds.h, bounds.x + bounds.w, bounds.y + bounds.h}, {bounds.x + bounds.w, bounds.y + bounds.h - corner, bounds.x + bounds.w, bounds.y + bounds.h},
	} {
		a.strokeLine(screen, line[0], line[1], line[2], line[3], 1.5, tone, true)
	}
	nameWidth, _ := a.labelRoleMeasure(spec.Name, typeLabel)
	nameWidthWithPadding := float32(nameWidth) + 28*s
	name := rect{bounds.x + (bounds.w-max(104*s, nameWidthWithPadding))/2, bounds.y - 36*s, max(104*s, nameWidthWithPadding), 28 * s}
	a.drawSurface(screen, name, surfaceStyle{Fill: theme.SurfaceRaised, Border: theme.BorderQuiet, Radius: theme.RadiusSmall, Shadow: true})
	a.labelRoleCentered(screen, spec.Name, name, typeLabel, theme.Text)
	amount := float32(0)
	if spec.MaximumHP > 0 {
		amount = float32(spec.HP / spec.MaximumHP)
	}
	track := rect{bounds.x + 18*s, bounds.y + bounds.h + 10*s, bounds.w - 36*s, 6 * s}
	a.fillPill(screen, track, theme.CanvasRaised)
	if amount > 0 {
		a.fillPill(screen, rect{track.x, track.y, max(track.h, track.w*amount), track.h}, tone)
	}
	if spec.Detail != "" {
		a.labelRoleCentered(screen, spec.Detail, rect{bounds.x - 40*s, track.y + 11*s, bounds.w + 80*s, 24 * s}, typeCaption, theme.TextMuted)
	}
}

func (a *App) drawDestinationChip(screen *ebiten.Image, bounds rect, label, detail string) rect {
	s := max(float32(.75), a.presentationScale)
	a.drawSurface(screen, bounds, surfaceStyle{Fill: theme.SurfaceRaised, Border: theme.BorderQuiet, Radius: theme.RadiusControl, Shadow: true})
	a.drawIcon(screen, rect{bounds.x + 8*s, bounds.y, 32 * s, bounds.h}, iconTarget, theme.Accent)
	a.labelRoleVerticallyCentered(screen, label, rect{bounds.x + 42*s, bounds.y, bounds.w - 128*s, bounds.h}, typeLabel, theme.Text)
	a.labelRoleRightVerticallyCentered(screen, detail, rect{bounds.x + 42*s, bounds.y, bounds.w - 86*s, bounds.h}, typeCaption, theme.TextMuted)
	cancel := rect{bounds.x + bounds.w - 42*s, bounds.y + 3*s, 36 * s, bounds.h - 6*s}
	a.drawIconButton(screen, cancel, iconClose, false, false)
	return cancel
}

func (a *App) drawTransientGain(screen *ebiten.Image, bounds rect, value string, rare bool) {
	tone := choose(rare, theme.Warning, theme.Accent)
	a.drawSurface(screen, bounds, surfaceStyle{Fill: theme.SurfaceRaised, Border: mixColor(theme.BorderQuiet, tone, .5), Radius: bounds.h / 2, Shadow: true})
	a.labelRoleCentered(screen, value, bounds, typeCaption, tone)
}

func (a *App) drawLegacyRadar(screen *ebiten.Image, bounds rect) {
	cx, cy := bounds.x+bounds.w/2, bounds.y+bounds.h/2
	radius := min(bounds.w, bounds.h)/2 - 3
	a.fillCircle(screen, cx, cy, radius, color.RGBA{R: 7, G: 20, B: 28, A: 226}, true)
	a.strokeCircle(screen, cx, cy, radius, 1, theme.BorderQuiet, true)
	a.strokeCircle(screen, cx, cy, radius*.62, 1, theme.BorderQuiet, true)
	a.strokeCircle(screen, cx, cy, radius*.28, 1, theme.BorderQuiet, true)
	a.strokeLine(screen, cx-radius*.78, cy, cx+radius*.78, cy, 1, theme.BorderQuiet, false)
	a.strokeLine(screen, cx, cy-radius*.78, cx, cy+radius*.78, 1, theme.BorderQuiet, false)
	for _, marker := range []struct {
		x, y float32
		c    color.RGBA
	}{{-.42, -.28, theme.TextMuted}, {.31, -.44, theme.TextMuted}, {.48, .18, theme.Accent}, {-.18, .46, theme.Warning}} {
		a.fillCircle(screen, cx+marker.x*radius, cy+marker.y*radius, 3, marker.c, true)
	}
	// Player direction uses a small triangular pointer in the visual center.
	angle := float32(-math.Pi / 2)
	points := [3][2]float32{{cx + float32(math.Cos(float64(angle)))*8, cy + float32(math.Sin(float64(angle)))*8}, {cx - 5, cy + 6}, {cx + 5, cy + 6}}
	var path vector.Path
	path.MoveTo(points[0][0]*float32(a.renderScale), points[0][1]*float32(a.renderScale))
	path.LineTo(points[1][0]*float32(a.renderScale), points[1][1]*float32(a.renderScale))
	path.LineTo(points[2][0]*float32(a.renderScale), points[2][1]*float32(a.renderScale))
	path.Close()
	op := &vector.DrawPathOptions{AntiAlias: true}
	op.ColorScale.ScaleWithColor(theme.Text)
	vector.FillPath(screen, &path, nil, op)
}
