package uiprototype

import (
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// The personal map is the permanent record of an account's journey: fog of
// war clears through exploration, biomes are named regions, and saved
// destinations are the only things a mouse can route to. Nothing here is
// authoritative simulation; the offline scenario supplies the record.

const (
	mapTileSize     = 30
	mapRailWidth    = 288
	biomeVesper     = 0
	biomeEmber      = 1
	biomeSilicate   = 2
	biomeUnexplored = 3
)

var biomeNames = [3]string{"Vesper crystal fields", "Ember shelf", "Silicate belt"}
var biomeTints = [3]color.RGBA{
	{R: 77, G: 211, B: 222, A: 255},
	{R: 231, G: 166, B: 77, A: 255},
	{R: 155, G: 140, B: 255, A: 255},
}

type savedDestination struct {
	Name     string
	Distance string
	X, Y     float32
}

var savedDestinations = []savedDestination{
	{Name: "Ember Drift", Distance: "8,400 GU", X: .68, Y: .62},
	{Name: "Quiet Expanse", Distance: "11,900 GU", X: .22, Y: .24},
	{Name: "Vesper Shelf", Distance: "5,600 GU", X: .52, Y: .78},
}

var personalMarkers = []string{"Rich ferric pocket", "Debris field"}

func mapNoise(i, j, seed int) float64 {
	hash := uint32(i*374761393 + j*668265263 + seed*1274126177)
	hash = (hash ^ (hash >> 13)) * 1274126177
	return float64(hash&(0x7fffffff)) / float64(0x7fffffff)
}

// mapTileState classifies one fog cell. Exploration is permanent, so the
// revealed mask is a pure function of the cell instead of mutable session UI.
func mapTileState(col, row int) (explored bool, biome int) {
	stationCol, stationRow := .78, .16
	playerCol, playerRow := .34, .52
	distance := math.Hypot(float64(col)/16-stationCol, float64(row)/10-stationRow)
	home := math.Hypot(float64(col)/16-playerCol, float64(row)/10-playerRow)
	explored = distance < .34 || home < .3 || mapNoise(col, row, 7) > .52
	if !explored {
		return false, biomeUnexplored
	}
	value := mapNoise(col, row, 13)
	switch {
	case value < .38:
		return true, biomeVesper
	case value < .72:
		return true, biomeEmber
	default:
		return true, biomeSilicate
	}
}

type personalMapLayout struct {
	Panel, Header, Close rect
	Canvas               rect
	Rail                 rect
	Route                rect
	Hint                 rect
}

func personalMapLayoutFor(outsideWidth, outsideHeight int, s float32) personalMapLayout {
	w, h := float32(outsideWidth), float32(outsideHeight)
	panelWidth := min(1020*s, w-72)
	panelHeight := min(650*s, h-72)
	panel := rect{(w - panelWidth) / 2, (h - panelHeight) / 2, panelWidth, panelHeight}
	header := rect{panel.x, panel.y, panel.w, 74 * s}
	closeSize := theme.Components.IconButtonSize * s
	railWidth := min(mapRailWidth*s, panel.w*.36)
	canvas := rect{panel.x + 20*s, header.y + header.h, panel.w - railWidth - 48*s, panel.h - header.h - 88*s}
	rail := rect{canvas.x + canvas.w + 20*s, header.y + header.h, railWidth, canvas.h}
	return personalMapLayout{
		Panel:  panel,
		Header: header,
		Close:  rect{header.x + header.w - closeSize - 14*s, header.y + (header.h-closeSize)/2, closeSize, closeSize},
		Canvas: canvas,
		Rail:   rail,
		Route:  rect{panel.x + panel.w - 234*s - 20*s, panel.y + panel.h - 66*s, 234 * s, 46 * s},
		Hint:   rect{panel.x + 20*s, panel.y + panel.h - 66*s, panel.w - 290*s, 46 * s},
	}
}

func (a *App) drawPersonalMapOverlay(screen *ebiten.Image) {
	s := a.expeditionUIScale()
	layout := personalMapLayoutFor(a.outsideWidth, a.outsideHeight, s)
	a.drawSurfaceDim(screen, 132)
	a.blockUI(layout.Panel)
	a.drawSurface(screen, layout.Panel, panelSurface())

	a.labelRole(screen, "PERSONAL MAP", layout.Header.x+24*s, layout.Header.y+18*s, typeTitle, theme.Text)
	a.labelRole(screen, "Fog clears permanently as you explore", layout.Header.x+24*s, layout.Header.y+46*s, typeCaption, theme.TextMuted)
	a.drawIconButton(screen, layout.Close, iconClose, false, false)
	a.click(layout.Close, func() { a.expeditionOverlay = expeditionOverlayNone })

	a.drawMapCanvas(screen, layout.Canvas, s)
	a.drawMapRail(screen, layout.Rail, s)

	charted, total := a.chartedSectors(layout.Canvas, s)
	a.labelRoleVerticallyCentered(
		screen,
		fmt.Sprintf("%d of %d sectors charted · %d biomes discovered", charted, total, len(biomeNames)),
		layout.Hint, typeCaption, theme.TextMuted,
	)
	disabled := a.expedition.Docked || a.expedition.Returning
	a.drawStyledButton(screen, layout.Route, "ROUTE TO STATION", buttonPrimary, a.pointerState(layout.Route, false, disabled))
	if !disabled {
		a.click(layout.Route, func() {
			a.hasWorldDestination = false
			a.expedition.Returning = true
			a.expedition.RouteLabel = ""
			a.expeditionOverlay = expeditionOverlayNone
		})
	}
}

func (a *App) chartedSectors(canvas rect, s float32) (charted, total int) {
	tileSize := mapTileSize * s
	cols := int(canvas.w / tileSize)
	rows := int(canvas.h / tileSize)
	for col := 0; col < cols; col++ {
		for row := 0; row < rows; row++ {
			total++
			if explored, _ := mapTileState(col, row); explored {
				charted++
			}
		}
	}
	return charted, total
}

func (a *App) drawMapCanvas(screen *ebiten.Image, canvas rect, s float32) {
	a.drawSurface(screen, canvas, surfaceStyle{Fill: theme.CanvasRaised, Border: theme.BorderQuiet, Radius: theme.RadiusCard})
	tileSize := mapTileSize * s
	cols := int(canvas.w / tileSize)
	rows := int(canvas.h / tileSize)
	cellW := canvas.w / float32(cols)
	cellH := canvas.h / float32(rows)
	scale := float32(a.renderScale)

	// Every tile shares three batched paths (fog, revealed base, and one per
	// biome tint), so a full grid costs a handful of GPU draws instead of
	// hundreds of immediate-mode rectangles.
	fog := &vector.Path{}
	base := &vector.Path{}
	var dots [3]*vector.Path
	for i := range dots {
		dots[i] = &vector.Path{}
	}
	appendCell := func(path *vector.Path, col, row int, inset float32) {
		x0 := (canvas.x + float32(col)*cellW + inset) * scale
		y0 := (canvas.y + float32(row)*cellH + inset) * scale
		x1 := (canvas.x + float32(col+1)*cellW - inset) * scale
		y1 := (canvas.y + float32(row+1)*cellH - inset) * scale
		path.MoveTo(x0, y0)
		path.LineTo(x1, y0)
		path.LineTo(x1, y1)
		path.LineTo(x0, y1)
		path.Close()
	}
	for col := 0; col < cols; col++ {
		for row := 0; row < rows; row++ {
			explored, biome := mapTileState(col, row)
			if !explored {
				appendCell(fog, col, row, 2*s)
				continue
			}
			appendCell(base, col, row, 2*s)
			dot := dots[biome]
			cx := (canvas.x + float32(col)*cellW + cellW/2) * scale
			cy := (canvas.y + float32(row)*cellH + cellH/2) * scale
			dot.Arc(cx, cy, 3.2*s*scale, 0, 2*math.Pi, 0)
			dot.Close()
		}
	}
	fillBatched := func(path *vector.Path, clr color.RGBA) {
		op := &vector.DrawPathOptions{AntiAlias: false}
		op.ColorScale.ScaleWithColor(clr)
		vector.FillPath(screen, path, nil, op)
	}
	fillBatched(fog, mixColor(theme.CanvasRaised, theme.Surface, .35))
	fillBatched(base, mixColor(theme.CanvasRaised, theme.SurfaceInteractive, .8))
	for i, dot := range dots {
		tint := biomeTints[i]
		fillBatched(dot, premultipliedRGBA(tint.R, tint.G, tint.B, 150))
	}

	fraction := func(fx, fy float32) [2]float32 {
		return [2]float32{canvas.x + canvas.w*fx, canvas.y + canvas.h*fy}
	}

	if a.expedition.Returning {
		start := fraction(.34, .52)
		end := fraction(.78, .16)
		steps := 14
		for i := 0; i < steps; i += 2 {
			t0 := float32(i) / float32(steps)
			t1 := float32(i+1) / float32(steps)
			x0 := start[0] + (end[0]-start[0])*t0
			y0 := start[1] + (end[1]-start[1])*t0
			x1 := start[0] + (end[0]-start[0])*t1
			y1 := start[1] + (end[1]-start[1])*t1
			a.strokeLine(screen, x0, y0, x1, y1, 2, theme.Accent, true)
		}
	}

	station := fraction(.78, .16)
	a.fillCircle(screen, station[0], station[1], 13*s, premultipliedRGBA(theme.Accent.R, theme.Accent.G, theme.Accent.B, 60), true)
	a.drawIcon(screen, rect{station[0] - 11*s, station[1] - 11*s, 22 * s, 22 * s}, iconStation, theme.Accent)

	for _, destination := range savedDestinations {
		pin := fraction(destination.X, destination.Y)
		pinBounds := rect{pin[0] - 9*s, pin[1] - 12*s, 18 * s, 18 * s}
		a.drawIcon(screen, pinBounds, iconPin, theme.Warning)
	}

	player := fraction(.34, .52)
	playerColor := premultipliedRGBA(theme.Highlight.R, theme.Highlight.G, theme.Highlight.B, 70)
	a.fillCircle(screen, player[0], player[1], 11*s, playerColor, true)
	a.fillCircle(screen, player[0], player[1], 4.5*s, theme.Text, true)
}

func (a *App) drawMapRail(screen *ebiten.Image, rail rect, s float32) {
	padding := 4 * s
	rowGap := 8 * s
	y := rail.y

	a.labelRole(screen, "SAVED DESTINATIONS", rail.x+padding, y, typeCaption, theme.TextMuted)
	y += 24 * s
	for _, destination := range savedDestinations {
		row := rect{rail.x, y, rail.w, 52 * s}
		a.drawMapDestinationRow(screen, row, destination, s)
		target := destination.Name
		a.click(row, func() {
			a.hasWorldDestination = false
			a.expedition.Returning = true
			a.expedition.RouteLabel = target
			a.expeditionOverlay = expeditionOverlayNone
		})
		y += row.h + rowGap
	}

	y += 12 * s
	a.labelRole(screen, "BIOMES", rail.x+padding, y, typeCaption, theme.TextMuted)
	y += 24 * s
	counts := a.biomeSiteCounts()
	for i, name := range biomeNames {
		row := rect{rail.x, y, rail.w, 34 * s}
		a.drawSurface(screen, row, surfaceStyle{Fill: theme.CanvasRaised, Border: theme.BorderQuiet, Radius: theme.RadiusSmall})
		tint := biomeTints[i]
		a.fillCircle(screen, row.x+16*s, row.y+row.h/2, 4.5*s, tint, true)
		a.labelRoleVerticallyCentered(screen, name, rect{row.x + 30*s, row.y, row.w * .62, row.h}, typeCaption, theme.Text)
		siteText := fmt.Sprintf("%d sites", counts[i])
		siteWidth, _ := a.labelRoleMeasure(siteText, typeMono)
		a.labelRoleRightVerticallyCentered(screen, siteText, rect{row.x + row.w - float32(siteWidth) - 10*s, row.y, float32(siteWidth), row.h}, typeMono, theme.TextMuted)
		y += row.h + rowGap
	}

	y += 12 * s
	a.labelRole(screen, "PERSONAL MARKERS", rail.x+padding, y, typeCaption, theme.TextMuted)
	y += 24 * s
	for _, marker := range personalMarkers {
		row := rect{rail.x, y, rail.w, 38 * s}
		a.drawSurface(screen, row, surfaceStyle{Fill: theme.SurfaceInteractive, Border: theme.BorderQuiet, Radius: theme.RadiusSmall})
		a.drawIcon(screen, rect{row.x + 6*s, row.y, row.h, row.h}, iconTarget, theme.Accent)
		a.labelRoleVerticallyCentered(screen, marker, rect{row.x + row.h + 6*s, row.y, row.w - row.h - 12*s, row.h}, typeCaption, theme.Text)
		y += row.h + rowGap
	}
}

// drawMapDestinationRow is the single primitive for every saved destination;
// the icon and both text lines share deliberate insets and never borrow width
// beyond the row's right edge.
func (a *App) drawMapDestinationRow(screen *ebiten.Image, bounds rect, destination savedDestination, s float32) {
	a.drawSurface(screen, bounds, surfaceStyle{Fill: theme.SurfaceInteractive, Border: theme.BorderQuiet, Radius: theme.RadiusControl})
	iconSize := 22 * s
	iconBounds := rect{bounds.x + 12*s, bounds.y + (bounds.h-iconSize)/2, iconSize, iconSize}
	a.drawIcon(screen, iconBounds, iconPin, theme.Warning)

	textX := bounds.x + 46*s
	textWidth := max(float32(0), bounds.x+bounds.w-12*s-textX)
	a.labelRoleVerticallyCentered(screen, destination.Name, rect{textX, bounds.y + 4*s, textWidth, 23 * s}, typeLabel, theme.Text)
	a.labelRoleVerticallyCentered(screen, destination.Distance, rect{textX, bounds.y + 27*s, textWidth, 19 * s}, typeCaption, theme.TextMuted)
}

func (a *App) biomeSiteCounts() [3]int {
	var counts [3]int
	for col := 0; col < 16; col++ {
		for row := 0; row < 10; row++ {
			explored, biome := mapTileState(col, row)
			if explored && biome != biomeUnexplored {
				counts[biome]++
			}
		}
	}
	return counts
}
