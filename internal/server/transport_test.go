package server

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	gameclient "github.com/ignoxx/spaceminer/internal/client"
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
	for name, updates := range map[string]<-chan *spaceminerpb.MovementUpdate{"local": first.Updates, "remote": second.Updates} {
		for {
			select {
			case update := <-updates:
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
