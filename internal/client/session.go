// Package client owns client-side connection and session startup.
package client

import (
	"context"
	"fmt"

	"github.com/coder/websocket"
	"github.com/ignoxx/spaceminer/internal/protocol"
	"github.com/ignoxx/spaceminer/internal/session"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

func EnterUniverse(ctx context.Context, address, localIdentity string) (session.InitialState, error) {
	connection, _, err := websocket.Dial(ctx, address, nil)
	if err != nil {
		return session.InitialState{}, fmt.Errorf("connect to game server: %w", err)
	}
	defer connection.CloseNow()
	hello, err := protocol.MarshalClientHello(protocol.CurrentCompatibilityVersion)
	if err != nil {
		return session.InitialState{}, err
	}
	auth, err := protocol.MarshalDevAuth(localIdentity)
	if err != nil {
		return session.InitialState{}, err
	}
	for _, payload := range [][]byte{hello, auth} {
		if err := connection.Write(ctx, websocket.MessageBinary, payload); err != nil {
			return session.InitialState{}, err
		}
	}

	var state session.InitialState
	for {
		messageType, data, err := connection.Read(ctx)
		if err != nil {
			return session.InitialState{}, fmt.Errorf("read initial state: %w", err)
		}
		if messageType != websocket.MessageBinary {
			return session.InitialState{}, fmt.Errorf("server sent non-binary message")
		}
		envelope, err := protocol.UnmarshalServer(data)
		if err != nil {
			return session.InitialState{}, err
		}
		switch payload := envelope.Payload.(type) {
		case *spaceminerpb.ServerEnvelope_HandshakeRejected:
			return session.InitialState{}, fmt.Errorf("handshake rejected: %s", payload.HandshakeRejected.Reason)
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
				return session.InitialState{}, fmt.Errorf("server enabled input before complete initial state")
			}
			return state, nil
		}
	}
}
