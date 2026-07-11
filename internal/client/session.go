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
	Events     chan EntityEvent
}

type EntityEvent struct {
	Movement      *spaceminerpb.MovementUpdate
	LeftEntityID  string
	PublicContent *session.PublicContent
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
	var pendingUpdates []*spaceminerpb.MovementUpdate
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
			state.Content = mapPublicContent(payload.PublicContent)
		case *spaceminerpb.ServerEnvelope_World:
			state.World = session.WorldSnapshot{UniverseID: payload.World.UniverseId, PlayerShipID: payload.World.PlayerShipId, X: payload.World.X, Y: payload.World.Y}
		case *spaceminerpb.ServerEnvelope_InterestSnapshot:
			pendingUpdates = append(pendingUpdates, payload.InterestSnapshot.Entities...)
		case *spaceminerpb.ServerEnvelope_InputEnabled:
			if state.Identity.AccountID == "" || state.Content.Version == "" || state.World.UniverseID == "" {
				return fail(fmt.Errorf("server enabled input before complete initial state"))
			}
			capacity := 32
			if len(pendingUpdates) > capacity {
				capacity = len(pendingUpdates)
			}
			connected := &GameSession{Initial: state, connection: connection, Events: make(chan EntityEvent, capacity)}
			for _, update := range pendingUpdates {
				connected.Events <- EntityEvent{Movement: update}
			}
			go connected.readEvents()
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

func (s *GameSession) readEvents() {
	defer close(s.Events)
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
			s.Events <- EntityEvent{Movement: update}
		}
		if left := envelope.GetEntityLeft(); left != nil {
			s.Events <- EntityEvent{LeftEntityID: left.EntityId}
		}
		if snapshot := envelope.GetInterestSnapshot(); snapshot != nil {
			for _, update := range snapshot.Entities {
				s.Events <- EntityEvent{Movement: update}
			}
		}
		if public := envelope.GetPublicContent(); public != nil {
			value := mapPublicContent(public)
			s.Events <- EntityEvent{PublicContent: &value}
		}
	}
}

func mapPublicContent(value *spaceminerpb.PublicContentSnapshot) session.PublicContent {
	result := session.PublicContent{Version: value.Version}
	for _, v := range value.Ships {
		result.Ships = append(result.Ships, session.ShipDefinition{ID: v.Id, Name: v.Name, Description: v.Description, Role: v.Role, Visual: v.Visual, Speed: v.Speed, CargoCapacity: v.CargoCapacity, BatteryCapacity: v.BatteryCapacity, EnergyRegeneration: v.EnergyRegeneration, MiningSpeed: v.MiningSpeed, MiningRange: v.MiningRange, DrillStrength: v.DrillStrength, RadiationResistance: v.RadiationResistance})
	}
	for _, v := range value.Biomes {
		result.Biomes = append(result.Biomes, session.BiomeDefinition{ID: v.Id, Name: v.Name, Background: v.Background, Radiation: v.Radiation})
	}
	for _, v := range value.AsteroidFamilies {
		result.AsteroidFamilies = append(result.AsteroidFamilies, session.AsteroidFamilyDefinition{ID: v.Id, Name: v.Name, Visual: v.Visual})
	}
	for _, v := range value.Resources {
		result.Resources = append(result.Resources, session.ResourceDefinition{ID: v.Id, Name: v.Name, Icon: v.Icon, CreditValue: v.CreditValue})
	}
	for _, v := range value.Achievements {
		result.Achievements = append(result.Achievements, session.AchievementDefinition{ID: v.Id, Name: v.Name, Description: v.Description, Icon: v.Icon})
	}
	return result
}
