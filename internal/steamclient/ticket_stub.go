//go:build !windows

package steamclient

import (
	"context"
	"fmt"
)

type TicketSource struct{}

func NewTicketSource() (*TicketSource, error) {
	return nil, fmt.Errorf("Steam production authentication is available only in the Windows client build")
}

func (*TicketSource) Close() error { return nil }

func (*TicketSource) WebAPIAuthTicket(context.Context, string) ([]byte, error) {
	return nil, fmt.Errorf("Steam production authentication is available only in the Windows client build")
}
