package ebitenapp

import (
	"fmt"
	"image/color"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	text "github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	gameclient "github.com/ignoxx/spaceminer/internal/client"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/presentation"
	"github.com/ignoxx/spaceminer/internal/session"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

type hudReadout struct {
	hull, maxHull, energy, maxEnergy float64
	cargo, maxCargo                  uint32
	radiation                        float64
	miningState                      string
}

func (g *game) flightHUDReadout() hudReadout {
	value := hudReadout{miningState: "DRIFT"}
	if g.mining != nil {
		value.hull, value.maxHull = g.mining.Hull, g.mining.MaxHull
		value.energy, value.maxEnergy = g.mining.Energy, g.mining.MaxEnergy
		value.radiation = g.mining.RadiationExposure
		if g.mining.MiningIntent {
			value.miningState = "LASERS ARMED"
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

type flightMetricData struct {
	label, value, detail string
	detailCenter         float32
	fraction, emphasis   float32
	accent               color.RGBA
	pulse                flightMetricPulseFrame
	alert                flightMetricAlertFrame
}

type flightMetricPulse struct {
	lastFraction    float32
	displayFraction float32
	lastFrameAt     float64
	startedAt       float64
	direction       float32
	pulseActive     bool
	initialized     bool
}

type flightMetricPulseFrame struct {
	fraction, phase, strength, direction float32
}

const flightMetricPulseDuration = .64

// flightMetricAlertFrame drives the flash that explains why mining stopped:
// the bar swells in, breathes a few times, and a bright spark orbits it, all
// settling into a soft steady highlight while the condition (cargo full or
// battery empty) still holds.
type flightMetricAlertFrame struct {
	burst  float32 // 0..1 animated flash envelope (attack then decay)
	steady float32 // 0..1 persistent highlight while the condition holds
	pulse  float32 // -1..1 soft brightness breathing during the blink window
	phase  float32 // 0..1 spark position along the arc
}

const (
	flightMetricAlertBurst   = 1.4
	flightMetricAlertBlink   = 1.0
	flightMetricAlertBlinkHz = 4.0
	flightMetricAlertAttack  = .22
	// flightMetricAlertPulseHz is the calm breathing rate the full/empty bar
	// keeps after the initial flash, and the orbit rate of the burst spark.
	flightMetricAlertPulseHz = 1.2
)

func computeFlightMetricAlertFrame(startedAt, now time.Time, steady bool) flightMetricAlertFrame {
	var frame flightMetricAlertFrame
	if steady {
		frame.steady = 1
	}
	if startedAt.IsZero() {
		return frame
	}
	age := max(0, now.Sub(startedAt).Seconds())
	// The phase advances continuously so the bar keeps calmly breathing for as
	// long as the condition holds, not just during the initial flash.
	frame.phase = float32(math.Mod(age*flightMetricAlertPulseHz, 1))
	if age >= flightMetricAlertBurst {
		return frame
	}
	t := float32(age / flightMetricAlertBurst)
	switch {
	case t < flightMetricAlertAttack:
		frame.burst = t / flightMetricAlertAttack
	default:
		p := (t - flightMetricAlertAttack) / (1 - flightMetricAlertAttack)
		frame.burst = 1 - p*p
	}
	if age < flightMetricAlertBlink {
		frame.pulse = float32(math.Cos(age * flightMetricAlertBlinkHz * 2 * math.Pi))
	}
	return frame
}

const (
	// defaultConsoleSupersample renders the whole flight console (radar arcs,
	// minimap, curved labels, status text) at this multiple of native
	// resolution and then downsamples it. Rotated text and small vector work
	// come out sharp instead of pixelated. Debug UI can switch 1/2/3/4.
	defaultConsoleSupersample = 4.0
	defaultCameraLookahead    = 0.05
)

// drawBottomFlightConsole is the quiet flight instrument shown at the bottom
// of the world. The navigation scope is deliberately the only minimap; four
// small metric quadrants wrap around it as a radial instrument instead of a
// dashboard made from side cards.
//
// The whole console is composed at supersampled resolution so the curved
// metric labels and the small status text stay crisp, matching how the station
// panel preserves the ADR-0039 reference-canvas invariant.
func (g *game) drawBottomFlightConsole(screen *ebiten.Image, l flightConsoleLayout, p uiPalette, now time.Time, position movement.Point, biome session.BiomeDefinition) {
	ss := max(1.0, g.consoleSupersample)
	width := int(math.Ceil(float64(l.Bounds.width) * ss))
	height := int(math.Ceil(float64(l.Bounds.height) * ss))
	if g.consoleSurface == nil || g.consoleSurface.Bounds().Dx() != width || g.consoleSurface.Bounds().Dy() != height {
		g.consoleSurface = ebiten.NewImage(width, height)
	}
	g.consoleSurface.Clear()
	// The console is composed in its own local coordinates (origin at the
	// console's top-left) so content lands inside the surface; the minimap
	// rect is first made relative to the console bounds, then supersampled.
	scaled := flightConsoleLayout{
		Bounds: rectangle{width: l.Bounds.width * float32(ss), height: l.Bounds.height * float32(ss)},
		Minimap: rectangle{
			x:      (l.Minimap.x - l.Bounds.x) * float32(ss),
			y:      (l.Minimap.y - l.Bounds.y) * float32(ss),
			width:  l.Minimap.width * float32(ss),
			height: l.Minimap.height * float32(ss),
		},
	}
	g.drawBottomFlightConsoleInto(g.consoleSurface, scaled, p, now, position, biome, ss)
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(1/ss, 1/ss)
	op.GeoM.Translate(math.Round(float64(l.Bounds.x)), math.Round(float64(l.Bounds.y)))
	screen.DrawImage(g.consoleSurface, op)
}

func (g *game) drawBottomFlightConsoleInto(screen *ebiten.Image, l flightConsoleLayout, p uiPalette, now time.Time, position movement.Point, biome session.BiomeDefinition, ss float64) {
	readout := g.flightHUDReadout()
	s := ss * responsiveTextScale(g.settings.TextScale, l.Bounds.width, 840)
	cx := l.Minimap.x + l.Minimap.width/2
	cy := l.Minimap.y + l.Minimap.height/2
	plotRadius := min(l.Minimap.width, l.Minimap.height) * .41
	metricRadius := plotRadius + 14*float32(s)

	hullFraction := hudFraction(readout.hull, readout.maxHull)
	energyFraction := hudFraction(readout.energy, readout.maxEnergy)
	cargoFraction := hudFraction(float64(readout.cargo), float64(readout.maxCargo))
	radiationResistance := max(g.shipRadiationResistance(), 1)
	radiationFraction := hudFraction(readout.radiation, radiationResistance)
	creditsDetail := ""
	if g.station != nil && g.station.Docked {
		creditsDetail = fmt.Sprintf("%d CR", g.credits)
	}
	metrics := [4]flightMetricData{
		{label: "HULL", value: formatHUDValue(readout.hull, readout.maxHull), fraction: hullFraction, emphasis: 1 - hullFraction, accent: p.amber},
		{label: "ENERGY", value: formatHUDValue(readout.energy, readout.maxEnergy), fraction: energyFraction, emphasis: 1 - energyFraction, accent: p.cyan},
		{label: "RADIATION", value: formatHUDValue(readout.radiation, radiationResistance), fraction: radiationFraction, emphasis: radiationFraction, accent: p.magenta},
		{label: "CARGO", value: fmt.Sprintf("%d / %d CU", readout.cargo, readout.maxCargo), detail: creditsDetail, detailCenter: .90, fraction: cargoFraction, emphasis: cargoFraction, accent: p.cargo},
	}
	angles := [4][2]float32{
		{float32(math.Pi), float32(math.Pi * 1.5)},
		{float32(-math.Pi / 2), 0},
		{float32(math.Pi / 2), float32(math.Pi)},
		{0, float32(math.Pi / 2)},
	}
	gaps := [4]float32{.09, .09, .25, .25}
	centers := [4]float32{
		float32(math.Pi * 1.25), float32(-math.Pi * .25),
		float32(math.Pi * .75), .70,
	}
	values := [4]float32{hullFraction, energyFraction, radiationFraction, cargoFraction}
	pulses := g.flightMetricPulseFrames(values)
	cargoAlert := computeFlightMetricAlertFrame(g.cargoAlertAt, now, readout.maxCargo > 0 && readout.cargo >= readout.maxCargo)
	energyAlert := computeFlightMetricAlertFrame(g.energyAlertAt, now, readout.maxEnergy > 0 && readout.energy <= 0)
	for i := range metrics {
		metrics[i].pulse = pulses[i]
		metrics[i].fraction = pulses[i].fraction
		if i < 2 {
			metrics[i].emphasis = 1 - pulses[i].fraction
		} else {
			metrics[i].emphasis = pulses[i].fraction
		}
	}
	metrics[1].alert = energyAlert
	metrics[3].alert = cargoAlert
	g.drawMinimap(screen, l.Minimap, p, position, ss)
	// The scope is the base layer; the four metric arcs sit above it so their
	// semantic colors cannot be washed out by the cyan navigation ring.
	for i, metric := range metrics {
		drawFlightMetricArc(screen, cx, cy, metricRadius, angles[i][0], angles[i][1], gaps[i], metric.fraction, metric.emphasis, metric.accent, metric.pulse, metric.alert, float32(s))
		drawCurvedMetricPair(screen, cx, cy, metricRadius+10*float32(s), centers[i], metric, s)
	}
	// The console keeps only the persistent flight and mining state. Event
	// feedback (loot gains, cargo full, blocked attempts) lives in the world
	// next to the action, so the scope stays calm instead of flashing banners.
	status := readout.miningState
	statusColor := p.cyan
	if readout.maxEnergy > 0 && readout.energy <= 0 {
		status, statusColor = "RECHARGING", p.amber
	}
	statusLabel := elide(status, 28)
	statusScale := fitUITextScale(statusLabel, .8*s, float64(l.Minimap.width*.8))
	statusWidth, statusHeight := measureText(statusLabel, statusScale)
	// The readout sits in the gap below the arc ring, clear of the radiation
	// and cargo bars, as part of the radial instrument rather than a box.
	statusY := cy + plotRadius + float32(20*s)
	breath := 0.5 + 0.5*math.Sin(g.effectTime*4)
	dot := statusColor
	dot.A = uint8(120 + 120*breath)
	dotX := float32(cx) - float32(statusWidth)/2 - float32(9*s)
	dotY := statusY + float32(statusHeight)/2
	vector.FillCircle(screen, dotX, dotY, float32(3.5*s), dot, true)
	drawText(screen, statusLabel, float64(cx)-statusWidth/2, float64(statusY), statusScale, statusColor)
}

func formatHUDValue(value, maximum float64) string {
	if maximum <= 0 {
		return "-- / --"
	}
	return fmt.Sprintf("%.0f / %.0f", value, maximum)
}

func drawFlightMetricArc(screen *ebiten.Image, cx, cy, radius, start, end, gap, fraction, emphasis float32, accent color.RGBA, pulse flightMetricPulseFrame, alert flightMetricAlertFrame, scale float32) {
	fraction = max(0, min(1, fraction))
	emphasis = max(0, min(1, emphasis))
	track := metricTrackColor(accent)
	trackWidth := 5.6 * scale * (1 + .10*emphasis)
	trackStart, trackEnd := start+gap, end-gap
	// The alert animates in and breathes instead of popping: the active bar
	// grows and pulses in brightness, and a bright spark orbits the arc. No
	// thick halo is drawn, so the glow never covers the status text below.
	alerting := alert.burst > .005 || alert.steady > .005
	barPulse := float32(1)
	barGrowth := float32(0)
	calm := float32(0)
	if alerting {
		// calm is a 0..1 slow sine. While full/empty the bar visibly breathes:
		// it swells and dims between a resting and an emphasized state instead
		// of sitting still, so the reason mining stopped stays obvious.
		calm = float32(.5 + .5*math.Sin(2*math.Pi*float64(alert.phase)))
		barPulse = 1 + .5*alert.burst
		barGrowth = .6 * alert.burst
		if alert.steady > .005 {
			barPulse *= .55 + .65*calm
			barGrowth += (.25 + .35*calm) * alert.steady
		}
	}
	strokeArc(screen, cx, cy, radius, trackStart, trackEnd, trackWidth, track)
	pulseAngle := trackStart
	if pulse.strength > .001 {
		travel := pulse.phase
		if pulse.direction < 0 {
			travel = 1 - travel
		}
		pulseAngle = trackStart + (trackEnd-trackStart)*travel
		pulseGlow := accent
		pulseGlow.A = uint8(44 + 54*pulse.strength)
		pulseWindow := (.10 + .035*pulse.strength) * (trackEnd - trackStart)
		pulseStart := max(trackStart, pulseAngle-pulseWindow)
		pulseEnd := min(trackEnd, pulseAngle+pulseWindow)
		strokeArc(screen, cx, cy, radius, pulseStart, pulseEnd, trackWidth+1.7*scale*pulse.strength, pulseGlow)
	}
	if fraction > .001 {
		active := accent
		active.A = uint8(min(255, (210+45*emphasis)*barPulse))
		activeEnd := trackStart + (trackEnd-trackStart)*fraction
		activeWidth := (3.5 * scale * (1 + .20*emphasis + .08*pulse.strength)) * (1 + barGrowth)
		strokeArc(screen, cx, cy, radius, trackStart, activeEnd, activeWidth, active)
	}
	if pulse.strength > .001 {
		pulseX := cx + radius*float32(math.Cos(float64(pulseAngle)))
		pulseY := cy + radius*float32(math.Sin(float64(pulseAngle)))
		pulseColor := accent
		pulseColor.A = uint8(170 + 58*pulse.strength)
		vector.FillCircle(screen, pulseX, pulseY, (1.9+1.4*pulse.strength)*scale, pulseColor, true)
	}
	if alert.burst > .005 {
		sparkAngle := trackStart + (trackEnd-trackStart)*alert.phase
		sparkX := cx + radius*float32(math.Cos(float64(sparkAngle)))
		sparkY := cy + radius*float32(math.Sin(float64(sparkAngle)))
		spark := accent
		spark.A = uint8(255 * alert.burst)
		vector.FillCircle(screen, sparkX, sparkY, (2.2+1.6*alert.burst)*scale, spark, true)
	}
	if alert.steady > .005 && fraction >= .999 {
		// Full gauge: a bright rounded cap at the leading end marks the bar as
		// complete, so a full hold reads as finished at a glance. It breathes
		// in time with the calm steady pulse.
		cap := accent
		cap.A = uint8(150 + 105*calm)
		capX := cx + radius*float32(math.Cos(float64(trackEnd)))
		capY := cy + radius*float32(math.Sin(float64(trackEnd)))
		vector.FillCircle(screen, capX, capY, (2.0+1.3*calm)*scale, cap, true)
	}
}

func metricTrackColor(accent color.RGBA) color.RGBA {
	return color.RGBA{
		R: uint8(float32(accent.R) * .16), G: uint8(float32(accent.G) * .16), B: uint8(float32(accent.B) * .16), A: 228,
	}
}

func (g *game) flightMetricPulseFrames(values [4]float32) [4]flightMetricPulseFrame {
	var frames [4]flightMetricPulseFrame
	for i, value := range values {
		state := &g.flightMetricPulses[i]
		if !state.initialized {
			state.lastFraction = value
			state.displayFraction = value
			state.lastFrameAt = g.effectTime
			state.initialized = true
			frames[i].fraction = value
			continue
		}
		if math.Abs(float64(value-state.lastFraction)) > .001 {
			state.direction = 1
			if value < state.lastFraction {
				state.direction = -1
			}
			state.lastFraction = value
			if !state.pulseActive {
				state.startedAt = g.effectTime
				state.pulseActive = true
			}
		}
		deltaTime := g.effectTime - state.lastFrameAt
		if deltaTime > 0 {
			response := float32(1 - math.Exp(-deltaTime*12))
			state.displayFraction += (state.lastFraction - state.displayFraction) * response
		}
		state.lastFrameAt = g.effectTime
		if state.pulseActive {
			age := g.effectTime - state.startedAt
			if age < 0 || age >= flightMetricPulseDuration {
				state.pulseActive = false
			} else {
				phase := float32(age / flightMetricPulseDuration)
				strength := 1 - phase
				strength *= strength
				frames[i] = flightMetricPulseFrame{fraction: state.displayFraction, phase: phase, strength: strength, direction: state.direction}
				continue
			}
		}
		frames[i].fraction = state.displayFraction
	}
	return frames
}

func strokeArc(screen *ebiten.Image, cx, cy, radius, start, end, width float32, clr color.RGBA) {
	if end <= start {
		return
	}
	path := &vector.Path{}
	path.MoveTo(cx+radius*float32(math.Cos(float64(start))), cy+radius*float32(math.Sin(float64(start))))
	path.Arc(cx, cy, radius, start, end, vector.Clockwise)
	options := &vector.DrawPathOptions{AntiAlias: true}
	options.ColorScale.ScaleWithColor(clr)
	// Rounded caps give the bar smooth, domed ends instead of hard cutoffs.
	vector.StrokePath(screen, path, &vector.StrokeOptions{Width: width, LineCap: vector.LineCapRound}, options)
}

func drawCurvedMetricPair(screen *ebiten.Image, cx, cy, radius, centerAngle float32, metric flightMetricData, scale float64) {
	// The label and value sizes are fixed per role so all four quadrants read
	// identically; only the arcs carry the state-driven emphasis.
	labelScale := .85 * scale
	valueScale := 1.0 * scale
	labelFace := activeFontRuntime.face(labelScale)
	valueFace := activeFontRuntime.face(valueScale)
	labelWidth, _ := text.Measure(metric.label, labelFace, 0)
	valueWidth, _ := text.Measure(metric.value, valueFace, 0)
	gapWidth, _ := text.Measure("  ", labelFace, 0)
	totalAngle := (labelWidth + gapWidth + valueWidth) / float64(radius)
	direction := curvedTextDirection(centerAngle)
	startAngle := float64(centerAngle) - direction*totalAngle/2
	drawCurvedTextRun(screen, metric.label, cx, cy, radius, startAngle, direction, labelScale, metric.accent)
	startAngle += direction * (labelWidth + gapWidth) / float64(radius)
	valueColor := color.RGBA{R: 224, G: 242, B: 246, A: 255}
	if alert := metric.alert; alert.burst > .005 {
		// The value text breathes between accent and a dim whisper while the
		// flash runs, so the alert reads as motion rather than a hard blink.
		strength := .55 + .45*alert.pulse
		valueColor = metric.accent
		valueColor.A = uint8(90 + 165*strength)
	} else if alert.steady > .005 {
		// While full/empty, the value stays in its accent color and breathes
		// strongly in time with the bar so it stays readable from a glance.
		calm := float32(.5 + .5*math.Sin(2*math.Pi*float64(alert.phase)))
		valueColor = metric.accent
		valueColor.A = uint8(120 + 135*calm)
	}
	drawCurvedTextRun(screen, metric.value, cx, cy, radius, startAngle, direction, valueScale, valueColor)
	if metric.detail != "" {
		detailCenter := centerAngle
		if metric.detailCenter != 0 {
			detailCenter = metric.detailCenter
		}
		drawCurvedText(screen, elide(metric.detail, 18), cx, cy, radius+12*float32(scale), detailCenter, .75*scale, color.RGBA{R: 125, G: 158, B: 173, A: 255})
	}
}

func curvedTextDirection(centerAngle float32) float64 {
	if math.Sin(float64(centerAngle)) > 0 {
		return -1
	}
	return 1
}

func drawCurvedText(screen *ebiten.Image, value string, cx, cy, radius, centerAngle float32, scale float64, clr color.RGBA) {
	face := activeFontRuntime.face(scale)
	width, _ := text.Measure(value, face, 0)
	direction := curvedTextDirection(centerAngle)
	startAngle := float64(centerAngle) - direction*width/(2*float64(radius))
	drawCurvedTextRun(screen, value, cx, cy, radius, startAngle, direction, scale, clr)
}

func drawCurvedTextRun(screen *ebiten.Image, value string, cx, cy, radius float32, startAngle, direction, scale float64, clr color.RGBA) {
	face := activeFontRuntime.face(scale)
	angle := startAngle
	for _, runeValue := range []rune(value) {
		glyph := string(runeValue)
		width, height := text.Measure(glyph, face, 0)
		if width <= 0 {
			continue
		}
		center := angle + direction*width/(2*float64(radius))
		x := float64(cx) + math.Cos(center)*float64(radius)
		y := float64(cy) + math.Sin(center)*float64(radius)
		tangent := center + direction*math.Pi/2
		op := &text.DrawOptions{}
		op.ColorScale.ScaleWithColor(clr)
		op.GeoM.Translate(-width/2, -height/2)
		op.GeoM.Rotate(tangent)
		op.GeoM.Translate(x, y)
		text.Draw(screen, glyph, face, op)
		angle += direction * width / float64(radius)
	}
}

func lootFeedbackText(update *spaceminerpb.LootUpdate) string {
	if update == nil || len(update.Extracted) == 0 {
		return ""
	}
	items := append([]*spaceminerpb.CargoItem(nil), update.Extracted...)
	sort.Slice(items, func(i, j int) bool { return items[i].ResourceId < items[j].ResourceId })
	parts := make([]string, 0, len(items))
	for _, item := range items {
		if item != nil {
			parts = append(parts, fmt.Sprintf("+%d %s", item.Quantity, strings.ToUpper(item.ResourceId)))
		}
	}
	return "LOOT  " + strings.Join(parts, "  ·  ")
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
	sprite := activeTextSprites.get(value, activeFontRuntime, scale)
	return float64(sprite.Bounds().Dx()) / textSupersample, float64(sprite.Bounds().Dy()) / textSupersample
}

func measureTextWidth(value string, scale float64) float64 {
	width, _ := measureText(value, scale)
	return width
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

func (g *game) drawMinimap(screen *ebiten.Image, r rectangle, p uiPalette, player movement.Point, ss float64) {
	cx, cy := r.x+r.width/2, r.y+r.height/2
	plotRadius := min(r.width, r.height) * .41
	glass := p.panel
	glass.A = 142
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
	station := movement.Point{X: g.content.world.StationX, Y: g.content.world.StationY}
	plot(station, 6, p.cyan, true)
	if _, _, visible := project(station); !visible {
		drawMinimapDirection(screen, cx, cy, plotRadius-13, station, player, p.cyan)
	}
	if g.travel.ActiveAutopilot != nil {
		if x, y, visible := project(*g.travel.ActiveAutopilot); visible {
			drawWaypointIcon(screen, presentation.Point{X: x, Y: y}, 7, p.cyan, true)
		} else {
			drawMinimapDirection(screen, cx, cy, plotRadius-13, *g.travel.ActiveAutopilot, player, p.cyan)
		}
	} else if g.travel.OrdinaryDestination != nil {
		if x, y, visible := project(*g.travel.OrdinaryDestination); visible {
			drawWaypointIcon(screen, presentation.Point{X: x, Y: y}, 7, p.amber, false)
		} else {
			drawMinimapDirection(screen, cx, cy, plotRadius-13, *g.travel.OrdinaryDestination, player, p.amber)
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
	drawTextCentered(screen, "850 GU", float64(cx), float64(cy-plotRadius+9*float32(ss)), .52*ss*responsiveTextScale(g.settings.TextScale, r.width, 300), p.muted)
	if g.settings.ColorblindIndicators {
		legendScale := ss * .9 * responsiveTextScale(g.settings.TextScale, r.width, 300)
		lines := minimapLegendLines(true, r.width-18, legendScale)
		for i, line := range lines {
			drawTextCentered(screen, line, float64(cx), float64(r.y+r.height-10-float32(len(lines)-1-i)*13*float32(ss)), legendScale, p.text)
		}
	}
}

func drawMinimapDirection(screen *ebiten.Image, cx, cy, radius float32, target, player movement.Point, clr color.RGBA) {
	dx, dy := target.X-player.X, target.Y-player.Y
	length := math.Hypot(dx, dy)
	if length <= 1e-6 {
		return
	}
	ux, uy := float32(dx/length), float32(dy/length)
	tipX, tipY := cx+ux*radius, cy+uy*radius
	baseX, baseY := tipX-ux*12, tipY-uy*12
	vector.StrokeLine(screen, cx, cy, baseX, baseY, 1.5, clr, true)
	vector.StrokeLine(screen, tipX, tipY, baseX-uy*6, baseY+ux*6, 2, clr, true)
	vector.StrokeLine(screen, tipX, tipY, baseX+uy*6, baseY-ux*6, 2, clr, true)
}
