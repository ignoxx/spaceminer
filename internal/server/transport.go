package server

import (
	"log/slog"
	"net/http"

	"github.com/coder/websocket"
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
	// Ownership transfers to SessionActor. The handler must neither read nor
	// close the connection after this point.
	if err := h.app.AcceptSession(connection, h.compatibilityVersion, h.logger); err != nil {
		_ = connection.Close(websocket.StatusTryAgainLater, "server is stopping")
	}
}
