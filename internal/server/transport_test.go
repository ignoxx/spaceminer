package server

import (
	"context"
	"io"
	"log/slog"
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
	if err = connected.GetProfile(ctx, connected.Initial.Identity.AccountID); err != nil {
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
				profile = e.Profile.DisplayName == "social-client" && e.Profile.CurrentShipId == "starter"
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
	app := startedTestApplication(t)
	server := httptest.NewServer(testSessionHandler(app))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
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

	playerPosition := movement.Point{X: float64(connected.Initial.World.X), Y: float64(connected.Initial.World.Y)}
	var inRange, outOfRange string
	var initialHP uint32
	for id, asteroid := range asteroids {
		position := movement.Dequantize(asteroid.Position.X, asteroid.Position.Y)
		distance := pointDistance(playerPosition, position)
		switch {
		case distance <= 180 && (inRange == "" || asteroid.RemainingHp < initialHP):
			inRange, initialHP = id, asteroid.RemainingHp
		case distance > 180 && outOfRange == "":
			outOfRange = id
		}
	}
	if inRange == "" || outOfRange == "" {
		t.Fatalf("test world lacks representative asteroids: in_range=%q out_of_range=%q", inRange, outOfRange)
	}

	if err := connected.SelectTarget(ctx, outOfRange); err != nil {
		t.Fatal(err)
	}
	waitForMiningTarget(t, ctx, connected.Events, outOfRange)
	if err := connected.StartMining(ctx); err != nil {
		t.Fatal(err)
	}
	waitForMiningRejection(t, ctx, connected.Events, "asteroid is out of mining range")

	if err := connected.SelectTarget(ctx, inRange); err != nil {
		t.Fatal(err)
	}
	waitForMiningTarget(t, ctx, connected.Events, inRange)
	if err := connected.StartMining(ctx); err != nil {
		t.Fatal(err)
	}
	active, hpDecreased, cargoIncreased := false, false, false
	for !(active && hpDecreased && cargoIncreased) {
		select {
		case event := <-connected.Events:
			if event.PlayerMining != nil && event.PlayerMining.TargetAsteroidId == inRange && event.PlayerMining.MiningActive {
				active = true
			}
			if event.Asteroid != nil && event.Asteroid.AsteroidId == inRange && event.Asteroid.RemainingHp < initialHP {
				hpDecreased = true
			}
			if event.Cargo != nil && event.Cargo.Used > initialCargo {
				cargoIncreased = true
			}
		case <-ctx.Done():
			t.Fatalf("mining loop active=%v hp_decreased=%v cargo_increased=%v", active, hpDecreased, cargoIncreased)
		}
	}

	for {
		select {
		case event := <-connected.Events:
			if event.Asteroid != nil && event.Asteroid.AsteroidId == inRange && event.Asteroid.Depleted {
				goto depleted
			}
		case <-ctx.Done():
			t.Fatal("selected asteroid did not deplete")
		}
	}

depleted:
	if err := connected.StopMining(ctx); err != nil {
		t.Fatal(err)
	}
	waitForMiningStopped(t, ctx, connected.Events, inRange)
	if err := connected.StartMining(ctx); err != nil {
		t.Fatal(err)
	}
	waitForMiningRejection(t, ctx, connected.Events, "asteroid is depleted")
}

func TestConnectedClientReceivesAsteroidFieldsWhileCrossingAndRevisitingCells(t *testing.T) {
	source := copyContentTree(t, resolveDevelopmentPath("content/src"))
	shipPath := filepath.Join(source, "public/ships/starter.toml")
	data, err := os.ReadFile(shipPath)
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.Replace(string(data), "\nspeed = 120\n", "\nspeed = 10000\n", 1))
	if err := os.WriteFile(shipPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := gamecontent.Load(source, resolveDevelopmentPath("content/assets"))
	if err != nil {
		t.Fatal(err)
	}
	config := DefaultConfig()
	config.Interest.NearRadius = 30
	config.Interest.FarRadius = 30
	config.World.CellSize = 100
	config.World.PrefetchMargin = 0
	config.World.UnloadCooldown = time.Millisecond
	app, err := NewWithSnapshot(config, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	startTestApplication(t, app)
	server := httptest.NewServer(testSessionHandler(app))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	connected, err := gameclient.Connect(ctx, websocketURL(server.URL), "cell-travel-client")
	if err != nil {
		t.Fatal(err)
	}
	defer connected.Close()

	waitForAsteroidAt := func(wantX float64) *spaceminerpb.AsteroidState {
		t.Helper()
		for {
			select {
			case event := <-connected.Events:
				if event.Asteroid == nil {
					continue
				}
				position := movement.Dequantize(event.Asteroid.Position.X, event.Asteroid.Position.Y)
				if position == (movement.Point{X: wantX}) {
					return event.Asteroid
				}
			case <-ctx.Done():
				t.Fatalf("authoritative asteroid at x=%v did not reach connected client", wantX)
			}
		}
	}
	waitForTransition := func(wantX float64, wantLeftID string) *spaceminerpb.AsteroidState {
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
					position := movement.Dequantize(event.Asteroid.Position.X, event.Asteroid.Position.Y)
					if position == (movement.Point{X: wantX}) {
						asteroid = event.Asteroid
					}
				}
			case <-ctx.Done():
				t.Fatalf("transition to x=%v did not add its asteroid and remove %q", wantX, wantLeftID)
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

	move(100)
	first := waitForAsteroidAt(100)
	move(200)
	second := waitForTransition(200, first.AsteroidId)
	if second.FieldId == first.FieldId {
		t.Fatalf("successive cells shared field id %q", first.FieldId)
	}
	move(400)
	waitForTransition(400, second.AsteroidId)
	move(100)
	revisited := waitForAsteroidAt(100)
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

func TestClientReceivesImmediateAuthoritativeSaleResult(t *testing.T) {
	app := startedTestApplication(t)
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
	for {
		select {
		case event := <-connected.Events:
			if event.Asteroid != nil {
				x, y := int64(event.Asteroid.Position.X), int64(event.Asteroid.Position.Y)
				distance := x*x + y*y
				if asteroidID == "" || distance < closestDistance {
					asteroidID, closestDistance = event.Asteroid.AsteroidId, distance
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
	edited := strings.Replace(string(data), "name = \"Starter Ship\"", "name = \"Starter Ship Revised\"", 1)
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
				if event.PublicContent.Ships[0].Name != "Starter Ship Revised" {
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

func testSessionHandler(app *Application) sessionHandler {
	return sessionHandler{app: app, logger: slog.New(slog.NewTextHandler(io.Discard, nil)), compatibilityVersion: protocol.CurrentCompatibilityVersion}
}
