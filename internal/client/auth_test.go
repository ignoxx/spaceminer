package client

import (
	"context"
	"testing"

	"github.com/ignoxx/spaceminer/internal/protocol"
)

type stubTicketSource struct {
	ticket []byte
	err    error
}

func (s stubTicketSource) WebAPIAuthTicket(context.Context) ([]byte, error) { return s.ticket, s.err }

func TestSteamAuthenticatorObtainsTicketFromClientIntegrationBoundary(t *testing.T) {
	payload, err := (SteamAuthenticator{Tickets: stubTicketSource{ticket: []byte{1, 2, 3}}}).Handshake(context.Background())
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
}
