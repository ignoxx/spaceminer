package uiprototype

import (
	"fmt"
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

type prototypeView uint8

const (
	prototypeViewGallery prototypeView = iota
	prototypeViewExpedition
)

type expeditionOverlay uint8

const (
	expeditionOverlayNone expeditionOverlay = iota
	expeditionOverlayMap
	expeditionOverlaySettings
)

type pointerGestureOwner uint8

const (
	pointerOwnerNone pointerGestureOwner = iota
	pointerOwnerUI
	pointerOwnerEntity
	pointerOwnerWorld
)

var expeditionScenarios = [...]ExpeditionScenario{
	ExpeditionNormal,
	ExpeditionTargeted,
	ExpeditionMining,
	ExpeditionDanger,
	ExpeditionStationNearby,
	ExpeditionDocked,
}

func (a *App) SetView(value string) {
	if strings.EqualFold(value, "expedition") || strings.EqualFold(value, "hud") {
		a.view = prototypeViewExpedition
		return
	}
	a.view = prototypeViewGallery
}

func (a *App) SetExpeditionScenario(value string) bool {
	for _, scenario := range expeditionScenarios {
		if string(scenario) != value {
			continue
		}
		a.expeditionScenario = scenario
		a.expedition = NewExpeditionState(scenario)
		a.expeditionOverlay = expeditionOverlayNone
		a.chatExpanded = false
		a.hasWorldDestination = false
		return true
	}
	return false
}

func (a *App) SetLabControls(visible bool) { a.showLabControls = visible }

func (a *App) SetLegacyMinimap(visible bool) { a.legacyMinimap = visible }

func (a *App) SetExpeditionOverlay(value string) {
	switch strings.ToLower(value) {
	case "map", "destinations":
		a.expeditionOverlay = expeditionOverlayMap
	case "settings":
		a.expeditionOverlay = expeditionOverlaySettings
	case "station-sell":
		a.openStationEvidence(StationPhaseSell)
	case "station-sold":
		a.openStationEvidence(StationPhaseSold)
	case "station-hangar":
		a.openStationEvidence(StationPhaseHangar)
	case "station-profile":
		a.openStationEvidence(StationPhaseProfile)
	case "station-ranks":
		a.openStationEvidence(StationPhaseRanks)
	default:
		a.expeditionOverlay = expeditionOverlayNone
	}
}

// openStationEvidence forces a deterministic station state for reproducible
// captures. The docked review scenario supplies the hold; selling it first
// produces the sale summary evidence.
func (a *App) openStationEvidence(phase StationPhase) {
	if !a.expedition.Docked {
		a.SetExpeditionScenario(string(ExpeditionDocked))
	}
	a.expedition.Workspace = ExpeditionWorkspaceStation
	switch phase {
	case StationPhaseSold:
		a.expedition.Phase = StationPhaseSell
		a.expedition.SellCargo()
	default:
		a.expedition.Phase = phase
	}
}

func (a *App) SetPresentationScales(ui, text float64) {
	a.uiScale = max(.8, min(1.25, ui))
	a.textScale = max(.8, min(1.4, text))
}

func (a *App) expeditionUIScale() float32 {
	// Independent text scaling still needs enough physical control geometry to
	// preserve insets and line height. Above the normal reading size, let text
	// establish a responsive floor for the shared expedition composition.
	textGeometryFloor := a.textScale * .9
	return float32(max(.8, min(1.25, max(a.uiScale, textGeometryFloor))))
}

func (a *App) blockUI(bounds rect) { a.uiRegions = append(a.uiRegions, bounds) }

func (a *App) clickWorld(bounds rect, action func()) {
	a.worldHits = append(a.worldHits, hit{bounds: bounds, action: action})
}

func (a *App) pointInUI(x, y int) bool {
	for i := len(a.uiRegions) - 1; i >= 0; i-- {
		if a.uiRegions[i].contains(x, y) {
			return true
		}
	}
	return false
}

func pointerOwnerAt(overUI, overEntity bool) pointerGestureOwner {
	if overUI {
		return pointerOwnerUI
	}
	if overEntity {
		return pointerOwnerEntity
	}
	return pointerOwnerWorld
}

func (a *App) handleExpeditionPointerPress(x, y int) {
	if handled := a.handlePointerPress(x, y); handled {
		a.gestureOwner = pointerOwnerAt(true, false)
		return
	}
	if a.pointInUI(x, y) {
		a.gestureOwner = pointerOwnerAt(true, false)
		return
	}
	// The world belongs to the ship first: a press on open space dismisses
	// every raised surface (station, map, chat) and then steers, so leaving a
	// window is the same gesture as flying.
	a.dismissExpeditionSurfaces()
	for i := len(a.worldHits) - 1; i >= 0; i-- {
		if a.worldHits[i].bounds.contains(x, y) {
			a.gestureOwner = pointerOwnerAt(false, true)
			a.interruptExpeditionRoute()
			a.hasWorldDestination = false
			a.worldHits[i].action()
			return
		}
	}
	a.gestureOwner = pointerOwnerAt(false, false)
	a.interruptExpeditionRoute()
	a.setWorldDestination(x, y)
}

// escapeExpeditionSurface peels one raised layer at a time: an open sale offer
// defers, a summary continues, and the station home views close.
func (a *App) escapeExpeditionSurface() {
	if a.expedition.Workspace != ExpeditionWorkspaceNone {
		switch a.expedition.Phase {
		case StationPhaseSell:
			a.expedition.DeferSelling()
		case StationPhaseSold:
			a.expedition.DismissSaleSummary()
		default:
			a.expedition.CloseWorkspace()
		}
	}
	a.expeditionOverlay = expeditionOverlayNone
	a.chatExpanded = false
}

// dismissExpeditionSurfaces closes every blocking presentation layer. The
// collapsed chat chip stays available, matching the always-visible default.
func (a *App) dismissExpeditionSurfaces() bool {
	dismissed := false
	if a.expedition.CloseWorkspace() {
		dismissed = true
	}
	if a.expeditionOverlay != expeditionOverlayNone {
		a.expeditionOverlay = expeditionOverlayNone
		dismissed = true
	}
	if a.chatExpanded {
		a.chatExpanded = false
		dismissed = true
	}
	if a.focusedField >= 0 {
		a.focusedField = -1
		dismissed = true
	}
	return dismissed
}

func (a *App) interruptExpeditionRoute() {
	if a.expedition.Returning {
		a.expedition.Returning = false
	}
}

func (a *App) setWorldDestination(x, y int) {
	a.worldDestination = [2]float32{float32(x), float32(y)}
	a.hasWorldDestination = true
}

func (a *App) drawExpeditionScreen(screen *ebiten.Image) {
	previousScale := a.presentationScale
	a.presentationScale = a.expeditionUIScale()
	defer func() { a.presentationScale = previousScale }()
	a.drawExpeditionWorld(screen)
	a.drawExpeditionHUD(screen)
	surfaceOpen := a.expedition.Workspace != ExpeditionWorkspaceNone || a.expeditionOverlay != expeditionOverlayNone
	if surfaceOpen {
		if a.expedition.Workspace != ExpeditionWorkspaceNone {
			a.drawStationWorkspace(screen)
		} else if a.expeditionOverlay == expeditionOverlayMap {
			a.drawPersonalMapOverlay(screen)
		} else {
			a.drawSettingsOverlay(screen)
		}
	}
	if a.showLabControls {
		a.drawExpeditionLabControls(screen)
	}
}

type expeditionObject struct {
	Target ExpeditionTarget
	X, Y   float32
	Radius float32
	HP     float64
	MaxHP  float64
	Tint   color.RGBA
}

func (a *App) expeditionObjects() []expeditionObject {
	w, h := float32(a.outsideWidth), float32(a.outsideHeight)
	return []expeditionObject{
		{Target: ExpeditionTarget{ID: "asteroid-crystal-17", Name: "Crystal shard", Family: "Vesper crystal"}, X: w * .64, Y: h * .39, Radius: 54, HP: 248, MaxHP: 300, Tint: color.RGBA{R: 46, G: 104, B: 126, A: 255}},
		{Target: ExpeditionTarget{ID: "asteroid-iron-04", Name: "Iron bloom", Family: "Ferric"}, X: w * .25, Y: h * .31, Radius: 40, HP: 180, MaxHP: 180, Tint: color.RGBA{R: 77, G: 81, B: 91, A: 255}},
		{Target: ExpeditionTarget{ID: "asteroid-quiet-09", Name: "Quiet stone", Family: "Silicate"}, X: w * .79, Y: h * .68, Radius: 31, HP: 110, MaxHP: 110, Tint: color.RGBA{R: 50, G: 70, B: 77, A: 255}},
	}
}

func (a *App) drawExpeditionWorld(screen *ebiten.Image) {
	w, h := float32(a.outsideWidth), float32(a.outsideHeight)
	// Sparse, low-contrast landmarks give the glass something real to sit over
	// without turning the prototype into a competing environment-art exercise.
	for i := 0; i < 54; i++ {
		x := float32((i*313)%max(1, a.outsideWidth)) + float32((i%3)*7)
		y := float32((i*197)%max(1, a.outsideHeight)) + float32((i%5)*5)
		radius := float32(0.7 + float64(i%4)*.25)
		star := premultipliedRGBA(118, 168, 180, uint8(42+i%4*16))
		a.fillCircle(screen, x, y, radius, star, true)
	}

	objects := a.expeditionObjects()
	for _, object := range objects {
		selected := a.expedition.Target != nil && a.expedition.Target.ID == object.Target.ID
		a.drawAsteroid(screen, object, selected)
		hit := rect{object.X - object.Radius - 12, object.Y - object.Radius - 12, (object.Radius + 12) * 2, (object.Radius + 12) * 2}
		candidate := object
		a.clickWorld(hit, func() {
			if a.expedition.SelectTarget(candidate.Target, candidate.HP, candidate.MaxHP) {
				// The primary specimen asteroid is close enough to exercise the
				// complete mouse-only Mine/Stop flow immediately.
				a.expedition.SetTargetInRange(candidate.Target.ID == "asteroid-crystal-17")
				a.expeditionScenario = ExpeditionTargeted
			}
		})
	}

	shipX, shipY := w*.48, h*.58
	if a.expedition.MiningActive && a.expedition.Target != nil {
		if object, ok := a.objectForTarget(a.expedition.Target.ID); ok {
			a.strokeLine(screen, shipX+18, shipY-8, object.X, object.Y, 7, premultipliedRGBA(40, 195, 214, 24), true)
			a.strokeLine(screen, shipX+18, shipY-8, object.X, object.Y, 2, theme.Accent, true)
		}
	}
	a.drawPlayerShip(screen, shipX, shipY)
	if a.expedition.Target == nil && !a.expedition.Returning && !a.expedition.Docked {
		s := a.expeditionUIScale()
		hint := rect{shipX - 126*s, shipY + 48*s, 252 * s, 34 * s}
		a.drawSurface(screen, hint, surfaceStyle{Fill: theme.CanvasRaised, Border: theme.BorderQuiet, Radius: hint.h / 2, Shadow: true})
		a.drawIcon(screen, rect{hint.x + 7*s, hint.y, 30 * s, hint.h}, iconTarget, theme.Accent)
		a.labelRoleCentered(screen, "SELECT AN ASTEROID", rect{hint.x + 27*s, hint.y, hint.w - 39*s, hint.h}, typeCaption, theme.TextMuted)
	}

	if a.hasWorldDestination && a.gestureOwner != pointerOwnerEntity {
		x, y := a.worldDestination[0], a.worldDestination[1]
		a.strokeCircle(screen, x, y, 12, 1, theme.TextMuted, true)
		a.strokeLine(screen, x-18, y, x-8, y, 1, theme.TextMuted, false)
		a.strokeLine(screen, x+8, y, x+18, y, 1, theme.TextMuted, false)
		a.strokeLine(screen, x, y-18, x, y-8, 1, theme.TextMuted, false)
		a.strokeLine(screen, x, y+8, x, y+18, 1, theme.TextMuted, false)
	}

	if a.expedition.StationNearby || a.expedition.Returning || a.expedition.Docked {
		stationX, stationY := w*.79, h*.25
		a.drawStationObject(screen, stationX, stationY)
	}

	a.drawTargetInteraction(screen)
}

func (a *App) objectForTarget(id string) (expeditionObject, bool) {
	for _, object := range a.expeditionObjects() {
		if object.Target.ID == id {
			return object, true
		}
	}
	return expeditionObject{}, false
}

func (a *App) drawAsteroid(screen *ebiten.Image, object expeditionObject, selected bool) {
	points := make([][2]float32, 11)
	for i := range points {
		angle := float64(i) / float64(len(points)) * math.Pi * 2
		variation := float32(.84 + .12*math.Sin(float64(i*7)+float64(len(object.Target.ID))))
		points[i] = [2]float32{object.X + float32(math.Cos(angle))*object.Radius*variation, object.Y + float32(math.Sin(angle))*object.Radius*variation}
	}
	var path vector.Path
	path.MoveTo(points[0][0]*float32(a.renderScale), points[0][1]*float32(a.renderScale))
	for _, point := range points[1:] {
		path.LineTo(point[0]*float32(a.renderScale), point[1]*float32(a.renderScale))
	}
	path.Close()
	fill := object.Tint
	if selected {
		fill = mixColor(fill, theme.Accent, .18)
	}
	op := &vector.DrawPathOptions{AntiAlias: true}
	op.ColorScale.ScaleWithColor(fill)
	vector.FillPath(screen, &path, nil, op)
	stroke := &vector.DrawPathOptions{AntiAlias: true}
	stroke.ColorScale.ScaleWithColor(choose(selected, theme.Accent, theme.BorderQuiet))
	vector.StrokePath(screen, &path, &vector.StrokeOptions{Width: choose(selected, float32(1.6), float32(1)) * float32(a.renderScale), LineJoin: vector.LineJoinRound}, stroke)
	a.fillCircle(screen, object.X-object.Radius*.18, object.Y-object.Radius*.14, object.Radius*.22, premultipliedRGBA(4, 14, 20, 65), true)
}

func (a *App) drawPlayerShip(screen *ebiten.Image, x, y float32) {
	a.fillCircle(screen, x, y, 34, premultipliedRGBA(54, 211, 228, 18), true)
	var path vector.Path
	s := float32(a.renderScale)
	path.MoveTo((x+28)*s, y*s)
	path.LineTo((x-18)*s, (y-17)*s)
	path.LineTo((x-9)*s, y*s)
	path.LineTo((x-18)*s, (y+17)*s)
	path.Close()
	op := &vector.DrawPathOptions{AntiAlias: true}
	op.ColorScale.ScaleWithColor(color.RGBA{R: 116, G: 155, B: 166, A: 255})
	vector.FillPath(screen, &path, nil, op)
	stroke := &vector.DrawPathOptions{AntiAlias: true}
	stroke.ColorScale.ScaleWithColor(theme.Highlight)
	vector.StrokePath(screen, &path, &vector.StrokeOptions{Width: 1.3 * s, LineJoin: vector.LineJoinRound}, stroke)
	a.strokeLine(screen, x-19, y-8, x-32, y-8, 3, premultipliedRGBA(55, 205, 226, 120), true)
	a.strokeLine(screen, x-19, y+8, x-32, y+8, 3, premultipliedRGBA(55, 205, 226, 120), true)
}

func (a *App) drawStationObject(screen *ebiten.Image, x, y float32) {
	a.fillCircle(screen, x, y, 68, premultipliedRGBA(68, 204, 218, 14), true)
	a.strokeCircle(screen, x, y, 48, 3, theme.Border, true)
	a.strokeCircle(screen, x, y, 30, 2, theme.Accent, true)
	a.strokeLine(screen, x-58, y, x+58, y, 5, theme.Border, true)
	a.strokeLine(screen, x, y-58, x, y+58, 5, theme.Border, true)
	a.fillCircle(screen, x, y, 11, theme.SurfaceRaised, true)
}

func (a *App) drawTargetInteraction(screen *ebiten.Image) {
	if a.expedition.Target == nil {
		return
	}
	object, ok := a.objectForTarget(a.expedition.Target.ID)
	if !ok {
		return
	}
	percent := 0
	if a.expedition.AsteroidMaxHP > 0 {
		percent = int(math.Round(a.expedition.AsteroidHP / a.expedition.AsteroidMaxHP * 100))
	}
	detail := fmt.Sprintf("ASTEROID · %d%%", percent)
	tone := theme.Accent
	switch {
	case a.expedition.Cargo >= a.expedition.CargoCapacity:
		detail, tone = "CARGO FULL", theme.Warning
	case a.expedition.Energy <= 0:
		detail, tone = "ENERGY EMPTY", theme.Warning
	case a.expedition.MiningActive:
		detail = fmt.Sprintf("MINING · %d%%", percent)
	case a.expedition.MiningIntent:
		detail = "MINING ARMED · MOVE CLOSER"
	case !a.expedition.TargetInRange:
		detail = "MOVE CLOSER · 312 GU"
	}
	s := a.expeditionUIScale()
	markerPadding := 22 * s
	marker := rect{object.X - object.Radius - markerPadding, object.Y - object.Radius - markerPadding, (object.Radius + markerPadding) * 2, (object.Radius + markerPadding) * 2}
	a.drawTargetMarker(screen, marker, targetMarkerSpec{Name: a.expedition.Target.Name, Detail: detail, HP: a.expedition.AsteroidHP, MaximumHP: a.expedition.AsteroidMaxHP, Tone: tone})

	// Mine remains available before the ship reaches range. Activating it arms
	// intent, so the same mouse-only action naturally becomes Stop while the
	// ship approaches and mining resumes automatically on arrival (ADR-0025).
	canStart := a.expedition.AsteroidHP > 0 && a.expedition.Energy > 0 && a.expedition.Cargo < a.expedition.CargoCapacity
	if a.expedition.MiningIntent || canStart {
		actionWidth := 188 * s
		action := rect{object.X - actionWidth/2, marker.y + marker.h + 52*s, actionWidth, 48 * s}
		label := choose(a.expedition.MiningIntent, "STOP MINING", "MINE")
		icon := choose(a.expedition.MiningIntent, iconStop, iconMine)
		variant := choose(a.expedition.MiningIntent, worldActionWarning, worldActionPrimary)
		a.drawWorldAction(screen, action, icon, label, variant, false)
		a.click(action, func() {
			if a.expedition.ToggleMining() {
				a.expeditionScenario = choose(a.expedition.MiningIntent, ExpeditionMining, ExpeditionTargeted)
			}
		})
	}
	if a.expedition.MiningActive {
		a.drawTransientGain(screen, rect{object.X + object.Radius + 24*s, object.Y - 12*s, 126 * s, 30 * s}, "+1 ASTERITE", true)
	}
}

func (a *App) drawExpeditionHUD(screen *ebiten.Image) {
	w, h := float32(a.outsideWidth), float32(a.outsideHeight)
	s := a.expeditionUIScale()
	// The dock contracts before it can collide with the collapsed chat surface
	// at the 1280×720 review boundary, including at the largest supported scale.
	sidePadding := 28 * s
	minimumChatWidth := 260 * s
	minimumGap := 18 * s
	maximumDockWidth := w - 2*(sidePadding+minimumChatWidth+minimumGap)
	dockWidth := min(620*s, max(360*s, maximumDockWidth))
	dock := rect{(w - dockWidth) / 2, h - 24*s - 58*s, dockWidth, 58 * s}
	a.drawSurface(screen, dock, surfaceStyle{Fill: theme.Surface, Border: theme.BorderQuiet, Radius: theme.RadiusPanel, Shadow: true, EdgeLight: true})
	a.blockUI(dock)
	gap := 24 * s
	panelPadding := theme.PaddingPanel * s
	vitalWidth := (dock.w - 2*panelPadding - gap) / 2
	energyTone := choose(a.expedition.Energy/a.expedition.EnergyCapacity < .2, theme.Warning, theme.Accent)
	a.drawVitalIndicator(screen, rect{dock.x + panelPadding, dock.y + 8*s, vitalWidth, 42 * s}, vitalIndicatorSpec{
		Icon: iconEnergy, Label: "ENERGY", Value: fmt.Sprintf("%d%%", percentage(a.expedition.Energy, a.expedition.EnergyCapacity)), Amount: fraction(a.expedition.Energy, a.expedition.EnergyCapacity), Tone: energyTone,
	})
	cargoTone := choose(a.expedition.Cargo >= a.expedition.CargoCapacity, theme.Warning, theme.Accent)
	a.drawVitalIndicator(screen, rect{dock.x + panelPadding + vitalWidth + gap, dock.y + 8*s, vitalWidth, 42 * s}, vitalIndicatorSpec{
		Icon: iconCargo, Label: "CARGO", Value: fmt.Sprintf("%d / %d CU", a.expedition.Cargo, a.expedition.CargoCapacity), Amount: fraction(float64(a.expedition.Cargo), float64(a.expedition.CargoCapacity)), Tone: cargoTone,
	})

	showHull := a.expedition.Hull < a.expedition.HullCapacity*.7
	showRadiation := a.expedition.Radiation > 20
	if showHull || showRadiation {
		risk := rect{dock.x, dock.y - 66*s, dock.w, 56 * s}
		a.drawSurface(screen, risk, surfaceStyle{Fill: theme.SurfaceRaised, Border: mixColor(theme.BorderQuiet, theme.Danger, .35), Radius: theme.RadiusPanel, Shadow: true})
		a.blockUI(risk)
		riskCount := 0
		if showHull {
			riskCount++
		}
		if showRadiation {
			riskCount++
		}
		riskWidth := (risk.w - 2*panelPadding - float32(riskCount-1)*gap) / float32(riskCount)
		riskX := risk.x + panelPadding
		if showHull {
			a.drawVitalIndicator(screen, rect{riskX, risk.y + 7*s, riskWidth, 42 * s}, vitalIndicatorSpec{Icon: iconHull, Label: "HULL", Value: fmt.Sprintf("%d%%", percentage(a.expedition.Hull, a.expedition.HullCapacity)), Amount: fraction(a.expedition.Hull, a.expedition.HullCapacity), Tone: theme.Danger, Emphasized: true})
			riskX += riskWidth + gap
		}
		if showRadiation {
			a.drawVitalIndicator(screen, rect{riskX, risk.y + 7*s, riskWidth, 42 * s}, vitalIndicatorSpec{Icon: iconRadiation, Label: "RADIATION", Value: fmt.Sprintf("%d%%", int(math.Round(a.expedition.Radiation))), Amount: float32(a.expedition.Radiation / 100), Tone: choose(a.expedition.Radiation > 75, theme.Danger, theme.Warning), Emphasized: true})
		}
	}

	surfaceOpen := a.expedition.Workspace != ExpeditionWorkspaceNone || a.expeditionOverlay != expeditionOverlayNone
	if !surfaceOpen {
		a.drawExpeditionChat(screen)
		a.drawExpeditionCornerActions(screen)
	}
	a.drawStationHUDAction(screen)
}

func percentage(value, maximum float64) int {
	return int(math.Round(float64(fraction(value, maximum) * 100)))
}

func fraction(value, maximum float64) float32 {
	if maximum <= 0 {
		return 0
	}
	return max(float32(0), min(float32(1), float32(value/maximum)))
}

// Ebitengine's vector primitives consume premultiplied color.RGBA values.
// Keeping the conversion here prevents low-alpha world glows from turning
// into opaque-looking discs while leaving the theme's opaque semantic colors
// untouched.
func premultipliedRGBA(red, green, blue, alpha uint8) color.RGBA {
	return color.RGBA{
		R: uint8(uint16(red) * uint16(alpha) / 255),
		G: uint8(uint16(green) * uint16(alpha) / 255),
		B: uint8(uint16(blue) * uint16(alpha) / 255),
		A: alpha,
	}
}

func (a *App) drawExpeditionChat(screen *ebiten.Image) {
	w := float32(a.outsideWidth)
	h := float32(a.outsideHeight)
	s := a.expeditionUIScale()
	if !a.chatExpanded {
		sidePadding := 28 * s
		maximumDockWidth := w - 2*(sidePadding+260*s+18*s)
		dockWidth := min(620*s, max(360*s, maximumDockWidth))
		panelWidth := min(374*s, max(260*s, (w-dockWidth)/2-46*s))
		panel := rect{sidePadding, h - 24*s - 82*s, panelWidth, 82 * s}
		a.drawSurface(screen, panel, surfaceStyle{Fill: theme.Surface, Border: theme.BorderQuiet, Radius: theme.RadiusPanel, Shadow: true})
		a.blockUI(panel)
		a.drawIcon(screen, rect{panel.x + 10*s, panel.y + 8*s, 28 * s, 28 * s}, iconChat, theme.Accent)
		a.labelRoleVerticallyCentered(screen, "CHAT", rect{panel.x + 43*s, panel.y + 8*s, 72 * s, 28 * s}, typeCaption, theme.TextMuted)
		a.labelRole(screen, "Mara", panel.x+13*s, panel.y+41*s, typeCaption, theme.Accent)
		a.labelRole(screen, "Crystal Reach is quiet tonight.", panel.x+61*s, panel.y+41*s, typeCaption, theme.Text)
		a.click(panel, func() { a.chatExpanded = true })
		return
	}
	panel := rect{28 * s, h - 24*s - 254*s, 404 * s, 254 * s}
	a.drawSurface(screen, panel, panelSurface())
	a.blockUI(panel)
	a.drawIcon(screen, rect{panel.x + 12*s, panel.y + 10*s, 30 * s, 30 * s}, iconChat, theme.Accent)
	a.labelRoleVerticallyCentered(screen, "GLOBAL CHAT", rect{panel.x + 48*s, panel.y + 10*s, 160 * s, 30 * s}, typeLabel, theme.Text)
	close := rect{panel.x + panel.w - 46*s, panel.y + 8*s, 38 * s, 38 * s}
	a.drawIconButton(screen, close, iconClose, false, false)
	a.click(close, func() { a.chatExpanded = false; a.focusedField = -1 })
	messages := []struct{ name, text string }{{"Mara", "Crystal Reach is quiet tonight."}, {"Ivo", "Asterite near the outer rim."}, {"Nia", "Heading back with a full hold."}}
	for i, message := range messages {
		y := panel.y + 58*s + float32(i)*34*s
		a.labelRole(screen, message.name, panel.x+14*s, y, typeCaption, theme.Accent)
		a.labelRole(screen, message.text, panel.x+74*s, y, typeCaption, theme.Text)
	}
	field := rect{panel.x + 12*s, panel.y + panel.h - 56*s, panel.w - 104*s, theme.Components.FieldHeight * s}
	a.drawEditableTextField(screen, field, fieldChat, "", "Share a discovery…")
	send := rect{field.x + field.w + 8*s, field.y, 72 * s, field.h}
	a.drawStyledButton(screen, send, "SEND", buttonPrimary, a.pointerState(send, false, a.chatValue == ""))
	if a.chatValue != "" {
		a.click(send, func() { a.chatValue = ""; a.focusedField = -1 })
	}
}

func (a *App) drawExpeditionCornerActions(screen *ebiten.Image) {
	w, h := float32(a.outsideWidth), float32(a.outsideHeight)
	s := a.expeditionUIScale()
	buttonSize := theme.Components.IconButtonSize * s
	settings := rect{w - 28*s - buttonSize, h - 24*s - buttonSize, buttonSize, buttonSize}
	worldMap := rect{settings.x - buttonSize - 10*s, settings.y, buttonSize, buttonSize}
	a.drawIconButton(screen, worldMap, iconMap, a.expeditionOverlay == expeditionOverlayMap, false)
	a.drawIconButton(screen, settings, iconSettings, a.expeditionOverlay == expeditionOverlaySettings, false)
	a.click(worldMap, func() { a.expeditionOverlay = expeditionOverlayMap; a.chatExpanded = false; a.focusedField = -1 })
	a.click(settings, func() { a.expeditionOverlay = expeditionOverlaySettings; a.chatExpanded = false; a.focusedField = -1 })
	if a.legacyMinimap {
		// Keep a deliberate gap above the fixed corner actions. The radar must
		// never cover their painted or clickable bounds at any viewport size.
		radarSize := 176 * s
		radar := rect{w - 28*s - radarSize, settings.y - 16*s - radarSize, radarSize, radarSize}
		a.drawLegacyRadar(screen, radar)
		a.blockUI(radar)
	}
}

func (a *App) drawStationHUDAction(screen *ebiten.Image) {
	w, h := float32(a.outsideWidth), float32(a.outsideHeight)
	s := a.expeditionUIScale()
	if a.expedition.Returning {
		chip := rect{(w - 390*s) / 2, 28 * s, 390 * s, 46 * s}
		label := choose(a.expedition.RouteLabel == "", "STATION", a.expedition.RouteLabel)
		cancel := a.drawDestinationChip(screen, chip, label, "FINAL APPROACH")
		a.blockUI(chip)
		a.click(cancel, func() { a.expedition.Returning = false; a.expedition.RouteLabel = "" })
		return
	}
	action := a.expedition.StationAction()
	if action == ExpeditionStationActionNone {
		return
	}
	stationX, stationY := w*.79, h*.25
	bounds := rect{stationX - 112*s, stationY + 96*s, 224 * s, 50 * s}
	if action == ExpeditionStationActionEnter {
		// Docking range is the moment players wait for: pulse a halo around the
		// station and lift the dock action so proximity reads at a glance.
		pulse := float32(.5 + .5*math.Sin(float64(a.frame)*.09))
		haloColor := premultipliedRGBA(theme.Accent.R, theme.Accent.G, theme.Accent.B, uint8(30+40*pulse))
		a.strokeCircle(screen, stationX, stationY, 58+8*pulse, 2.5, haloColor, true)
		captionWidth := 208 * s
		caption := rect{stationX - captionWidth/2, bounds.y - 34*s, captionWidth, 26 * s}
		a.drawSurface(screen, caption, surfaceStyle{Fill: theme.SurfaceRaised, Border: mixColor(theme.BorderQuiet, theme.Accent, .45), Radius: caption.h / 2, Shadow: true})
		a.labelRoleCentered(screen, "WITHIN DOCKING RANGE", caption, typeCaption, theme.Text)
		a.drawWorldAction(screen, bounds, iconStation, "DOCK", worldActionPrimary, false)
	} else {
		a.drawWorldAction(screen, bounds, iconStation, "RETURN TO STATION", worldActionPrimary, false)
	}
	a.click(bounds, func() {
		a.hasWorldDestination = false
		a.expedition.ActivateStationAction()
	})
}

func (a *App) drawSettingsOverlay(screen *ebiten.Image) {
	// Like every raised surface, only the panel blocks the pointer; a press on
	// the visible world dismisses the settings and steers the ship.
	s := a.expeditionUIScale()
	w, h := float32(a.outsideWidth), float32(a.outsideHeight)
	a.drawSurfaceDim(screen, 132)
	panelWidth, panelHeight := min(720*s, w-64), min(430*s, h-64)
	panel := rect{(w - panelWidth) / 2, (h - panelHeight) / 2, panelWidth, panelHeight}
	a.blockUI(panel)
	a.drawSurface(screen, panel, panelSurface())
	close := rect{panel.x + panel.w - 58*s, panel.y + 14*s, 42 * s, 42 * s}
	a.drawIconButton(screen, close, iconClose, false, false)
	a.click(close, func() { a.expeditionOverlay = expeditionOverlayNone })

	a.labelRole(screen, "SETTINGS", panel.x+28*s, panel.y+24*s, typeDisplay, theme.Text)
	a.labelRole(screen, "Interface", panel.x+28*s, panel.y+78*s, typeHeading, theme.Text)
	stepperRows := []struct {
		label              string
		value              int
		suffix             string
		minimum, maximum   int
		decrease, increase func()
	}{
		{label: "UI scale", value: int(math.Round(a.uiScale * 100)), suffix: "%", minimum: 80, maximum: 125,
			decrease: func() { a.uiScale = max(.8, a.uiScale-.05) }, increase: func() { a.uiScale = min(1.25, a.uiScale+.05) }},
		{label: "Text size", value: int(math.Round(a.textScale * 100)), suffix: "%", minimum: 80, maximum: 140,
			decrease: func() { a.textScale = max(.8, a.textScale-.1) }, increase: func() { a.textScale = min(1.4, a.textScale+.1) }},
	}
	for i, row := range stepperRows {
		bounds := rect{panel.x + 28*s, panel.y + (112+float32(i)*60)*s, panel.w - 56*s, 44 * s}
		a.drawStepperControl(screen, bounds, row.label, row.value, row.suffix, row.minimum, row.maximum)
		_, minus, _, plus := a.stepperControlParts(bounds)
		if row.value > row.minimum {
			a.click(minus, row.decrease)
		}
		if row.value < row.maximum {
			a.click(plus, row.increase)
		}
	}
	rows := []struct {
		label string
		value *bool
	}{{"Legacy minimap", &a.legacyMinimap}, {"Reduced visual effects", &a.toggles[1]}}
	for i, row := range rows {
		y := panel.y + (246+float32(i)*62)*s
		bounds := rect{panel.x + 28*s, y, panel.w - 56*s, 46 * s}
		a.drawSurface(screen, bounds, surfaceStyle{Fill: theme.CanvasRaised, Border: theme.BorderQuiet, Radius: theme.RadiusControl})
		a.labelRoleVerticallyCentered(screen, row.label, rect{bounds.x + 14*s, bounds.y, bounds.w - 92*s, bounds.h}, typeBody, theme.Text)
		track := rect{bounds.x + bounds.w - 62*s, bounds.y + 14*s, 46 * s, 18 * s}
		a.drawToggle(screen, track, *row.value)
		value := row.value
		a.click(bounds, func() { *value = !*value })
	}
}

func (a *App) drawExpeditionLabControls(screen *ebiten.Image) {
	labels := []string{"Normal", "Target", "Mining", "Danger", "Station", "Docked"}
	w := min(float32(790), float32(a.outsideWidth)-40)
	bounds := rect{(float32(a.outsideWidth) - w) / 2, 18, w, 42}
	a.drawSurface(screen, bounds, surfaceStyle{Fill: theme.SurfaceRaised, Border: theme.BorderQuiet, Radius: theme.RadiusControl, Shadow: true})
	a.blockUI(bounds)
	selected := 0
	for i, scenario := range expeditionScenarios {
		if a.expeditionScenario == scenario {
			selected = i
		}
	}
	galleryWidth := float32(108)
	segments := rect{bounds.x, bounds.y, bounds.w - galleryWidth - 8, bounds.h}
	a.drawSegmentedControl(screen, segments, labels, selected)
	segmentWidth := segments.w / float32(len(labels))
	for i, label := range labels {
		_ = label
		segment := rect{segments.x + float32(i)*segmentWidth, segments.y, segmentWidth, segments.h}
		scenario := expeditionScenarios[i]
		a.click(segment, func() { a.SetExpeditionScenario(string(scenario)) })
	}
	gallery := rect{bounds.x + bounds.w - galleryWidth, bounds.y + 3, galleryWidth, bounds.h - 6}
	a.drawStyledButton(screen, gallery, "COMPONENTS", buttonQuiet, a.pointerState(gallery, false, false))
	a.click(gallery, func() { a.view = prototypeViewGallery; a.category = 6 })
}
