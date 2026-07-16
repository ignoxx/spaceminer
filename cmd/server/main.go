package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/ignoxx/spaceminer/internal/server"
	"github.com/ignoxx/spaceminer/internal/session"
)

func main() {
	config := server.DefaultConfig()
	flag.BoolVar(&config.Production, "production", false, "enforce fail-closed production startup requirements")
	authMode := flag.String("auth", "dev", "identity provider: dev or steam")
	steamAppID := flag.Uint("steam-app-id", 0, "Steam application ID (production Steam auth)")
	steamIdentity := flag.String("steam-web-api-identity", "", "identity passed to Steam GetAuthTicketForWebApi and AuthenticateUserTicket")
	preflight := flag.Bool("preflight", false, "validate production startup without opening player ingress")
	flag.DurationVar(&config.ShutdownTimeout, "shutdown-timeout", config.ShutdownTimeout, "maximum graceful shutdown time")
	flag.StringVar(&config.ListenAddress, "listen", config.ListenAddress, "HTTP address for the game WebSocket")
	flag.StringVar(&config.MetricsListenAddress, "metrics-listen", config.MetricsListenAddress, "loopback HTTP address for load metrics")
	flag.Uint64Var(&config.CompatibilityVersion, "compatibility-version", config.CompatibilityVersion, "exact client compatibility version accepted by the server")
	flag.StringVar(&config.ContentDirectory, "content", config.ContentDirectory, "human-authored TOML content root")
	flag.StringVar(&config.ContentAssetDirectory, "content-assets", config.ContentAssetDirectory, "source asset root used to validate public visual references")
	flag.BoolVar(&config.ContentReload, "content-reload", config.ContentReload, "watch and atomically activate valid content edits")
	flag.DurationVar(&config.ContentDebounce, "content-debounce", config.ContentDebounce, "quiet period before validating a complete content edit")
	flag.StringVar(&config.DatabasePath, "database", config.DatabasePath, "SQLite account progression database path")
	flag.Float64Var(&config.ExplorationTileSize, "exploration-tile-size", config.ExplorationTileSize, "personal-map exploration tile size in game units")
	flag.IntVar(&config.Chat.MaxMessageLength, "chat-max-length", config.Chat.MaxMessageLength, "maximum global chat message length in Unicode characters")
	flag.IntVar(&config.Chat.RateLimitCount, "chat-rate-count", config.Chat.RateLimitCount, "messages allowed per account in the chat rate window")
	flag.DurationVar(&config.Chat.RateLimitWindow, "chat-rate-window", config.Chat.RateLimitWindow, "global chat per-account rate-limit window")
	var chatAdmins string
	flag.StringVar(&chatAdmins, "chat-admins", "", "comma-separated authoritative administrator account/Steam IDs")
	flag.Float64Var(&config.Interest.CellSize, "interest-cell-size", config.Interest.CellSize, "server spatial-index cell size in game units")
	flag.Float64Var(&config.Interest.NearRadius, "interest-near-radius", config.Interest.NearRadius, "server-owned near relevance radius in game units")
	flag.Float64Var(&config.Interest.FarRadius, "interest-far-radius", config.Interest.FarRadius, "server-owned maximum relevance radius in game units")
	flag.Float64Var(&config.Interest.LeaveHysteresis, "interest-leave-hysteresis", config.Interest.LeaveHysteresis, "fractional margin beyond the far radius before an entity leaves interest")
	flag.Uint64Var(&config.Interest.NearUpdateEveryTicks, "interest-near-update-ticks", config.Interest.NearUpdateEveryTicks, "near-tier update interval in world ticks")
	flag.Uint64Var(&config.Interest.FarUpdateEveryTicks, "interest-far-update-ticks", config.Interest.FarUpdateEveryTicks, "far-tier update interval in world ticks")
	flag.DurationVar(&config.Interest.DisconnectGrace, "disconnect-grace", config.Interest.DisconnectGrace, "time an unexpectedly disconnected ship remains in the live world")
	flag.DurationVar(&config.Session.PingInterval, "session-ping-interval", config.Session.PingInterval, "interval between server WebSocket liveness probes")
	flag.DurationVar(&config.Session.PongTimeout, "session-pong-timeout", config.Session.PongTimeout, "maximum wait for a WebSocket pong before disconnecting a dead session")
	flag.DurationVar(&config.Session.WriteTimeout, "session-write-timeout", config.Session.WriteTimeout, "maximum time allowed for one session WebSocket write")
	flag.Parse()
	if config.Production && *authMode == "dev" {
		slog.Error("invalid production configuration", "err", "production requires -auth steam")
		os.Exit(1)
	}
	switch *authMode {
	case "dev":
		config.IdentityProvider = session.DevAuthProvider{}
	case "steam":
		config.IdentityProvider = &session.SteamProvider{AppID: uint32(*steamAppID), PublisherKey: os.Getenv("STEAM_WEB_API_PUBLISHER_KEY"), Identity: *steamIdentity}
	default:
		slog.Error("invalid authentication mode", "mode", *authMode)
		os.Exit(1)
	}
	if chatAdmins != "" {
		config.Chat.AdministratorAccountIDs = strings.Split(chatAdmins, ",")
	}
	if config.Production {
		reloadSignals := make(chan os.Signal, 1)
		signal.Notify(reloadSignals, syscall.Signal(1)) // SIGHUP on the Linux release host.
		defer signal.Stop(reloadSignals)
		updates := make(chan struct{}, 1)
		config.ContentUpdates = updates
		go func() {
			for range reloadSignals {
				select {
				case updates <- struct{}{}:
				default:
				}
			}
		}()
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *preflight {
		if err := server.Preflight(ctx, config, slog.Default()); err != nil {
			slog.Error("server preflight failed", "err", err)
			os.Exit(1)
		}
		slog.Info("server preflight passed")
		return
	}

	if err := server.Run(ctx, config, slog.Default()); err != nil {
		slog.Error("server stopped with an error", "err", err)
		os.Exit(1)
	}
}
