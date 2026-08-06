package ebitenapp

import (
	"context"
	"fmt"
	"image/color"
	"math"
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

func TestAsteroidRenderOrderIsStableForEqualDepthOverlaps(t *testing.T) {
	now := time.Unix(10, 0)
	makeAsteroid := func(id string, point movement.Point) asteroidView {
		x, y := movement.Quantize(point)
		return asteroidView{
			state:      &spaceminerpb.AsteroidState{AsteroidId: id, Position: &spaceminerpb.QuantizedPoint{X: x, Y: y}, MaxHp: 50},
			receivedAt: now,
		}
	}
	g := &game{
		asteroids: map[string]asteroidView{
			"b-tie": makeAsteroid("b-tie", movement.Point{X: 0, Y: 0}),
			"a-low": makeAsteroid("a-low", movement.Point{X: 0, Y: -5}),
			"a-tie": makeAsteroid("a-tie", movement.Point{X: 0, Y: 0}),
		},
		settings: DefaultSettings(),
	}
	entries := g.sortedAsteroidRenderEntries(presentation.NewCamera(movement.Point{}, 100, 100), now)
	got := make([]string, len(entries))
	for i, entry := range entries {
		got[i] = entry.id
	}
	want := []string{"a-low", "a-tie", "b-tie"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("asteroid painter order = %v, want %v", got, want)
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
	if got := worldPresentationForAsteroid(state); got != asteroidWorldDepletedCore {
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

func TestDepletedWorldCoreAndMinimapMarkerHaveDistinctStyles(t *testing.T) {
	if depletedAsteroidPlaceholderLabel == "" {
		t.Fatal("depleted world core fallback has no visible label")
	}
	if asteroidMinimapAvailable == asteroidMinimapDepleted {
		t.Fatal("depleted minimap marker does not select a distinct rendering branch")
	}
}

func TestShipWorldLabelUsesLocalDisplayNameAndReadableRemoteIdentity(t *testing.T) {
	if got := shipWorldLabel("ship:local", "ship:local", "  Star Miner  "); got != "Star Miner" {
		t.Fatalf("local label = %q", got)
	}
	if got := shipWorldLabel("ship:local", "ship:local", " "); got != "PILOT" {
		t.Fatalf("local fallback = %q", got)
	}
	if got := shipWorldLabel("ship:dev:neighbour", "ship:local", "Local"); got != "neighbour" {
		t.Fatalf("remote label = %q", got)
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
	now := time.Unix(10, 0)
	g := &game{
		mining:          &spaceminerpb.PlayerMiningState{TargetAsteroidId: "old"},
		miningRejection: "asteroid is out of mining range",
	}
	g.applyMiningState(&spaceminerpb.PlayerMiningState{TargetAsteroidId: "new"}, now)
	if g.miningRejection != "" {
		t.Fatalf("target change retained rejection %q", g.miningRejection)
	}
	g.mining = &spaceminerpb.PlayerMiningState{TargetAsteroidId: "new", MiningIntent: true}
	g.miningRejection = "asteroid is out of mining range"
	g.applyMiningState(&spaceminerpb.PlayerMiningState{TargetAsteroidId: "new"}, now)
	if g.miningRejection != "" {
		t.Fatalf("cancelled mining retained rejection %q", g.miningRejection)
	}
	g.miningRejection = "insufficient energy"
	g.applyMiningState(&spaceminerpb.PlayerMiningState{TargetAsteroidId: "new", MiningIntent: true, MiningActive: true}, now)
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

func TestControlledShipIsVisitedAfterRemoteShips(t *testing.T) {
	flights := map[string]*gameclient.Flight{
		"remote-a": {},
		"me":       {},
		"remote-b": {},
	}
	var order []string
	visitShipsBackToFront(flights, "me", func(id string, _ *gameclient.Flight) {
		order = append(order, id)
	})
	if len(order) != len(flights) {
		t.Fatalf("visited %d ships, want %d", len(order), len(flights))
	}
	if got := order[len(order)-1]; got != "me" {
		t.Fatalf("foreground ship = %q, want controlled ship", got)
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
			g.flights["me"].ApplyAuthoritative(authoritative, heldAt)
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

func TestMovementReleasePublishesAndPredictsCanonicalFinalDestination(t *testing.T) {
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
	final := movement.Point{X: 1200.04, Y: 10.06}
	g.updateDestinationInput("me", false, true, final, false, now.Add(50*time.Millisecond))
	point, sent := g.updateDestinationInput("me", false, false, final, false, now.Add(51*time.Millisecond))
	want := movement.Point{X: 1200, Y: 10.1}
	if !sent || point != want {
		t.Fatalf("release publication = %+v, sent=%v; want %+v", point, sent, want)
	}
	if destination := g.flights["me"].State.Destination; destination != want {
		t.Fatalf("release prediction = %+v, want wire-canonical %+v", destination, want)
	}
	if g.travel.OrdinaryDestination == nil || *g.travel.OrdinaryDestination != want {
		t.Fatalf("presented release destination = %+v, want %+v", g.travel.OrdinaryDestination, want)
	}
	arrivalAt := now.Add(20 * time.Second)
	flight := g.flights["me"]
	before := flight.PresentedAt(arrivalAt).Position
	if before != want {
		t.Fatalf("local prediction arrived at %+v, want final published point %+v", before, want)
	}
	if !flight.ApplyAuthoritative(movement.State{Position: want, Destination: want, UpdatedAt: arrivalAt}, arrivalAt) {
		t.Fatal("authoritative arrival was rejected")
	}
	if after := flight.PresentedAt(arrivalAt).Position; after != before {
		t.Fatalf("authoritative arrival visibly corrected %+v to %+v", before, after)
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
		{"flight console", int(layout.FlightConsole.Bounds.x + 2), int(layout.FlightConsole.Bounds.y + 2)},
		{"map button", int(layout.MapButton.x + 2), int(layout.MapButton.y + 2)},
		{"chat", int(layout.Chat.x + 2), int(layout.Chat.y + 50)},
		{"minimap", int(layout.FlightConsole.Minimap.x + 2), int(layout.FlightConsole.Minimap.y + 2)},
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
	u := min(layout.Station.width/1120, layout.Station.height/780)
	tabBounds := rectangle{x: layout.Station.x + 28*u, y: layout.Station.y + 74*u, width: layout.Station.width - 56*u, height: 34 * u}
			pills := uiTabs{Bounds: tabBounds, Labels: stationTabs}.Rects()
	stationTabX := pills[1].x + pills[1].width/2
	stationTabY := pills[1].y + pills[1].height/2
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
				for frame := 1; frame <= fps; frame++ {
					at := started.Add(time.Duration(frame) * frameStep)
					cursor := movement.Point{X: 10000 + float64(frame)}
					point, sent := g.updateDestinationInput("me", false, true, cursor, false, at)
					if destination := g.flights["me"].State.Destination; destination != cursor {
						t.Fatalf("frame %d local destination = %+v, want cursor %+v", frame, destination, cursor)
					}
					if sent {
						if at.Sub(lastSent) < 100*time.Millisecond {
							t.Fatalf("send interval = %s, want at least 100ms", at.Sub(lastSent))
						}
						lastSent, sends = at, sends+1
						wireX, wireY := movement.Quantize(movement.Point{X: speed * at.Sub(started).Seconds()})
						g.flights["me"].ApplyAuthoritative(movement.State{
							Position: movement.Dequantize(wireX, wireY), Destination: point, Speed: speed, UpdatedAt: at,
						}, at)
					}
					position := g.flights["me"].State.At(at).Position.X
					if position <= previousPosition {
						t.Fatalf("frame %d position = %v after %v; movement did not advance continuously", frame, position, previousPosition)
					}
					previousPosition = position
				}
				if sends < 9 || sends > 11 {
					t.Fatalf("held movement sends = %d over one second, want about ten at 100ms intervals", sends)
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
	if position != 10 || position == 1000 {
		t.Fatalf("remote position after movement-start delivery = %v, want idle position 10 kept without destination teleport", position)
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
	if got := shipVisualForDefinition("starter", ships); got != "images/ships/starter.png" {
		t.Fatalf("known ship visual = %q", got)
	}
	if got := shipVisualForDefinition("unknown", ships); got != "" {
		t.Fatalf("unknown selected ship invented visual %q", got)
	}
}

func TestMovementUpdateRemembersRemoteShipDefinitionLifecycle(t *testing.T) {
	g := &game{flights: make(map[string]*gameclient.Flight), shipDefinitions: make(map[string]string)}
	update := &spaceminerpb.MovementUpdate{
		ShipId: "remote", ShipDefinitionId: "prototype_deep_miner",
		Start: &spaceminerpb.QuantizedPoint{}, Destination: &spaceminerpb.QuantizedPoint{},
	}
	if !g.seedMovementUpdate(update, time.Now()) {
		t.Fatal("movement seed rejected")
	}
	if got := g.shipDefinitions["remote"]; got != "prototype_deep_miner" {
		t.Fatalf("remote definition = %q", got)
	}
	g.applyInterestEvent(gameclient.EntityEvent{LeftEntityID: "remote"}, time.Now())
	if _, exists := g.shipDefinitions["remote"]; exists {
		t.Fatal("departed remote definition remained cached")
	}
}

func TestStationWorkspaceOwnsInputAndUsesProgressiveTabs(t *testing.T) {
	g := &game{settings: DefaultSettings(), stationOpen: true, station: &spaceminerpb.StationState{Docked: true, OwnedShips: []*spaceminerpb.OwnedShip{{ShipId: "starter", Usable: true}}}}
	layout := layoutFor(2560, 1440, 1)
	if !g.uiAt(layout.Station.x+10, layout.Station.y+10, layout) {
		t.Fatal("station workspace leaked input to world")
	}
	if len(stationTabs) != 3 || stationTabs[0] != "TRADE" || stationTabs[2] != "LOG" {
		t.Fatalf("station tabs=%v", stationTabs)
	}
	if g.ownedShip("starter") == nil || g.ownedShip("hidden") != nil {
		t.Fatal("hangar ownership projection is not authoritative")
	}
}

func TestChatPanelOwnsPointerWhenExpanded(t *testing.T) {
	g := &game{settings: DefaultSettings(), width: 1280, height: 720}
	layout := layoutFor(g.width, g.height, g.settings.UIScale)
	setPanelExpanded(&g.settings, "chat", false)
	if g.uiAt(layout.Chat.x+10, layout.Chat.y+10, layout) {
		t.Fatal("collapsed chat body owned pointer input")
	}
	setPanelExpanded(&g.settings, "chat", true)
	if !g.uiAt(layout.Chat.x+10, layout.Chat.y+10, layout) {
		t.Fatal("expanded chat body did not own pointer input")
	}
}

func TestReturnedExpeditionOpensOpaqueSummaryAtSupportedSizes(t *testing.T) {
	g := &game{settings: DefaultSettings()}
	g.applyStationState(&spaceminerpb.StationState{Docked: false})
	g.saleResult = &spaceminerpb.SaleResult{Accepted: true}
	summary := &spaceminerpb.ExpeditionSummary{ExpeditionNumber: 8, ShipId: "starter"}
	g.applyExpeditionSummary(summary)
	g.applyStationState(&spaceminerpb.StationState{Docked: true})

	if g.stationOpen || !g.returnSummaryOpen || g.expeditionSummary == nil || g.expeditionSummary.ExpeditionNumber != 8 || g.expeditionSummary.ShipId != "starter" {
		t.Fatalf("returned station=%v summaryOpen=%v summary=%+v, want standalone expedition 8", g.stationOpen, g.returnSummaryOpen, g.expeditionSummary)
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
	g.enterStationFromSummary()
	if g.returnSummaryOpen || !g.stationOpen || g.stationTab != 0 {
		t.Fatalf("enter station summaryOpen=%v station=%v tab=%d", g.returnSummaryOpen, g.stationOpen, g.stationTab)
	}
}

func TestReturnSummaryCanKeepFlyingWithoutOpeningStation(t *testing.T) {
	g := &game{settings: DefaultSettings(), station: &spaceminerpb.StationState{Docked: true}, returnSummaryOpen: true}
	layout := layoutFor(1280, 720, g.settings.UIScale)
	button := returnSummaryContinueRect(layout.Station)
	if err := g.handleReturnSummaryClick(button.x+button.width/2, button.y+button.height/2, layout); err != nil {
		t.Fatalf("keep flying click error = %v", err)
	}
	if g.returnSummaryOpen || g.stationOpen {
		t.Fatalf("keep flying left summary/workspace open: summary=%v station=%v", g.returnSummaryOpen, g.stationOpen)
	}
}

func TestReturnSummaryAchievementProgressUsesDedicatedScrollableViewport(t *testing.T) {
	progress := make([]*spaceminerpb.AchievementProgress, 14)
	for i := range progress {
		progress[i] = &spaceminerpb.AchievementProgress{AchievementId: fmt.Sprintf("achievement-%d", i), Current: uint64(i), Threshold: 20}
	}
	g := &game{
		settings:          DefaultSettings(),
		expeditionSummary: &spaceminerpb.ExpeditionSummary{AchievementProgress: progress},
	}
	layout := layoutFor(1280, 720, g.settings.UIScale)
	g.refreshSummaryScrollState(layout.Station)
	if !g.achievementScroll.NeedsScroll() {
		t.Fatal("achievement progress did not report overflow")
	}
	if g.summaryScroll.NeedsScroll() {
		t.Fatal("cargo summary unexpectedly overflowed with no returned cargo")
	}
	viewport := summaryAchievementScrollViewport(layout.Station)
	if got := g.summaryScrollAt(layout.Station, viewport.x+viewport.width/2, viewport.y+viewport.height/2); got != &g.achievementScroll {
		t.Fatal("summary input did not route the achievement viewport to its own scroll state")
	}
	g.achievementScroll.Page(1)
	if g.achievementScroll.Offset() <= 0 {
		t.Fatal("achievement page down did not reveal additional progress rows")
	}
}

func TestDuplicateExpeditionSummaryDoesNotReopenDismissedModal(t *testing.T) {
	g := &game{station: &spaceminerpb.StationState{Docked: true}}
	summary := &spaceminerpb.ExpeditionSummary{Id: "expedition:8", ExpeditionNumber: 8}
	g.applyExpeditionSummary(summary)
	g.enterStationFromSummary()
	g.applyExpeditionSummary(summary)
	if g.returnSummaryOpen || !g.stationOpen {
		t.Fatalf("duplicate summary reopened modal: summary=%v station=%v", g.returnSummaryOpen, g.stationOpen)
	}
}

func TestFreshStationStateStaysClosedAndDepartureWinsOverProfileReply(t *testing.T) {
	g := &game{}
	g.applyStationState(&spaceminerpb.StationState{Docked: true, Credits: 12})
	if g.stationOpen || g.credits != 12 {
		t.Fatalf("fresh docked state open=%v credits=%d, want world-first start with workspace closed", g.stationOpen, g.credits)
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
	if label, enabled := g.stationAccess(); !enabled || label != "H  ·  OPEN STATION" {
		t.Fatalf("initial docked access = %q, enabled=%v, want world-first OPEN STATION hint", label, enabled)
	}
	if !g.toggleStation() || !g.stationOpen {
		t.Fatal("docked station did not open on explicit toggle")
	}
	g.applyStationState(&spaceminerpb.StationState{Docked: true, Credits: 13})
	if !g.stationOpen {
		t.Fatal("routine docked update closed a player-opened station")
	}
	if !g.toggleStation() || g.stationOpen {
		t.Fatal("docked station did not close")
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

func TestRenderedStationHasWorldHitAreaWithoutHUDAffordance(t *testing.T) {
	g := &game{settings: DefaultSettings(), station: &spaceminerpb.StationState{Docked: true}}
	layout := layoutFor(2560, 1440, 1)
	if stationHitRadius >= stationPresentationSize*.25 {
		t.Fatalf("station interaction radius %v grew with monumental visual size %v", stationHitRadius, stationPresentationSize)
	}
	if !g.uiAt(layout.FlightConsole.Minimap.x+1, layout.FlightConsole.Minimap.y+1, layout) {
		t.Fatal("minimap leaked its input surface")
	}
	if !screenPointAt(
		presentation.Point{X: 100, Y: 100},
		presentation.Point{X: 100 + stationHitRadius - 1, Y: 100},
		stationHitRadius,
	) {
		t.Fatal("rendered station hit area omitted a visible station point")
	}
	if screenPointAt(
		presentation.Point{X: 100, Y: 100},
		presentation.Point{X: 100 + stationHitRadius + 1, Y: 100},
		stationHitRadius,
	) {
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
	for _, action := range []string{"Travel / retarget destination", "Select asteroid target", "Lock the held flight heading", "Open chat / send message", "Close controls, station, or profile", "Open next station tab"} {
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
	if !g.uiAt(layout.FlightConsole.Minimap.x+1, layout.FlightConsole.Minimap.y+1, layout) {
		t.Fatal("minimap click leaked to world")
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
		{name: "chat", hide: func() { g.settings.Panels["chat"] = false }, x: layout.Chat.x + 1, y: layout.Chat.y + 1},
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
	g.settings.Panels["status"] = false
	if !g.uiAt(layout.FlightConsole.Minimap.x+1, layout.FlightConsole.Minimap.y+1, layout) {
		t.Fatal("legacy status=false hid the non-collapsible essential minimap input")
	}
	g.settings.Panels["minimap"] = false
	if !g.uiAt(layout.FlightConsole.Minimap.x+1, layout.FlightConsole.Minimap.y+1, layout) {
		t.Fatal("collapsed radar punched an input hole through the visible console")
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
	if got := destinationWorldLabel("Alpha", false); got != "SAVED LOCATION · Alpha" {
		t.Fatalf("saved label = %q", got)
	}
	if got := destinationWorldLabel("Alpha", true); got != "SELECTED LOCATION · Alpha" {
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

func TestStationClickTargetsAtMultipleScales(t *testing.T) {
	g := &game{
		stationOpen: true,
		station:     &spaceminerpb.StationState{Docked: true},
		settings:    DefaultSettings(),
		cargo:       &spaceminerpb.CargoUpdate{Items: []*spaceminerpb.CargoItem{}},
		content:     sessionContent{world: session.WorldDefinition{StationName: "Test"}},
	}
	sizes := []struct {
		width, height int
	}{
		{width: 1280, height: 720},
		{width: 2560, height: 1440},
	}
	scales := []float64{0.75, 1.0, 1.5}
	testTabs := []int{0, 1, 2}
	for _, size := range sizes {
		for _, scale := range scales {
			layout := layoutFor(size.width, size.height, scale)
			r := layout.Station
			u := min(r.width/1120, r.height/780)
			tabBounds := rectangle{x: r.x + 28*u, y: r.y + 74*u, width: r.width - 56*u, height: 34 * u}
	pills := uiTabs{Bounds: tabBounds, Labels: stationTabs}.Rects()
			for _, tab := range testTabs {
				g.stationTab = 99
				tabCenterX := pills[tab].x + pills[tab].width/2
				tabCenterY := pills[tab].y + pills[tab].height/2
				if err := g.handleStationClick(tabCenterX, tabCenterY, layout); err != nil {
					t.Fatalf("%dx%d scale=%.2f tab=%d click returned error: %v", size.width, size.height, scale, tab, err)
				}
				if g.stationTab != tab {
					t.Fatalf("%dx%d scale=%.2f tab=%d click at (%.1f, %.1f) set stationTab=%d, want %d", size.width, size.height, scale, tab, tabCenterX, tabCenterY, g.stationTab, tab)
				}
			}
		}
	}
	g.stationOpen = true
	layout := layoutFor(1280, 720, 1)
	if err := g.handleStationClick(-10, -10, layout); err != nil {
		t.Fatal(err)
	}
	if g.stationOpen {
		t.Fatal("click outside station did not close")
	}
}

func TestJournalTitleHitTestMatchesDrawnRowsAfterScroll(t *testing.T) {
	// The LOG tab draws the journal inside a rect that excludes the bottom
	// leaderboard band (stationLogJournalRect). The hit-test must use that same
	// rect and scale, otherwise a click on a scrolled title row maps to a
	// different row. This guards the scroll-offset/scale mismatch that used to
	// make the equip button unreachable after scrolling.
	g := &game{
		settings:  DefaultSettings(),
		station:   &spaceminerpb.StationState{Docked: true},
		stationTab: 2,
	}
	for i := 0; i < 12; i++ {
		g.station.AchievementProgress = append(g.station.AchievementProgress, &spaceminerpb.AchievementProgress{AchievementId: fmt.Sprintf("achievement-%d", i), Current: uint64(i), Threshold: 20})
		g.station.Titles = append(g.station.Titles, fmt.Sprintf("title-%d", i))
	}
	layout := layoutFor(1280, 720, 1)
	body := stationBodyRect(layout.Station)
	journal := stationLogJournalRect(body)
	u := min(journal.width/1052, journal.height/590)
	viewport := journalViewport(journal, u)

	// Scroll far enough that title rows shift and the first rows leave the
	// viewport; without matching geometry the row under the cursor drifts.
	g.journalScroll.Set(g.journalContentHeight(u), viewport.height)
	g.journalScroll.Scroll(-40 * u)

	// Recompute the drawn Y of title rows exactly like drawJournal does.
	contentY := viewport.y - g.journalScroll.Offset()
	contentY += float32(len(g.station.AchievementProgress)) * 46 * u
	contentY += 10*u + 30*u
	for i, title := range g.station.Titles {
		row := rectangle{x: viewport.x, y: contentY, width: viewport.width - 12, height: 39 * u}
		contentY += 44 * u
		if !journalRowVisible(row, viewport) {
			continue
		}
		// Click at the visual centre of the title row's equip button area.
		x := row.x + row.width - 52*u
		y := row.y + row.height/2
		got, ok := g.journalTitleAt(journal, x, y)
		if !ok || got != title {
			t.Fatalf("row %d title hit = %q, ok=%v, want %q (journal=%+v u=%.3f offset=%.1f)", i, got, ok, title, journal, u, g.journalScroll.Offset())
		}
	}
}

func TestLeaderboardCategoryHitTestUsesRanksRectScale(t *testing.T) {
	// drawLeaderboard scales the category row from the ranks rect; the click
	// handler must use the same rect and scale or the category is unreachable.
	g := &game{
		settings:   DefaultSettings(),
		station:    &spaceminerpb.StationState{Docked: true},
		stationTab: 2,
		stationOpen: true,
	}
	for _, size := range [][2]int{{1280, 720}, {2560, 1440}} {
		layout := layoutFor(size[0], size[1], 1)
		body := stationBodyRect(layout.Station)
		ranks := stationLogRanksRect(body)
		ru := min(ranks.width/1052, ranks.height/590)
		categoryY := leaderboardCategoryY(ranks, ru)
		for i, category := range leaderboardCategories {
			categoryWidth := ranks.width / float32(len(leaderboardCategories))
			x := ranks.x + float32(i)*categoryWidth + categoryWidth/2
			if err := g.handleStationClick(x, categoryY+12*ru, layout); err != nil {
				t.Fatalf("%dx%d category %q click error: %v", size[0], size[1], category, err)
			}
			if g.leaderboardCategory != category {
				t.Fatalf("%dx%d category click set %q, want %q", size[0], size[1], g.leaderboardCategory, category)
			}
		}
	}
}

func TestShipFacesAsteroidWhileActivelyMining(t *testing.T) {
	now := time.Unix(1000, 0)
	makeAsteroid := func(x, y int32) asteroidView {
		return asteroidView{
			state: &spaceminerpb.AsteroidState{
				AsteroidId:       "ast",
				Position:         &spaceminerpb.QuantizedPoint{X: x, Y: y},
				ServerTimeMillis: now.UnixMilli(),
			},
			receivedAt: now,
		}
	}
	within := func(name string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 1e-9 {
			t.Fatalf("%s = %v, want %v", name, got, want)
		}
	}
	g := &game{
		playerShipID: "me",
		shipAngles:   map[string]float64{"me": math.Pi},
		asteroids:    map[string]asteroidView{"ast": makeAsteroid(10000, 0)},
		mining:       &spaceminerpb.PlayerMiningState{TargetAsteroidId: "ast", MiningActive: true},
		activeMining: map[string]string{"me": "ast"},
	}
	idle := movement.State{Position: movement.Point{}, Destination: movement.Point{}, Speed: 0, UpdatedAt: now}
	within("mining faces asteroid east", g.shipTargetAngle("me", idle, now), 0)

	g.asteroids["ast"] = makeAsteroid(0, 10000)
	within("mining faces asteroid below", g.shipTargetAngle("me", idle, now), -math.Pi/2)

	g.mining.MiningActive = false
	delete(g.activeMining, "me")
	within("idle keeps current angle", g.shipTargetAngle("me", idle, now), math.Pi)
	moving := movement.State{Position: movement.Point{}, Destination: movement.Point{X: 100}, Speed: 10, UpdatedAt: now}
	within("moving faces destination", g.shipTargetAngle("me", moving, now), 0)

	g.mining.MiningActive = true
	g.asteroids["ast"] = makeAsteroid(0, -10000)
	within("mining overrides destination while moving", g.shipTargetAngle("me", moving, now), math.Pi/2)

	g.mining.MiningActive = false
	within("remote mining faces its asteroid", g.shipTargetAngle("other", idle, now), 0)
	g.activeMining["other"] = "ast"
	within("remote mining faces its asteroid", g.shipTargetAngle("other", idle, now), math.Pi/2)
	delete(g.activeMining, "other")
	within("remote idle keeps current angle", g.shipTargetAngle("other", idle, now), 0)

	delete(g.asteroids, "ast")
	g.activeMining["me"] = "ast"
	within("mining without asteroid view keeps current angle", g.shipTargetAngle("me", idle, now), math.Pi)
}

func TestUpdateShipAnglesRotatesTowardMinedAsteroid(t *testing.T) {
	now := time.Unix(1000, 0)
	last := now.Add(-16 * time.Millisecond)
	g := &game{
		playerShipID:    "me",
		shipAngles:      map[string]float64{"me": 0},
		shipFrames:      map[string]int{},
		lastAngleUpdate: last,
		asteroids: map[string]asteroidView{"ast": {
			state: &spaceminerpb.AsteroidState{
				AsteroidId:       "ast",
				Position:         &spaceminerpb.QuantizedPoint{X: 0, Y: -10000},
				ServerTimeMillis: now.UnixMilli(),
			},
			receivedAt: now,
		}},
		mining: &spaceminerpb.PlayerMiningState{TargetAsteroidId: "ast", MiningActive: true},
		flights: map[string]*gameclient.Flight{"me": {State: movement.State{
			Position: movement.Point{}, Destination: movement.Point{X: 500}, Speed: 0, UpdatedAt: last,
		}}},
	}
	g.updateShipAngles(now)
	got := g.shipAngles["me"]
	if got <= 0 || got >= math.Pi/2 {
		t.Fatalf("angle %v did not start rotating toward asteroid (want (0, pi/2))", got)
	}
	for i := 0; i < 40; i++ {
		g.updateShipAngles(g.lastAngleUpdate.Add(16 * time.Millisecond))
	}
	if math.Abs(g.shipAngles["me"]-math.Pi/2) > 1e-3 {
		t.Fatalf("angle %v did not converge on mined asteroid", g.shipAngles["me"])
	}
}

func TestShipKeepsFacingMinedAsteroidWithinGraceBeyondRange(t *testing.T) {
	now := time.Unix(1000, 0)
	makeAsteroid := func() asteroidView {
		return asteroidView{
			state: &spaceminerpb.AsteroidState{
				AsteroidId:       "ast",
				Position:         &spaceminerpb.QuantizedPoint{X: 0, Y: 0},
				MaxHp:            100,
				ServerTimeMillis: now.UnixMilli(),
			},
			receivedAt: now,
		}
	}
	stateAt := func(x float64) movement.State {
		return movement.State{Position: movement.Point{X: x}, Destination: movement.Point{}, Speed: 0, UpdatedAt: now}
	}
	g := &game{
		playerShipID:  "me",
		currentShipID: "starter",
		shipAngles:    map[string]float64{"me": 0},
		asteroids:     map[string]asteroidView{"ast": makeAsteroid()},
		mining: &spaceminerpb.PlayerMiningState{
			TargetAsteroidId: "ast", MiningIntent: true, MiningActive: false, Energy: 50,
		},
		content: sessionContent{
			ships: []session.ShipDefinition{{ID: "starter", MiningRange: 100}},
		},
	}
	within := func(name string, got, want float64) {
		t.Helper()
		if d := math.Abs(math.Mod(got-want+3*math.Pi, 2*math.Pi) - math.Pi); d > 1e-9 {
			t.Fatalf("%s = %v, want %v", name, got, want)
		}
	}
	within("in range keeps facing", g.shipTargetAngle("me", stateAt(80), now), math.Pi)
	within("inside grace zone keeps facing", g.shipTargetAngle("me", stateAt(120), now), math.Pi)
	within("beyond grace zone releases lock", g.shipTargetAngle("me", stateAt(160), now), 0)

	g.mining.Energy = 0
	within("empty energy releases lock", g.shipTargetAngle("me", stateAt(80), now), 0)
	g.mining.Energy = 50
	g.cargo = &spaceminerpb.CargoUpdate{Used: 50, Capacity: 50}
	within("full cargo releases lock", g.shipTargetAngle("me", stateAt(80), now), 0)
	g.cargo = nil
	asteroid := makeAsteroid()
	asteroid.state.Depleted = true
	g.asteroids["ast"] = asteroid
	within("depleted asteroid releases lock", g.shipTargetAngle("me", stateAt(80), now), 0)
	g.asteroids["ast"] = makeAsteroid()
	g.mining.MiningIntent = false
	within("cancelled intent releases lock", g.shipTargetAngle("me", stateAt(80), now), 0)
}

func TestCargoFullFlashTriggersOnFillTransition(t *testing.T) {
	now := time.Unix(10, 0)
	g := &game{}
	g.applyCargoUpdate(&spaceminerpb.CargoUpdate{Used: 10, Capacity: 50}, now)
	if !g.cargoAlertAt.IsZero() {
		t.Fatal("partial cargo triggered the full flash")
	}
	g.applyCargoUpdate(&spaceminerpb.CargoUpdate{Used: 50, Capacity: 50}, now)
	if g.cargoAlertAt.IsZero() {
		t.Fatal("cargo reaching capacity did not trigger the flash")
	}
}

func TestEnergyEmptyFlashTriggersOnDrainTransition(t *testing.T) {
	now := time.Unix(10, 0)
	g := &game{mining: &spaceminerpb.PlayerMiningState{Energy: 30, MaxEnergy: 100}}
	g.applyMiningState(&spaceminerpb.PlayerMiningState{Energy: 30, MaxEnergy: 100}, now)
	if !g.energyAlertAt.IsZero() {
		t.Fatal("unchanged battery update triggered the flash")
	}
	g.applyMiningState(&spaceminerpb.PlayerMiningState{Energy: 0, MaxEnergy: 100}, now)
	if g.energyAlertAt.IsZero() {
		t.Fatal("battery draining to zero did not trigger the flash")
	}
	g2 := &game{}
	g2.applyMiningState(&spaceminerpb.PlayerMiningState{Energy: 0, MaxEnergy: 100}, now)
	if !g2.energyAlertAt.IsZero() {
		t.Fatal("recovery-reported empty battery flashed the meter")
	}
}

func TestFlightMetricAlertFrameDecaysAndBlinks(t *testing.T) {
	start := time.Unix(10, 0)
	swell := computeFlightMetricAlertFrame(start, start.Add(300*time.Millisecond), true)
	if swell.burst <= .9 || swell.steady <= 0 || swell.pulse == 0 {
		t.Fatalf("swelling alert frame = %+v", swell)
	}
	if swell.phase < 0 || swell.phase > 1 {
		t.Fatalf("spark phase out of range: %+v", swell)
	}
	settled := computeFlightMetricAlertFrame(start, start.Add(2*time.Second), false)
	if settled.burst != 0 || settled.steady != 0 || settled.pulse != 0 || settled.phase < 0 || settled.phase > 1 {
		t.Fatalf("settled alert frame = %+v", settled)
	}
	persistent := computeFlightMetricAlertFrame(start, start.Add(10*time.Second), true)
	if persistent.steady != 1 || persistent.burst != 0 {
		t.Fatalf("persistent alert frame = %+v", persistent)
	}
	// The attack ramp means the flash swells in from zero instead of popping.
	instant := computeFlightMetricAlertFrame(start, start, false)
	if instant.burst != 0 {
		t.Fatalf("flash started at full strength: %+v", instant)
	}
}
