package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/ignoxx/spaceminer/internal/protocol"
)

type sessionHandler struct {
	app                  *Application
	logger               *slog.Logger
	compatibilityVersion uint64
}

func (h sessionHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	connection, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer connection.CloseNow()
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	hello, err := readClientMessage(ctx, connection)
	if err != nil {
		connection.Close(websocket.StatusPolicyViolation, "ClientHello required")
		return
	}
	if hello.CompatibilityVersion != h.compatibilityVersion {
		reason := fmt.Sprintf("update required: server requires compatibility version %d", h.compatibilityVersion)
		if payload, marshalErr := protocol.MarshalRejection(h.compatibilityVersion, reason); marshalErr == nil {
			_ = connection.Write(ctx, websocket.MessageBinary, payload)
		}
		connection.Close(websocket.StatusPolicyViolation, reason)
		return
	}

	auth, err := readClientMessage(ctx, connection)
	if err != nil || strings.TrimSpace(auth.DevelopmentIdentity) == "" {
		connection.Close(websocket.StatusPolicyViolation, "DevAuth required")
		return
	}
	live, err := h.app.OpenSession(ctx, auth.DevelopmentIdentity)
	if err != nil {
		connection.Close(websocket.StatusPolicyViolation, "DevAuth rejected: "+err.Error())
		return
	}
	defer h.app.Leave(live.sessionID)
	messages, err := protocol.MarshalInitialState(live.Initial)
	if err != nil {
		connection.Close(websocket.StatusInternalError, "could not encode initial state")
		return
	}
	for _, message := range messages {
		if err := connection.Write(ctx, websocket.MessageBinary, message); err != nil {
			return
		}
	}
	h.logger.Info("development player entered universe", "account_id", live.Initial.Identity.AccountID, "session_id", live.Initial.Identity.SessionID)
	liveCtx, cancelLive := context.WithCancel(r.Context())
	defer cancelLive()
	errCh := make(chan error, 2)
	go func() {
		for update := range live.Updates {
			payload, marshalErr := protocol.MarshalMovement(update.ShipID, update.State, update.State.Speed > 0)
			if marshalErr != nil {
				errCh <- marshalErr
				return
			}
			if writeErr := connection.Write(liveCtx, websocket.MessageBinary, payload); writeErr != nil {
				errCh <- writeErr
				return
			}
		}
		errCh <- nil
	}()
	go func() {
		for {
			message, readErr := readClientMessage(liveCtx, connection)
			if readErr != nil {
				errCh <- readErr
				return
			}
			if message.MoveTo == nil {
				connection.Close(websocket.StatusPolicyViolation, "MoveTo required")
				errCh <- fmt.Errorf("unexpected client message")
				return
			}
			if moveErr := h.app.MoveTo(liveCtx, live.sessionID, *message.MoveTo); moveErr != nil {
				connection.Close(websocket.StatusPolicyViolation, "invalid MoveTo")
				errCh <- moveErr
				return
			}
		}
	}()
	<-errCh
}

func readClientMessage(ctx context.Context, connection *websocket.Conn) (protocol.ClientMessage, error) {
	messageType, data, err := connection.Read(ctx)
	if err != nil {
		return protocol.ClientMessage{}, err
	}
	if messageType != websocket.MessageBinary {
		return protocol.ClientMessage{}, fmt.Errorf("expected binary WebSocket message")
	}
	return protocol.UnmarshalClient(data)
}
