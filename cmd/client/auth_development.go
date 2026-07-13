//go:build !production

package main

import (
	"context"
	"flag"
	"fmt"

	gameclient "github.com/ignoxx/spaceminer/internal/client"
	"github.com/ignoxx/spaceminer/internal/session"
	"github.com/ignoxx/spaceminer/internal/steamclient"
)

var (
	localIdentity = flag.String("identity", session.DefaultLocalIdentity, "local development player identity")
	authMode      = flag.String("auth", "dev", "identity provider: dev or steam")
	steamIdentity = flag.String("steam-web-api-identity", "", "identity passed to Steam GetAuthTicketForWebApi")
)

func connectConfiguredClient(ctx context.Context, address string) (*gameclient.GameSession, func(), error) {
	switch *authMode {
	case "dev":
		connected, err := gameclient.Connect(ctx, address, *localIdentity)
		return connected, func() {}, err
	case "steam":
		return connectSteamClient(ctx, address, *steamIdentity)
	default:
		return nil, func() {}, fmt.Errorf("invalid authentication mode %q", *authMode)
	}
}

func connectSteamClient(ctx context.Context, address, identity string) (*gameclient.GameSession, func(), error) {
	if identity == "" {
		return nil, func() {}, fmt.Errorf("Steam Web API identity is required")
	}
	tickets, err := steamclient.NewTicketSource()
	if err != nil {
		return nil, func() {}, err
	}
	connected, err := gameclient.ConnectAuthenticated(ctx, address, gameclient.SteamAuthenticator{Identity: identity, Tickets: tickets})
	if err != nil {
		_ = tickets.Close()
		return nil, func() {}, err
	}
	return connected, func() { _ = tickets.Close() }, nil
}
