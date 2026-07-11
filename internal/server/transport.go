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
	state, err := h.app.EnterUniverse(ctx, auth.DevelopmentIdentity)
	if err != nil {
		connection.Close(websocket.StatusPolicyViolation, "DevAuth rejected: "+err.Error())
		return
	}
	messages, err := protocol.MarshalInitialState(state)
	if err != nil {
		connection.Close(websocket.StatusInternalError, "could not encode initial state")
		return
	}
	for _, message := range messages {
		if err := connection.Write(ctx, websocket.MessageBinary, message); err != nil {
			return
		}
	}
	h.logger.Info("development player entered universe", "account_id", state.Identity.AccountID, "session_id", state.Identity.SessionID)
	connection.Close(websocket.StatusNormalClosure, "initial state delivered")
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
