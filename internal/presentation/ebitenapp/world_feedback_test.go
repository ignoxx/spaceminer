package ebitenapp

import (
	"context"
	"math"
	"testing"
	"time"

	gameclient "github.com/ignoxx/spaceminer/internal/client"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/session"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

func TestMiningStatusPopupForMapsRejectionReasons(t *testing.T) {
	cases := []struct {
		reason string
		text   string
		red    bool
	}{
		{"cargo is full", "CARGO FULL", true},
		{"asteroid is out of mining range", "BLOCKED  ·  OUT OF RANGE", false},
		{"asteroid is depleted", "DEPLETED", false},
		{"insufficient energy", "RECHARGING", false},
		{"mining systems are recharging", "RECHARGING", false},
		{"unknown reason", "MINING UNAVAILABLE", false},
	}
	for _, tc := range cases {
		text, clr := miningStatusPopupFor(tc.reason)
		if text != tc.text {
			t.Fatalf("reason %q text = %q, want %q", tc.reason, text, tc.text)
		}
		want := worldPopupAmber
		if tc.red {
			want = worldPopupRed
		}
		if clr != want {
			t.Fatalf("reason %q color = %+v, want %+v", tc.reason, clr, want)
		}
	}
}

func TestLootPopupsSpawnIndependentlyAndAreCapped(t *testing.T) {
	g := &game{mining: &spaceminerpb.PlayerMiningState{TargetAsteroidId: "rock"}}
	base := time.Now()
	loot := func(resource string, quantity uint32) *spaceminerpb.LootUpdate {
		return &spaceminerpb.LootUpdate{Extracted: []*spaceminerpb.CargoItem{{ResourceId: resource, Quantity: quantity}}}
	}
	for i, resource := range []string{"ferrite", "prismite", "iridium"} {
		g.pushLootPopup(loot(resource, 1), base.Add(time.Duration(i)*250*time.Millisecond))
	}
	if len(g.worldPopups) != 3 {
		t.Fatalf("loot popups = %d, want 3 independent popups", len(g.worldPopups))
	}
	// A fast miner must not accumulate forever: the oldest popups are dropped.
	for i := 0; i < 6; i++ {
		g.pushLootPopup(loot("ferrite", 1), base.Add(time.Duration(i)*100*time.Millisecond))
	}
	if len(g.worldPopups) != worldPopupMaxLoot {
		t.Fatalf("capped loot popups = %d, want %d", len(g.worldPopups), worldPopupMaxLoot)
	}
}

func TestStatusPopupReplacesAndSurvivesLoot(t *testing.T) {
	g := &game{mining: &spaceminerpb.PlayerMiningState{TargetAsteroidId: "rock"}}
	base := time.Now()
	g.pushStatusPopup("rock", "CARGO FULL", worldPopupAmber, base)
	g.pushLootPopup(&spaceminerpb.LootUpdate{Extracted: []*spaceminerpb.CargoItem{{ResourceId: "ferrite", Quantity: 1}}}, base.Add(200*time.Millisecond))
	g.pushStatusPopup("rock", "BLOCKED", worldPopupAmber, base.Add(300*time.Millisecond))
	if len(g.worldPopups) != 2 {
		t.Fatalf("popups = %d, want 1 loot + 1 status", len(g.worldPopups))
	}
	statusSeen := 0
	for _, pop := range g.worldPopups {
		if pop.kind == worldPopupStatus {
			statusSeen++
			if pop.text != "BLOCKED" {
				t.Fatalf("status popup text = %q, want replaced BLOCKED", pop.text)
			}
		}
	}
	if statusSeen != 1 {
		t.Fatalf("status popups = %d, want 1", statusSeen)
	}
	g.pruneWorldPopups(base.Add(worldPopupStatusLifetime + time.Second))
	if len(g.worldPopups) != 0 {
		t.Fatalf("pruned popups = %d, want 0", len(g.worldPopups))
	}
}

func TestRangeCueEnvelopeFadesInAndOut(t *testing.T) {
	shipID := "ship-a"
	start := time.Now()
	g := &game{
		settings: DefaultSettings(),
		session:  &gameclient.GameSession{Initial: session.InitialState{World: session.WorldSnapshot{PlayerShipID: shipID}}},
		flights: map[string]*gameclient.Flight{
			shipID: {State: movement.State{Position: movement.Point{}, Destination: movement.Point{}, UpdatedAt: start}},
		},
		content:       sessionContent{ships: []session.ShipDefinition{{ID: "starter", MiningRange: 350}}},
		currentShipID: "starter",
	}
	g.mining = &spaceminerpb.PlayerMiningState{TargetAsteroidId: "rock"}
	// 600 GU is out of mining range (350) but below the 1000 GU unlock, so the
	// envelope fades in without triggering a server unlock request.
	g.asteroids = map[string]asteroidView{
		"rock": {state: &spaceminerpb.AsteroidState{AsteroidId: "rock", Position: &spaceminerpb.QuantizedPoint{X: int32(600 * movement.UnitsPerWireUnit), Y: 0}, RemainingHp: 100, MaxHp: 100}, receivedAt: start},
	}
	now := start
	for i := 0; i < 30; i++ {
		now = now.Add(16 * time.Millisecond)
		g.updateRangeCue(now)
	}
	if g.rangeCueEnvelope < 0.7 {
		t.Fatalf("range cue did not fade in while out of range: %.2f", g.rangeCueEnvelope)
	}
	g.asteroids["rock"] = asteroidView{
		state:      &spaceminerpb.AsteroidState{AsteroidId: "rock", Position: &spaceminerpb.QuantizedPoint{X: int32(100 * movement.UnitsPerWireUnit), Y: 0}, RemainingHp: 100, MaxHp: 100},
		receivedAt: now,
	}
	for i := 0; i < 80; i++ {
		now = now.Add(16 * time.Millisecond)
		g.updateRangeCue(now)
	}
	if g.rangeCueEnvelope > 0.2 {
		t.Fatalf("range cue did not fade out when in range: %.2f", g.rangeCueEnvelope)
	}
}

func TestRangeCueFadesOutLocallyBeyondUnlockDistance(t *testing.T) {
	shipID := "ship-a"
	start := time.Now()
	g := &game{
		settings: DefaultSettings(),
		session:  &gameclient.GameSession{Initial: session.InitialState{World: session.WorldSnapshot{PlayerShipID: shipID}}},
		flights: map[string]*gameclient.Flight{
			shipID: {State: movement.State{Position: movement.Point{}, Destination: movement.Point{}, UpdatedAt: start}},
		},
		content:          sessionContent{ships: []session.ShipDefinition{{ID: "starter", MiningRange: 350}}},
		currentShipID:    "starter",
		sendUnlockTarget: func(context.Context, string) error { return nil },
	}
	g.mining = &spaceminerpb.PlayerMiningState{TargetAsteroidId: "rock"}
	g.asteroids = map[string]asteroidView{
		// 600 GU: out of range but within the unlock window, so the cue is on.
		"rock": {state: &spaceminerpb.AsteroidState{AsteroidId: "rock", Position: &spaceminerpb.QuantizedPoint{X: int32(600 * movement.UnitsPerWireUnit), Y: 0}, RemainingHp: 100, MaxHp: 100}, receivedAt: start},
	}
	now := start
	for i := 0; i < 40; i++ {
		now = now.Add(16 * time.Millisecond)
		g.updateRangeCue(now)
	}
	if g.rangeCueEnvelope < 0.8 {
		t.Fatalf("cue did not fade in within unlock window: %.2f", g.rangeCueEnvelope)
	}
	// The ship flies away past 1000 GU. The target is still selected (the
	// server has not replied yet), but the cue must fade out locally.
	g.asteroids["rock"] = asteroidView{
		state:      &spaceminerpb.AsteroidState{AsteroidId: "rock", Position: &spaceminerpb.QuantizedPoint{X: int32(1400 * movement.UnitsPerWireUnit), Y: 0}, RemainingHp: 100, MaxHp: 100},
		receivedAt: now,
	}
	for i := 0; i < 90; i++ {
		now = now.Add(16 * time.Millisecond)
		g.updateRangeCue(now)
	}
	if g.rangeCueEnvelope > 0.15 {
		t.Fatalf("cue did not fade out past unlock distance: %.2f", g.rangeCueEnvelope)
	}
}

func TestCameraLookaheadShiftsTowardFlightAndSettles(t *testing.T) {
	shipID := "ship-a"
	start := time.Now()
	g := &game{
		settings: DefaultSettings(),
		session:  &gameclient.GameSession{Initial: session.InitialState{World: session.WorldSnapshot{PlayerShipID: shipID}}},
		flights: map[string]*gameclient.Flight{
			shipID: {State: movement.State{Position: movement.Point{X: 0, Y: 0}, Destination: movement.Point{X: 10000, Y: 0}, Speed: 400, UpdatedAt: start}},
		},
		cameraLookahead: 0.5,
		width:           1920, height: 1080,
	}
	now := start
	// A direct follow must still place the ship exactly at the camera once the
	// lookahead is disabled.
	g.cameraLookahead = 0
	if cam := g.camera(now); cam.Center.X != 0 || cam.Center.Y != 0 {
		t.Fatalf("lookahead disabled center = %+v, want ship position", cam.Center)
	}
	g.cameraLookahead = 0.5
	cam := g.camera(now)
	for i := 0; i < 90; i++ {
		now = now.Add(16 * time.Millisecond)
		cam = g.camera(now)
	}
	ship := g.flights[shipID].PresentedAt(now).Position
	offset := cam.Center.X - ship.X
	want := 400 * 0.5
	if math.Abs(offset-want) > 5 {
		t.Fatalf("settled lookahead offset = %.1f, want ~%.1f (ship %.1f)", offset, want, ship.X)
	}
	// A stopped ship pulls the camera back to dead centre.
	g.flights[shipID].State = movement.State{Position: ship, Destination: ship, Speed: 0, UpdatedAt: now}
	for i := 0; i < 120; i++ {
		now = now.Add(16 * time.Millisecond)
		cam = g.camera(now)
	}
	if math.Abs(cam.Center.X-ship.X) > 1 || math.Abs(cam.Center.Y-ship.Y) > 1 {
		t.Fatalf("stopped ship camera = %+v, want ship %+v", cam.Center, ship)
	}
}
