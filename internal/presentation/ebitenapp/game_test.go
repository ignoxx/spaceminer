package ebitenapp

import (
	"context"
	"fmt"
	"image/color"
	"strings"
	"testing"
	"time"

	gameclient "github.com/ignoxx/spaceminer/internal/client"
	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/presentation"
	"github.com/ignoxx/spaceminer/internal/session"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

func TestAsteroidHitTestingUsesWorldCoordinates(t *testing.T) {
	now := time.Unix(10, 0)
	asteroids := map[string]asteroidView{
		"authoritative": {
			state: &spaceminerpb.AsteroidState{
				AsteroidId: "authoritative",
				Position:   &spaceminerpb.QuantizedPoint{X: 10000, Y: -4000},
			},
			receivedAt: now,
		},
	}
	if id, hit := asteroidAt(movement.Point{X: 1002, Y: -399}, asteroids, now, 28); !hit || id != "authoritative" {
		t.Fatalf("hit = %q, %v", id, hit)
	}
	if _, hit := asteroidAt(movement.Point{X: 0, Y: 0}, asteroids, now, 28); hit {
		t.Fatal("hit asteroid outside world-space radius")
	}
}

func TestDepletedAsteroidIsUnavailableToConnectedHitTesting(t *testing.T) {
	now := time.Unix(10, 0)
	asteroids := map[string]asteroidView{
		"depleted": {
			state: &spaceminerpb.AsteroidState{
				AsteroidId: "depleted",
				Position:   &spaceminerpb.QuantizedPoint{X: 100, Y: 100},
				Depleted:   true,
			},
			receivedAt: now,
		},
	}

	if id, hit := asteroidAt(movement.Point{X: 10, Y: 10}, asteroids, now, 28); hit {
		t.Fatalf("depleted asteroid remained mineable through connected hit testing: %q", id)
	}
}

func TestAuthoritativeAsteroidLifecycleSelectsWorldAndMinimapPresentation(t *testing.T) {
	state := &spaceminerpb.AsteroidState{AsteroidId: "asteroid", RemainingHp: 20, MaxHp: 20}
	if got := worldPresentationForAsteroid(state); got != asteroidWorldSprite {
		t.Fatalf("available world presentation = %v", got)
	}
	if got := minimapMarkerForAsteroid(state); got != asteroidMinimapAvailable {
		t.Fatalf("available minimap marker = %v", got)
	}

	state.RemainingHp = 0
	state.Depleted = true
	if got := worldPresentationForAsteroid(state); got != asteroidWorldDepletedPlaceholder {
		t.Fatalf("depleted world presentation = %v", got)
	}
	if got := minimapMarkerForAsteroid(state); got != asteroidMinimapDepleted {
		t.Fatalf("depleted minimap marker = %v", got)
	}

	state.RemainingHp = state.MaxHp
	state.Depleted = false
	if got := worldPresentationForAsteroid(state); got != asteroidWorldSprite {
		t.Fatalf("respawned world presentation = %v", got)
	}
	if got := minimapMarkerForAsteroid(state); got != asteroidMinimapAvailable {
		t.Fatalf("respawned minimap marker = %v", got)
	}
}

func TestDepletedWorldPlaceholderAndMinimapMarkerHaveDistinctStyles(t *testing.T) {
	if depletedAsteroidPlaceholderLabel == "" {
		t.Fatal("depleted world placeholder has no visible label")
	}
	if asteroidMinimapAvailable == asteroidMinimapDepleted {
		t.Fatal("depleted minimap marker does not select a distinct rendering branch")
	}
}

func TestConnectedInterestEventsAddAndRemoveAsteroidViews(t *testing.T) {
	g := &game{
		flights:   map[string]*gameclient.Flight{"asteroid:new-field": {}},
		asteroids: make(map[string]asteroidView),
	}
	receivedAt := time.Unix(10, 0)
	asteroid := &spaceminerpb.AsteroidState{AsteroidId: "asteroid:new-field"}
	if !g.applyInterestEvent(gameclient.EntityEvent{Asteroid: asteroid}, receivedAt) {
		t.Fatal("authoritative asteroid addition was not handled")
	}
	view, exists := g.asteroids[asteroid.AsteroidId]
	if !exists || view.state != asteroid || view.receivedAt != receivedAt {
		t.Fatalf("connected asteroid view = %+v, exists=%v", view, exists)
	}
	if !g.applyInterestEvent(gameclient.EntityEvent{LeftEntityID: asteroid.AsteroidId}, receivedAt.Add(time.Second)) {
		t.Fatal("authoritative entity leave was not handled")
	}
	if _, exists := g.asteroids[asteroid.AsteroidId]; exists {
		t.Fatal("irrelevant asteroid remained in connected presentation state")
	}
	if _, exists := g.flights[asteroid.AsteroidId]; exists {
		t.Fatal("entity leave no longer removed matching flight state")
	}
	if g.applyInterestEvent(gameclient.EntityEvent{}, receivedAt) {
		t.Fatal("unrelated connected event was consumed")
	}
}

func TestAuthoritativeMiningProgressClearsStaleRejection(t *testing.T) {
	g := &game{
		mining:          &spaceminerpb.PlayerMiningState{TargetAsteroidId: "old"},
		miningRejection: "asteroid is out of mining range",
	}
	g.applyMiningState(&spaceminerpb.PlayerMiningState{TargetAsteroidId: "new"})
	if g.miningRejection != "" {
		t.Fatalf("target change retained rejection %q", g.miningRejection)
	}
	g.mining = &spaceminerpb.PlayerMiningState{TargetAsteroidId: "new", MiningIntent: true}
	g.miningRejection = "asteroid is out of mining range"
	g.applyMiningState(&spaceminerpb.PlayerMiningState{TargetAsteroidId: "new"})
	if g.miningRejection != "" {
		t.Fatalf("cancelled mining retained rejection %q", g.miningRejection)
	}
	g.miningRejection = "insufficient energy"
	g.applyMiningState(&spaceminerpb.PlayerMiningState{TargetAsteroidId: "new", MiningIntent: true, MiningActive: true})
	if g.miningRejection != "" {
		t.Fatalf("active mining retained rejection %q", g.miningRejection)
	}
}

func TestShipHitTestingExcludesOwnShipAndCapturesOtherEntity(t *testing.T) {
	now := time.Unix(1, 0)
	flights := map[string]*gameclient.Flight{"me": {State: movement.State{Position: movement.Point{X: 0}, UpdatedAt: now}}, "other": {State: movement.State{Position: movement.Point{X: 100}, UpdatedAt: now}}}
	if !shipAt(movement.Point{X: 101}, flights, "me", now, 28) {
		t.Fatal("other ship not interactive")
	}
	if id, hit := shipIDAt(movement.Point{X: 101}, flights, "me", now, 28); !hit || id != "other" {
		t.Fatalf("profile ship hit=%q, %v", id, hit)
	}
	if shipAt(movement.Point{}, flights, "me", now, 28) {
		t.Fatal("own ship captured movement")
	}
}

func TestHeldMovementPredictsAtMultipleAuthoredShipSpeeds(t *testing.T) {
	for _, speed := range []float64{120, 420} {
		t.Run(fmt.Sprintf("%.0f_game_units_per_second", speed), func(t *testing.T) {
			now := time.Unix(1, 0)
			g := &game{
				input:         gameclient.NewDestinationInput(),
				flights:       map[string]*gameclient.Flight{"me": {State: movement.State{UpdatedAt: now}}},
				currentShipID: "selected",
				content:       sessionContent{ships: []session.ShipDefinition{{ID: "selected", Speed: speed}}},
			}
			first := movement.Point{X: 1000}
			if point, sent := g.updateDestinationInput("me", true, true, first, false, now); !sent || point != first {
				t.Fatalf("initial press = %+v, sent=%v", point, sent)
			}
			heldAt := now.Add(101 * time.Millisecond)
			held := movement.Point{X: 2000}
			if point, sent := g.updateDestinationInput("me", false, true, held, false, heldAt); !sent || point != held {
				t.Fatalf("held update = %+v, sent=%v", point, sent)
			}
			state := g.flights["me"].State
			if state.Speed != speed {
				t.Fatalf("predicted speed = %v, want authored %v", state.Speed, speed)
			}
			wantPosition := speed * .101
			if state.Position.X != wantPosition {
				t.Fatalf("held prediction advanced to %v, want %v", state.Position.X, wantPosition)
			}
			if state.Destination != held {
				t.Fatalf("held destination = %+v, want %+v", state.Destination, held)
			}
			wireX, wireY := movement.Quantize(movement.Point{X: wantPosition})
			authoritative := movement.State{
				Position:    movement.Dequantize(wireX, wireY),
				Destination: held,
				Speed:       speed,
				UpdatedAt:   heldAt,
			}
			if authoritative.Position == state.Position {
				t.Fatal("reconciliation fixture did not include wire quantization error")
			}
			g.flights["me"].Correct(authoritative, heldAt)
			reconciled := g.flights["me"].State
			if reconciled.Position != state.Position || reconciled.Speed != speed || reconciled.Destination != held {
				t.Fatalf("zero-latency reconciliation changed prediction: before=%+v after=%+v", state, reconciled)
			}
		})
	}
}

func TestHeldMovementPredictionContinuesAcrossInteractiveRegions(t *testing.T) {
	now := time.Unix(1, 0)
	g := &game{
		input:         gameclient.NewDestinationInput(),
		flights:       map[string]*gameclient.Flight{"me": {State: movement.State{UpdatedAt: now}}},
		currentShipID: "selected",
		content:       sessionContent{ships: []session.ShipDefinition{{ID: "selected", Speed: 120}}},
	}
	if _, sent := g.updateDestinationInput("me", true, true, movement.Point{X: 1000}, false, now); !sent {
		t.Fatal("initial world press did not start travel")
	}
	crossed := movement.Point{X: 1100}
	if point, sent := g.updateDestinationInput("me", false, true, crossed, true, now.Add(100*time.Millisecond)); !sent || point != crossed {
		t.Fatalf("crossing interactive region produced point=%+v sent=%v", point, sent)
	}
	if destination := g.flights["me"].State.Destination; destination != crossed {
		t.Fatalf("local prediction destination = %+v, want crossed cursor %+v", destination, crossed)
	}
	if g.travel.OrdinaryDestination == nil || *g.travel.OrdinaryDestination != crossed {
		t.Fatalf("presented destination = %+v, want crossed cursor %+v", g.travel.OrdinaryDestination, crossed)
	}
	returned := movement.Point{X: 1200}
	if point, sent := g.updateDestinationInput("me", false, true, returned, false, now.Add(200*time.Millisecond)); !sent || point != returned {
		t.Fatalf("returning to world produced point=%+v sent=%v", point, sent)
	}
}

func TestWorldOwnedHeldGestureDoesNotActivateCrossedPresentationHandlers(t *testing.T) {
	now := time.Unix(1, 0)
	g := &game{
		session: &gameclient.GameSession{Initial: session.InitialState{World: session.WorldSnapshot{
			PlayerShipID: "me",
		}}},
		input:     gameclient.NewDestinationInput(),
		flights:   map[string]*gameclient.Flight{"me": {State: movement.State{UpdatedAt: now}}},
		asteroids: make(map[string]asteroidView),
		chat: []*spaceminerpb.ChatMessage{{
			AccountId: "chat-account",
		}},
		currentShipID: "selected",
		content:       sessionContent{ships: []session.ShipDefinition{{ID: "selected", Speed: 120}}},
		settings:      DefaultSettings(),
		station:       &spaceminerpb.StationState{Docked: true},
		width:         1280,
		height:        720,
	}
	if _, sent := g.updateDestinationInput("me", true, true, movement.Point{X: 1000}, false, now); !sent {
		t.Fatal("initial world press did not own the gesture")
	}

	layout := layoutFor(g.width, g.height, g.settings.UIScale)
	for _, crossed := range []struct {
		name string
		x, y int
	}{
		{"controls affordance", int(controlsAccessRect(layout.Status).x + 2), int(controlsAccessRect(layout.Status).y + 2)},
		{"station affordance", int(stationAccessRect(layout.Status).x + 2), int(stationAccessRect(layout.Status).y + 2)},
		{"chat", int(layout.Chat.x + 2), int(layout.Chat.y + 50)},
		{"minimap", int(layout.Minimap.x + 2), int(layout.Minimap.y + 2)},
	} {
		t.Run(crossed.name, func(t *testing.T) {
			if err := g.updatePointer(now.Add(50*time.Millisecond), crossed.x, crossed.y, false, true); err != nil {
				t.Fatalf("crossing handler: %v", err)
			}
			if g.controlsOpen || g.stationOpen || g.profileOpen || g.profileAccountID != "" || g.moderationAccountID != "" {
				t.Fatalf("crossed handler activated state: controls=%v station=%v profile=%v profile_account=%q moderation_account=%q",
					g.controlsOpen, g.stationOpen, g.profileOpen, g.profileAccountID, g.moderationAccountID)
			}
		})
	}

	g.settings.Diagnostics = true
	if err := g.updatePointer(now.Add(50*time.Millisecond), int(layout.Diagnostics.x+2), int(layout.Diagnostics.y+2), false, true); err != nil {
		t.Fatalf("crossing diagnostics handler: %v", err)
	}

	g.stationOpen = true
	tabWidth := (float32(1120) - 56) / float32(len(stationTabs))
	stationScale := layout.Station.width / 1120
	stationTabX := layout.Station.x + (28+tabWidth*1.5)*stationScale
	stationTabY := layout.Station.y + 100*stationScale
	if err := g.updatePointer(now.Add(50*time.Millisecond), int(stationTabX), int(stationTabY), false, true); err != nil {
		t.Fatalf("crossing station tab handler: %v", err)
	}
	if g.stationTab != 0 {
		t.Fatalf("crossed station tab selected tab %d", g.stationTab)
	}
	g.stationOpen = false

	g.profileOpen = true
	if err := g.updatePointer(now.Add(50*time.Millisecond), int(layout.Profile.x+2), int(layout.Profile.y+2), false, true); err != nil {
		t.Fatalf("crossing profile surface: %v", err)
	}
	if !g.profileOpen {
		t.Fatal("crossed profile surface changed profile state")
	}
	g.profileOpen = false

	centerX, centerY := g.width/2, g.height/2
	center := movement.Point{}
	g.flights["other"] = &gameclient.Flight{State: movement.State{Position: center, UpdatedAt: now}}
	if err := g.updatePointer(now.Add(50*time.Millisecond), centerX, centerY, false, true); err != nil {
		t.Fatalf("crossing ship handler: %v", err)
	}
	if g.profileOpen {
		t.Fatal("crossed ship opened profile")
	}
	delete(g.flights, "other")

	g.asteroids["target"] = asteroidView{
		state:      &spaceminerpb.AsteroidState{AsteroidId: "target", Position: &spaceminerpb.QuantizedPoint{}},
		receivedAt: now,
	}
	if err := g.updatePointer(now.Add(50*time.Millisecond), centerX, centerY, false, true); err != nil {
		t.Fatalf("crossing asteroid handler: %v", err)
	}
	if g.mining != nil {
		t.Fatalf("crossed asteroid changed target state: %+v", g.mining)
	}
	delete(g.asteroids, "target")

	g.personalMap = exploration.NewMap()
	g.personalMap.Destinations["saved"] = exploration.SavedCoordinate{ID: "saved", Point: center}
	if err := g.updatePointer(now.Add(50*time.Millisecond), centerX, centerY, false, true); err != nil {
		t.Fatalf("crossing saved-destination handler: %v", err)
	}
	if g.travel.ActiveAutopilot != nil || g.travel.SelectedSaved != nil {
		t.Fatalf("crossed saved destination activated autopilot: %+v", g.travel)
	}
}

func TestMovementWaitsForAuthoredSelectedShipBeforeAcceptingInput(t *testing.T) {
	now := time.Unix(1, 0)
	g := &game{input: gameclient.NewDestinationInput(), flights: map[string]*gameclient.Flight{"me": {State: movement.State{UpdatedAt: now}}}}
	if _, sent := g.updateDestinationInput("me", true, true, movement.Point{X: 1000}, false, now); sent {
		t.Fatal("movement sent before the selected authored ship was known")
	}
	g.currentShipID = "selected"
	g.content.ships = []session.ShipDefinition{{ID: "selected", Speed: 120}}
	if _, sent := g.updateDestinationInput("me", false, true, movement.Point{X: 1001}, false, now.Add(time.Second)); sent {
		t.Fatal("gated press became movement without a new world press")
	}
	if _, sent := g.updateDestinationInput("me", true, true, movement.Point{X: 1002}, false, now.Add(2*time.Second)); !sent {
		t.Fatal("new press did not predict after selected ship initialization")
	}
}

func TestHeldMovementAdvancesEveryFrameBetweenBoundedSends(t *testing.T) {
	for _, speed := range []float64{120, 420} {
		for _, fps := range []int{60, 120, 144} {
			t.Run(fmt.Sprintf("%.0f_gu_%d_fps", speed, fps), func(t *testing.T) {
				started := time.Unix(1, 0)
				g := &game{
					input:         gameclient.NewDestinationInput(),
					flights:       map[string]*gameclient.Flight{"me": {State: movement.State{UpdatedAt: started}}},
					currentShipID: "selected",
					content:       sessionContent{ships: []session.ShipDefinition{{ID: "selected", Speed: speed}}},
				}
				if _, sent := g.updateDestinationInput("me", true, true, movement.Point{X: 10000}, false, started); !sent {
					t.Fatal("initial movement was not accepted")
				}
				previousPosition := 0.0
				lastSent, sends := started, 1
				frameStep := time.Second / time.Duration(fps)
				for frame := 1; frame <= fps/2; frame++ {
					at := started.Add(time.Duration(frame) * frameStep)
					cursor := movement.Point{X: 10000 + float64(frame)}
					point, sent := g.updateDestinationInput("me", false, true, cursor, false, at)
					if sent {
						if at.Sub(lastSent) < 100*time.Millisecond {
							t.Fatalf("send interval = %s, want at least 100ms", at.Sub(lastSent))
						}
						lastSent, sends = at, sends+1
						wireX, wireY := movement.Quantize(movement.Point{X: speed * at.Sub(started).Seconds()})
						g.flights["me"].Correct(movement.State{
							Position: movement.Dequantize(wireX, wireY), Destination: point, Speed: speed, UpdatedAt: at,
						}, at)
					}
					position := g.flights["me"].State.At(at).Position.X
					if position <= previousPosition {
						t.Fatalf("frame %d position = %v after %v; movement did not advance continuously", frame, position, previousPosition)
					}
					previousPosition = position
				}
				if sends < 4 || sends > 6 {
					t.Fatalf("held movement sends = %d over 500ms, want bounded 10Hz cadence", sends)
				}
			})
		}
	}
}

func TestMovementStartDeliveryCannotReplaceNewerRemoteFlight(t *testing.T) {
	base := time.Unix(50, 0)
	g := &game{flights: make(map[string]*gameclient.Flight)}
	idle := &spaceminerpb.MovementUpdate{
		ShipId: "other", Start: &spaceminerpb.QuantizedPoint{X: 100}, Destination: &spaceminerpb.QuantizedPoint{X: 100},
		ServerTimeMillis: base.UnixMilli(),
	}
	if !g.seedMovementUpdate(idle, base) {
		t.Fatal("idle remote state was not seeded")
	}
	startedAt := base.Add(time.Second)
	started := &spaceminerpb.MovementUpdate{
		ShipId: "other", Start: &spaceminerpb.QuantizedPoint{X: 100}, Destination: &spaceminerpb.QuantizedPoint{X: 10000},
		Speed: 1200, Moving: true, ServerTimeMillis: startedAt.UnixMilli(),
	}
	deliveredAt := startedAt.Add(100 * time.Millisecond)
	if !g.applyMovementUpdate(started, deliveredAt) {
		t.Fatal("movement-start delivery was rejected")
	}
	position := g.flights["other"].State.Position.X
	if position != 22 || position == 1000 {
		t.Fatalf("remote position after movement-start delivery = %v, want reconstructed 22 without destination teleport", position)
	}
	stale := &spaceminerpb.MovementUpdate{
		ShipId: "other", Start: &spaceminerpb.QuantizedPoint{X: 100}, Destination: &spaceminerpb.QuantizedPoint{X: -10000},
		Speed: 1200, Moving: true, ServerTimeMillis: base.Add(500 * time.Millisecond).UnixMilli(),
	}
	if g.applyMovementUpdate(stale, deliveredAt.Add(time.Second)) {
		t.Fatal("out-of-order remote movement replaced newer flight")
	}
	if got := g.flights["other"].State.Destination.X; got != 1000 {
		t.Fatalf("stale remote destination = %v, want 1000", got)
	}
}

func TestConnectedShipVisualUsesAuthoritativeSelectedShipWhereKnown(t *testing.T) {
	ships := []session.ShipDefinition{{ID: "starter", Visual: "images/ships/starter.png"}}
	if got := shipVisualForEntity("player-entity", "player-entity", "starter", ships); got != "images/ships/starter.png" {
		t.Fatalf("local ship visual = %q", got)
	}
	if got := shipVisualForEntity("other-entity", "player-entity", "starter", ships); got != "" {
		t.Fatalf("unknown remote ship invented visual %q", got)
	}
	if got := shipVisualForEntity("player-entity", "player-entity", "unknown", ships); got != "" {
		t.Fatalf("unknown selected ship invented visual %q", got)
	}
}

func TestStationWorkspaceOwnsInputAndUsesProgressiveTabs(t *testing.T) {
	g := &game{settings: DefaultSettings(), stationOpen: true, station: &spaceminerpb.StationState{Docked: true, OwnedShips: []*spaceminerpb.OwnedShip{{ShipId: "starter", Usable: true}}}}
	layout := layoutFor(2560, 1440, 1)
	if !g.uiAt(layout.Station.x+10, layout.Station.y+10, layout) {
		t.Fatal("station workspace leaked input to world")
	}
	if len(stationTabs) != 6 || stationTabs[0] != "CARGO" || stationTabs[5] != "PROFILE" {
		t.Fatalf("station tabs=%v", stationTabs)
	}
	if g.ownedShip("starter") == nil || g.ownedShip("hidden") != nil {
		t.Fatal("hangar ownership projection is not authoritative")
	}
}

func TestReturnedExpeditionOpensOpaqueSummaryAtSupportedSizes(t *testing.T) {
	g := &game{settings: DefaultSettings()}
	g.applyStationState(&spaceminerpb.StationState{Docked: false})
	g.saleResult = &spaceminerpb.SaleResult{Accepted: true}
	g.applyStationState(&spaceminerpb.StationState{Docked: true})
	summary := &spaceminerpb.ExpeditionSummary{ExpeditionNumber: 8, ShipId: "starter"}
	g.applyExpeditionSummary(summary)

	if !g.stationOpen || g.stationTab != 1 || g.expeditionSummary == nil || g.expeditionSummary.ExpeditionNumber != 8 || g.expeditionSummary.ShipId != "starter" {
		t.Fatalf("returned workspace open=%v tab=%d summary=%+v, want open RETURN expedition 8", g.stationOpen, g.stationTab, g.expeditionSummary)
	}
	if g.saleResult != nil {
		t.Fatal("new expedition summary retained the previous expedition sale result")
	}
	panel := color.RGBA{R: 9, G: 24, B: 43, A: 232}
	if got := stationWorkspaceFill(panel); got.R != panel.R || got.G != panel.G || got.B != panel.B || got.A != 255 {
		t.Fatalf("station workspace fill = %+v, want original colour with opaque alpha", got)
	}

	viewports := []struct {
		name          string
		width, height int
	}{
		{name: "minimum supported", width: 1280, height: 720},
		{name: "reported Retina logical viewport", width: 1506, height: 947},
		{name: "reference supported", width: 2560, height: 1440},
	}
	for _, viewport := range viewports {
		for _, scale := range []float64{.75, 1, 1.5} {
			layout := layoutFor(viewport.width, viewport.height, scale)
			station := layout.Station
			if station.x < 0 || station.y < 0 || station.x+station.width > float32(viewport.width) || station.y+station.height > float32(viewport.height) {
				t.Fatalf("%s %dx%d scale %.2f returned station outside viewport: %+v", viewport.name, viewport.width, viewport.height, scale, station)
			}
			if !g.uiAt(station.x+station.width/2, station.y+station.height/2, layout) {
				t.Fatalf("%s %dx%d scale %.2f returned station did not retain modal input ownership", viewport.name, viewport.width, viewport.height, scale)
			}
		}
	}
}

func TestFreshStationStateOpensAndDepartureWinsOverProfileReply(t *testing.T) {
	g := &game{}
	g.applyStationState(&spaceminerpb.StationState{Docked: true, Credits: 12})
	if !g.stationOpen || g.credits != 12 {
		t.Fatalf("fresh docked state open=%v credits=%d", g.stationOpen, g.credits)
	}
	g.stationOpen = false
	requestID := g.beginProfileRequest("neighbour-account")
	if !g.applyProfile(&spaceminerpb.PublicProfile{DisplayName: "Neighbour", RequestId: requestID}) {
		t.Fatal("current profile reply was not applied")
	}
	layout := layoutFor(2560, 1440, 1)
	if g.uiAt(1200, 700, layout) {
		t.Fatal("lightweight profile overlay captured unrelated world input")
	}
	if !g.uiAt(layout.Profile.x+2, layout.Profile.y+2, layout) {
		t.Fatal("profile overlay did not own its own input")
	}
	g.applyStationState(&spaceminerpb.StationState{Docked: false})
	if g.applyProfile(&spaceminerpb.PublicProfile{DisplayName: "Neighbour", RequestId: requestID}) {
		t.Fatal("delayed profile reply reopened focus after departure")
	}
	if g.stationOpen || g.profileOpen || g.profile != nil || g.profileAccountID != "" {
		t.Fatalf("departure station=%v profile=%v account=%q", g.stationOpen, g.profileOpen, g.profileAccountID)
	}
}

func TestChatProfileSelectionMovesAndRejectsDelayedReplies(t *testing.T) {
	message := &spaceminerpb.ChatMessage{AccountId: "first-account", DisplayName: "First", Text: "hello"}
	g := &game{chat: []*spaceminerpb.ChatMessage{message}}
	firstRequest := g.selectChatIdentity(message.AccountId)
	if firstRequest == 0 || !g.profileOpen || g.profileAccountID != message.AccountId {
		t.Fatalf("chat selection request=%d open=%v account=%q", firstRequest, g.profileOpen, g.profileAccountID)
	}
	if got := g.chatIdentityMarker(message.AccountId); got != "PROFILE · " {
		t.Fatalf("non-admin marker=%q", got)
	}
	if g.moderationAccountID != "" {
		t.Fatalf("ordinary profile selection changed moderation target %q", g.moderationAccountID)
	}
	if message.AccountId != "first-account" || message.DisplayName != "First" {
		t.Fatalf("presentation selection mutated authoritative chat identity: %+v", message)
	}

	secondRequest := g.selectChatIdentity("second-account")
	if secondRequest <= firstRequest || g.profileAccountID != "second-account" {
		t.Fatalf("replacement request=%d after %d account=%q", secondRequest, firstRequest, g.profileAccountID)
	}
	if got := g.chatIdentityMarker("first-account"); got != "" {
		t.Fatalf("old identity retained marker %q", got)
	}
	if g.applyProfile(&spaceminerpb.PublicProfile{DisplayName: "First", RequestId: firstRequest}) {
		t.Fatal("delayed replaced profile reply was applied")
	}
	if !g.applyProfile(&spaceminerpb.PublicProfile{DisplayName: "Second", RequestId: secondRequest}) {
		t.Fatal("current replacement profile reply was rejected")
	}
	if g.profile == nil || g.profile.DisplayName != "Second" {
		t.Fatalf("replacement profile=%+v", g.profile)
	}
}

func TestProfileDismissalsClearTransientFocus(t *testing.T) {
	inputs := map[string]profileDismissInput{
		"Escape":             {escape: true},
		"close control":      {closeButton: true},
		"modal transition":   {modalTransition: true},
		"station transition": {stationTransition: true},
	}
	for name, input := range inputs {
		t.Run(name, func(t *testing.T) {
			g := &game{}
			requestID := g.beginProfileRequest("account")
			g.applyProfile(&spaceminerpb.PublicProfile{DisplayName: "Pilot", RequestId: requestID})
			if !g.dismissProfile(input) {
				t.Fatal("open profile did not consume dismissal")
			}
			if g.profileOpen || g.profile != nil || g.profileAccountID != "" || g.profileRequestID != 0 {
				t.Fatalf("dismissal left transient state: open=%v profile=%+v account=%q request=%d", g.profileOpen, g.profile, g.profileAccountID, g.profileRequestID)
			}
			if g.applyProfile(&spaceminerpb.PublicProfile{DisplayName: "Pilot", RequestId: requestID}) {
				t.Fatal("delayed reply restored dismissed profile")
			}
		})
	}
	g := &game{}
	g.beginProfileRequest("account")
	if g.dismissProfile(profileDismissInput{}) || !g.profileOpen {
		t.Fatal("unrelated input dismissed profile")
	}
	layout := layoutFor(2560, 1440, 1)
	closeControl := profileCloseRect(layout.Profile)
	if !layout.Profile.contains(closeControl.x+1, closeControl.y+1) {
		t.Fatalf("profile close control escaped overlay: profile=%+v close=%+v", layout.Profile, closeControl)
	}
}

func TestAdministratorModerationTargetSurvivesProfileClosure(t *testing.T) {
	g := &game{chatAdministrator: true}
	requestID := g.selectChatIdentity("moderated-account")
	if g.moderationAccountID != "moderated-account" || g.profileAccountID != "moderated-account" {
		t.Fatalf("admin chat selection moderation=%q profile=%q", g.moderationAccountID, g.profileAccountID)
	}
	if got := g.chatIdentityMarker("moderated-account"); got != "PROFILE · ADMIN TARGET · " {
		t.Fatalf("open administrator marker=%q", got)
	}
	g.dismissProfile(profileDismissInput{escape: true})
	if g.moderationAccountID != "moderated-account" {
		t.Fatal("closing public profile silently changed moderation intent")
	}
	if got := g.chatIdentityMarker("moderated-account"); got != "ADMIN TARGET · " {
		t.Fatalf("closed administrator marker=%q", got)
	}
	if g.applyProfile(&spaceminerpb.PublicProfile{DisplayName: "Stale", RequestId: requestID}) {
		t.Fatal("delayed reply restored closed administrator profile focus")
	}

	ordinary := &game{}
	ordinary.selectChatIdentity("ordinary-account")
	ordinary.closeProfile()
	if ordinary.moderationAccountID != "" || ordinary.chatIdentityMarker("ordinary-account") != "" {
		t.Fatal("non-administrator gained persistent moderation selection")
	}
}

func TestStationAccessClosesReopensAndPreservesPlayerChoice(t *testing.T) {
	g := &game{settings: DefaultSettings()}
	g.applyStationState(&spaceminerpb.StationState{Docked: true, Credits: 12})
	if label, enabled := g.stationAccess(); !enabled || label != "H  ·  CLOSE STATION" {
		t.Fatalf("initial station access = %q, enabled=%v", label, enabled)
	}
	if !g.toggleStation() || g.stationOpen {
		t.Fatal("docked station did not close")
	}
	g.applyStationState(&spaceminerpb.StationState{Docked: true, Credits: 13})
	if g.stationOpen {
		t.Fatal("routine docked update reopened a player-closed station")
	}
	if !g.toggleStation() || !g.stationOpen {
		t.Fatal("docked station did not reopen")
	}
	g.applyStationState(&spaceminerpb.StationState{Docked: false})
	if g.stationOpen {
		t.Fatal("departure left station interface open")
	}
	if label, enabled := g.stationAccess(); !enabled || label != "H  ·  RETURN TO STATION" {
		t.Fatalf("undocked station access = %q, enabled=%v", label, enabled)
	}
	if g.toggleStation() || g.stationOpen {
		t.Fatal("undocked station action opened interface")
	}
	station := movement.Point{X: 175, Y: -90}
	g.content.world.StationX, g.content.world.StationY = station.X, station.Y
	g.travel.OrdinaryDestination = &station
	if label, enabled := g.stationAccess(); !enabled || label != "H  ·  RETURNING TO STATION" {
		t.Fatalf("returning station access = %q, enabled=%v", label, enabled)
	}
}

func TestStationAffordanceIsOwnedByStatusPanel(t *testing.T) {
	g := &game{settings: DefaultSettings(), station: &spaceminerpb.StationState{Docked: true}}
	layout := layoutFor(2560, 1440, 1)
	access := stationAccessRect(layout.Status)
	if !layout.Status.contains(access.x, access.y) || !layout.Status.contains(access.x+access.width, access.y+access.height) {
		t.Fatalf("station affordance escaped status panel: status=%+v access=%+v", layout.Status, access)
	}
	if !g.uiAt(access.x+1, access.y+1, layout) {
		t.Fatal("station affordance click leaked to movement or targeting")
	}
	if !screenPointAt(presentation.Point{X: 100, Y: 100}, presentation.Point{X: 130, Y: 100}, stationHitRadius) {
		t.Fatal("rendered station hit area omitted a visible station point")
	}
	if screenPointAt(presentation.Point{X: 100, Y: 100}, presentation.Point{X: 141, Y: 100}, stationHitRadius) {
		t.Fatal("rendered station hit area captured unrelated world input")
	}
}

func TestUndockedStationActionSendsAuthoredReturnAndPredictsTravel(t *testing.T) {
	now := time.Unix(20, 0)
	station := movement.Point{X: 175, Y: -90}
	var sent movement.Point
	g := &game{
		station:       &spaceminerpb.StationState{Docked: false},
		currentShipID: "starter",
		playerShipID:  "ship:player",
		flights:       make(map[string]*gameclient.Flight),
		settings:      DefaultSettings(),
		content: sessionContent{
			world: session.WorldDefinition{StationX: station.X, StationY: station.Y},
			ships: []session.ShipDefinition{{ID: "starter", Speed: 120}},
		},
		sendMoveTo: func(_ context.Context, destination movement.Point) error {
			sent = destination
			return nil
		},
	}
	if err := g.activateStation(now); err != nil {
		t.Fatal(err)
	}
	if sent != station {
		t.Fatalf("station action sent %+v, want authored %+v", sent, station)
	}
	if !g.returningToStation() {
		t.Fatal("station action did not publish returning presentation")
	}
	if flight := g.flights[g.playerShipID]; flight == nil || flight.State.Destination != station || flight.State.Speed != 120 {
		t.Fatalf("station action prediction = %+v", flight)
	}
	if g.stationOpen {
		t.Fatal("undocked return action opened station interface")
	}
}

func TestControlReferenceProjectsCurrentBindingsAndActualActions(t *testing.T) {
	settings := DefaultSettings()
	settings.Bindings["controls"] = "C"
	settings.Bindings["station"] = "S"
	settings.Bindings["world_map"] = "M"
	settings.Bindings["mine"] = "D"
	settings.Bindings["cancel_autopilot"] = "H"
	settings.Bindings["settings"] = "F10"
	settings.Bindings["diagnostics"] = "F3"
	lines := controlReference(settings)
	want := map[string]string{
		"Open / close this control reference":            "C",
		"Return to station / open or close while docked": "S",
		"Open / close world map outside station":         "M",
		"Start / stop mining selected asteroid":          "D",
		"Cancel active autopilot":                        "H",
		"Open / close local settings":                    "F10",
		"Toggle development diagnostics":                 "F3",
	}
	for _, line := range lines {
		if input, exists := want[line.Action]; exists {
			if line.Input != input {
				t.Fatalf("%q input = %q, want %q", line.Action, line.Input, input)
			}
			delete(want, line.Action)
		}
	}
	if len(want) != 0 {
		t.Fatalf("control reference omitted binding-backed actions: %v", want)
	}
	for _, action := range []string{"Travel / retarget destination", "Select asteroid target", "Show / hide nearby minimap context", "Open chat / send message", "Close controls, station, or profile", "Open next station tab"} {
		found := false
		for _, line := range lines {
			found = found || line.Action == action
		}
		if !found {
			t.Fatalf("control reference omitted actual action %q", action)
		}
	}
}

func TestControlReferenceOverlayOwnsInputAndStaysInViewport(t *testing.T) {
	g := &game{settings: DefaultSettings()}
	for _, size := range [][2]int{{1280, 720}, {2560, 1440}} {
		layout := layoutFor(size[0], size[1], 1)
		access := controlsAccessRect(layout.Status)
		if !layout.Status.contains(access.x+1, access.y+1) || !g.uiAt(access.x+1, access.y+1, layout) {
			t.Fatalf("%dx%d controls affordance leaked input to gameplay: %+v", size[0], size[1], access)
		}
		r := layout.Controls
		if r.x < 0 || r.y < 0 || r.x+r.width > float32(size[0]) || r.y+r.height > float32(size[1]) {
			t.Fatalf("%dx%d controls outside viewport: %+v", size[0], size[1], r)
		}
		g.controlsOpen = true
		if !g.uiAt(0, 0, layout) {
			t.Fatalf("%dx%d open controls leaked input to gameplay", size[0], size[1])
		}
		g.controlsOpen = false
	}
}

func TestControlReferenceInputRoutingOwnsOpenAndCloseActions(t *testing.T) {
	if open, consumed := routeControlReference(false, controlReferenceInput{openBinding: true}); !open || !consumed {
		t.Fatalf("open binding routed to open=%t consumed=%t, want true/true", open, consumed)
	}
	if open, consumed := routeControlReference(true, controlReferenceInput{}); !open || !consumed {
		t.Fatalf("unrelated gameplay input while open routed to open=%t consumed=%t, want true/true", open, consumed)
	}
	for name, input := range map[string]controlReferenceInput{
		"binding": {openBinding: true},
		"escape":  {escape: true},
		"button":  {closeButton: true},
	} {
		t.Run(name, func(t *testing.T) {
			if open, consumed := routeControlReference(true, input); open || !consumed {
				t.Fatalf("close routed to open=%t consumed=%t, want false/true", open, consumed)
			}
		})
	}
	if open, consumed := routeControlReference(false, controlReferenceInput{}); open || consumed {
		t.Fatalf("inactive controls routed to open=%t consumed=%t, want false/false", open, consumed)
	}
}

func TestMutePagingReachesEveryAuthoritativeEntry(t *testing.T) {
	if start, end, page, pages := mutePageWindow(5, 2, 2); start != 4 || end != 5 || page != 2 || pages != 3 {
		t.Fatalf("window=%d:%d page=%d/%d", start, end, page, pages)
	}
	if got := clampMutePage(99, 5, 2); got != 2 {
		t.Fatalf("clamped page=%d", got)
	}
}

func TestStationLogicalCanvasScalesAtSupportedSizes(t *testing.T) {
	for _, scale := range []float64{.75, 1, 1.5} {
		layout := layoutFor(2560, 1440, scale)
		if got := layout.Station.width / 1120; got != float32(scale) {
			t.Fatalf("scale %.2f ratio %.2f", scale, got)
		}
		logicalBody := rectangle{x: 34, y: 160, width: 1052, height: 590}
		action := stationHangarActionRect(logicalBody)
		if action.y < logicalBody.y || action.y+action.height > logicalBody.y+logicalBody.height {
			t.Fatalf("scale %.2f action outside logical body: %+v", scale, action)
		}
	}
	if got := elide(strings.Repeat("界", 100), 12); len([]rune(got)) != 12 || !strings.HasSuffix(got, "…") {
		t.Fatalf("elide=%q", got)
	}
}

func TestDisabledHangarActionsShareDrawAndInputPredicate(t *testing.T) {
	ship := session.ShipDefinition{ID: "scout", CreditCost: 100, RequiredAchievementID: "earned"}
	g := &game{station: &spaceminerpb.StationState{Docked: true, Credits: 99}}
	if _, enabled, purchase := g.hangarAction(ship); enabled || !purchase {
		t.Fatalf("locked action enabled=%v purchase=%v", enabled, purchase)
	}
	g.station.AchievementIds = []string{"earned"}
	if _, enabled, _ := g.hangarAction(ship); enabled {
		t.Fatal("unaffordable action enabled")
	}
	g.station.Credits = 100
	if _, enabled, _ := g.hangarAction(ship); !enabled {
		t.Fatal("valid purchase disabled")
	}
	g.station.OwnedShips = []*spaceminerpb.OwnedShip{{ShipId: "scout", Usable: true}}
	g.station.SelectedShipId = "scout"
	if label, enabled, purchase := g.hangarAction(ship); label != "SELECTED" || enabled || purchase {
		t.Fatalf("selected action=%q %v %v", label, enabled, purchase)
	}
	g.station.Docked = false
	g.station.SelectedShipId = "starter"
	if _, enabled, _ := g.hangarAction(ship); enabled {
		t.Fatal("undocked selection enabled")
	}
}

func TestUIOwnsPanelAndModalInput(t *testing.T) {
	g := &game{settings: DefaultSettings()}
	layout := layoutFor(2560, 1440, 1)
	if !g.uiAt(layout.Status.x+1, layout.Status.y+1, layout) {
		t.Fatal("status click leaked to world")
	}
	if g.uiAt(1200, 700, layout) {
		t.Fatal("uncovered world point treated as UI")
	}
	g.worldMapOpen = true
	if !g.uiAt(10, 10, layout) {
		t.Fatal("world-map modal allowed world movement")
	}
}

func TestHiddenPanelsAndClosedOverlaysDoNotOwnInput(t *testing.T) {
	g := &game{settings: DefaultSettings()}
	layout := layoutFor(2560, 1440, 1)

	for _, test := range []struct {
		name string
		hide func()
		x, y float32
	}{
		{name: "status", hide: func() { g.settings.Panels["status"] = false }, x: layout.Status.x + 1, y: layout.Status.y + 1},
		{name: "chat", hide: func() { g.settings.Panels["chat"] = false }, x: layout.Chat.x + 1, y: layout.Chat.y + 1},
		{name: "minimap", hide: func() { g.settings.Panels["minimap"] = false }, x: layout.Minimap.x + 1, y: layout.Minimap.y + 1},
		{name: "diagnostics", hide: func() { g.settings.Diagnostics = false }, x: layout.Diagnostics.x + 1, y: layout.Diagnostics.y + 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			g.settings = DefaultSettings()
			g.settings.Diagnostics = true
			test.hide()
			if g.uiAt(test.x, test.y, layout) {
				t.Fatalf("hidden %s panel retained its input surface", test.name)
			}
		})
	}

	g.settings = DefaultSettings()
	g.stationOpen = false
	g.profileOpen = false
	g.controlsOpen = false
	g.worldMapOpen = false
	g.settingsOpen = false
	for name, point := range map[string][2]float32{
		"station":  {layout.Station.x + 1, layout.Station.y + 1},
		"profile":  {layout.Profile.x + 1, layout.Profile.y + 1},
		"controls": {layout.Controls.x + 1, layout.Controls.y + 1},
	} {
		if g.uiAt(point[0], point[1], layout) {
			t.Fatalf("closed %s overlay retained its input surface", name)
		}
	}
}

func TestHiddenChatRowsCannotOpenPublicProfile(t *testing.T) {
	g := &game{
		session:     &gameclient.GameSession{Initial: session.InitialState{World: session.WorldSnapshot{PlayerShipID: "me"}}},
		input:       gameclient.NewDestinationInput(),
		flights:     map[string]*gameclient.Flight{},
		asteroids:   map[string]asteroidView{},
		personalMap: exploration.NewMap(),
		settings:    DefaultSettings(),
		chat:        []*spaceminerpb.ChatMessage{{AccountId: "hidden-account", DisplayName: "Hidden", Text: "row"}},
		width:       1280,
		height:      720,
	}
	g.settings.Panels["chat"] = false
	layout := layoutFor(g.width, g.height, g.settings.UIScale)
	if err := g.updatePointer(time.Unix(1, 0), int(layout.Chat.x+24), int(layout.Chat.y+52), true, false); err != nil {
		t.Fatal(err)
	}
	if g.profileOpen || g.profileAccountID != "" || g.profileRequestID != 0 {
		t.Fatalf("hidden chat opened profile: open=%v account=%q request=%d", g.profileOpen, g.profileAccountID, g.profileRequestID)
	}
}

func TestWorldMapSavedRowsSelectAuthoritativePersonalDestination(t *testing.T) {
	g := &game{personalMap: exploration.NewMap()}
	g.personalMap.Destinations["alpha"] = exploration.SavedCoordinate{ID: "alpha", Label: "Alpha", Point: movement.Point{X: 10}}
	layout := layoutFor(2560, 1440, 1)
	rows := worldMapPanelLayout(layout.Map).Destinations
	id, ok := g.worldMapDestinationAt(rows.x+1, rows.y+1, layout)
	if !ok || id != "alpha" {
		t.Fatalf("destination = %q, %v", id, ok)
	}
}

func TestConnectedDestinationLabelsUseAuthoritativeMeaningInsteadOfPlaceholderTerms(t *testing.T) {
	if got := destinationWorldLabel("Alpha", false); got != "SAVED DESTINATION · Alpha" {
		t.Fatalf("saved label = %q", got)
	}
	if got := destinationWorldLabel("Alpha", true); got != "SELECTED DESTINATION · Alpha" {
		t.Fatalf("selected label = %q", got)
	}
}

func TestWorldMapOwnsInputUntilExplicitlyClosed(t *testing.T) {
	if open, consumed := routeWorldMap(false, true, false, true); !open || !consumed {
		t.Fatalf("open route = %v, %v", open, consumed)
	}
	if open, consumed := routeWorldMap(false, true, false, false); open || !consumed {
		t.Fatalf("map binding opened over station: %v, %v", open, consumed)
	}
	if open, consumed := routeWorldMap(true, false, false, true); !open || !consumed {
		t.Fatalf("ordinary input leaked through open map: %v, %v", open, consumed)
	}
	for _, closeInput := range [][2]bool{{true, false}, {false, true}} {
		if open, consumed := routeWorldMap(true, closeInput[0], closeInput[1], true); open || !consumed {
			t.Fatalf("close route = %v, %v for %v", open, consumed, closeInput)
		}
	}
}

func TestWorldMapPanelRegionsStayBoundedAtSupportedDimensions(t *testing.T) {
	for _, size := range [][2]int{{1280, 720}, {2560, 1440}} {
		panel := layoutFor(size[0], size[1], 1).Map
		l := worldMapPanelLayout(panel)
		for name, r := range map[string]rectangle{"close": l.Close, "map": l.MapArea, "biomes": l.Biomes, "destinations": l.Destinations, "legend": l.Legend} {
			if r.width <= 0 || r.height <= 0 || r.x < panel.x || r.y < panel.y ||
				r.x+r.width > panel.x+panel.width || r.y+r.height > panel.y+panel.height {
				t.Fatalf("%dx%d %s outside world-map panel: panel=%+v region=%+v", size[0], size[1], name, panel, r)
			}
		}
		if l.MapArea.x+l.MapArea.width >= l.Destinations.x {
			t.Fatalf("%dx%d map and interactive destination rows overlap", size[0], size[1])
		}
	}
}

func TestFrameStatsUseElapsedTimeAtHighRefresh(t *testing.T) {
	stats := frameStats{Last: time.Unix(10, 0)}
	stats.finish(stats.Last.Add(time.Second / 144))
	if stats.FPS < 143 || stats.FPS > 145 {
		t.Fatalf("FPS = %v", stats.FPS)
	}
}

func TestRecoveryReplacesStaleTravelForAutopilotOrdinaryAndMissingPlayer(t *testing.T) {
	auto := recoveredTravel([]*spaceminerpb.MovementUpdate{{ShipId: "me", Moving: true, TravelMode: spaceminerpb.TravelMode_TRAVEL_MODE_AUTOPILOT, Destination: &spaceminerpb.QuantizedPoint{X: 100}}}, "me")
	if auto.ActiveAutopilot == nil || auto.OrdinaryDestination != nil {
		t.Fatalf("auto=%+v", auto)
	}
	ordinary := recoveredTravel([]*spaceminerpb.MovementUpdate{{ShipId: "me", Moving: true, Destination: &spaceminerpb.QuantizedPoint{X: 200}}}, "me")
	if ordinary.ActiveAutopilot != nil || ordinary.OrdinaryDestination == nil {
		t.Fatalf("ordinary=%+v", ordinary)
	}
	cleared := recoveredTravel(nil, "me")
	if cleared.ActiveAutopilot != nil || cleared.OrdinaryDestination != nil || cleared.SelectedSaved != nil {
		t.Fatalf("cleared=%+v", cleared)
	}
}

func TestRevealedTileCoverageHasArea(t *testing.T) {
	r, ok := revealedTileRect(exploration.Tile{X: 0, Y: 0}, 250, movement.Point{}, 1000, rectangle{x: 0, y: 0, width: 800, height: 800})
	if !ok || r.width < 90 || r.height < 90 {
		t.Fatalf("coverage=%+v ok=%v", r, ok)
	}
}

func TestRevealedTileCoverageClipsToMapAtSupportedDimensions(t *testing.T) {
	for _, size := range [][2]int{{1280, 720}, {2560, 1440}} {
		area := worldMapPanelLayout(layoutFor(size[0], size[1], 1).Map).MapArea
		for _, test := range []struct {
			name   string
			tile   exploration.Tile
			center movement.Point
		}{
			{name: "left", tile: exploration.Tile{X: -4, Y: 0}, center: movement.Point{X: 100}},
			{name: "top", tile: exploration.Tile{X: 0, Y: -4}, center: movement.Point{Y: 100}},
			{name: "right", tile: exploration.Tile{X: 3, Y: 0}, center: movement.Point{X: -100}},
			{name: "bottom", tile: exploration.Tile{X: 0, Y: 3}, center: movement.Point{Y: -100}},
		} {
			r, ok := revealedTileRect(test.tile, 250, test.center, 1000, area)
			if !ok {
				t.Fatalf("%dx%d %s tile was discarded", size[0], size[1], test.name)
			}
			if r.width <= 0 || r.height <= 0 || r.x < area.x || r.y < area.y ||
				r.x+r.width > area.x+area.width || r.y+r.height > area.y+area.height {
				t.Fatalf("%dx%d %s coverage escaped map: area=%+v coverage=%+v", size[0], size[1], test.name, area, r)
			}
		}
	}
}

func TestRevealedTileCoverageRejectsTileOutsideMap(t *testing.T) {
	area := rectangle{x: 30, y: 80, width: 800, height: 600}
	if r, ok := revealedTileRect(exploration.Tile{X: -8, Y: -8}, 250, movement.Point{}, 1000, area); ok {
		t.Fatalf("outside coverage=%+v, want rejected", r)
	}
}

func TestDiscoveredBiomeFilterNeverIncludesHiddenContent(t *testing.T) {
	g := game{personalMap: exploration.NewMap(), content: sessionContent{biomes: []session.BiomeDefinition{{ID: "known", Name: "Known"}, {ID: "hidden", Name: "Hidden"}}}}
	g.personalMap.Biomes["known"] = struct{}{}
	var names []string
	for _, b := range g.content.biomes {
		if _, ok := g.personalMap.Biomes[b.ID]; ok {
			names = append(names, b.Name)
		}
	}
	if len(names) != 1 || names[0] != "Known" {
		t.Fatalf("names=%v", names)
	}
}

func TestAllAuthoritativeProgressNotificationsMapToDistinctNonblockingKinds(t *testing.T) {
	kinds := []spaceminerpb.ProgressNotificationKind{spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_DISCOVERY, spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_ACHIEVEMENT, spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_TITLE, spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_SHIP_UNLOCK, spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_COLLECTION_MILESTONE}
	seen := map[notificationKind]bool{}
	for i, kind := range kinds {
		n, ok := notificationFromWire(&spaceminerpb.ProgressNotification{Id: fmt.Sprint(i), Kind: kind, Label: "event"}, time.Now())
		if !ok {
			t.Fatalf("kind %v rejected", kind)
		}
		seen[n.Kind] = true
	}
	if len(seen) != 5 {
		t.Fatalf("mapped kinds=%v", seen)
	}
}

func TestBiomeAtUsesStableDirectionalBoundaries(t *testing.T) {
	world := session.WorldDefinition{SafeZoneRadius: 100}
	biomes := []session.BiomeDefinition{
		{ID: "safe", Name: "Safe", MinDistance: 0, MaxDistance: 100, ArcDegrees: 360},
		{ID: "east", Name: "East", MinDistance: 100, MaxDistance: 1000, DirectionDegrees: 0, ArcDegrees: 180},
		{ID: "west", Name: "West", MinDistance: 100, MaxDistance: 1000, DirectionDegrees: 180, ArcDegrees: 180},
	}
	if got := biomeAt(movement.Point{X: 99}, world, biomes).ID; got != "safe" {
		t.Fatalf("safe biome = %q", got)
	}
	if got := biomeAt(movement.Point{X: -100}, world, biomes).ID; got != "west" {
		t.Fatalf("west biome = %q", got)
	}
}

func TestWorldMapAddMarkerButtonStartsTextInput(t *testing.T) {
	g := &game{
		session:      &gameclient.GameSession{Initial: session.InitialState{World: session.WorldSnapshot{PlayerShipID: "me"}}},
		playerShipID: "me",
		width:        1280, height: 720,
		settings:     DefaultSettings(),
		worldMapOpen: true,
		personalMap:  exploration.NewMap(),
		content:      sessionContent{world: session.WorldDefinition{StationX: 0, StationY: 0}},
	}
	layout := layoutFor(g.width, g.height, g.settings.UIScale)
	mapLayout := worldMapPanelLayout(layout.Map)
	addX, addY := int(mapLayout.Add.x+2), int(mapLayout.Add.y+2)
	if err := g.handleWorldMapClick(addX, addY); err != nil {
		t.Fatalf("add button click: %v", err)
	}
	if !g.mapMarkerTyping {
		t.Fatal("add button did not start marker typing")
	}
	if g.mapMarkerInput != "" {
		t.Fatalf("marker input not empty: %q", g.mapMarkerInput)
	}
}

// fakeMapSaver records SaveMarker and SaveDestination calls so tests can
// verify the submit path without a live WebSocket connection.
type fakeMapSaver struct {
	markers      []exploration.SavedCoordinate
	destinations []exploration.SavedCoordinate
}

func (f *fakeMapSaver) SaveMarker(_ context.Context, value exploration.SavedCoordinate) error {
	f.markers = append(f.markers, value)
	return nil
}

func (f *fakeMapSaver) SaveDestination(_ context.Context, value exploration.SavedCoordinate) error {
	f.destinations = append(f.destinations, value)
	return nil
}

func TestWorldMapMarkerInputSubmitsAndCancels(t *testing.T) {
	// Submit with a fake saver exercises the full save path.
	fake := &fakeMapSaver{}
	g := &game{
		saver:        fake,
		playerShipID: "me",
		width:        1280, height: 720,
		settings:        DefaultSettings(),
		worldMapOpen:    true,
		mapMarkerTyping: true,
		mapMarkerInput:  "  camp  ",
		flights:         map[string]*gameclient.Flight{"me": {State: movement.State{Position: movement.Point{X: 100, Y: 200}, UpdatedAt: time.Now()}}},
		personalMap:     exploration.NewMap(),
		content:         sessionContent{world: session.WorldDefinition{StationX: 0, StationY: 0}},
	}
	if err := g.submitMapMarkerInput(); err != nil {
		t.Fatalf("submit: %v", err)
	}
	if g.mapMarkerTyping || g.mapMarkerInput != "" {
		t.Fatalf("submit state typing=%v input=%q", g.mapMarkerTyping, g.mapMarkerInput)
	}
	// Both SaveMarker and SaveDestination must be called exactly once with the
	// trimmed label, a non-empty ID, and the current ship position.
	if len(fake.markers) != 1 {
		t.Fatalf("SaveMarker calls = %d, want 1", len(fake.markers))
	}
	if len(fake.destinations) != 1 {
		t.Fatalf("SaveDestination calls = %d, want 1", len(fake.destinations))
	}
	m := fake.markers[0]
	d := fake.destinations[0]
	if m.Label != "camp" {
		t.Fatalf("marker label = %q, want %q", m.Label, "camp")
	}
	if d.Label != "camp" {
		t.Fatalf("destination label = %q, want %q", d.Label, "camp")
	}
	if m.ID == "" || d.ID == "" {
		t.Fatalf("empty ID: marker=%q destination=%q", m.ID, d.ID)
	}
	if m.ID != d.ID {
		t.Fatalf("mismatched IDs: marker=%q destination=%q", m.ID, d.ID)
	}
	if m.Point.X != 100 || m.Point.Y != 200 {
		t.Fatalf("marker position = (%v, %v), want (100, 200)", m.Point.X, m.Point.Y)
	}
	if d.Point.X != 100 || d.Point.Y != 200 {
		t.Fatalf("destination position = (%v, %v), want (100, 200)", d.Point.X, d.Point.Y)
	}

	// Empty label short-circuits without calling the saver.
	g.mapMarkerTyping = true
	g.mapMarkerInput = "   "
	g.saver = fake
	fake.markers = nil
	fake.destinations = nil
	if err := g.submitMapMarkerInput(); err != nil {
		t.Fatalf("empty-label submit: %v", err)
	}
	if len(fake.markers) != 0 {
		t.Fatalf("empty label produced %d SaveMarker calls", len(fake.markers))
	}

	// Nilled saver short-circuits.
	g.mapMarkerTyping = true
	g.mapMarkerInput = "camp"
	g.saver = nil
	if err := g.submitMapMarkerInput(); err != nil {
		t.Fatalf("nil-saver submit: %v", err)
	}

	// Cancel clears state without saving.
	g.mapMarkerTyping = true
	g.mapMarkerInput = "camp"
	g.cancelMapMarkerInput()
	if g.mapMarkerTyping || g.mapMarkerInput != "" {
		t.Fatalf("cancel state typing=%v input=%q", g.mapMarkerTyping, g.mapMarkerInput)
	}
}

func TestMinimapRightClickOpensMapAndStartsMarkerInput(t *testing.T) {
	g := &game{
		session:      &gameclient.GameSession{Initial: session.InitialState{World: session.WorldSnapshot{PlayerShipID: "me"}}},
		playerShipID: "me",
		width:        1280, height: 720,
		settings:    DefaultSettings(),
		personalMap: exploration.NewMap(),
		content:     sessionContent{world: session.WorldDefinition{StationX: 0, StationY: 0}},
	}
	layout := layoutFor(g.width, g.height, g.settings.UIScale)
	miniX, miniY := int(layout.Minimap.x+10), int(layout.Minimap.y+10)
	// Verify the production handleMinimapRightClick method opens the map and
	// starts marker typing when the click lands on the minimap.
	if err := g.handleMinimapRightClick(miniX, miniY); err != nil {
		t.Fatalf("minimap right-click: %v", err)
	}
	if !g.worldMapOpen || !g.mapMarkerTyping {
		t.Fatalf("minimap right-click did not open map and start typing: map=%v typing=%v", g.worldMapOpen, g.mapMarkerTyping)
	}

	// Settings-open guard: right-click behind the settings panel must not open
	// the map or start marker input.
	g2 := &game{
		session:      &gameclient.GameSession{Initial: session.InitialState{World: session.WorldSnapshot{PlayerShipID: "me"}}},
		playerShipID: "me",
		width:        1280, height: 720,
		settings:     DefaultSettings(),
		settingsOpen: true,
		personalMap:  exploration.NewMap(),
		content:      sessionContent{world: session.WorldDefinition{StationX: 0, StationY: 0}},
	}
	if err := g2.handleMinimapRightClick(miniX, miniY); err != nil {
		t.Fatalf("settings-open minimap right-click: %v", err)
	}
	if g2.worldMapOpen || g2.mapMarkerTyping {
		t.Fatalf("settings-open right-click leaked through: map=%v typing=%v", g2.worldMapOpen, g2.mapMarkerTyping)
	}

	// Click outside the minimap must not open the map.
	g3 := &game{
		session:      &gameclient.GameSession{Initial: session.InitialState{World: session.WorldSnapshot{PlayerShipID: "me"}}},
		playerShipID: "me",
		width:        1280, height: 720,
		settings:    DefaultSettings(),
		personalMap: exploration.NewMap(),
		content:     sessionContent{world: session.WorldDefinition{StationX: 0, StationY: 0}},
	}
	if err := g3.handleMinimapRightClick(0, 0); err != nil {
		t.Fatalf("outside-minimap right-click: %v", err)
	}
	if g3.worldMapOpen || g3.mapMarkerTyping {
		t.Fatalf("outside-minimap right-click opened map: map=%v typing=%v", g3.worldMapOpen, g3.mapMarkerTyping)
	}
}
