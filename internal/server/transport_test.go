package server

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	gameclient "github.com/ignoxx/spaceminer/internal/client"
	gamecontent "github.com/ignoxx/spaceminer/internal/content"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/protocol"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

func TestDevAuthEntersUniverseFromCompleteInitialState(t *testing.T) {
	app := startedTestApplication(t)
	server := httptest.NewServer(testSessionHandler(app))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	state, err := gameclient.EnterUniverse(ctx, websocketURL(server.URL), "miner")
	if err != nil {
		t.Fatal(err)
	}
	if state.Identity.AccountID != "dev:miner" {
		t.Fatalf("account = %q", state.Identity.AccountID)
	}
	if state.Identity.SessionID == "" || state.Content.Version == "" || len(state.Content.Ships) == 0 || state.World.UniverseID != "shared-universe" {
		t.Fatalf("incomplete initial state: %+v", state)
	}
}

func TestFreshLoginReceivesDockedStationStateWithoutRequest(t *testing.T) {
	app := startedTestApplication(t)
	server := httptest.NewServer(testSessionHandler(app))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	connected, err := gameclient.Connect(ctx, websocketURL(server.URL), "fresh-station")
	if err != nil {
		t.Fatal(err)
	}
	defer connected.Close()
	for {
		select {
		case event := <-connected.Events:
			if event.StationState != nil {
				if !event.StationState.Docked || event.StationState.SelectedShipId != "starter" {
					t.Fatalf("initial station=%+v", event.StationState)
				}
				return
			}
		case <-ctx.Done():
			t.Fatal("fresh login dropped pre-input station state")
		}
	}
}

func TestConnectedClientReturnsToAuthoredStationAndDocksOnce(t *testing.T) {
	const stationX, stationY = 320, -240
	app, err := NewWithSnapshot(DefaultConfig(), snapshotWithStarterSpeedAndStation(t, 10000, stationX, stationY))
	if err != nil {
		t.Fatal(err)
	}
	startTestApplication(t, app)
	server := httptest.NewServer(testSessionHandler(app))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	connected, err := gameclient.Connect(ctx, websocketURL(server.URL), "station-return-client")
	if err != nil {
		t.Fatal(err)
	}
	defer connected.Close()
	authored := movement.Point{X: stationX, Y: stationY}
	if connected.Initial.World.World.StationX != authored.X || connected.Initial.World.World.StationY != authored.Y {
		t.Fatalf("connected authored station = (%v,%v), want %+v", connected.Initial.World.World.StationX, connected.Initial.World.World.StationY, authored)
	}

	departures := []movement.Point{
		{X: stationX + 900, Y: stationY + 700},
		{X: stationX - 900, Y: stationY + 700},
		{X: stationX - 900, Y: stationY - 700},
		{X: stationX + 900, Y: stationY - 700},
	}
	for _, departure := range departures {
		if err := connected.SendMoveTo(ctx, departure); err != nil {
			t.Fatal(err)
		}
		waitForConnectedStationState(t, ctx, connected.Events, false)
		returnConnectedClientAndWait(t, ctx, connected, authored)
	}
}

func returnConnectedClientAndWait(t *testing.T, ctx context.Context, connected *gameclient.GameSession, authored movement.Point) {
	t.Helper()
	// Repeated return input must keep targeting the exact authored station and
	// must not create duplicate docking completion.
	for range 2 {
		if err := connected.SendMoveTo(ctx, authored); err != nil {
			t.Fatal(err)
		}
	}
	wantX, wantY := movement.Quantize(authored)
	sawExactReturn := false
	docked, summaries := 0, 0
	settle := time.NewTimer(500 * time.Millisecond)
	defer settle.Stop()
	for {
		select {
		case event := <-connected.Events:
			if update := event.Movement; update != nil && update.ShipId == connected.Initial.World.PlayerShipID &&
				update.Destination.X == wantX && update.Destination.Y == wantY {
				sawExactReturn = true
			}
			if event.StationState != nil && event.StationState.Docked {
				docked++
			}
			if event.ExpeditionSummary != nil {
				summaries++
			}
			if sawExactReturn && docked == 1 && summaries == 1 {
				settle.Reset(200 * time.Millisecond)
			}
		case <-settle.C:
			if !sawExactReturn || docked != 1 || summaries != 1 {
				t.Fatalf("return transition exact=%v docked=%d summaries=%d", sawExactReturn, docked, summaries)
			}
			return
		case <-ctx.Done():
			t.Fatalf("return transition timed out exact=%v docked=%d summaries=%d", sawExactReturn, docked, summaries)
		}
	}
}

func TestConnectedClientReconnectsDuringStationReturn(t *testing.T) {
	const stationX, stationY = -180, 260
	app, err := NewWithSnapshot(DefaultConfig(), snapshotWithStarterSpeedAndStation(t, 1000, stationX, stationY))
	if err != nil {
		t.Fatal(err)
	}
	startTestApplication(t, app)
	server := httptest.NewServer(testSessionHandler(app))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	const identity = "station-return-reconnect"
	first, err := gameclient.Connect(ctx, websocketURL(server.URL), identity)
	if err != nil {
		t.Fatal(err)
	}
	authored := movement.Point{X: stationX, Y: stationY}
	if err := first.SendMoveTo(ctx, movement.Point{X: stationX + 500, Y: stationY - 400}); err != nil {
		t.Fatal(err)
	}
	waitForConnectedStationState(t, ctx, first.Events, false)
	time.Sleep(150 * time.Millisecond)
	if err := first.SendMoveTo(ctx, authored); err != nil {
		t.Fatal(err)
	}
	first.Close()

	reconnected, err := gameclient.Connect(ctx, websocketURL(server.URL), identity)
	if err != nil {
		t.Fatal(err)
	}
	defer reconnected.Close()
	// A repeated return after reconnect must remain safe and exact.
	if err := reconnected.SendMoveTo(ctx, authored); err != nil {
		t.Fatal(err)
	}
	docked, summaries := 0, 0
	settle := time.NewTimer(time.Second)
	defer settle.Stop()
	for {
		select {
		case event := <-reconnected.Events:
			if event.StationState != nil && event.StationState.Docked {
				docked++
			}
			if event.ExpeditionSummary != nil {
				summaries++
			}
			if docked == 1 && summaries == 1 {
				settle.Reset(250 * time.Millisecond)
			}
		case <-settle.C:
			if docked != 1 || summaries != 1 {
				t.Fatalf("reconnected return docked=%d summaries=%d", docked, summaries)
			}
			return
		case <-ctx.Done():
			t.Fatalf("reconnected return timed out docked=%d summaries=%d", docked, summaries)
		}
	}
}

func waitForConnectedStationState(t *testing.T, ctx context.Context, events <-chan gameclient.EntityEvent, docked bool) {
	t.Helper()
	for {
		select {
		case event := <-events:
			if event.StationState != nil && event.StationState.Docked == docked {
				return
			}
		case <-ctx.Done():
			t.Fatalf("connected station state did not become docked=%v", docked)
		}
	}
}

func TestClientCanReachHangarProfileAndLeaderboardCommands(t *testing.T) {
	app := startedTestApplication(t)
	server := httptest.NewServer(testSessionHandler(app))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	connected, err := gameclient.Connect(ctx, websocketURL(server.URL), "social-client")
	if err != nil {
		t.Fatal(err)
	}
	defer connected.Close()
	if err = connected.SelectShip(ctx, "starter"); err != nil {
		t.Fatal(err)
	}
	if err = connected.PurchaseShip(ctx, "starter"); err != nil {
		t.Fatal(err)
	}
	const profileRequestID = 73
	if err = connected.GetProfile(ctx, connected.Initial.Identity.AccountID, profileRequestID); err != nil {
		t.Fatal(err)
	}
	if err = connected.GetLeaderboard(ctx, "lifetime_score", "", 2); err != nil {
		t.Fatal(err)
	}
	var selected, purchased, profile, leaderboard, station, permissions bool
	for !(selected && purchased && profile && leaderboard && station && permissions) {
		select {
		case e := <-connected.Events:
			if e.ShipSelectionResult != nil {
				selected = e.ShipSelectionResult.Accepted
			}
			if e.PurchaseResult != nil {
				purchased = !e.PurchaseResult.Accepted && strings.Contains(e.PurchaseResult.Reason, "already owned")
			}
			if e.Profile != nil {
				profile = e.Profile.DisplayName == "social-client" && e.Profile.CurrentShipId == "starter" && e.Profile.RequestId == profileRequestID
			}
			if e.Leaderboard != nil {
				leaderboard = len(e.Leaderboard.Ranks) == 1 && e.Leaderboard.Ranks[0].IsRequester
			}
			if e.StationState != nil {
				station = e.StationState.Docked && e.StationState.SelectedShipId == "starter" && len(e.StationState.OwnedShips) == 1
			}
			if e.ChatPermissions != nil {
				permissions = !e.ChatPermissions.Administrator
			}
		case <-ctx.Done():
			t.Fatalf("results selected=%v purchased=%v profile=%v leaderboard=%v station=%v permissions=%v", selected, purchased, profile, leaderboard, station, permissions)
		}
	}
}

func TestConnectedClientCompletesAuthoritativeMiningLoopAndReceivesRejections(t *testing.T) {
	app, err := NewWithSnapshot(DefaultConfig(), snapshotWithFastDepletion(t, 10000, 5))
	if err != nil {
		t.Fatal(err)
	}
	startTestApplication(t, app)
	server := httptest.NewServer(testSessionHandler(app))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	connected, err := gameclient.Connect(ctx, websocketURL(server.URL), "mining-client")
	if err != nil {
		t.Fatal(err)
	}
	defer connected.Close()

	asteroids := map[string]*spaceminerpb.AsteroidState{}
	var initialCargo uint32
	for {
		select {
		case event := <-connected.Events:
			if event.Asteroid != nil {
				asteroids[event.Asteroid.AsteroidId] = event.Asteroid
			}
			if event.Cargo != nil {
				initialCargo = event.Cargo.Used
				goto initialStateRead
			}
		case <-ctx.Done():
			t.Fatal("initial mining state was not received")
		}
	}

initialStateRead:
	if err := connected.StartMining(ctx); err != nil {
		t.Fatal(err)
	}
	waitForMiningRejection(t, ctx, connected.Events, "no asteroid selected")
	if err := connected.SelectTarget(ctx, "missing-asteroid"); err != nil {
		t.Fatal(err)
	}
	waitForMiningRejection(t, ctx, connected.Events, "invalid asteroid target")

	var target *spaceminerpb.AsteroidState
	for _, asteroid := range asteroids {
		target = asteroid
		if asteroid.Orbit == nil {
			break
		}
	}
	if target == nil {
		t.Fatal("test world lacks an asteroid")
	}
	targetPosition := movement.Dequantize(target.Position.X, target.Position.Y)
	targetID, initialHP := target.AsteroidId, target.RemainingHp

	if err := connected.SelectTarget(ctx, targetID); err != nil {
		t.Fatal(err)
	}
	waitForMiningTarget(t, ctx, connected.Events, targetID)
	if err := connected.StartMining(ctx); err != nil {
		t.Fatal(err)
	}
	waitForMiningRejection(t, ctx, connected.Events, "asteroid is out of mining range")

	if err := connected.SendMoveTo(ctx, targetPosition); err != nil {
		t.Fatal(err)
	}
	time.Sleep(250 * time.Millisecond)
	if err := connected.SelectTarget(ctx, targetID); err != nil {
		t.Fatal(err)
	}
	waitForMiningTarget(t, ctx, connected.Events, targetID)
	if err := connected.StartMining(ctx); err != nil {
		t.Fatal(err)
	}
	active, hpDecreased, cargoIncreased := false, false, false
	for !(active && hpDecreased && cargoIncreased) {
		select {
		case event := <-connected.Events:
			if event.PlayerMining != nil && event.PlayerMining.TargetAsteroidId == targetID && event.PlayerMining.MiningActive {
				active = true
			}
			if event.Asteroid != nil && event.Asteroid.AsteroidId == targetID && event.Asteroid.RemainingHp < initialHP {
				hpDecreased = true
			}
			if event.Cargo != nil && event.Cargo.Used > initialCargo {
				cargoIncreased = true
			}
		case <-ctx.Done():
			t.Fatalf("mining loop active=%v hp_decreased=%v cargo_increased=%v", active, hpDecreased, cargoIncreased)
		}
	}

	depletedState, miningEnded := false, false
	var respawnAtMillis int64
	for !(depletedState && miningEnded) {
		select {
		case event := <-connected.Events:
			if event.Asteroid != nil && event.Asteroid.AsteroidId == targetID && event.Asteroid.Depleted {
				if event.Asteroid.RemainingHp != 0 || event.Asteroid.RespawnAtMillis == 0 {
					t.Fatalf("invalid depleted asteroid state: %+v", event.Asteroid)
				}
				depletedState = true
				respawnAtMillis = event.Asteroid.RespawnAtMillis
			}
			if event.PlayerMining != nil && event.PlayerMining.TargetAsteroidId == targetID && !event.PlayerMining.MiningIntent && !event.PlayerMining.MiningActive {
				miningEnded = true
			}
		case <-ctx.Done():
			t.Fatalf("depletion transition depleted=%v mining_ended=%v", depletedState, miningEnded)
		}
	}

	if err := connected.SelectTarget(ctx, targetID); err != nil {
		t.Fatal(err)
	}
	waitForMiningRejection(t, ctx, connected.Events, "asteroid is depleted")
	if err := connected.StartMining(ctx); err != nil {
		t.Fatal(err)
	}
	waitForMiningRejection(t, ctx, connected.Events, "asteroid is depleted")

	if err := connected.GetStationState(ctx); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case event := <-connected.Events:
			assertAsteroidStillCooling(t, event, targetID, respawnAtMillis, "pre-docking station check")
			if event.StationState != nil && !event.StationState.Docked {
				goto confirmedAwayDuringCooldown
			}
		case <-ctx.Done():
			t.Fatal("client was not authoritatively away from the station during asteroid cooldown")
		}
	}

confirmedAwayDuringCooldown:
	if err := connected.SendMoveTo(ctx, movement.Point{}); err != nil {
		t.Fatal(err)
	}
	for {
		if err := connected.GetStationState(ctx); err != nil {
			t.Fatal(err)
		}
		for {
			select {
			case event := <-connected.Events:
				assertAsteroidStillCooling(t, event, targetID, respawnAtMillis, "docking")
				if event.StationState == nil {
					continue
				}
				if event.StationState.Docked {
					goto dockedDuringCooldown
				}
				goto pollDockingAgain
			case <-ctx.Done():
				t.Fatal("client did not dock during asteroid cooldown")
			}
		}
	pollDockingAgain:
		time.Sleep(20 * time.Millisecond)
	}

dockedDuringCooldown:
	if err := connected.GetStationState(ctx); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case event := <-connected.Events:
			assertAsteroidStillCooling(t, event, targetID, respawnAtMillis, "station reopen")
			if event.StationState != nil {
				if !event.StationState.Docked {
					t.Fatalf("reopened station state was not docked: %+v", event.StationState)
				}
				goto stationReopenedDuringCooldown
			}
		case <-ctx.Done():
			t.Fatal("station state did not reopen during asteroid cooldown")
		}
	}

stationReopenedDuringCooldown:
	if err := connected.SelectTarget(ctx, targetID); err != nil {
		t.Fatal(err)
	}
	waitForMiningRejection(t, ctx, connected.Events, "asteroid is depleted")
	if err := connected.SellCargo(ctx); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case event := <-connected.Events:
			assertAsteroidStillCooling(t, event, targetID, respawnAtMillis, "cargo sale")
			if event.SaleResult != nil {
				if !event.SaleResult.Accepted {
					t.Fatalf("sale during asteroid cooldown was rejected: %+v", event.SaleResult)
				}
				goto soldDuringCooldown
			}
		case <-ctx.Done():
			t.Fatal("cargo sale during asteroid cooldown was not received")
		}
	}

soldDuringCooldown:
	for {
		select {
		case event := <-connected.Events:
			if event.Asteroid != nil && event.Asteroid.AsteroidId == targetID && !event.Asteroid.Depleted {
				if event.Asteroid.ServerTimeMillis < respawnAtMillis {
					t.Fatalf("asteroid respawned before authoritative deadline: state=%+v deadline=%d", event.Asteroid, respawnAtMillis)
				}
				if event.Asteroid.RemainingHp != event.Asteroid.MaxHp {
					t.Fatalf("respawned asteroid = %+v", event.Asteroid)
				}
				goto respawned
			}
		case <-ctx.Done():
			t.Fatal("configured asteroid respawn was not published")
		}
	}

respawned:
	if err := connected.SendMoveTo(ctx, targetPosition); err != nil {
		t.Fatal(err)
	}
	time.Sleep(250 * time.Millisecond)
	if err := connected.SelectTarget(ctx, targetID); err != nil {
		t.Fatal(err)
	}
	waitForMiningTarget(t, ctx, connected.Events, targetID)
	if err := connected.StartMining(ctx); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case event := <-connected.Events:
			if event.PlayerMining != nil && event.PlayerMining.TargetAsteroidId == targetID && event.PlayerMining.MiningIntent && event.PlayerMining.MiningActive {
				return
			}
		case <-ctx.Done():
			t.Fatal("explicit post-respawn mining activation was not accepted")
		}
	}
}

func TestConnectedClientReceivesAsteroidFieldsWhileCrossingAndRevisitingCells(t *testing.T) {
	config := DefaultConfig()
	config.Interest.NearRadius = 150
	config.Interest.FarRadius = 150
	config.World.CellSize = 100
	config.World.PrefetchMargin = 0
	config.World.UnloadCooldown = time.Millisecond
	app, err := NewWithSnapshot(config, snapshotWithStaticGeneratedFields(t, 10000))
	if err != nil {
		t.Fatal(err)
	}
	startTestApplication(t, app)
	server := httptest.NewServer(testSessionHandler(app))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	connected, err := gameclient.Connect(ctx, websocketURL(server.URL), "cell-travel-client")
	if err != nil {
		t.Fatal(err)
	}
	defer connected.Close()

	asteroidCellX := func(asteroid *spaceminerpb.AsteroidState) float64 {
		point := asteroid.Position
		if asteroid.Orbit != nil {
			point = asteroid.Orbit.Center
		}
		position := movement.Dequantize(point.X, point.Y)
		return math.Floor(position.X/100) * 100
	}
	waitForAsteroidInCell := func(wantCellX float64, wantID string) *spaceminerpb.AsteroidState {
		t.Helper()
		for {
			select {
			case event := <-connected.Events:
				if event.Asteroid == nil {
					continue
				}
				if asteroidCellX(event.Asteroid) == wantCellX && (wantID == "" || event.Asteroid.AsteroidId == wantID) {
					return event.Asteroid
				}
			case <-ctx.Done():
				t.Fatalf("authoritative asteroid in cell x=%v did not reach connected client", wantCellX)
			}
		}
	}
	waitForTransition := func(wantCellX float64, wantLeftID string) *spaceminerpb.AsteroidState {
		t.Helper()
		var asteroid *spaceminerpb.AsteroidState
		left := false
		for asteroid == nil || !left {
			select {
			case event := <-connected.Events:
				if event.LeftEntityID == wantLeftID {
					left = true
				}
				if event.Asteroid != nil {
					if asteroidCellX(event.Asteroid) == wantCellX {
						asteroid = event.Asteroid
					}
				}
			case <-ctx.Done():
				t.Fatalf("transition to cell x=%v did not add its asteroid and remove %q", wantCellX, wantLeftID)
			}
		}
		return asteroid
	}
	move := func(x float64) {
		t.Helper()
		if err := connected.SendMoveTo(ctx, movement.Point{X: x}); err != nil {
			t.Fatal(err)
		}
	}

	var first *spaceminerpb.AsteroidState
	for first == nil {
		select {
		case event := <-connected.Events:
			if event.Asteroid != nil && asteroidCellX(event.Asteroid) == 0 {
				first = event.Asteroid
			}
			if event.Cargo != nil && first == nil {
				t.Fatal("initial interest lacked an authoritative asteroid in cell x=0")
			}
		case <-ctx.Done():
			t.Fatal("initial generated field did not reach connected client")
		}
	}
	move(550)
	second := waitForTransition(500, first.AsteroidId)
	if second.FieldId == first.FieldId {
		t.Fatalf("successive cells shared field id %q", first.FieldId)
	}
	move(1050)
	waitForTransition(1000, second.AsteroidId)
	move(50)
	revisited := waitForAsteroidInCell(0, first.AsteroidId)
	if revisited.AsteroidId != first.AsteroidId || revisited.FieldId != first.FieldId {
		t.Fatalf("revisited asteroid = %q/%q, want %q/%q", revisited.AsteroidId, revisited.FieldId, first.AsteroidId, first.FieldId)
	}
}

func waitForMiningRejection(t *testing.T, ctx context.Context, events <-chan gameclient.EntityEvent, reason string) {
	t.Helper()
	for {
		select {
		case event := <-events:
			if event.MiningCommandRejected != nil && event.MiningCommandRejected.Reason == reason {
				return
			}
		case <-ctx.Done():
			t.Fatalf("mining rejection %q was not received", reason)
		}
	}
}

func waitForMiningTarget(t *testing.T, ctx context.Context, events <-chan gameclient.EntityEvent, asteroidID string) {
	t.Helper()
	for {
		select {
		case event := <-events:
			if event.PlayerMining != nil && event.PlayerMining.TargetAsteroidId == asteroidID {
				return
			}
		case <-ctx.Done():
			t.Fatalf("authoritative target %q was not received", asteroidID)
		}
	}
}

func waitForMiningStopped(t *testing.T, ctx context.Context, events <-chan gameclient.EntityEvent, asteroidID string) {
	t.Helper()
	for {
		select {
		case event := <-events:
			if event.PlayerMining != nil && event.PlayerMining.TargetAsteroidId == asteroidID && !event.PlayerMining.MiningIntent && !event.PlayerMining.MiningActive {
				return
			}
		case <-ctx.Done():
			t.Fatalf("mining did not stop for %q", asteroidID)
		}
	}
}

func assertAsteroidStillCooling(t *testing.T, event gameclient.EntityEvent, asteroidID string, respawnAtMillis int64, phase string) {
	t.Helper()
	asteroid := event.Asteroid
	if asteroid == nil || asteroid.AsteroidId != asteroidID {
		return
	}
	if !asteroid.Depleted || asteroid.RemainingHp != 0 || asteroid.RespawnAtMillis != respawnAtMillis {
		t.Fatalf("asteroid cooldown changed during %s: state=%+v deadline=%d", phase, asteroid, respawnAtMillis)
	}
}

func TestClientReceivesImmediateAuthoritativeSaleResult(t *testing.T) {
	app, err := NewWithSnapshot(DefaultConfig(), snapshotWithStarterSpeed(t, 10000))
	if err != nil {
		t.Fatal(err)
	}
	startTestApplication(t, app)
	server := httptest.NewServer(testSessionHandler(app))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	connected, err := gameclient.Connect(ctx, websocketURL(server.URL), "selling-client")
	if err != nil {
		t.Fatal(err)
	}
	defer connected.Close()
	var asteroidID string
	var closestDistance int64
	var asteroidPosition movement.Point
	for {
		select {
		case event := <-connected.Events:
			if event.Asteroid != nil {
				x, y := int64(event.Asteroid.Position.X), int64(event.Asteroid.Position.Y)
				distance := x*x + y*y
				if asteroidID == "" || distance < closestDistance {
					asteroidID, closestDistance = event.Asteroid.AsteroidId, distance
					asteroidPosition = movement.Dequantize(event.Asteroid.Position.X, event.Asteroid.Position.Y)
				}
			}
			if event.Cargo != nil {
				goto initialStateRead
			}
		case <-ctx.Done():
			t.Fatal("initial asteroid state was not received")
		}
	}
initialStateRead:
	if asteroidID == "" {
		t.Fatal("initial state had no asteroid")
	}
	if err := connected.SendMoveTo(ctx, asteroidPosition); err != nil {
		t.Fatal(err)
	}
	time.Sleep(250 * time.Millisecond)
	if err := connected.SelectTarget(ctx, asteroidID); err != nil {
		t.Fatal(err)
	}
	if err := connected.StartMining(ctx); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case event := <-connected.Events:
			if event.Cargo != nil && event.Cargo.Used > 0 {
				if err := connected.StopMining(ctx); err != nil {
					t.Fatal(err)
				}
				goto mined
			}
		case <-ctx.Done():
			t.Fatal("client did not receive mined cargo")
		}
	}
mined:
	for {
		select {
		case event := <-connected.Events:
			if event.PlayerMining != nil && !event.PlayerMining.MiningActive {
				if err := connected.SendMoveTo(ctx, movement.Point{}); err != nil {
					t.Fatal(err)
				}
				time.Sleep(250 * time.Millisecond)
				if err := connected.SellCargo(ctx); err != nil {
					t.Fatal(err)
				}
				goto selling
			}
		case <-ctx.Done():
			t.Fatal("client mining did not stop")
		}
	}
selling:
	for {
		select {
		case event := <-connected.Events:
			if event.SaleResult == nil {
				continue
			}
			if !event.SaleResult.Accepted || event.SaleResult.OperationId == "" || event.SaleResult.CreditsEarned == 0 || event.SaleResult.Credits != event.SaleResult.LifetimeScore {
				t.Fatalf("client sale result = %+v", event.SaleResult)
			}
			return
		case <-ctx.Done():
			t.Fatal("client did not receive sale result")
		}
	}
}

func TestTwoConnectedPlayersReceiveAuthoritativeMovement(t *testing.T) {
	app := startedTestApplication(t)
	server := httptest.NewServer(testSessionHandler(app))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	first, err := gameclient.Connect(ctx, websocketURL(server.URL), "first")
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := gameclient.Connect(ctx, websocketURL(server.URL), "second")
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if err := first.SendMoveTo(ctx, movement.Point{X: 250, Y: 80}); err != nil {
		t.Fatal(err)
	}
	for name, events := range map[string]<-chan gameclient.EntityEvent{"local": first.Events, "remote": second.Events} {
		for {
			select {
			case event := <-events:
				update := event.Movement
				if update == nil {
					continue
				}
				if update.ShipId == first.Initial.World.PlayerShipID && update.Destination.X == 2500 && update.Destination.Y == 800 {
					goto received
				}
			case <-ctx.Done():
				t.Fatalf("%s client did not receive movement", name)
			}
		}
	received:
	}
}

func TestCompatibleConnectedAndNewClientsReceiveActivatedPublicRevision(t *testing.T) {
	app := startedTestApplication(t)
	server := httptest.NewServer(testSessionHandler(app))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	first, err := gameclient.Connect(ctx, websocketURL(server.URL), "first")
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()

	source := copyContentTree(t, resolveDevelopmentPath("content/src"))
	shipPath := filepath.Join(source, "public/ships/starter.toml")
	data, err := os.ReadFile(shipPath)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(data), "name = \"Prospector\"", "name = \"Prospector Revised\"", 1)
	edited = strings.Replace(edited, "\nspeed = 120\n", "\nspeed = 60\n", 1)
	if err := os.WriteFile(shipPath, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	candidate, err := gamecontent.Load(source, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := app.ProposeContent(candidate); err != nil {
		t.Fatal(err)
	}

	for {
		select {
		case event := <-first.Events:
			if event.PublicContent != nil && event.PublicContent.Version == candidate.PublicVersion() {
				var revised bool
				for _, ship := range event.PublicContent.Ships {
					if ship.ID == "starter" && ship.Name == "Prospector Revised" {
						revised = true
						break
					}
				}
				if !revised {
					t.Fatalf("public update = %+v", event.PublicContent)
				}
				goto updated
			}
		case <-ctx.Done():
			t.Fatal("connected client did not receive activated public revision")
		}
	}
updated:
	second, err := gameclient.Connect(ctx, websocketURL(server.URL), "second")
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if second.Initial.Content.Version != candidate.PublicVersion() {
		t.Fatalf("new client version = %q, want %q", second.Initial.Content.Version, candidate.PublicVersion())
	}
	if err := first.SendMoveTo(ctx, movement.Point{X: 100, Y: 0}); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case event := <-first.Events:
			if event.Movement != nil && event.Movement.ShipId == first.Initial.World.PlayerShipID && event.Movement.Destination.X == 1000 {
				if event.Movement.Speed != 600 {
					t.Fatalf("data-driven speed = %d, want 600", event.Movement.Speed)
				}
				return
			}
		case <-ctx.Done():
			t.Fatal("did not receive movement using revised authored speed")
		}
	}
}

func copyContentTree(t *testing.T, source string) string {
	t.Helper()
	destination := t.TempDir()
	err := filepath.WalkDir(source, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
	return destination
}

func TestIncompatibleHandshakeIsRejectedBeforeWorldEntry(t *testing.T) {
	app := startedTestApplication(t)
	server := httptest.NewServer(testSessionHandler(app))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	connection, _, err := websocket.Dial(ctx, websocketURL(server.URL), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.CloseNow()
	hello, err := protocol.MarshalClientHello(protocol.CurrentCompatibilityVersion - 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := connection.Write(ctx, websocket.MessageBinary, hello); err != nil {
		t.Fatal(err)
	}
	messageType, data, err := connection.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if messageType != websocket.MessageBinary {
		t.Fatalf("message type = %v", messageType)
	}
	envelope, err := protocol.UnmarshalServer(data)
	if err != nil {
		t.Fatal(err)
	}
	rejection := envelope.GetHandshakeRejected()
	if rejection == nil || rejection.RequiredCompatibilityVersion != protocol.CurrentCompatibilityVersion || !strings.Contains(rejection.Reason, "update required") {
		t.Fatalf("unclear rejection: %+v", rejection)
	}
	state, err := gameclient.EnterUniverse(ctx, websocketURL(server.URL), "miner")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(state.Identity.SessionID, ":1") {
		t.Fatalf("expected session 1 after rejected handshake, got %q", state.Identity.SessionID)
	}
}

func TestSessionHandlerRejectsUnsupportedHTTPRoutes(t *testing.T) {
	handler := testSessionHandler(startedTestApplication(t))
	for _, test := range []struct {
		name   string
		method string
		path   string
		status int
	}{
		{name: "method", method: http.MethodPost, path: "/", status: http.StatusMethodNotAllowed},
		{name: "path", method: http.MethodGet, path: "/health", status: http.StatusNotFound},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(test.method, test.path, nil))
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d", response.Code, test.status)
			}
		})
	}
}

func TestWhitespaceDevAuthIsRejectedBeforeWorldEntry(t *testing.T) {
	app := startedTestApplication(t)
	server := httptest.NewServer(testSessionHandler(app))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := gameclient.EnterUniverse(ctx, websocketURL(server.URL), "   ")
	if err == nil || !strings.Contains(err.Error(), "DevAuth required") {
		t.Fatalf("error = %v, want clear DevAuth rejection", err)
	}
	state, err := gameclient.EnterUniverse(ctx, websocketURL(server.URL), "miner")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(state.Identity.SessionID, ":1") {
		t.Fatalf("expected session 1 after rejected DevAuth, got %q", state.Identity.SessionID)
	}
}

func startedTestApplication(t *testing.T) *Application {
	t.Helper()
	app := New()
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-app.Ready():
	case <-time.After(time.Second):
		t.Fatal("world did not start")
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := app.Close(ctx); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})
	return app
}

func websocketURL(httpURL string) string { return "ws" + strings.TrimPrefix(httpURL, "http") }

func snapshotWithStarterSpeed(t *testing.T, speed int) *gamecontent.Snapshot {
	return snapshotWithGeneratedFieldOptions(t, speed, false)
}

func snapshotWithStarterSpeedAndStation(t *testing.T, speed int, stationX, stationY int) *gamecontent.Snapshot {
	t.Helper()
	source := copyContentTree(t, resolveDevelopmentPath("content/src"))
	shipPath := filepath.Join(source, "public/ships/starter.toml")
	ship, err := os.ReadFile(shipPath)
	if err != nil {
		t.Fatal(err)
	}
	ship = []byte(strings.Replace(string(ship), "\nspeed = 120\n", fmt.Sprintf("\nspeed = %d\n", speed), 1))
	if err := os.WriteFile(shipPath, ship, 0o600); err != nil {
		t.Fatal(err)
	}
	worldPath := filepath.Join(source, "public/world/universe.toml")
	world, err := os.ReadFile(worldPath)
	if err != nil {
		t.Fatal(err)
	}
	world = []byte(strings.Replace(string(world), "station_x = 0", fmt.Sprintf("station_x = %d", stationX), 1))
	world = []byte(strings.Replace(string(world), "station_y = 0", fmt.Sprintf("station_y = %d", stationY), 1))
	if err := os.WriteFile(worldPath, world, 0o600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := gamecontent.Load(source, resolveDevelopmentPath("content/assets"))
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func snapshotWithFastDepletion(t *testing.T, speed int, respawnSeconds float64) *gamecontent.Snapshot {
	t.Helper()
	source := copyContentTree(t, resolveDevelopmentPath("content/src"))
	shipPath := filepath.Join(source, "public/ships/starter.toml")
	data, err := os.ReadFile(shipPath)
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.Replace(string(data), "\nspeed = 120\n", fmt.Sprintf("\nspeed = %d\n", speed), 1))
	if err := os.WriteFile(shipPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	rewriteAsteroidMiningWindow(t, source, "5", fmt.Sprintf("%g", respawnSeconds))
	snapshot, err := gamecontent.Load(source, resolveDevelopmentPath("content/assets"))
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func rewriteAsteroidMiningWindow(t *testing.T, source, maxHP, respawnSeconds string) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(source, "public", "asteroids", "*.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("authored content has no asteroid templates")
	}
	for _, asteroidPath := range paths {
		data, err := os.ReadFile(asteroidPath)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(data), "\n")
		for i, line := range lines {
			switch {
			case strings.HasPrefix(line, "max_hp = "):
				lines[i] = "max_hp = " + maxHP
			case strings.HasPrefix(line, "respawn_seconds = "):
				lines[i] = "respawn_seconds = " + respawnSeconds
			}
		}
		if err := os.WriteFile(asteroidPath, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func snapshotWithStaticGeneratedFields(t *testing.T, speed int) *gamecontent.Snapshot {
	return snapshotWithGeneratedFieldOptions(t, speed, true)
}

func snapshotWithGeneratedFieldOptions(t *testing.T, speed int, staticOnly bool) *gamecontent.Snapshot {
	t.Helper()
	source := copyContentTree(t, resolveDevelopmentPath("content/src"))
	shipPath := filepath.Join(source, "public/ships/starter.toml")
	data, err := os.ReadFile(shipPath)
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.Replace(string(data), "\nspeed = 120\n", fmt.Sprintf("\nspeed = %d\n", speed), 1))
	if err := os.WriteFile(shipPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if staticOnly {
		biomeEntries, err := os.ReadDir(filepath.Join(source, "public/biomes"))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range biomeEntries {
			if entry.IsDir() || filepath.Ext(entry.Name()) != ".toml" {
				continue
			}
			path := filepath.Join(source, "public/biomes", entry.Name())
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, removeAsteroidTemplateBlocks(data, ""), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		worldPath := filepath.Join(source, "public/world/universe.toml")
		world, err := os.ReadFile(worldPath)
		if err != nil {
			t.Fatal(err)
		}
		world = []byte(strings.Replace(string(world), "orbital_weight = 1", "orbital_weight = 0", 1))
		if err := os.WriteFile(worldPath, world, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	snapshot, err := gamecontent.Load(source, resolveDevelopmentPath("content/assets"))
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func removeAsteroidTemplateBlocks(data []byte, templateID string) []byte {
	lines := strings.Split(string(data), "\n")
	result := make([]string, 0, len(lines))
	for index := 0; index < len(lines); {
		if strings.TrimSpace(lines[index]) != "[[asteroid_template]]" {
			result = append(result, lines[index])
			index++
			continue
		}
		end := index + 1
		for end < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[end]), "[[") {
			end++
		}
		block := strings.Join(lines[index:end], "\n")
		if templateID != "" && !strings.Contains(block, `template_id = "`+templateID+`"`) {
			result = append(result, lines[index:end]...)
		}
		index = end
	}
	return []byte(strings.Join(result, "\n"))
}

func testSessionHandler(app *Application) sessionHandler {
	return sessionHandler{app: app, logger: slog.New(slog.NewTextHandler(io.Discard, nil)), compatibilityVersion: protocol.CurrentCompatibilityVersion}
}
