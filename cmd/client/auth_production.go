//go:build production

package main

import (
	"context"
	"flag"
	"fmt"

	gameclient "github.com/ignoxx/spaceminer/internal/client"
	"github.com/ignoxx/spaceminer/internal/steamclient"
)

var steamIdentity = flag.String("steam-web-api-identity", "", "required identity passed to Steam GetAuthTicketForWebApi")

func connectConfiguredClient(ctx context.Context, address string) (*gameclient.GameSession, func(), error) {
	if *steamIdentity == "" {
		return nil, func() {}, fmt.Errorf("Steam Web API identity is required")
	}
	tickets, err := steamclient.NewTicketSource()
	if err != nil {
		return nil, func() {}, err
	}
	connected, err := gameclient.ConnectAuthenticated(ctx, address, gameclient.SteamAuthenticator{Identity: *steamIdentity, Tickets: tickets})
	if err != nil {
		_ = tickets.Close()
		return nil, func() {}, err
	}
	return connected, func() { _ = tickets.Close() }, nil
}
