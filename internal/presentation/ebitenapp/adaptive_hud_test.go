package ebitenapp

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	gameclient "github.com/ignoxx/spaceminer/internal/client"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/session"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

func TestAdaptiveFlightLayoutStaysAnchoredAndClear(t *testing.T) {
	overlaps := func(a, b rectangle) bool {
		return a.x < b.x+b.width && a.x+a.width > b.x && a.y < b.y+b.height && a.y+a.height > b.y
	}
	for _, viewport := range [][2]int{{1280, 720}, {1506, 947}, {1920, 1080}, {2560, 1440}, {3440, 1440}} {
		for _, uiScale := range []float64{.75, 1, 1.5} {
			layout := layoutFor(viewport[0], viewport[1], uiScale)
			flight := layout.Flight
			if got, want := flight.Dock.x+flight.Dock.width/2, float32(viewport[0])/2; math.Abs(float64(got-want)) > .01 {
				t.Fatalf("%dx%d scale %.2f dock center %.2f, want %.2f", viewport[0], viewport[1], uiScale, got, want)
			}
			for name, r := range map[string]rectangle{
				"dock": flight.Dock, "risk": flight.Risk, "chat": flight.ChatCollapsed,
				"chat-expanded": flight.ChatExpanded, "map": flight.MapButton,
				"settings": flight.SettingsButton, "radar": flight.DebugRadar, "return": flight.ReturnChip,
			} {
				if r.width <= 0 || r.height <= 0 || r.x < 0 || r.y < 0 || r.x+r.width > float32(viewport[0]) || r.y+r.height > float32(viewport[1]) {
					t.Fatalf("%dx%d scale %.2f %s escaped viewport: %+v", viewport[0], viewport[1], uiScale, name, r)
				}
			}
			if overlaps(flight.Dock, flight.ChatCollapsed) || overlaps(flight.Dock, flight.MapButton) || overlaps(flight.MapButton, flight.SettingsButton) {
				t.Fatalf("%dx%d scale %.2f adaptive flight controls overlap", viewport[0], viewport[1], uiScale)
			}
			centerX, centerY := float32(viewport[0])/2, float32(viewport[1])/2
			if flight.Dock.contains(centerX, centerY) || flight.ChatExpanded.contains(centerX, centerY) {
				t.Fatalf("%dx%d scale %.2f flight chrome obscures world center", viewport[0], viewport[1], uiScale)
			}
		}
	}
}

func TestAdaptiveTargetActionAvailabilityMatchesMiningIntent(t *testing.T) {
	g := &game{
		mining: &spaceminerpb.PlayerMiningState{TargetAsteroidId: "rock", Energy: 10},
		cargo:  &spaceminerpb.CargoUpdate{Used: 1, Capacity: 10},
		asteroids: map[string]asteroidView{"rock": {
			state: &spaceminerpb.AsteroidState{AsteroidId: "rock", RemainingHp: 10, MaxHp: 10},
		}},
	}
	if !g.adaptiveTargetActionAvailable() {
		t.Fatal("valid selected asteroid did not expose Mine")
	}
	g.cargo.Used = g.cargo.Capacity
	if g.adaptiveTargetActionAvailable() {
		t.Fatal("full cargo exposed a new Mine action")
	}
	g.mining.MiningIntent = true
	if !g.adaptiveTargetActionAvailable() {
		t.Fatal("armed mining did not retain Stop while cargo was full")
	}
	g.mining.MiningIntent = false
	g.cargo.Used = 0
	g.asteroids["rock"].state.RemainingHp = 0
	if g.adaptiveTargetActionAvailable() {
		t.Fatal("depleted target exposed Mine")
	}
}

func TestAdaptiveTargetStatusPrioritisesDepletion(t *testing.T) {
	g := &game{
		mining: &spaceminerpb.PlayerMiningState{TargetAsteroidId: "rock", Energy: 10},
		cargo:  &spaceminerpb.CargoUpdate{Used: 10, Capacity: 10},
		asteroids: map[string]asteroidView{"rock": {
			state: &spaceminerpb.AsteroidState{AsteroidId: "rock", RemainingHp: 0, MaxHp: 10},
		}},
	}
	if status, _ := g.adaptiveTargetStatus(time.Unix(20, 0), nil); status != "DEPLETED" {
		t.Fatalf("depleted full-cargo target status = %q", status)
	}
}

func TestAdaptiveChatAndSettingsHaveMousePaths(t *testing.T) {
	g := &game{settings: DefaultSettings(), width: 1920, height: 1080}
	layout := layoutFor(g.width, g.height, 1)
	chat := g.adaptiveChatLayout(layout)
	handled, err := g.handleAdaptiveHUDPress(chat.Panel.x+8, chat.Panel.y+8, layout, time.Unix(20, 0))
	if err != nil || !handled || !g.chatExpanded {
		t.Fatalf("chat panel click = handled %t expanded %t err %v", handled, g.chatExpanded, err)
	}
	chat = g.adaptiveChatLayout(layout)
	if chat.Composer.x+chat.Composer.width+8*layout.Flight.FlightScale() != chat.Send.x {
		t.Fatalf("composer/send gap changed: composer=%+v send=%+v", chat.Composer, chat.Send)
	}
	g.settings.TextScale = 1.5
	chat = g.adaptiveChatLayout(layout)
	if got := galleryFitText("SEND", chat.Send.width-54, galleryLabel, .88*g.adaptiveTextScale()); got != "SEND" {
		t.Fatalf("maximum-text send label = %q, want fully visible", got)
	}
	composer := galleryFitTextTail("Found a rich prismite field│", chat.Composer.width-24*layout.Flight.FlightScale(), galleryBody, g.adaptiveTextScale())
	if !strings.HasSuffix(composer, "field│") {
		t.Fatalf("maximum-text composer lost its active tail: %q", composer)
	}
	handled, err = g.handleAdaptiveHUDPress(layout.Flight.SettingsButton.x+4, layout.Flight.SettingsButton.y+4, layout, time.Unix(20, 0))
	if err != nil || !handled || !g.settingsOpen {
		t.Fatalf("settings click = handled %t open %t err %v", handled, g.settingsOpen, err)
	}
}

func TestDebugRadarOwnsInputOnlyWhileVisible(t *testing.T) {
	g := &game{settings: DefaultSettings()}
	layout := layoutFor(1920, 1080, 1)
	x, y := layout.Flight.DebugRadar.x+2, layout.Flight.DebugRadar.y+2
	if g.uiAt(x, y, layout) {
		t.Fatal("hidden legacy radar retained an input hole")
	}
	g.debugLegacyRadar = true
	if !g.uiAt(x, y, layout) {
		t.Fatal("visible debug radar did not own its painted bounds")
	}
}

func TestAdaptiveRiskShowsRadiationForUnshieldedShip(t *testing.T) {
	g := &game{
		mining:        &spaceminerpb.PlayerMiningState{Hull: 100, MaxHull: 100, RadiationExposure: 2},
		currentShipID: "starter",
		content:       sessionContent{ships: []session.ShipDefinition{{ID: "starter", RadiationResistance: 0}}},
	}
	hull, radiation, resistance := g.adaptiveRiskVisibility(g.flightHUDReadout())
	if hull || !radiation || resistance != 0 {
		t.Fatalf("unshielded risk = hull %t radiation %t resistance %.1f", hull, radiation, resistance)
	}
}

func TestAdaptiveRadiationValueExplainsMissingProtection(t *testing.T) {
	if got := adaptiveRadiationValue(3, 0); got != "UNSHIELDED" {
		t.Fatalf("unshielded radiation value = %q", got)
	}
	if got := adaptiveRadiationValue(3, 5); got != "3 / 5" {
		t.Fatalf("shielded radiation value = %q", got)
	}
}

func TestAdaptiveStationActionIsContextual(t *testing.T) {
	now := time.Unix(20, 0)
	g := &game{
		settings: DefaultSettings(), width: 1920, height: 1080, playerShipID: "me",
		session: &gameclient.GameSession{Initial: session.InitialState{World: session.WorldSnapshot{PlayerShipID: "me"}}},
		station: &spaceminerpb.StationState{Docked: false},
		flights: map[string]*gameclient.Flight{"me": {State: movement.State{Position: movement.Point{}, Destination: movement.Point{}, UpdatedAt: now}}},
	}
	g.content.world.StationX = 5000
	if g.adaptiveStationAction(now).Visible {
		t.Fatal("distant station showed the proximity action")
	}
	g.content.world.StationX = 0
	if action := g.adaptiveStationAction(now); !action.Visible || action.Label != "RETURN TO STATION" {
		t.Fatalf("near station action = %+v", action)
	}
	g.station.Docked = true
	if action := g.adaptiveStationAction(now); !action.Visible || action.Label != "ENTER STATION" {
		t.Fatalf("docked station action = %+v", action)
	}
}

func stationEdgeTestGame(now time.Time) *game {
	g := &game{
		settings: DefaultSettings(), width: 1920, height: 1080,
		playerShipID: "me", currentShipID: "starter",
		session: &gameclient.GameSession{Initial: session.InitialState{World: session.WorldSnapshot{PlayerShipID: "me"}}},
		station: &spaceminerpb.StationState{Docked: false},
		flights: map[string]*gameclient.Flight{"me": {State: movement.State{Position: movement.Point{}, Destination: movement.Point{}, Speed: 120, UpdatedAt: now}}},
		content: sessionContent{ships: []session.ShipDefinition{{ID: "starter", Speed: 120}}},
	}
	return g
}

func TestAdaptiveStationEdgeIndicatorTracksEveryOffscreenDirection(t *testing.T) {
	now := time.Unix(20, 0)
	g := stationEdgeTestGame(now)
	for _, test := range []struct {
		name string
		at   movement.Point
		dx   float32
		dy   float32
	}{
		{"left", movement.Point{X: -5000}, -1, 0},
		{"right", movement.Point{X: 5000}, 1, 0},
		{"top", movement.Point{Y: -5000}, 0, -1},
		{"bottom", movement.Point{Y: 5000}, 0, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			g.content.world.StationX, g.content.world.StationY = test.at.X, test.at.Y
			action := g.adaptiveStationEdgeAction(now)
			if !action.Visible {
				t.Fatal("offscreen station did not produce an edge indicator")
			}
			if action.DirectionX*test.dx+action.DirectionY*test.dy < .99 {
				t.Fatalf("direction = %.2f, %.2f; want toward %.0f, %.0f", action.DirectionX, action.DirectionY, test.dx, test.dy)
			}
			if action.Bounds.x < 0 || action.Bounds.y < 0 || action.Bounds.x+action.Bounds.width > float32(g.width) || action.Bounds.y+action.Bounds.height > float32(g.height) {
				t.Fatalf("indicator %+v escaped viewport", action.Bounds)
			}
			nearestEdge := min(action.Bounds.x, action.Bounds.y, float32(g.width)-action.Bounds.x-action.Bounds.width, float32(g.height)-action.Bounds.y-action.Bounds.height)
			if nearestEdge > 13 {
				t.Fatalf("indicator %+v is %.1f px from its nearest edge", action.Bounds, nearestEdge)
			}
		})
	}
	g.content.world.StationX, g.content.world.StationY = 400, 0
	if action := g.adaptiveStationEdgeAction(now); action.Visible {
		t.Fatalf("onscreen station produced edge indicator %+v", action)
	}
}

func TestAdaptiveStationEdgeIndicatorAvoidsPaintedHUD(t *testing.T) {
	now := time.Unix(20, 0)
	g := stationEdgeTestGame(now)
	g.notifications = []notification{{Kind: notificationDiscovery, Message: "Prototype Prismite", At: now}}
	for _, station := range []movement.Point{
		{X: -7500, Y: 5000}, // bottom-left chat
		{X: 8500, Y: 5000},  // bottom-right controls
		{X: 0, Y: -5000},    // top notifications
	} {
		g.content.world.StationX, g.content.world.StationY = station.X, station.Y
		action := g.adaptiveStationEdgeAction(now)
		if !action.Visible {
			t.Fatalf("station %+v did not produce an edge indicator", station)
		}
		layout := layoutFor(g.width, g.height, g.settings.UIScale)
		for _, blocker := range g.stationEdgeBlockers(layout, now) {
			if rectanglesOverlap(action.Bounds, blocker) {
				t.Fatalf("station %+v indicator %+v overlaps HUD %+v", station, action.Bounds, blocker)
			}
		}
	}
	g.settings.Diagnostics = true
	g.content.world.StationX, g.content.world.StationY = 5000, 0
	action := g.adaptiveStationEdgeAction(now)
	if rectanglesOverlap(action.Bounds, diagnosticsPanelLayout(g.width, g.height).Panel) {
		t.Fatalf("diagnostics indicator %+v overlaps telemetry panel", action.Bounds)
	}
}

func TestAdaptiveStationEdgeIndicatorStartsReturnFlight(t *testing.T) {
	now := time.Unix(20, 0)
	g := stationEdgeTestGame(now)
	station := movement.Point{X: 5000, Y: -2200}
	g.content.world.StationX, g.content.world.StationY = station.X, station.Y
	var sent movement.Point
	g.sendMoveTo = func(_ context.Context, destination movement.Point) error {
		sent = destination
		return nil
	}
	action := g.adaptiveStationEdgeAction(now)
	handled, err := g.handleAdaptiveHUDPress(action.Bounds.x+action.Bounds.width/2, action.Bounds.y+action.Bounds.height/2, layoutFor(g.width, g.height, 1), now)
	if err != nil {
		t.Fatal(err)
	}
	if !handled || sent != station || !g.returningToStation() {
		t.Fatalf("edge click handled=%t sent=%+v returning=%t; want station %+v", handled, sent, g.returningToStation(), station)
	}
	if active := g.adaptiveStationEdgeAction(now); !active.Visible || !active.Active {
		t.Fatalf("returning indicator = %+v; want visible active state", active)
	}
}

func TestAdaptiveWorldActionsAvoidPaintedFlightHUD(t *testing.T) {
	g := &game{settings: DefaultSettings(), width: 1920, height: 1080}
	layout := layoutFor(g.width, g.height, 1)
	for _, blocker := range []rectangle{layout.Flight.Dock, layout.Flight.ChatCollapsed, layout.Flight.MapButton, layout.Flight.SettingsButton} {
		action := rectangle{x: blocker.x + 4, y: blocker.y + 4, width: min(float32(180), blocker.width), height: 48}
		adjusted := g.adaptiveAvoidHUD(action, layout, 12)
		if rectanglesOverlap(adjusted, blocker) {
			t.Fatalf("action %+v still overlaps blocker %+v after adjustment", adjusted, blocker)
		}
	}
}

func TestHUDReadoutFractionsClampPresentationValues(t *testing.T) {
	for _, test := range []struct {
		value, maximum float64
		want           float32
	}{
		{value: -1, maximum: 100, want: 0},
		{value: 25, maximum: 100, want: .25},
		{value: 200, maximum: 100, want: 1},
		{value: 10, maximum: 0, want: 0},
	} {
		if got := hudFraction(test.value, test.maximum); got != test.want {
			t.Fatalf("hudFraction(%v,%v)=%.2f, want %.2f", test.value, test.maximum, got, test.want)
		}
	}
}
