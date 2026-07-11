// Package protocol is the transport boundary between generated Protobuf values
// and the game's domain models.
package protocol

import (
	"fmt"

	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/session"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
	"google.golang.org/protobuf/proto"
)

const CurrentCompatibilityVersion uint64 = 3

type ClientMessage struct {
	CompatibilityVersion uint64
	DevelopmentIdentity  string
	MoveTo               *movement.Point
}

func MarshalMoveTo(destination movement.Point) ([]byte, error) {
	x, y := movement.Quantize(destination)
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_MoveTo{MoveTo: &spaceminerpb.MoveTo{Destination: &spaceminerpb.QuantizedPoint{X: x, Y: y}}}})
}

func MarshalClientHello(version uint64) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_Hello{
		Hello: &spaceminerpb.ClientHello{CompatibilityVersion: version},
	}})
}

func MarshalDevAuth(identity string) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_DevAuth{
		DevAuth: &spaceminerpb.DevAuth{LocalIdentity: identity},
	}})
}

func UnmarshalClient(data []byte) (ClientMessage, error) {
	var envelope spaceminerpb.ClientEnvelope
	if err := proto.Unmarshal(data, &envelope); err != nil {
		return ClientMessage{}, fmt.Errorf("decode client message: %w", err)
	}
	switch payload := envelope.Payload.(type) {
	case *spaceminerpb.ClientEnvelope_Hello:
		return ClientMessage{CompatibilityVersion: payload.Hello.CompatibilityVersion}, nil
	case *spaceminerpb.ClientEnvelope_DevAuth:
		return ClientMessage{DevelopmentIdentity: payload.DevAuth.LocalIdentity}, nil
	case *spaceminerpb.ClientEnvelope_MoveTo:
		if payload.MoveTo.Destination == nil {
			return ClientMessage{}, fmt.Errorf("MoveTo has no destination")
		}
		point := movement.Dequantize(payload.MoveTo.Destination.X, payload.MoveTo.Destination.Y)
		return ClientMessage{MoveTo: &point}, nil
	default:
		return ClientMessage{}, fmt.Errorf("client message has no supported payload")
	}
}

func MarshalMovement(shipID string, state movement.State, moving bool) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_Movement{Movement: movementMessage(shipID, state, moving)}})
}

func movementMessage(shipID string, state movement.State, moving bool) *spaceminerpb.MovementUpdate {
	sx, sy := movement.Quantize(state.Position)
	dx, dy := movement.Quantize(state.Destination)
	return &spaceminerpb.MovementUpdate{
		ShipId: shipID, Start: &spaceminerpb.QuantizedPoint{X: sx, Y: sy}, Destination: &spaceminerpb.QuantizedPoint{X: dx, Y: dy},
		Speed: uint32(movement.UnitsPerWireUnit * state.Speed), ServerTimeMillis: state.UpdatedAt.UnixMilli(), Moving: moving,
	}
}

type EntityMovement struct {
	EntityID string
	State    movement.State
}

func MarshalInterestSnapshot(entities []EntityMovement) ([]byte, error) {
	messages := make([]*spaceminerpb.MovementUpdate, len(entities))
	for i, entity := range entities {
		messages[i] = movementMessage(entity.EntityID, entity.State, entity.State.Speed > 0)
	}
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_InterestSnapshot{InterestSnapshot: &spaceminerpb.InterestSnapshot{Entities: messages}}})
}

func MarshalEntityLeft(entityID string) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_EntityLeft{EntityLeft: &spaceminerpb.EntityLeft{EntityId: entityID}}})
}

func MarshalRejection(required uint64, reason string) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_HandshakeRejected{
		HandshakeRejected: &spaceminerpb.HandshakeRejected{RequiredCompatibilityVersion: required, Reason: reason},
	}})
}

func MarshalInitialState(state session.InitialState) ([][]byte, error) {
	ships := make([]*spaceminerpb.ShipDefinition, len(state.Content.Ships))
	for i, ship := range state.Content.Ships {
		ships[i] = &spaceminerpb.ShipDefinition{Id: ship.ID, Name: ship.Name}
	}
	messages := []*spaceminerpb.ServerEnvelope{
		{Payload: &spaceminerpb.ServerEnvelope_Authenticated{Authenticated: &spaceminerpb.Authenticated{AccountId: state.Identity.AccountID, SessionId: state.Identity.SessionID, DisplayName: state.Identity.DisplayName}}},
		{Payload: &spaceminerpb.ServerEnvelope_PublicContent{PublicContent: &spaceminerpb.PublicContentSnapshot{Version: state.Content.Version, Ships: ships}}},
		{Payload: &spaceminerpb.ServerEnvelope_World{World: &spaceminerpb.WorldSnapshot{UniverseId: state.World.UniverseID, PlayerShipId: state.World.PlayerShipID, X: state.World.X, Y: state.World.Y}}},
		{Payload: &spaceminerpb.ServerEnvelope_InputEnabled{InputEnabled: &spaceminerpb.InputEnabled{}}},
	}
	encoded := make([][]byte, len(messages))
	for i, message := range messages {
		var err error
		encoded[i], err = proto.Marshal(message)
		if err != nil {
			return nil, fmt.Errorf("encode initial message %d: %w", i, err)
		}
	}
	return encoded, nil
}

func UnmarshalServer(data []byte) (*spaceminerpb.ServerEnvelope, error) {
	var envelope spaceminerpb.ServerEnvelope
	if err := proto.Unmarshal(data, &envelope); err != nil {
		return nil, fmt.Errorf("decode server message: %w", err)
	}
	return &envelope, nil
}
