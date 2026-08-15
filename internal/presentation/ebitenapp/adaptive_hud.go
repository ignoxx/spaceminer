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
	dockFill := color.RGBA{R: 9, G: 24, B: 32, A: 242}
	dockBorder := color.RGBA{R: 25, G: 67, B: 77, A: 220}
	drawAdaptiveSurface(screen, l.Flight.Dock, dockFill, dockBorder, 12*l.Flight.FlightScale(), true)
	padding := 16 * l.Flight.FlightScale()
	gap := 24 * l.Flight.FlightScale()
	width := (l.Flight.Dock.width - padding*2 - gap) / 2
	energyTone := p.cyan
	if readout.maxEnergy > 0 && readout.energy/readout.maxEnergy < .2 {
		energyTone = p.amber
	}
	drawAdaptiveVital(screen, rectangle{x: l.Flight.Dock.x + padding, y: l.Flight.Dock.y + 8*l.Flight.FlightScale(), width: width, height: 42 * l.Flight.FlightScale()}, adaptiveVitalSpec{
		Icon: adaptiveIconEnergy, Label: "ENERGY", Value: fmt.Sprintf("%.0f%%", float64(hudFraction(readout.energy, readout.maxEnergy))*100), Amount: hudFraction(readout.energy, readout.maxEnergy), Tone: energyTone,
	}, p, textScale)
	cargoTone := p.cyan
	if readout.maxCargo > 0 && readout.cargo >= readout.maxCargo {
		cargoTone = p.amber
	}
	drawAdaptiveVital(screen, rectangle{x: l.Flight.Dock.x + padding + width + gap, y: l.Flight.Dock.y + 8*l.Flight.FlightScale(), width: width, height: 42 * l.Flight.FlightScale()}, adaptiveVitalSpec{
		Icon: adaptiveIconCargo, Label: "CARGO", Value: fmt.Sprintf("%d / %d CU", readout.cargo, readout.maxCargo), Amount: hudFraction(float64(readout.cargo), float64(readout.maxCargo)), Tone: cargoTone,
	}, p, textScale)

	hullVisible, radiationVisible, radiationResistance := g.adaptiveRiskVisibility(readout)
	if hullVisible || radiationVisible {
		riskBorder := adaptiveMix(dockBorder, p.danger, .36)
		drawAdaptiveSurface(screen, l.Flight.Risk, color.RGBA{R: 12, G: 29, B: 37, A: 246}, riskBorder, 12*l.Flight.FlightScale(), true)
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
			drawAdaptiveVital(screen, rectangle{x: x, y: l.Flight.Risk.y + 7*l.Flight.FlightScale(), width: riskWidth, height: 42 * l.Flight.FlightScale()}, adaptiveVitalSpec{Icon: adaptiveIconHull, Label: "HULL", Value: fmt.Sprintf("%.0f%%", float64(hudFraction(readout.hull, readout.maxHull))*100), Amount: hudFraction(readout.hull, readout.maxHull), Tone: p.danger, Emphasized: true}, p, textScale)
			x += riskWidth + gap
		}
		if radiationVisible {
			severity := float32(1)
			if radiationResistance > 0 {
				severity = hudFraction(readout.radiation, radiationResistance)
			}
			tone := p.amber
			if readout.radiation > radiationResistance {
				tone = p.danger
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
	return adaptiveChatLayout{
		Panel:    panel,
		Close:    rectangle{x: panel.x + panel.width - 46*s, y: panel.y + 8*s, width: 38 * s, height: 38 * s},
		Composer: rectangle{x: panel.x + 12*s, y: panel.y + panel.height - 56*s, width: panel.width - 120*s, height: 44 * s},
		Send:     rectangle{x: panel.x + panel.width - 100*s, y: panel.y + panel.height - 56*s, width: 88 * s, height: 44 * s},
	}
}

func (g *game) drawAdaptiveChat(screen *ebiten.Image, l interfaceLayout, p uiPalette) {
	if !panelExpanded(g.settings, "chat") {
		return
	}
	cl := g.adaptiveChatLayout(l)
	s := l.Flight.FlightScale()
	textScale := g.adaptiveTextScale()
	drawAdaptiveSurface(screen, cl.Panel, color.RGBA{R: 9, G: 24, B: 32, A: 242}, color.RGBA{R: 25, G: 67, B: 77, A: 220}, 12*s, true)
	drawAdaptiveIcon(screen, rectangle{x: cl.Panel.x + 10*s, y: cl.Panel.y + 8*s, width: 28 * s, height: 28 * s}, adaptiveIconChat, p.cyan)
	if !g.chatExpanded {
		drawAdaptiveTextInRect(screen, "CHAT", rectangle{x: cl.Panel.x + 43*s, y: cl.Panel.y + 8*s, width: 72 * s, height: 28 * s}, .72*textScale, p.muted, uiAlignStart)
		drawAdaptiveTextInRect(screen, "CLICK TO OPEN", rectangle{x: cl.Panel.x + 120*s, y: cl.Panel.y + 8*s, width: cl.Panel.width - 134*s, height: 28 * s}, .68*textScale, p.muted, uiAlignEnd)
		name, message := "GLOBAL", "No messages yet."
		if len(g.chat) > 0 {
			latest := g.chat[len(g.chat)-1]
			name, message = latest.DisplayName, latest.Text
		}
		drawAdaptiveTextInRect(screen, elide(name, 14), rectangle{x: cl.Panel.x + 13*s, y: cl.Panel.y + 39*s, width: 62 * s, height: 26 * s}, .74*textScale, p.cyan, uiAlignStart)
		drawAdaptiveTextInRect(screen, elide(message, max(18, int(cl.Panel.width/8))), rectangle{x: cl.Panel.x + 76*s, y: cl.Panel.y + 39*s, width: cl.Panel.width - 90*s, height: 26 * s}, .76*textScale, p.text, uiAlignStart)
		return
	}
	drawAdaptiveTextInRect(screen, "GLOBAL CHAT", rectangle{x: cl.Panel.x + 48*s, y: cl.Panel.y + 9*s, width: 170 * s, height: 30 * s}, .82*textScale, p.text, uiAlignStart)
	closeHover, closePressed := g.adaptivePointerState(cl.Close)
	drawAdaptiveIconButton(screen, cl.Close, adaptiveIconClose, false, closeHover, closePressed, p)
	maxRows := 4
	start := max(0, len(g.chat)-maxRows-g.chatScroll)
	end := min(len(g.chat), start+maxRows)
	for i, message := range g.chat[start:end] {
		y := cl.Panel.y + (54+float32(i)*31)*s
		drawAdaptiveTextInRect(screen, elide(message.DisplayName, 12), rectangle{x: cl.Panel.x + 14*s, y: y, width: 66 * s, height: 25 * s}, .7*textScale, p.cyan, uiAlignStart)
		drawAdaptiveTextInRect(screen, elide(message.Text, max(20, int(cl.Panel.width/8))), rectangle{x: cl.Panel.x + 82*s, y: y, width: cl.Panel.width - 96*s, height: 25 * s}, .72*textScale, p.text, uiAlignStart)
	}
	fieldBorder := color.RGBA{R: 28, G: 69, B: 79, A: 230}
	if g.chatTyping {
		fieldBorder = p.cyan
	}
	drawAdaptiveSurface(screen, cl.Composer, color.RGBA{R: 11, G: 30, B: 38, A: 250}, fieldBorder, 7*s, false)
	composer := "Share a discovery…"
	composerColor := p.muted
	if g.chatTyping || g.chatInput != "" {
		composer = g.chatInput
		composerColor = p.text
		if g.chatTyping {
			composer += "│"
		}
	}
	drawAdaptiveTextInRect(screen, elide(composer, max(16, int(cl.Composer.width/8))), rectangle{x: cl.Composer.x + 12*s, y: cl.Composer.y, width: cl.Composer.width - 24*s, height: cl.Composer.height}, .75*textScale, composerColor, uiAlignStart)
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
	p := uiPalette{cyan: color.RGBA{R: 72, G: 224, B: 226, A: 255}, amber: color.RGBA{R: 255, G: 183, B: 77, A: 255}, danger: color.RGBA{R: 255, G: 76, B: 67, A: 255}}
	if g.mining != nil {
		if asteroid, ok := g.asteroids[g.mining.TargetAsteroidId]; ok && asteroid.state != nil && asteroid.state.RemainingHp <= 0 {
			return "DEPLETED", p.amber
		}
	}
	if g.cargo != nil && g.cargo.Capacity > 0 && g.cargo.Used >= g.cargo.Capacity {
		return "CARGO FULL", p.amber
	}
	if g.mining != nil && g.mining.Energy <= 0 {
		return "ENERGY EMPTY", p.amber
	}
	if g.mining != nil && g.mining.MiningActive {
		return "MINING", p.cyan
	}
	distance := g.adaptiveTargetDistance(now, state)
	if g.mining != nil && g.mining.MiningIntent {
		return fmt.Sprintf("APPROACH TO MINE · %.0f GU", distance), p.amber
	}
	if rangeLimit := g.localMiningRange(); rangeLimit > 0 && distance > rangeLimit {
		return fmt.Sprintf("MOVE CLOSER · %.0f GU", distance), p.amber
	}
	return "READY", p.cyan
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
	drawAdaptiveSurface(screen, l.Name, color.RGBA{R: 11, G: 31, B: 40, A: 248}, color.RGBA{R: 25, G: 67, B: 77, A: 230}, 5, true)
	drawAdaptiveTextInRect(screen, elide(name, 24), l.Name, .78*g.adaptiveTextScale(), p.text, uiAlignCenter)
	tone := p.cyan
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
	drawAdaptivePill(screen, rectangle{x: l.Bar.x, y: l.Bar.y, width: l.Bar.width, height: 5}, color.RGBA{R: 5, G: 17, B: 23, A: 255})
	if fraction > 0 {
		drawAdaptivePill(screen, rectangle{x: l.Bar.x, y: l.Bar.y, width: max(float32(5), l.Bar.width*fraction), height: 5}, tone)
	}
	drawAdaptiveTextInRect(screen, fmt.Sprintf("%s · %.0f%%", status, float64(fraction)*100), rectangle{x: l.Bar.x - 38, y: l.Bar.y + 8, width: l.Bar.width + 76, height: 24}, .68*g.adaptiveTextScale(), p.muted, uiAlignCenter)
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
	bounds := rectangle{x: at.X - 112*s, y: at.Y + 145*s, width: 224 * s, height: 50 * s}
	bounds.x = max(14*s, min(bounds.x, float32(g.width)-14*s-bounds.width))
	bounds.y = max(14*s, min(bounds.y, float32(g.height)-14*s-bounds.height))
	bounds = g.adaptiveAvoidHUD(bounds, layout, 12*s)
	label := "RETURN TO STATION"
	if g.station.Docked {
		label = "ENTER STATION"
	}
	return adaptiveStationAction{Bounds: bounds, Label: label, Visible: true}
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
	drawAdaptiveSurface(screen, r, color.RGBA{R: 10, G: 28, B: 36, A: 246}, color.RGBA{R: 25, G: 67, B: 77, A: 230}, r.height/2, true)
	drawAdaptiveIcon(screen, rectangle{x: r.x + 12, y: r.y + 6, width: r.height - 12, height: r.height - 12}, adaptiveIconStation, p.cyan)
	drawAdaptiveTextInRect(screen, "STATION", rectangle{x: r.x + 52, y: r.y, width: r.width - 170, height: r.height}, .78*g.adaptiveTextScale(), p.text, uiAlignStart)
	drawAdaptiveTextInRect(screen, "RETURNING", rectangle{x: r.x + 160, y: r.y, width: r.width - 212, height: r.height}, .68*g.adaptiveTextScale(), p.muted, uiAlignEnd)
	close := rectangle{x: r.x + r.width - r.height, y: r.y, width: r.height, height: r.height}
	drawAdaptiveIcon(screen, close, adaptiveIconClose, p.muted)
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
	return false
}

func (g *game) drawLegacyRadar(screen *ebiten.Image, r rectangle, p uiPalette, player movement.Point, now time.Time) {
	cx, cy := r.x+r.width/2, r.y+r.height/2
	plotRadius := min(r.width, r.height) * .41
	adaptiveFillRounded(screen, r, 12, color.RGBA{R: 7, G: 18, B: 28, A: 224})
	vector.StrokeCircle(screen, cx, cy, plotRadius, 1.2, p.cyan, true)
	vector.StrokeCircle(screen, cx, cy, plotRadius*.5, .8, p.cyanSoft, true)
	vector.StrokeLine(screen, cx-plotRadius, cy, cx+plotRadius, cy, .7, p.cyanSoft, true)
	vector.StrokeLine(screen, cx, cy-plotRadius, cx, cy+plotRadius, .7, p.cyanSoft, true)
	vector.FillCircle(screen, cx, cy, 5, p.cyan, true)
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
				vector.FillCircle(screen, x, y, 3, p.text, true)
			}
		}
	}
	station := g.stationPoint()
	if x, y, ok := project(station); ok {
		vector.StrokeRect(screen, x-5, y-5, 10, 10, 1.5, p.cyan, true)
	} else {
		drawMinimapDirection(screen, cx, cy, plotRadius-13, station, player, p.cyan)
	}
	drawAdaptiveTextInRect(screen, "LEGACY RADAR · 850 GU", rectangle{x: r.x + 8, y: r.y + 8, width: r.width - 16, height: 22}, .62*g.adaptiveTextScale(), p.muted, uiAlignCenter)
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
