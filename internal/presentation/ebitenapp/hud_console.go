package ebitenapp

import (
	"fmt"
	"image/color"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	text "github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	gameclient "github.com/ignoxx/spaceminer/internal/client"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/presentation"
	"github.com/ignoxx/spaceminer/internal/session"
)

type hudReadout struct {
	hull, maxHull, energy, maxEnergy float64
	cargo, maxCargo                  uint32
	radiation                        float64
	target, targetHP, miningState    string
}

func (g *game) flightHUDReadout() hudReadout {
	value := hudReadout{target: "NO TARGET", miningState: "DRIFT"}
	if g.mining != nil {
		value.hull, value.maxHull = g.mining.Hull, g.mining.MaxHull
		value.energy, value.maxEnergy = g.mining.Energy, g.mining.MaxEnergy
		value.radiation = g.mining.RadiationExposure
		if g.mining.TargetAsteroidId != "" {
			value.target = g.mining.TargetAsteroidId
			if asteroid, ok := g.asteroids[value.target]; ok {
				value.targetHP = fmt.Sprintf("%d/%d", asteroid.state.RemainingHp, asteroid.state.MaxHp)
			}
		}
		if g.mining.MiningIntent {
			value.miningState = "MINING ARMED"
		}
		if g.mining.MiningActive {
			value.miningState = "CUTTING"
		}
	}
	if g.cargo != nil {
		value.cargo, value.maxCargo = g.cargo.Used, g.cargo.Capacity
	}
	return value
}

func hudFraction(value, maximum float64) float32 {
	if maximum <= 0 {
		return 0
	}
	return float32(max(0, min(1, value/maximum)))
}

// drawStatus composes the essential flight state around the central radar.
// It deliberately has no rectangular outer panel: the silhouette reads as
// one ship instrument while leaving space visible between its parts.
func (g *game) drawStatus(screen *ebiten.Image, r rectangle, p uiPalette, position movement.Point, biome session.BiomeDefinition) {
	readout := g.flightHUDReadout()
	radarDiameter := min(r.height-24, r.width*.36)
	cx := r.x + r.width/2
	cy := r.y + 8 + radarDiameter/2
	radarRadius := radarDiameter / 2
	innerGap := radarRadius * .77
	s := responsiveTextScale(g.settings.TextScale, r.width, 900)

	glass := p.panel
	glass.A = 205
	left := []presentation.Point{
		{X: r.x + 5, Y: cy - 72},
		{X: cx - innerGap - 28, Y: cy - 103},
		{X: cx - innerGap + 2, Y: cy + 90},
		{X: r.x + 36, Y: cy + 70},
	}
	right := []presentation.Point{
		{X: r.x + r.width - 5, Y: cy - 72},
		{X: cx + innerGap + 28, Y: cy - 103},
		{X: cx + innerGap - 2, Y: cy + 90},
		{X: r.x + r.width - 36, Y: cy + 70},
	}
	fillHUDPolygon(screen, left, glass, p.cyanSoft)
	fillHUDPolygon(screen, right, glass, p.cyanSoft)

	// A thin eyebrow ties biome, target, and radar into one silhouette without
	// obscuring the world above it.
	eyebrow := rectangle{x: cx - radarRadius*.72, y: r.y, width: radarRadius * 1.44, height: 34}
	vector.FillRect(screen, eyebrow.x, eyebrow.y, eyebrow.width, eyebrow.height, glass, false)
	vector.StrokeLine(screen, eyebrow.x+8, eyebrow.y+eyebrow.height, eyebrow.x+eyebrow.width-8, eyebrow.y+eyebrow.height, 1, p.cyanSoft, true)
	drawTextCentered(screen, biome.Name, float64(cx), float64(eyebrow.y+4), .82*s, p.cyan)

	hullFraction := hudFraction(readout.hull, readout.maxHull)
	energyFraction := hudFraction(readout.energy, readout.maxEnergy)
	cargoFraction := hudFraction(float64(readout.cargo), float64(readout.maxCargo))
	drawSegmentedArc(screen, cx, cy, radarRadius+6, 2.33, 3.95, 13, 7, hullFraction, p.amber, p.cyanSoft)
	drawSegmentedArc(screen, cx, cy, radarRadius+6, -0.81, 0.81, 13, 7, energyFraction, p.cyan, p.cyanSoft)

	leftX := r.x + 28
	rightX := r.x + r.width - 28
	drawReadout(screen, leftX, cy-50, "HULL", readout.hull, readout.maxHull, p.amber, false, s)
	drawReadout(screen, rightX, cy-50, "ENERGY", readout.energy, readout.maxEnergy, p.cyan, true, s)
	drawText(screen, radiationStatus(position, g.content.world, readout.radiation, g.shipRadiationResistance()), float64(leftX), float64(cy+23), .58*s, p.muted)
	drawTextRight(screen, fmt.Sprintf("%d CR", g.credits), float64(rightX), float64(cy+23), .68*s, p.text)

	bridgeWidth := radarDiameter * .78
	bridge := rectangle{x: cx - bridgeWidth/2, y: r.y + r.height - 41, width: bridgeWidth, height: 33}
	drawCargoBridge(screen, bridge, cargoFraction, readout.cargo, readout.maxCargo, p, s)

	target := readout.target
	if readout.targetHP != "" {
		target += "  " + readout.targetHP
	}
	targetY := bridge.y - 24
	drawTextCentered(screen, target, float64(cx), float64(targetY), .72*s, p.text)
	drawTextCentered(screen, readout.miningState, float64(cx), float64(targetY+17), .58*s, p.cyan)
	if g.miningRejection != "" {
		drawTextCentered(screen, "BLOCKED  "+g.miningRejection, float64(cx), float64(r.y+r.height-7), .56*s, p.amber)
	}
}

func (g *game) shipRadiationResistance() float64 {
	ship, _ := g.ship(g.currentShipID)
	return ship.RadiationResistance
}

func drawReadout(screen *ebiten.Image, x, y float32, label string, value, maximum float64, accent color.RGBA, alignRight bool, scale float64) {
	number := "--/--"
	if maximum > 0 {
		number = fmt.Sprintf("%.0f/%.0f", value, maximum)
	}
	if alignRight {
		drawTextRight(screen, label, float64(x), float64(y), .64*scale, accent)
		drawTextRight(screen, number, float64(x), float64(y+22), 1.03*scale, color.RGBA{R: 224, G: 242, B: 246, A: 255})
		return
	}
	drawText(screen, label, float64(x), float64(y), .64*scale, accent)
	drawText(screen, number, float64(x), float64(y+22), 1.03*scale, color.RGBA{R: 224, G: 242, B: 246, A: 255})
}

func drawTextRight(screen *ebiten.Image, value string, right, y, scale float64, clr color.RGBA) {
	width, _ := measureText(value, scale)
	drawText(screen, value, right-width, y, scale, clr)
}

func measureText(value string, scale float64) (float64, float64) {
	return text.Measure(value, activeFontRuntime.face(scale), 0)
}

func fillHUDPolygon(screen *ebiten.Image, points []presentation.Point, fill, stroke color.RGBA) {
	if len(points) < 3 {
		return
	}
	path := &vector.Path{}
	path.MoveTo(points[0].X, points[0].Y)
	for _, point := range points[1:] {
		path.LineTo(point.X, point.Y)
	}
	path.Close()
	fillOptions := &vector.DrawPathOptions{AntiAlias: true}
	fillOptions.ColorScale.ScaleWithColor(fill)
	vector.FillPath(screen, path, nil, fillOptions)
	strokeOptions := &vector.DrawPathOptions{AntiAlias: true}
	strokeOptions.ColorScale.ScaleWithColor(stroke)
	vector.StrokePath(screen, path, &vector.StrokeOptions{Width: 1.2, LineJoin: vector.LineJoinBevel}, strokeOptions)
}

func drawSegmentedArc(screen *ebiten.Image, cx, cy, radius, start, end float32, segments int, width float32, fraction float32, fill, empty color.RGBA) {
	fraction = max(0, min(1, fraction))
	span := (end - start) / float32(segments)
	for i := 0; i < segments; i++ {
		gap := span * .18
		a := start + float32(i)*span + gap
		b := start + float32(i+1)*span - gap
		clr := empty
		clr.A = 95
		if float32(i+1)/float32(segments) <= fraction+.001 {
			clr = fill
		}
		path := &vector.Path{}
		path.MoveTo(cx+radius*float32(math.Cos(float64(a))), cy+radius*float32(math.Sin(float64(a))))
		path.Arc(cx, cy, radius, a, b, vector.Clockwise)
		options := &vector.DrawPathOptions{AntiAlias: true}
		options.ColorScale.ScaleWithColor(clr)
		vector.StrokePath(screen, path, &vector.StrokeOptions{Width: width, LineCap: vector.LineCapButt}, options)
	}
}

func drawCargoBridge(screen *ebiten.Image, r rectangle, fraction float32, used, capacity uint32, p uiPalette, scale float64) {
	back := p.panel
	back.A = 235
	vector.FillRect(screen, r.x, r.y, r.width, r.height, back, false)
	vector.StrokeLine(screen, r.x, r.y, r.x+12, r.y+r.height, 1, p.cyanSoft, true)
	vector.StrokeLine(screen, r.x+r.width, r.y, r.x+r.width-12, r.y+r.height, 1, p.cyanSoft, true)
	inset := float32(5)
	vector.FillRect(screen, r.x+inset, r.y+r.height-5, (r.width-inset*2)*fraction, 2, p.amber, false)
	drawText(screen, "CARGO", float64(r.x+18), float64(r.y+7), .58*scale, p.amber)
	drawTextRight(screen, fmt.Sprintf("%d/%d", used, capacity), float64(r.x+r.width-18), float64(r.y+5), .77*scale, p.text)
}

func (g *game) drawMinimap(screen *ebiten.Image, r rectangle, p uiPalette, player movement.Point) {
	cx, cy := r.x+r.width/2, r.y+r.height/2
	plotRadius := min(r.width, r.height) * .41
	glass := p.panel
	glass.A = 188
	vector.FillCircle(screen, cx, cy, plotRadius+7, glass, true)
	vector.StrokeCircle(screen, cx, cy, plotRadius+7, 2, p.cyanSoft, true)
	vector.StrokeCircle(screen, cx, cy, plotRadius, 1.2, p.cyan, true)
	vector.StrokeCircle(screen, cx, cy, plotRadius*.5, .8, p.cyanSoft, true)
	for i := 0; i < 24; i++ {
		angle := float64(i) * math.Pi * 2 / 24
		outer := plotRadius + 2
		inner := plotRadius - 3
		if i%3 == 0 {
			inner -= 4
		}
		vector.StrokeLine(screen,
			cx+inner*float32(math.Cos(angle)), cy+inner*float32(math.Sin(angle)),
			cx+outer*float32(math.Cos(angle)), cy+outer*float32(math.Sin(angle)),
			1, p.cyanSoft, true,
		)
	}
	vector.StrokeLine(screen, cx-plotRadius, cy, cx+plotRadius, cy, .7, p.cyanSoft, true)
	vector.StrokeLine(screen, cx, cy-plotRadius, cx, cy+plotRadius, .7, p.cyanSoft, true)
	vector.FillCircle(screen, cx, cy, 6, p.cyan, true)
	vector.StrokeLine(screen, cx-10, cy, cx+10, cy, 2, p.text, true)

	const radius = 850.0
	project := func(point movement.Point) (float32, float32, bool) {
		dx, dy := point.X-player.X, point.Y-player.Y
		if math.Hypot(dx, dy) > radius {
			return 0, 0, false
		}
		return cx + float32(dx/radius)*plotRadius, cy + float32(dy/radius)*plotRadius, true
	}
	plot := func(point movement.Point, size float32, clr color.RGBA, square bool) {
		x, y, visible := project(point)
		if !visible {
			return
		}
		if square {
			vector.StrokeRect(screen, x-size, y-size, size*2, size*2, 2, clr, true)
			return
		}
		vector.FillCircle(screen, x, y, size, clr, true)
	}
	for _, asteroid := range g.asteroids {
		x, y, visible := project(gameclient.PredictedAsteroidPosition(asteroid.state, asteroid.receivedAt, time.Now()))
		if visible {
			drawMinimapAsteroidMarker(screen, x, y, 3, minimapMarkerForAsteroid(asteroid.state), p)
		}
	}
	for id, flight := range g.flights {
		if id != g.session.Initial.World.PlayerShipID {
			plot(flight.State.Position, 4, p.text, false)
		}
	}
	plot(movement.Point{X: g.content.world.StationX, Y: g.content.world.StationY}, 6, p.cyan, true)
	if g.travel.ActiveAutopilot != nil {
		if x, y, visible := project(*g.travel.ActiveAutopilot); visible {
			drawWaypointIcon(screen, presentation.Point{X: x, Y: y}, 7, p.cyan, true)
		}
	} else if g.travel.OrdinaryDestination != nil {
		if x, y, visible := project(*g.travel.OrdinaryDestination); visible {
			drawWaypointIcon(screen, presentation.Point{X: x, Y: y}, 7, p.amber, false)
		}
	}
	for _, marker := range g.personalMap.Markers {
		if x, y, visible := project(marker.Point); visible {
			drawSavedLocationIcon(screen, x, y, 4, p.text, false)
		}
	}
	for _, destination := range g.personalMap.Destinations {
		if x, y, visible := project(destination.Point); visible {
			drawWaypointIcon(screen, presentation.Point{X: x, Y: y}, 5, p.amber, false)
		}
	}
	drawTextCentered(screen, "850 GU", float64(cx), float64(cy-plotRadius+9), .52*responsiveTextScale(g.settings.TextScale, r.width, 300), p.muted)
}
