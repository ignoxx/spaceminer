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

func TestDeadSessionIsClosedAfterConfiguredPongTimeout(t *testing.T) {
	config := DefaultConfig()
	config.Session.PingInterval = 20 * time.Millisecond
	config.Session.PongTimeout = 40 * time.Millisecond
	config.Session.WriteTimeout = 100 * time.Millisecond
	app := startedTestApplicationWithConfig(t, config)
	server := httptest.NewServer(testSessionHandler(app))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	connection, _, err := websocket.Dial(ctx, websocketURL(server.URL), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.CloseNow()
	hello, err := protocol.MarshalClientHello(protocol.CurrentCompatibilityVersion)
	if err != nil {
		t.Fatal(err)
	}
	auth, err := protocol.MarshalDevAuth("dead-session")
	if err != nil {
		t.Fatal(err)
	}
	for _, payload := range [][]byte{hello, auth} {
		if err := connection.Write(ctx, websocket.MessageBinary, payload); err != nil {
			t.Fatal(err)
		}
	}

	deadline := time.Now().Add(time.Second)
	sawActive := false
	for time.Now().Before(deadline) {
		active := app.Metrics().ActiveSessions
		sawActive = sawActive || active == 1
		if sawActive && active == 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("dead session was not closed after pong timeout; active=%d saw_active=%v", app.Metrics().ActiveSessions, sawActive)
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
