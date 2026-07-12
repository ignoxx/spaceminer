package session

import (
	"context"
	"fmt"
	"strings"
)

// Credentials are transport-independent proof presented by a client. Exactly
// one provider-specific field must be populated.
type Credentials struct {
	DevelopmentIdentity string
	SteamWebAPITicket   []byte
}

// IdentityProvider verifies credentials and returns the identity used by the
// authoritative world. Production and development providers are deliberately
// separate implementations.
type IdentityProvider interface {
	Authenticate(context.Context, Credentials, uint64) (Identity, error)
}

type DevAuthProvider struct{}

func (DevAuthProvider) Validate() error { return nil }

func (DevAuthProvider) Authenticate(_ context.Context, credentials Credentials, sequence uint64) (Identity, error) {
	if len(credentials.SteamWebAPITicket) != 0 {
		return Identity{}, fmt.Errorf("DevAuth credentials required")
	}
	return AuthenticateDevelopment(credentials.DevelopmentIdentity, sequence)
}

func NeutralSteamName(steamID string) string {
	trimmed := strings.TrimSpace(steamID)
	if len(trimmed) > 6 {
		trimmed = trimmed[len(trimmed)-6:]
	}
	if trimmed == "" {
		return "Steam player"
	}
	return "Steam player " + trimmed
}
