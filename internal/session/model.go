// Package session contains transport-independent session domain values.
package session

type Identity struct {
	AccountID   string
	SessionID   string
	DisplayName string
}

type ShipDefinition struct {
	ID   string
	Name string
}

type PublicContent struct {
	Version string
	Ships   []ShipDefinition
}

type WorldSnapshot struct {
	UniverseID   string
	PlayerShipID string
	X            int64
	Y            int64
}

type InitialState struct {
	Identity Identity
	Content  PublicContent
	World    WorldSnapshot
}
