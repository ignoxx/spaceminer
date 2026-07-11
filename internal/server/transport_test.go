package server

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	gameclient "github.com/ignoxx/spaceminer/internal/client"
	"github.com/ignoxx/spaceminer/internal/protocol"
)

func TestDevAuthEntersUniverseFromCompleteInitialState(t *testing.T) {
	app := startedTestApplication(t)
	server := httptest.NewServer(sessionHandler{app: app, logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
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

func TestIncompatibleHandshakeIsRejectedBeforeWorldEntry(t *testing.T) {
	app := startedTestApplication(t)
	server := httptest.NewServer(sessionHandler{app: app, logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	connection, _, err := websocket.Dial(ctx, websocketURL(server.URL), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.CloseNow()
	hello, err := protocol.MarshalClientHello(protocol.CompatibilityVersion - 1)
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
	if rejection == nil || rejection.RequiredCompatibilityVersion != protocol.CompatibilityVersion || !strings.Contains(rejection.Reason, "update required") {
		t.Fatalf("unclear rejection: %+v", rejection)
	}
	state, err := gameclient.EnterUniverse(ctx, websocketURL(server.URL), "miner")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(state.Identity.SessionID, ":1") {
		t.Fatalf("rejected handshake created a session before authentication: %q", state.Identity.SessionID)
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
