// Package client owns client-side connection and session startup.
package client

import (
	"context"
	"fmt"

	"github.com/coder/websocket"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/protocol"
	"github.com/ignoxx/spaceminer/internal/session"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

type GameSession struct {
	Initial    session.InitialState
	connection *websocket.Conn
	Updates    chan *spaceminerpb.MovementUpdate
}

func EnterUniverse(ctx context.Context, address, localIdentity string) (session.InitialState, error) {
	connected, err := Connect(ctx, address, localIdentity)
	if err != nil {
		return session.InitialState{}, err
	}
	defer connected.Close()
	return connected.Initial, nil
}

func Connect(ctx context.Context, address, localIdentity string) (*GameSession, error) {
	connection, _, err := websocket.Dial(ctx, address, nil)
	if err != nil {
		return nil, fmt.Errorf("connect to game server: %w", err)
	}
	fail := func(err error) (*GameSession, error) { connection.CloseNow(); return nil, err }
	hello, err := protocol.MarshalClientHello(protocol.CurrentCompatibilityVersion)
	if err != nil {
		return fail(err)
	}
	auth, err := protocol.MarshalDevAuth(localIdentity)
	if err != nil {
		return fail(err)
	}
	for _, payload := range [][]byte{hello, auth} {
		if err := connection.Write(ctx, websocket.MessageBinary, payload); err != nil {
			return fail(err)
		}
	}
	var state session.InitialState
	for {
		messageType, data, err := connection.Read(ctx)
		if err != nil {
			return fail(fmt.Errorf("read initial state: %w", err))
		}
		if messageType != websocket.MessageBinary {
			return fail(fmt.Errorf("server sent non-binary message"))
		}
		envelope, err := protocol.UnmarshalServer(data)
		if err != nil {
			return fail(err)
		}
		switch payload := envelope.Payload.(type) {
		case *spaceminerpb.ServerEnvelope_HandshakeRejected:
			return fail(fmt.Errorf("handshake rejected: %s", payload.HandshakeRejected.Reason))
		case *spaceminerpb.ServerEnvelope_Authenticated:
			state.Identity = session.Identity{AccountID: payload.Authenticated.AccountId, SessionID: payload.Authenticated.SessionId, DisplayName: payload.Authenticated.DisplayName}
		case *spaceminerpb.ServerEnvelope_PublicContent:
			state.Content.Version = payload.PublicContent.Version
			for _, ship := range payload.PublicContent.Ships {
				state.Content.Ships = append(state.Content.Ships, session.ShipDefinition{ID: ship.Id, Name: ship.Name})
			}
		case *spaceminerpb.ServerEnvelope_World:
			state.World = session.WorldSnapshot{UniverseID: payload.World.UniverseId, PlayerShipID: payload.World.PlayerShipId, X: payload.World.X, Y: payload.World.Y}
		case *spaceminerpb.ServerEnvelope_InputEnabled:
			if state.Identity.AccountID == "" || state.Content.Version == "" || state.World.UniverseID == "" {
				return fail(fmt.Errorf("server enabled input before complete initial state"))
			}
			connected := &GameSession{Initial: state, connection: connection, Updates: make(chan *spaceminerpb.MovementUpdate, 32)}
			go connected.readUpdates()
			return connected, nil
		}
	}
}

func (s *GameSession) SendMoveTo(ctx context.Context, destination movement.Point) error {
	payload, err := protocol.MarshalMoveTo(destination)
	if err != nil {
		return err
	}
	return s.connection.Write(ctx, websocket.MessageBinary, payload)
}

func (s *GameSession) Close() { _ = s.connection.Close(websocket.StatusNormalClosure, "client closed") }

func (s *GameSession) readUpdates() {
	defer close(s.Updates)
	for {
		messageType, data, err := s.connection.Read(context.Background())
		if err != nil {
			return
		}
		if messageType != websocket.MessageBinary {
			return
		}
		envelope, err := protocol.UnmarshalServer(data)
		if err != nil {
			return
		}
		if update := envelope.GetMovement(); update != nil {
			s.Updates <- update
		}
	}
}
