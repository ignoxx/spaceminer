package client

import (
	"context"
	"testing"

	"github.com/ignoxx/spaceminer/internal/protocol"
)

type stubTicketSource struct {
	ticket   []byte
	err      error
	identity string
}

func (s *stubTicketSource) WebAPIAuthTicket(_ context.Context, identity string) ([]byte, error) {
	s.identity = identity
	return s.ticket, s.err
}

func TestSteamAuthenticatorObtainsTicketFromClientIntegrationBoundary(t *testing.T) {
	source := &stubTicketSource{ticket: []byte{1, 2, 3}}
	payload, err := (SteamAuthenticator{Identity: "spaceminer-production", Tickets: source}).Handshake(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	message, err := protocol.UnmarshalClient(payload)
	if err != nil {
		t.Fatal(err)
	}
	if string(message.SteamTicket) != string([]byte{1, 2, 3}) {
		t.Fatalf("ticket = %v", message.SteamTicket)
	}
	if source.identity != "spaceminer-production" {
		t.Fatalf("ticket identity = %q", source.identity)
	}
}
