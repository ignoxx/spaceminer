package ebitenapp

import (
	"context"
	"fmt"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	gameclient "github.com/ignoxx/spaceminer/internal/client"
	"github.com/ignoxx/spaceminer/internal/movement"
)

type adaptiveTargetLayout struct {
	Marker, Name, Bar, Action rectangle
	Visible                   bool
}

type adaptiveStationAction struct {
	Bounds  rectangle
	Label   string
	Visible bool
}

type adaptiveStationEdgeAction struct {
	Bounds                 rectangle
	DirectionX, DirectionY float32
	Visible, Active        bool
}

type adaptiveChatLayout struct {
	Panel, Close, Composer, Send rectangle
}

func (g *game) adaptiveTextScale() float64 {
	return responsiveTextScale(g.settings.TextScale, float32(g.width), 1280)
}

func (g *game) adaptivePointerState(r rectangle) (hovered, pressed bool) {
	x, y := g.cursorPosition()
	hovered = r.contains(float32(x), float32(y))
	return hovered, hovered && ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
}

func (g *game) drawAdaptiveFlightHUD(screen *ebiten.Image, l interfaceLayout, p uiPalette, now time.Time, player movement.Point) {
	textScale := g.adaptiveTextScale()
	readout := g.flightHUDReadout()
	dockBorder := galleryTheme.BorderQuiet
	drawGallerySurface(screen, l.Flight.Dock, galleryPanelSurface())
	padding := 16 * l.Flight.FlightScale()
	gap := 24 * l.Flight.FlightScale()
	width := (l.Flight.Dock.width - padding*2 - gap) / 2
	energyTone := galleryTheme.Accent
	if readout.maxEnergy > 0 && readout.energy/readout.maxEnergy < .2 {
		energyTone = galleryTheme.Warning
	}
	drawAdaptiveVital(screen, rectangle{x: l.Flight.Dock.x + padding, y: l.Flight.Dock.y + 8*l.Flight.FlightScale(), width: width, height: 42 * l.Flight.FlightScale()}, adaptiveVitalSpec{
		Icon: adaptiveIconEnergy, Label: "ENERGY", Value: fmt.Sprintf("%.0f%%", float64(hudFraction(readout.energy, readout.maxEnergy))*100), Amount: hudFraction(readout.energy, readout.maxEnergy), Tone: energyTone,
	}, p, textScale)
	cargoTone := galleryTheme.Accent
	if readout.maxCargo > 0 && readout.cargo >= readout.maxCargo {
		cargoTone = galleryTheme.Warning
	}
	drawAdaptiveVital(screen, rectangle{x: l.Flight.Dock.x + padding + width + gap, y: l.Flight.Dock.y + 8*l.Flight.FlightScale(), width: width, height: 42 * l.Flight.FlightScale()}, adaptiveVitalSpec{
		Icon: adaptiveIconCargo, Label: "CARGO", Value: fmt.Sprintf("%d / %d CU", readout.cargo, readout.maxCargo), Amount: hudFraction(float64(readout.cargo), float64(readout.maxCargo)), Tone: cargoTone,
	}, p, textScale)

	hullVisible, radiationVisible, radiationResistance := g.adaptiveRiskVisibility(readout)
	if hullVisible || radiationVisible {
		riskStyle := galleryPanelSurface()
		riskStyle.border = adaptiveMix(dockBorder, galleryTheme.Danger, .36)
		drawGallerySurface(screen, l.Flight.Risk, riskStyle)
		count := 0
		if hullVisible {
			count++
		}
		if radiationVisible {
			count++
		}
		riskWidth := (l.Flight.Risk.width - padding*2 - float32(count-1)*gap) / float32(count)
		x := l.Flight.Risk.x + padding
		if hullVisible {
			drawAdaptiveVital(screen, rectangle{x: x, y: l.Flight.Risk.y + 7*l.Flight.FlightScale(), width: riskWidth, height: 42 * l.Flight.FlightScale()}, adaptiveVitalSpec{Icon: adaptiveIconHull, Label: "HULL", Value: fmt.Sprintf("%.0f%%", float64(hudFraction(readout.hull, readout.maxHull))*100), Amount: hudFraction(readout.hull, readout.maxHull), Tone: galleryTheme.Danger, Emphasized: true}, p, textScale)
			x += riskWidth + gap
		}
		if radiationVisible {
			severity := float32(1)
			if radiationResistance > 0 {
				severity = hudFraction(readout.radiation, radiationResistance)
			}
			tone := galleryTheme.Warning
			if readout.radiation > radiationResistance {
				tone = galleryTheme.Danger
			}
			drawAdaptiveVital(screen, rectangle{x: x, y: l.Flight.Risk.y + 7*l.Flight.FlightScale(), width: riskWidth, height: 42 * l.Flight.FlightScale()}, adaptiveVitalSpec{Icon: adaptiveIconRadiation, Label: "RADIATION", Value: adaptiveRadiationValue(readout.radiation, radiationResistance), Amount: severity, Tone: tone, Emphasized: true}, p, textScale)
		}
	}

	g.drawAdaptiveChat(screen, l, p)
	mapHover, mapPressed := g.adaptivePointerState(l.Flight.MapButton)
	settingsHover, settingsPressed := g.adaptivePointerState(l.Flight.SettingsButton)
	drawAdaptiveIconButton(screen, l.Flight.MapButton, adaptiveIconMap, g.worldMapOpen, mapHover, mapPressed, p)
	drawAdaptiveIconButton(screen, l.Flight.SettingsButton, adaptiveIconSettings, g.settingsOpen, settingsHover, settingsPressed, p)

	if g.debugLegacyRadar {
		g.drawLegacyRadar(screen, l.Flight.DebugRadar, p, player, now)
	}
	if g.returningToStation() {
		g.drawAdaptiveReturnChip(screen, l.Flight.ReturnChip, p)
	} else if action := g.adaptiveStationAction(now); action.Visible {
		hover, pressed := g.adaptivePointerState(action.Bounds)
		drawAdaptiveWorldAction(screen, action.Bounds, adaptiveIconStation, action.Label, adaptiveActionPrimary, hover, pressed, p, textScale)
	}
	if edge := g.adaptiveStationEdgeAction(now); edge.Visible {
		hover, pressed := g.adaptivePointerState(edge.Bounds)
		drawAdaptiveStationEdgeIndicator(screen, edge, hover, pressed)
	}
	g.drawAdaptiveTarget(screen, p, now)
}

func adaptiveRadiationValue(exposure, resistance float64) string {
	if resistance <= 0 {
		return "UNSHIELDED"
	}
	return fmt.Sprintf("%.0f / %.0f", exposure, resistance)
}

func (g *game) adaptiveRiskVisibility(readout hudReadout) (hull, radiation bool, resistance float64) {
	hull = readout.maxHull > 0 && readout.hull/readout.maxHull < .7
	resistance = g.shipRadiationResistance()
	radiation = readout.radiation > 0 && (resistance <= 0 || readout.radiation > resistance*.7)
	return hull, radiation, resistance
}

func (l adaptiveFlightLayout) FlightScale() float32 {
	if l.Dock.height <= 0 {
		return 1
	}
	return l.Dock.height / 58
}

func (g *game) adaptiveChatLayout(l interfaceLayout) adaptiveChatLayout {
	panel := l.Flight.ChatCollapsed
	if g.chatExpanded {
		panel = l.Flight.ChatExpanded
	}
	s := l.Flight.FlightScale()
	sendWidth := 88 * s
	if g.settings.TextScale > 1 {
		sendWidth += 60 * s * float32(g.settings.TextScale-1)
	}
	sendWidth = min(sendWidth, 124*s)
	return adaptiveChatLayout{
		Panel:    panel,
		Close:    rectangle{x: panel.x + panel.width - 46*s, y: panel.y + 8*s, width: 38 * s, height: 38 * s},
		Composer: rectangle{x: panel.x + 12*s, y: panel.y + panel.height - 56*s, width: panel.width - sendWidth - 32*s, height: 44 * s},
		Send:     rectangle{x: panel.x + panel.width - sendWidth - 12*s, y: panel.y + panel.height - 56*s, width: sendWidth, height: 44 * s},
	}
}

func (g *game) drawAdaptiveChat(screen *ebiten.Image, l interfaceLayout, p uiPalette) {
	if !panelExpanded(g.settings, "chat") {
		return
	}
	cl := g.adaptiveChatLayout(l)
	s := l.Flight.FlightScale()
	textScale := g.adaptiveTextScale()
	drawGallerySurface(screen, cl.Panel, galleryPanelSurface())
	drawAdaptiveIcon(screen, rectangle{x: cl.Panel.x + 10*s, y: cl.Panel.y + 8*s, width: 28 * s, height: 28 * s}, adaptiveIconChat, galleryTheme.Accent)
	if !g.chatExpanded {
		galleryTextVCenter(screen, "CHAT", rectangle{x: cl.Panel.x + 43*s, y: cl.Panel.y + 8*s, width: 72 * s, height: 28 * s}, galleryCaption, textScale, galleryTheme.TextMuted)
		name, message := "GLOBAL", "No messages yet."
		if len(g.chat) > 0 {
			latest := g.chat[len(g.chat)-1]
			name, message = latest.DisplayName, latest.Text
		}
		galleryTextVCenter(screen, galleryFitText(name, 76*s, galleryCaption, textScale), rectangle{x: cl.Panel.x + 13*s, y: cl.Panel.y + 39*s, width: 76 * s, height: 26 * s}, galleryCaption, textScale, galleryTheme.Accent)
		galleryTextVCenter(screen, galleryFitText(message, cl.Panel.width-104*s, galleryBody, textScale), rectangle{x: cl.Panel.x + 90*s, y: cl.Panel.y + 39*s, width: cl.Panel.width - 104*s, height: 26 * s}, galleryBody, textScale, galleryTheme.Text)
		return
	}
	galleryTextVCenter(screen, "GLOBAL CHAT", rectangle{x: cl.Panel.x + 48*s, y: cl.Panel.y + 9*s, width: 170 * s, height: 30 * s}, galleryLabel, textScale, galleryTheme.Text)
	closeHover, closePressed := g.adaptivePointerState(cl.Close)
	drawAdaptiveIconButton(screen, cl.Close, adaptiveIconClose, false, closeHover, closePressed, p)
	maxRows := 4
	start := max(0, len(g.chat)-maxRows-g.chatScroll)
	end := min(len(g.chat), start+maxRows)
	for i, message := range g.chat[start:end] {
		y := cl.Panel.y + (54+float32(i)*31)*s
		galleryTextVCenter(screen, galleryFitText(message.DisplayName, 66*s, galleryCaption, textScale), rectangle{x: cl.Panel.x + 14*s, y: y, width: 66 * s, height: 25 * s}, galleryCaption, textScale, galleryTheme.Accent)
		galleryTextVCenter(screen, galleryFitText(message.Text, cl.Panel.width-96*s, galleryCaption, textScale), rectangle{x: cl.Panel.x + 82*s, y: y, width: cl.Panel.width - 96*s, height: 25 * s}, galleryCaption, textScale, galleryTheme.Text)
	}
	fieldBorder := galleryTheme.BorderQuiet
	if g.chatTyping {
		fieldBorder = galleryTheme.Accent
	}
	drawGallerySurface(screen, cl.Composer, galleryControlSurface(galleryTheme.SurfaceInteractive, fieldBorder))
	composer := "Share a discovery…"
	composerColor := galleryTheme.TextMuted
	if g.chatTyping || g.chatInput != "" {
		composer = g.chatInput
		composerColor = galleryTheme.Text
		if g.chatTyping {
			composer += "│"
		}
	}
	galleryTextVCenter(screen, galleryFitTextTail(composer, cl.Composer.width-24*s, galleryBody, textScale), rectangle{x: cl.Composer.x + 12*s, y: cl.Composer.y, width: cl.Composer.width - 24*s, height: cl.Composer.height}, galleryBody, textScale, composerColor)
	sendHover, sendPressed := g.adaptivePointerState(cl.Send)
	drawAdaptiveWorldAction(screen, cl.Send, adaptiveIconSend, "SEND", adaptiveActionPrimary, sendHover, sendPressed, p, .88*textScale)
}

func (g *game) adaptiveTargetLayout(now time.Time) adaptiveTargetLayout {
	if g.mining == nil || g.mining.TargetAsteroidId == "" {
		return adaptiveTargetLayout{}
	}
	asteroid, ok := g.asteroids[g.mining.TargetAsteroidId]
	if !ok || asteroid.state == nil {
		return adaptiveTargetLayout{}
	}
	position := gameclient.PredictedAsteroidPosition(asteroid.state, asteroid.receivedAt, now)
	at := g.camera(now).WorldToScreen(position)
	size := asteroidDisplaySize(asteroid.state)
	if !visibleInViewport(at, size+130, g.width, g.height) {
		return adaptiveTargetLayout{}
	}
	s := layoutFor(g.width, g.height, g.settings.UIScale).Flight.FlightScale()
	markerSize := max(size+44*s, 124*s)
	marker := rectangle{x: at.X - markerSize/2, y: at.Y - markerSize/2, width: markerSize, height: markerSize}
	name := rectangle{x: at.X - 90*s, y: marker.y - 36*s, width: 180 * s, height: 30 * s}
	bar := rectangle{x: at.X - 70*s, y: marker.y + marker.height + 12*s, width: 140 * s, height: 34 * s}
	action := rectangle{x: at.X - 94*s, y: bar.y + 42*s, width: 188 * s, height: 48 * s}
	margin := 14 * s
	if action.x < margin {
		action.x = margin
	}
	if action.x+action.width > float32(g.width)-margin {
		action.x = float32(g.width) - margin - action.width
	}
	if action.y+action.height > float32(g.height)-margin {
		action.y = marker.y - action.height - 46*s
	}
	action = g.adaptiveAvoidHUD(action, layoutFor(g.width, g.height, g.settings.UIScale), 12*s)
	return adaptiveTargetLayout{Marker: marker, Name: name, Bar: bar, Action: action, Visible: true}
}

func (g *game) adaptiveTargetStatus(now time.Time, state *gameclient.Flight) (string, color.RGBA) {
	if g.mining != nil {
		if asteroid, ok := g.asteroids[g.mining.TargetAsteroidId]; ok && asteroid.state != nil && asteroid.state.RemainingHp <= 0 {
			return "DEPLETED", galleryTheme.Warning
		}
	}
	if g.cargo != nil && g.cargo.Capacity > 0 && g.cargo.Used >= g.cargo.Capacity {
		return "CARGO FULL", galleryTheme.Warning
	}
	if g.mining != nil && g.mining.Energy <= 0 {
		return "ENERGY EMPTY", galleryTheme.Warning
	}
	if g.mining != nil && g.mining.MiningActive {
		return "MINING", galleryTheme.Accent
	}
	distance := g.adaptiveTargetDistance(now, state)
	if g.mining != nil && g.mining.MiningIntent {
		return fmt.Sprintf("APPROACH TO MINE · %.0f GU", distance), galleryTheme.Warning
	}
	if rangeLimit := g.localMiningRange(); rangeLimit > 0 && distance > rangeLimit {
		return fmt.Sprintf("MOVE CLOSER · %.0f GU", distance), galleryTheme.Warning
	}
	return "READY", galleryTheme.Accent
}

func (g *game) adaptiveTargetDistance(now time.Time, flight *gameclient.Flight) float64 {
	if flight == nil || g.mining == nil {
		return 0
	}
	asteroid, ok := g.asteroids[g.mining.TargetAsteroidId]
	if !ok || asteroid.state == nil {
		return 0
	}
	player := flight.PresentedAt(now).Position
	target := gameclient.PredictedAsteroidPosition(asteroid.state, asteroid.receivedAt, now)
	return math.Hypot(target.X-player.X, target.Y-player.Y)
}

func (g *game) drawAdaptiveTarget(screen *ebiten.Image, p uiPalette, now time.Time) {
	l := g.adaptiveTargetLayout(now)
	if !l.Visible {
		return
	}
	asteroid := g.asteroids[g.mining.TargetAsteroidId].state
	name := strings.TrimSpace(g.content.asteroidFamilies[asteroid.FamilyId])
	if name == "" {
		name = "Asteroid"
	}
	drawGallerySurface(screen, l.Name, gallerySurfaceStyle{fill: galleryTheme.SurfaceRaised, border: galleryTheme.BorderQuiet, radius: 4, shadow: true})
	galleryTextCentered(screen, galleryFitText(name, l.Name.width-18, galleryLabel, g.adaptiveTextScale()), l.Name, galleryLabel, g.adaptiveTextScale(), galleryTheme.Text)
	tone := galleryTheme.Accent
	status, statusTone := g.adaptiveTargetStatus(now, g.flights[g.playerShipID])
	if statusTone.A != 0 {
		tone = statusTone
	}
	corner := 18 * l.FlightScale()
	for _, line := range [][4]float32{
		{l.Marker.x, l.Marker.y + corner, l.Marker.x, l.Marker.y}, {l.Marker.x, l.Marker.y, l.Marker.x + corner, l.Marker.y},
		{l.Marker.x + l.Marker.width - corner, l.Marker.y, l.Marker.x + l.Marker.width, l.Marker.y}, {l.Marker.x + l.Marker.width, l.Marker.y, l.Marker.x + l.Marker.width, l.Marker.y + corner},
		{l.Marker.x, l.Marker.y + l.Marker.height - corner, l.Marker.x, l.Marker.y + l.Marker.height}, {l.Marker.x, l.Marker.y + l.Marker.height, l.Marker.x + corner, l.Marker.y + l.Marker.height},
		{l.Marker.x + l.Marker.width - corner, l.Marker.y + l.Marker.height, l.Marker.x + l.Marker.width, l.Marker.y + l.Marker.height}, {l.Marker.x + l.Marker.width, l.Marker.y + l.Marker.height, l.Marker.x + l.Marker.width, l.Marker.y + l.Marker.height - corner},
	} {
		vector.StrokeLine(screen, line[0], line[1], line[2], line[3], 1.5, tone, true)
	}
	fraction := hudFraction(float64(asteroid.RemainingHp), float64(asteroid.MaxHp))
	drawAdaptivePill(screen, rectangle{x: l.Bar.x, y: l.Bar.y, width: l.Bar.width, height: 5}, galleryTheme.CanvasRaised)
	if fraction > 0 {
		drawAdaptivePill(screen, rectangle{x: l.Bar.x, y: l.Bar.y, width: max(float32(5), l.Bar.width*fraction), height: 5}, tone)
	}
	galleryTextCentered(screen, fmt.Sprintf("%s · %.0f%%", status, float64(fraction)*100), rectangle{x: l.Bar.x - 38, y: l.Bar.y + 8, width: l.Bar.width + 76, height: 24}, galleryCaption, g.adaptiveTextScale(), galleryTheme.TextMuted)
	if !g.adaptiveTargetActionAvailable() {
		return
	}
	label, icon, variant := "MINE", adaptiveIconMine, adaptiveActionPrimary
	if g.mining.MiningIntent {
		label, icon, variant = "STOP MINING", adaptiveIconStop, adaptiveActionWarning
	}
	hover, pressed := g.adaptivePointerState(l.Action)
	drawAdaptiveWorldAction(screen, l.Action, icon, label, variant, hover, pressed, p, g.adaptiveTextScale())
}

func (g *game) adaptiveTargetActionAvailable() bool {
	if g.mining == nil || g.mining.TargetAsteroidId == "" {
		return false
	}
	if g.mining.MiningIntent {
		// Intent can remain armed while activity is paused by range, energy, or
		// cargo. Stop must stay available in every one of those states.
		return true
	}
	asteroid, ok := g.asteroids[g.mining.TargetAsteroidId]
	if !ok || asteroid.state == nil || asteroid.state.RemainingHp <= 0 || g.mining.Energy <= 0 {
		return false
	}
	return g.cargo == nil || g.cargo.Capacity == 0 || g.cargo.Used < g.cargo.Capacity
}

func (l adaptiveTargetLayout) FlightScale() float32 {
	if l.Action.height <= 0 {
		return 1
	}
	return l.Action.height / 48
}

func (g *game) adaptiveStationAction(now time.Time) adaptiveStationAction {
	if g.station == nil {
		return adaptiveStationAction{}
	}
	playerFlight := g.flights[g.playerShipID]
	if playerFlight == nil {
		return adaptiveStationAction{}
	}
	player := playerFlight.PresentedAt(now).Position
	station := g.stationPoint()
	distance := math.Hypot(station.X-player.X, station.Y-player.Y)
	if !g.station.Docked && distance > 900 {
		return adaptiveStationAction{}
	}
	at := g.camera(now).WorldToScreen(station)
	if !visibleInViewport(at, stationHitRadius+130, g.width, g.height) {
		return adaptiveStationAction{}
	}
	layout := layoutFor(g.width, g.height, g.settings.UIScale)
	s := layout.Flight.FlightScale()
	label := "RETURN TO STATION"
	if g.station.Docked {
		label = "ENTER STATION"
	}
	labelWidth, _ := galleryMeasure(label, galleryLabel, g.adaptiveTextScale())
	width := min(float32(g.width)-28*s, max(224*s, float32(labelWidth)+68*s))
	bounds := rectangle{x: at.X - width/2, y: at.Y + 145*s, width: width, height: 50 * s}
	bounds.x = max(14*s, min(bounds.x, float32(g.width)-14*s-bounds.width))
	bounds.y = max(14*s, min(bounds.y, float32(g.height)-14*s-bounds.height))
	bounds = g.adaptiveAvoidHUD(bounds, layout, 12*s)
	return adaptiveStationAction{Bounds: bounds, Label: label, Visible: true}
}

func (g *game) adaptiveStationEdgeAction(now time.Time) adaptiveStationEdgeAction {
	if g.station != nil && g.station.Docked {
		return adaptiveStationEdgeAction{}
	}
	flight := g.flights[g.playerShipID]
	if flight == nil || g.width <= 0 || g.height <= 0 {
		return adaptiveStationEdgeAction{}
	}
	station := g.stationPoint()
	at := g.camera(now).WorldToScreen(station)
	if at.X >= 0 && at.X <= float32(g.width) && at.Y >= 0 && at.Y <= float32(g.height) {
		return adaptiveStationEdgeAction{}
	}
	dx, dy := at.X-float32(g.width)/2, at.Y-float32(g.height)/2
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length <= .001 {
		return adaptiveStationEdgeAction{}
	}
	dx, dy = dx/length, dy/length
	layout := layoutFor(g.width, g.height, g.settings.UIScale)
	s := layout.Flight.FlightScale()
	bounds := stationEdgeIndicatorBounds(float32(g.width), float32(g.height), dx, dy, 56*s, 12*s, g.stationEdgeBlockers(layout, now))
	return adaptiveStationEdgeAction{
		Bounds: bounds, DirectionX: dx, DirectionY: dy,
		Visible: true, Active: g.returningToStation(),
	}
}

type stationIndicatorEdge uint8

const (
	stationIndicatorLeft stationIndicatorEdge = iota
	stationIndicatorRight
	stationIndicatorTop
	stationIndicatorBottom
)

func stationEdgeIndicatorBounds(width, height, dx, dy, size, inset float32, blockers []rectangle) rectangle {
	half := size / 2
	availableX := max(float32(0), width/2-inset-half)
	availableY := max(float32(0), height/2-inset-half)
	tx, ty := float32(math.Inf(1)), float32(math.Inf(1))
	if math.Abs(float64(dx)) > .0001 {
		tx = availableX / float32(math.Abs(float64(dx)))
	}
	if math.Abs(float64(dy)) > .0001 {
		ty = availableY / float32(math.Abs(float64(dy)))
	}
	t := min(tx, ty)
	cx, cy := width/2+dx*t, height/2+dy*t
	edge := stationIndicatorTop
	if tx < ty {
		if dx < 0 {
			edge = stationIndicatorLeft
		} else {
			edge = stationIndicatorRight
		}
	} else if dy >= 0 {
		edge = stationIndicatorBottom
	}
	ideal := rectangle{x: cx - half, y: cy - half, width: size, height: size}
	return stationEdgeIndicatorAvoiding(ideal, edge, width, height, inset, 10, blockers)
}

func stationEdgeIndicatorAvoiding(ideal rectangle, edge stationIndicatorEdge, width, height, inset, gap float32, blockers []rectangle) rectangle {
	vertical := edge == stationIndicatorLeft || edge == stationIndicatorRight
	idealAxis := ideal.x
	minAxis, maxAxis := inset, width-inset-ideal.width
	if vertical {
		idealAxis = ideal.y
		minAxis, maxAxis = inset, height-inset-ideal.height
	}
	candidates := []float32{idealAxis, minAxis, maxAxis}
	for _, blocker := range blockers {
		if blocker.width <= 0 || blocker.height <= 0 {
			continue
		}
		if vertical {
			candidates = append(candidates, blocker.y-gap-ideal.height, blocker.y+blocker.height+gap)
		} else {
			candidates = append(candidates, blocker.x-gap-ideal.width, blocker.x+blocker.width+gap)
		}
	}
	best, bestOverlap, bestDistance := ideal, len(blockers)+1, float32(math.Inf(1))
	for _, axis := range candidates {
		candidate := ideal
		axis = max(minAxis, min(maxAxis, axis))
		if vertical {
			candidate.y = axis
		} else {
			candidate.x = axis
		}
		overlaps := 0
		for _, blocker := range blockers {
			if rectanglesOverlap(candidate, blocker) {
				overlaps++
			}
		}
		distance := float32(math.Abs(float64(axis - idealAxis)))
		if overlaps < bestOverlap || (overlaps == bestOverlap && distance < bestDistance) {
			best, bestOverlap, bestDistance = candidate, overlaps, distance
		}
	}
	return best
}

func (g *game) stationEdgeBlockers(layout interfaceLayout, now time.Time) []rectangle {
	blockers := []rectangle{layout.Flight.Dock, layout.Flight.MapButton, layout.Flight.SettingsButton}
	if panelExpanded(g.settings, "chat") {
		blockers = append(blockers, g.adaptiveChatLayout(layout).Panel)
	}
	readout := g.flightHUDReadout()
	hullVisible, radiationVisible, _ := g.adaptiveRiskVisibility(readout)
	if hullVisible || radiationVisible {
		blockers = append(blockers, layout.Flight.Risk)
	}
	if g.debugLegacyRadar {
		blockers = append(blockers, layout.Flight.DebugRadar)
	}
	if g.returningToStation() {
		blockers = append(blockers, layout.Flight.ReturnChip)
	}
	if g.settings.Diagnostics {
		blockers = append(blockers, diagnosticsPanelLayout(g.width, g.height).Panel)
	}
	if target := g.adaptiveTargetLayout(now); target.Visible {
		blockers = append(blockers, target.Marker, target.Name, target.Bar)
		if g.adaptiveTargetActionAvailable() {
			blockers = append(blockers, target.Action)
		}
	}
	blockers = append(blockers, notificationRects(layout.Notifications, len(g.notifications))...)
	return blockers
}

func drawAdaptiveStationEdgeIndicator(screen *ebiten.Image, action adaptiveStationEdgeAction, hovered, pressed bool) {
	r := action.Bounds
	fill, border := galleryTheme.SurfaceRaised, galleryTheme.Accent
	if action.Active {
		fill = galleryTheme.AccentSoft
	}
	if pressed {
		fill, border = galleryTheme.SurfacePressed, galleryTheme.Highlight
	} else if hovered {
		fill, border = galleryTheme.SurfaceHover, galleryTheme.Highlight
	}
	drawGallerySurface(screen, r, gallerySurfaceStyle{fill: fill, border: border, radius: r.width * .22, shadow: true, edgeLight: true})
	s := r.width / 56
	cx, cy := r.x+r.width/2, r.y+r.height/2
	dx, dy := action.DirectionX, action.DirectionY
	drawAdaptiveIcon(screen, rectangle{x: cx - 14*s - dx*4*s, y: cy - 14*s - dy*4*s, width: 28 * s, height: 28 * s}, adaptiveIconStation, galleryTheme.Text)
	px, py := -dy, dx
	tipX, tipY := cx+dx*23*s, cy+dy*23*s
	baseX, baseY := cx+dx*15*s, cy+dy*15*s
	vector.StrokeLine(screen, baseX+px*4*s, baseY+py*4*s, tipX, tipY, 2*s, galleryTheme.Accent, true)
	vector.StrokeLine(screen, baseX-px*4*s, baseY-py*4*s, tipX, tipY, 2*s, galleryTheme.Accent, true)
}

func rectanglesOverlap(a, b rectangle) bool {
	return a.x < b.x+b.width && a.x+a.width > b.x && a.y < b.y+b.height && a.y+a.height > b.y
}

func (g *game) adaptiveAvoidHUD(r rectangle, layout interfaceLayout, gap float32) rectangle {
	blockers := []rectangle{layout.Flight.Dock, layout.Flight.MapButton, layout.Flight.SettingsButton}
	if panelExpanded(g.settings, "chat") {
		blockers = append(blockers, g.adaptiveChatLayout(layout).Panel)
	}
	readout := g.flightHUDReadout()
	hullVisible, radiationVisible, _ := g.adaptiveRiskVisibility(readout)
	if hullVisible || radiationVisible {
		blockers = append(blockers, layout.Flight.Risk)
	}
	if g.debugLegacyRadar {
		blockers = append(blockers, layout.Flight.DebugRadar)
	}
	for _, blocker := range blockers {
		if rectanglesOverlap(r, blocker) {
			r.y = blocker.y - gap - r.height
		}
	}
	margin := max(float32(12), gap)
	r.y = max(margin, min(r.y, float32(g.height)-margin-r.height))
	return r
}

func (g *game) drawAdaptiveReturnChip(screen *ebiten.Image, r rectangle, p uiPalette) {
	drawGallerySurface(screen, r, gallerySurfaceStyle{fill: galleryTheme.SurfaceRaised, border: galleryTheme.BorderQuiet, radius: r.height / 2, shadow: true})
	drawAdaptiveIcon(screen, rectangle{x: r.x + 12, y: r.y + 6, width: r.height - 12, height: r.height - 12}, adaptiveIconStation, galleryTheme.Accent)
	galleryTextVCenter(screen, "STATION", rectangle{x: r.x + 52, y: r.y, width: r.width - 170, height: r.height}, galleryLabel, g.adaptiveTextScale(), galleryTheme.Text)
	galleryTextRightVCenter(screen, "RETURNING", rectangle{x: r.x + 160, y: r.y, width: r.width - 212, height: r.height}, galleryCaption, g.adaptiveTextScale(), galleryTheme.TextMuted)
	close := rectangle{x: r.x + r.width - r.height, y: r.y, width: r.height, height: r.height}
	drawAdaptiveIcon(screen, close, adaptiveIconClose, galleryTheme.TextMuted)
}

func (g *game) handleAdaptiveHUDPress(x, y float32, l interfaceLayout, now time.Time) (bool, error) {
	if g.hasFocusedUI() {
		return false, nil
	}
	if target := g.adaptiveTargetLayout(now); target.Visible && target.Action.contains(x, y) && g.adaptiveTargetActionAvailable() {
		if g.mining.MiningIntent {
			return true, g.session.StopMining(context.Background())
		}
		return true, g.session.StartMining(context.Background())
	}
	if g.returningToStation() && l.Flight.ReturnChip.contains(x, y) {
		flight := g.flights[g.playerShipID]
		if flight == nil {
			return true, nil
		}
		position := flight.PresentedAt(now).Position
		g.predictOrdinaryDestination(g.playerShipID, position, flight.State.Speed, now)
		return true, g.sendMoveTo(context.Background(), position)
	}
	if action := g.adaptiveStationEdgeAction(now); action.Visible && action.Bounds.contains(x, y) {
		return true, g.returnToStation(now)
	}
	if action := g.adaptiveStationAction(now); action.Visible && action.Bounds.contains(x, y) {
		return true, g.activateStation(now)
	}
	if panelExpanded(g.settings, "chat") {
		chat := g.adaptiveChatLayout(l)
		if chat.Panel.contains(x, y) {
			if !g.chatExpanded {
				g.chatExpanded = true
				return true, nil
			}
			if chat.Close.contains(x, y) {
				g.chatExpanded, g.chatTyping = false, false
				return true, nil
			}
			if chat.Composer.contains(x, y) {
				g.chatTyping = true
				return true, nil
			}
			if chat.Send.contains(x, y) {
				if strings.TrimSpace(g.chatInput) != "" {
					err := g.session.PublishChat(context.Background(), g.chatInput)
					if err == nil {
						g.chatInput, g.chatRejection = "", ""
					}
					return true, err
				}
				return true, nil
			}
			return true, nil
		}
	}
	if l.Flight.MapButton.contains(x, y) {
		g.openWorldMapModal()
		g.chatTyping = false
		return true, nil
	}
	if l.Flight.SettingsButton.contains(x, y) {
		g.openSettingsModal()
		g.chatTyping = false
		return true, nil
	}
	if g.debugLegacyRadar && l.Flight.DebugRadar.contains(x, y) {
		return true, nil
	}
	return false, nil
}

func (g *game) adaptiveHUDAt(x, y float32, l interfaceLayout, now time.Time) bool {
	if l.Flight.Dock.contains(x, y) {
		return true
	}
	readout := g.flightHUDReadout()
	hullVisible, radiationVisible, _ := g.adaptiveRiskVisibility(readout)
	if hullVisible || radiationVisible {
		if l.Flight.Risk.contains(x, y) {
			return true
		}
	}
	if panelExpanded(g.settings, "chat") && g.adaptiveChatLayout(l).Panel.contains(x, y) {
		return true
	}
	if l.Flight.MapButton.contains(x, y) || l.Flight.SettingsButton.contains(x, y) {
		return true
	}
	if g.debugLegacyRadar && l.Flight.DebugRadar.contains(x, y) {
		return true
	}
	if target := g.adaptiveTargetLayout(now); target.Visible && (target.Marker.contains(x, y) || target.Name.contains(x, y) || target.Bar.contains(x, y) || (g.adaptiveTargetActionAvailable() && target.Action.contains(x, y))) {
		return true
	}
	if g.returningToStation() && l.Flight.ReturnChip.contains(x, y) {
		return true
	}
	if action := g.adaptiveStationAction(now); action.Visible && action.Bounds.contains(x, y) {
		return true
	}
	if action := g.adaptiveStationEdgeAction(now); action.Visible && action.Bounds.contains(x, y) {
		return true
	}
	return false
}

func (g *game) drawLegacyRadar(screen *ebiten.Image, r rectangle, p uiPalette, player movement.Point, now time.Time) {
	drawGallerySurface(screen, r, galleryCardSurface())
	header := rectangle{r.x + 12, r.y + 8, r.width - 24, 24}
	galleryTextCentered(screen, galleryFitText("LOCAL SCAN · 850 GU", header.width, galleryCaption, g.adaptiveTextScale()), header, galleryCaption, g.adaptiveTextScale(), galleryTheme.TextMuted)
	plot := rectangle{r.x + 12, r.y + 38, r.width - 24, r.height - 50}
	cx, cy := plot.x+plot.width/2, plot.y+plot.height/2
	plotRadius := min(plot.width, plot.height) * .43
	vector.StrokeCircle(screen, cx, cy, plotRadius, 1.2, galleryTheme.Accent, true)
	vector.StrokeCircle(screen, cx, cy, plotRadius*.5, .8, galleryTheme.Border, true)
	vector.StrokeLine(screen, cx-plotRadius, cy, cx+plotRadius, cy, .7, galleryTheme.BorderQuiet, true)
	vector.StrokeLine(screen, cx, cy-plotRadius, cx, cy+plotRadius, .7, galleryTheme.BorderQuiet, true)
	vector.FillCircle(screen, cx, cy, 5, galleryTheme.Accent, true)
	const radius = 850.0
	project := func(point movement.Point) (float32, float32, bool) {
		dx, dy := point.X-player.X, point.Y-player.Y
		if math.Hypot(dx, dy) > radius {
			return 0, 0, false
		}
		return cx + float32(dx/radius)*plotRadius, cy + float32(dy/radius)*plotRadius, true
	}
	for _, asteroid := range g.asteroids {
		if asteroid.state == nil {
			continue
		}
		if x, y, ok := project(gameclient.PredictedAsteroidPosition(asteroid.state, asteroid.receivedAt, now)); ok {
			drawMinimapAsteroidMarker(screen, x, y, 3, minimapMarkerForAsteroid(asteroid.state), p)
		}
	}
	for id, flight := range g.flights {
		if id != g.playerShipID {
			if x, y, ok := project(flight.PresentedAt(now).Position); ok {
				vector.FillCircle(screen, x, y, 3, galleryTheme.Text, true)
			}
		}
	}
	station := g.stationPoint()
	if x, y, ok := project(station); ok {
		vector.StrokeRect(screen, x-5, y-5, 10, 10, 1.5, galleryTheme.Accent, true)
	} else {
		drawMinimapDirection(screen, cx, cy, plotRadius-13, station, player, galleryTheme.Accent)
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
