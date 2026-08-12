// Package client owns client-side connection and session startup.
package client

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/protocol"
	"github.com/ignoxx/spaceminer/internal/session"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

type GameSession struct {
	Initial         session.InitialState
	connection      *websocket.Conn
	Events          chan EntityEvent
	cancelRTT       context.CancelFunc
	rttNanos        atomic.Int64
	inboundBytes    atomic.Uint64
	inboundMessages atomic.Uint64
	inputEnabled    atomic.Bool
}

type EntityEvent struct {
	RecoveryStarted       *spaceminerpb.RecoveryStarted
	Movement              *spaceminerpb.MovementUpdate
	LeftEntityID          string
	PublicContent         *session.PublicContent
	Asteroid              *spaceminerpb.AsteroidState
	PlayerMining          *spaceminerpb.PlayerMiningState
	Mining                *spaceminerpb.MiningUpdate
	Cargo                 *spaceminerpb.CargoUpdate
	Loot                  *spaceminerpb.LootUpdate
	Progression           *spaceminerpb.AccountProgression
	PersonalMap           *spaceminerpb.PersonalMap
	SaleResult            *spaceminerpb.SaleResult
	PurchaseResult        *spaceminerpb.PurchaseResult
	ShipSelectionResult   *spaceminerpb.ShipSelectionResult
	Profile               *spaceminerpb.PublicProfile
	Leaderboard           *spaceminerpb.Leaderboard
	ChatMessage           *spaceminerpb.ChatMessage
	ChatRejected          *spaceminerpb.ChatRejected
	MiningCommandRejected *spaceminerpb.MiningCommandRejected
	ActiveMutes           *spaceminerpb.ActiveMutes
	SafeLogoutResult      *spaceminerpb.SafeLogoutResult
	Recovery              *spaceminerpb.RecoverySnapshot
	ProgressNotification  *spaceminerpb.ProgressNotification
	StationState          *spaceminerpb.StationState
	ExpeditionSummary     *spaceminerpb.ExpeditionSummary
	ChatPermissions       *spaceminerpb.ChatPermissions
	DeathNotice           *spaceminerpb.DeathNotice
	InsuranceResult       *spaceminerpb.InsuranceResult
	TitleSelectionResult  *spaceminerpb.TitleSelectionResult
}

// Authenticator supplies the provider-specific handshake message. A production
// Steam adapter implements TicketSource with GetAuthTicketForWebApi and waits
// for GetTicketForWebApiResponse_t before returning the ticket bytes.
type Authenticator interface {
	Handshake(context.Context) ([]byte, error)
}

type DevAuthenticator struct{ LocalIdentity string }

func (a DevAuthenticator) Handshake(_ context.Context) ([]byte, error) {
	return protocol.MarshalDevAuth(a.LocalIdentity)
}

type TicketSource interface {
	WebAPIAuthTicket(context.Context, string) ([]byte, error)
}

type SteamAuthenticator struct {
	Identity string
	Tickets  TicketSource
}

func (a SteamAuthenticator) Handshake(ctx context.Context) ([]byte, error) {
	if a.Tickets == nil {
		return nil, fmt.Errorf("Steam ticket source is required")
	}
	if strings.TrimSpace(a.Identity) == "" {
		return nil, fmt.Errorf("Steam Web API identity is required")
	}
	ticket, err := a.Tickets.WebAPIAuthTicket(ctx, a.Identity)
	if err != nil {
		return nil, fmt.Errorf("obtain Steam Web API auth ticket: %w", err)
	}
	if len(ticket) == 0 {
		return nil, fmt.Errorf("Steam returned an empty Web API auth ticket")
	}
	return protocol.MarshalSteamAuth(ticket)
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
	return ConnectAuthenticated(ctx, address, DevAuthenticator{LocalIdentity: localIdentity})
}

func ConnectAuthenticated(ctx context.Context, address string, authenticator Authenticator) (*GameSession, error) {
	connection, _, err := websocket.Dial(ctx, address, nil)
	if err != nil {
		return nil, fmt.Errorf("connect to game server: %w", err)
	}
	fail := func(err error) (*GameSession, error) { connection.CloseNow(); return nil, err }
	hello, err := protocol.MarshalClientHello(protocol.CurrentCompatibilityVersion)
	if err != nil {
		return fail(err)
	}
	if authenticator == nil {
		return fail(fmt.Errorf("client authenticator is required"))
	}
	auth, err := authenticator.Handshake(ctx)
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
	var pendingEvents []EntityEvent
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
			state.World = mapWorldSnapshot(payload.World)
		case *spaceminerpb.ServerEnvelope_InterestSnapshot:
			pendingUpdates = append(pendingUpdates, payload.InterestSnapshot.Entities...)
			for _, asteroid := range payload.InterestSnapshot.Asteroids {
				pendingEvents = append(pendingEvents, EntityEvent{Asteroid: asteroid})
			}
			for _, update := range payload.InterestSnapshot.Mining {
				pendingEvents = append(pendingEvents, EntityEvent{Mining: update})
			}
		case *spaceminerpb.ServerEnvelope_PlayerMining:
			pendingEvents = append(pendingEvents, EntityEvent{PlayerMining: payload.PlayerMining})
		case *spaceminerpb.ServerEnvelope_Cargo:
			pendingEvents = append(pendingEvents, EntityEvent{Cargo: payload.Cargo})
		case *spaceminerpb.ServerEnvelope_Progression:
			state.Progression = session.AccountProgression{Credits: payload.Progression.Credits, LifetimeScore: payload.Progression.LifetimeScore}
			pendingEvents = append(pendingEvents, EntityEvent{Progression: payload.Progression})
		case *spaceminerpb.ServerEnvelope_PersonalMap:
			state.PersonalMap = mapPersonalMap(payload.PersonalMap)
			state.ExplorationTileSize = payload.PersonalMap.ExplorationTileSize
			pendingEvents = append(pendingEvents, EntityEvent{PersonalMap: payload.PersonalMap})
		case *spaceminerpb.ServerEnvelope_StationState:
			pendingEvents = append(pendingEvents, EntityEvent{StationState: payload.StationState})
		case *spaceminerpb.ServerEnvelope_ChatHistory:
			for _, message := range payload.ChatHistory.Messages {
				state.RecentChat = append(state.RecentChat, session.ChatMessage{ID: message.Id, Timestamp: time.UnixMilli(message.TimestampMillis), DisplayName: message.DisplayName, AccountID: message.AccountId, Text: message.Text})
			}
		case *spaceminerpb.ServerEnvelope_InputEnabled:
			if state.Identity.AccountID == "" || state.Content.Version == "" || state.World.UniverseID == "" {
				return fail(fmt.Errorf("server enabled input before complete initial state"))
			}
			capacity := 32
			if len(pendingUpdates)+len(pendingEvents) > capacity {
				capacity = len(pendingUpdates) + len(pendingEvents)
			}
			connected := &GameSession{Initial: state, connection: connection, Events: make(chan EntityEvent, capacity)}
			connected.inputEnabled.Store(true)
			for _, update := range pendingUpdates {
				connected.Events <- EntityEvent{Movement: update}
			}
			for _, event := range pendingEvents {
				connected.Events <- event
			}
			go connected.readEvents()
			pingCtx, cancelPing := context.WithCancel(context.Background())
			connected.cancelRTT = cancelPing
			go connected.measureRTT(pingCtx)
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

func (s *GameSession) StartAutopilot(ctx context.Context, savedDestinationID string) error {
	payload, err := protocol.MarshalStartAutopilot(savedDestinationID)
	if err != nil {
		return err
	}
	return s.connection.Write(ctx, websocket.MessageBinary, payload)
}

func (s *GameSession) StopAutopilot(ctx context.Context) error {
	payload, err := protocol.MarshalStopAutopilot()
	if err != nil {
		return err
	}
	return s.connection.Write(ctx, websocket.MessageBinary, payload)
}

func (s *GameSession) SelectTarget(ctx context.Context, asteroidID string) error {
	payload, err := protocol.MarshalSelectTarget(asteroidID)
	if err != nil {
		return err
	}
	return s.connection.Write(ctx, websocket.MessageBinary, payload)
}

func (s *GameSession) StartMining(ctx context.Context) error {
	payload, err := protocol.MarshalStartMining()
	if err != nil {
		return err
	}
	return s.connection.Write(ctx, websocket.MessageBinary, payload)
}

func (s *GameSession) StopMining(ctx context.Context) error {
	payload, err := protocol.MarshalStopMining()
	if err != nil {
		return err
	}
	return s.connection.Write(ctx, websocket.MessageBinary, payload)
}

func (s *GameSession) SafeLogout(ctx context.Context) error {
	payload, err := protocol.MarshalSafeLogout()
	if err != nil {
		return err
	}
	return s.connection.Write(ctx, websocket.MessageBinary, payload)
}
func (s *GameSession) GetStationState(ctx context.Context) error {
	payload, err := protocol.MarshalGetStationState()
	if err != nil {
		return err
	}
	return s.connection.Write(ctx, websocket.MessageBinary, payload)
}

func (s *GameSession) SellCargo(ctx context.Context) error {
	payload, err := protocol.MarshalSellCargo()
	if err != nil {
		return err
	}
	return s.connection.Write(ctx, websocket.MessageBinary, payload)
}
func (s *GameSession) PurchaseShip(ctx context.Context, id string) error {
	p, e := protocol.MarshalPurchaseShip(id)
	if e != nil {
		return e
	}
	return s.connection.Write(ctx, websocket.MessageBinary, p)
}

func (s *GameSession) BuyInsurance(ctx context.Context, id string) error {
	payload, err := protocol.MarshalBuyInsurance(id)
	if err != nil {
		return err
	}
	return s.connection.Write(ctx, websocket.MessageBinary, payload)
}
func (s *GameSession) SelectShip(ctx context.Context, id string) error {
	p, e := protocol.MarshalSelectShip(id)
	if e != nil {
		return e
	}
	return s.connection.Write(ctx, websocket.MessageBinary, p)
}

func (s *GameSession) EquipTitle(ctx context.Context, title string) error {
	p, err := protocol.MarshalEquipTitle(title)
	if err != nil {
		return err
	}
	return s.connection.Write(ctx, websocket.MessageBinary, p)
}
func (s *GameSession) GetProfile(ctx context.Context, accountID string, requestID uint64) error {
	p, e := protocol.MarshalGetProfile(accountID, requestID)
	if e != nil {
		return e
	}
	return s.connection.Write(ctx, websocket.MessageBinary, p)
}
func (s *GameSession) GetLeaderboard(ctx context.Context, category, nearby string, radius uint32) error {
	p, e := protocol.MarshalGetLeaderboard(category, nearby, radius)
	if e != nil {
		return e
	}
	return s.connection.Write(ctx, websocket.MessageBinary, p)
}
func (s *GameSession) PublishChat(ctx context.Context, text string) error {
	p, e := protocol.MarshalPublishChat(text)
	if e != nil {
		return e
	}
	return s.connection.Write(ctx, websocket.MessageBinary, p)
}
func (s *GameSession) MuteChatAccount(ctx context.Context, accountID string, duration time.Duration) error {
	p, e := protocol.MarshalMuteAccount(accountID, duration)
	if e != nil {
		return e
	}
	return s.connection.Write(ctx, websocket.MessageBinary, p)
}
func (s *GameSession) ListActiveMutes(ctx context.Context) error {
	p, e := protocol.MarshalListActiveMutes()
	if e != nil {
		return e
	}
	return s.connection.Write(ctx, websocket.MessageBinary, p)
}
func (s *GameSession) UnmuteChatAccount(ctx context.Context, accountID string) error {
	p, e := protocol.MarshalUnmuteAccount(accountID)
	if e != nil {
		return e
	}
	return s.connection.Write(ctx, websocket.MessageBinary, p)
}

func (s *GameSession) SaveDestination(ctx context.Context, value exploration.SavedCoordinate) error {
	return s.saveCoordinate(ctx, 1, value)
}
func (s *GameSession) SaveMarker(ctx context.Context, value exploration.SavedCoordinate) error {
	return s.saveCoordinate(ctx, 2, value)
}

func (s *GameSession) DeleteDestination(ctx context.Context, id string) error {
	return s.deleteCoordinate(ctx, 1, id)
}

func (s *GameSession) DeleteMarker(ctx context.Context, id string) error {
	return s.deleteCoordinate(ctx, 2, id)
}

func (s *GameSession) deleteCoordinate(ctx context.Context, kind uint8, id string) error {
	payload, err := protocol.MarshalDeleteCoordinate(kind, id)
	if err != nil {
		return err
	}
	return s.connection.Write(ctx, websocket.MessageBinary, payload)
}

func (s *GameSession) saveCoordinate(ctx context.Context, kind uint8, value exploration.SavedCoordinate) error {
	payload, err := protocol.MarshalSaveCoordinate(kind, value)
	if err != nil {
		return err
	}
	return s.connection.Write(ctx, websocket.MessageBinary, payload)
}

func (s *GameSession) Close() {
	if s.cancelRTT != nil {
		s.cancelRTT()
	}
	_ = s.connection.Close(websocket.StatusNormalClosure, "client closed")
}

func (s *GameSession) RTT() time.Duration { return time.Duration(s.rttNanos.Load()) }
func (s *GameSession) InboundTraffic() (messages, bytes uint64) {
	return s.inboundMessages.Load(), s.inboundBytes.Load()
}
func (s *GameSession) InputEnabled() bool   { return s.inputEnabled.Load() }
func (s *GameSession) AcknowledgeRecovery() { s.inputEnabled.Store(true) }

func (s *GameSession) measureRTT(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			started := time.Now()
			pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := s.connection.Ping(pingCtx)
			cancel()
			if err != nil {
				return
			}
			s.rttNanos.Store(time.Since(started).Nanoseconds())
		}
	}
}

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
		s.inboundMessages.Add(1)
		s.inboundBytes.Add(uint64(len(data)))
		envelope, err := protocol.UnmarshalServer(data)
		if err != nil {
			return
		}
		if envelope.GetRecoveryStarted() != nil {
			s.inputEnabled.Store(false)
			s.Events <- EntityEvent{RecoveryStarted: envelope.GetRecoveryStarted()}
			continue
		}
		if recovery := envelope.GetRecoverySnapshot(); recovery != nil {
			s.Events <- EntityEvent{Recovery: recovery}
			continue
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
		if asteroid := envelope.GetAsteroid(); asteroid != nil {
			s.Events <- EntityEvent{Asteroid: asteroid}
		}
		if playerMining := envelope.GetPlayerMining(); playerMining != nil {
			s.Events <- EntityEvent{PlayerMining: playerMining}
		}
		if miningUpdate := envelope.GetMining(); miningUpdate != nil {
			s.Events <- EntityEvent{Mining: miningUpdate}
		}
		if cargo := envelope.GetCargo(); cargo != nil {
			s.Events <- EntityEvent{Cargo: cargo}
		}
		if loot := envelope.GetLoot(); loot != nil {
			s.Events <- EntityEvent{Loot: loot}
		}
		if progression := envelope.GetProgression(); progression != nil {
			s.Events <- EntityEvent{Progression: progression}
		}
		if sale := envelope.GetSaleResult(); sale != nil {
			s.Events <- EntityEvent{SaleResult: sale}
		}
		if personalMap := envelope.GetPersonalMap(); personalMap != nil {
			s.Events <- EntityEvent{PersonalMap: personalMap}
		}
		if v := envelope.GetPurchaseResult(); v != nil {
			s.Events <- EntityEvent{PurchaseResult: v}
		}
		if v := envelope.GetShipSelectionResult(); v != nil {
			s.Events <- EntityEvent{ShipSelectionResult: v}
		}
		if v := envelope.GetProfile(); v != nil {
			s.Events <- EntityEvent{Profile: v}
		}
		if v := envelope.GetLeaderboard(); v != nil {
			s.Events <- EntityEvent{Leaderboard: v}
		}
		if v := envelope.GetChatMessage(); v != nil {
			s.Events <- EntityEvent{ChatMessage: v}
		}
		if v := envelope.GetChatRejected(); v != nil {
			s.Events <- EntityEvent{ChatRejected: v}
		}
		if v := envelope.GetMiningCommandRejected(); v != nil {
			s.Events <- EntityEvent{MiningCommandRejected: v}
		}
		if v := envelope.GetActiveMutes(); v != nil {
			s.Events <- EntityEvent{ActiveMutes: v}
		}
		if v := envelope.GetSafeLogoutResult(); v != nil {
			s.Events <- EntityEvent{SafeLogoutResult: v}
		}
		if v := envelope.GetProgressNotification(); v != nil {
			s.Events <- EntityEvent{ProgressNotification: v}
		}
		if v := envelope.GetStationState(); v != nil {
			s.Events <- EntityEvent{StationState: v}
		}
		if v := envelope.GetExpeditionSummary(); v != nil {
			s.Events <- EntityEvent{ExpeditionSummary: v}
		}
		if v := envelope.GetChatPermissions(); v != nil {
			s.Events <- EntityEvent{ChatPermissions: v}
		}
		if v := envelope.GetDeathNotice(); v != nil {
			s.Events <- EntityEvent{DeathNotice: v}
		}
		if v := envelope.GetInsuranceResult(); v != nil {
			s.Events <- EntityEvent{InsuranceResult: v}
		}
		if v := envelope.GetTitleSelectionResult(); v != nil {
			s.Events <- EntityEvent{TitleSelectionResult: v}
		}
	}
}

func mapPersonalMap(value *spaceminerpb.PersonalMap) exploration.Map {
	result := exploration.NewMap()
	for _, tile := range value.RevealedTiles {
		result.Tiles[exploration.Tile{X: tile.X, Y: tile.Y}] = struct{}{}
	}
	for _, id := range value.DiscoveredBiomeIds {
		result.Biomes[id] = struct{}{}
	}
	mapSaved := func(values []*spaceminerpb.SavedCoordinate) map[string]exploration.SavedCoordinate {
		result := map[string]exploration.SavedCoordinate{}
		for _, v := range values {
			point := movement.Dequantize(v.Coordinate.X, v.Coordinate.Y)
			result[v.Id] = exploration.SavedCoordinate{ID: v.Id, Label: v.Label, Point: point}
		}
		return result
	}
	result.Destinations, result.Markers = mapSaved(value.Destinations), mapSaved(value.Markers)
	return result
}

func mapPublicContent(value *spaceminerpb.PublicContentSnapshot) session.PublicContent {
	result := session.PublicContent{Version: value.Version, World: mapWorldDefinition(value.World)}
	for _, v := range value.Ships {
		ship := session.ShipDefinition{ID: v.Id, Name: v.Name, Description: v.Description, Role: v.Role, Visual: v.Visual, Speed: v.Speed, CargoCapacity: v.CargoCapacity, BatteryCapacity: v.BatteryCapacity, MaxHull: v.MaxHull, EnergyRegeneration: v.EnergyRegeneration, MiningSpeed: v.MiningSpeed, MiningRange: v.MiningRange, DrillStrength: v.DrillStrength, RadiationResistance: v.RadiationResistance, MiningEnergyPerSecond: v.MiningEnergyPerSecond, CreditCost: v.CreditCost, RequiredAchievementID: v.RequiredAchievementId, InsuranceMode: v.InsuranceMode, InsurancePricePercent: v.InsurancePricePercent, DefaultVisualVariationID: v.DefaultVisualVariationId}
		for _, variation := range v.VisualVariations {
			uniforms := make(map[string]float64, len(variation.ShaderUniforms))
			for name, number := range variation.ShaderUniforms {
				uniforms[name] = number
			}
			ship.VisualVariations = append(ship.VisualVariations, session.ShipVisualVariation{ID: variation.Id, Name: variation.Name, ShaderUniforms: uniforms})
		}
		result.Ships = append(result.Ships, ship)
	}
	for _, v := range value.Biomes {
		biome := session.BiomeDefinition{ID: v.Id, Name: v.Name, Background: v.Background, ExplorationSignificance: v.ExplorationSignificance, Radiation: v.Radiation, MinDistance: v.MinDistance, MaxDistance: v.MaxDistance, DirectionDegrees: v.DirectionDegrees, ArcDegrees: v.ArcDegrees, MinAsteroids: v.MinAsteroids, MaxAsteroids: v.MaxAsteroids}
		for _, weight := range v.AsteroidFamilies {
			biome.AsteroidFamilies = append(biome.AsteroidFamilies, session.AsteroidFamilyWeight{FamilyID: weight.FamilyId, Weight: weight.Weight})
		}
		for _, weight := range v.AsteroidTemplates {
			biome.AsteroidTemplates = append(biome.AsteroidTemplates, session.AsteroidTemplateWeight{TemplateID: weight.TemplateId, Weight: weight.Weight})
		}
		result.Biomes = append(result.Biomes, biome)
	}
	for _, v := range value.AsteroidFamilies {
		result.AsteroidFamilies = append(result.AsteroidFamilies, session.AsteroidFamilyDefinition{ID: v.Id, Name: v.Name, Visual: v.Visual})
	}
	for _, v := range value.Asteroids {
		result.Asteroids = append(result.Asteroids, session.AsteroidDefinition{ID: v.Id, FamilyID: v.FamilyId, Motion: v.Motion, GenerationWeight: v.GenerationWeight, SemiMajorAxis: v.SemiMajorAxis, SemiMinorAxis: v.SemiMinorAxis, PeriodSeconds: v.PeriodSeconds, PhaseRadians: v.PhaseRadians, MaxHP: v.MaxHp, Resistance: v.Resistance, RespawnSeconds: v.RespawnSeconds})
	}
	for _, v := range value.Resources {
		result.Resources = append(result.Resources, session.ResourceDefinition{ID: v.Id, Name: v.Name, Icon: v.Icon, CreditValue: v.CreditValue})
	}
	for _, v := range value.Achievements {
		result.Achievements = append(result.Achievements, session.AchievementDefinition{ID: v.Id, Name: v.Name, Description: v.Description, Icon: v.Icon, Condition: v.Condition, Threshold: v.Threshold, Title: v.Title})
	}
	return result
}

func mapWorldDefinition(value *spaceminerpb.WorldDefinition) session.WorldDefinition {
	if value == nil {
		return session.WorldDefinition{}
	}
	station := movement.Dequantize(value.Station.X, value.Station.Y)
	result := session.WorldDefinition{ID: value.Id, StationID: value.StationId, StationName: value.StationName, StationVisual: value.StationVisual, StationX: station.X, StationY: station.Y, SafeZoneRadius: value.SafeZoneRadius}
	if generation := value.AsteroidFieldGeneration; generation != nil {
		result.AsteroidFieldGeneration = session.AsteroidFieldGeneration{
			MinAsteroids: generation.MinAsteroids, MaxAsteroids: generation.MaxAsteroids,
			PlacementMarginRatio: generation.PlacementMarginRatio, MinimumSeparationRatio: generation.MinimumSeparationRatio,
			BeltAsteroidRatio: generation.BeltAsteroidRatio, BeltLengthRatio: generation.BeltLengthRatio, BeltThicknessRatio: generation.BeltThicknessRatio,
			StaticWeight: generation.StaticWeight, OrbitalWeight: generation.OrbitalWeight,
		}
	}
	return result
}

func mapWorldSnapshot(value *spaceminerpb.WorldSnapshot) session.WorldSnapshot {
	return session.WorldSnapshot{UniverseID: value.UniverseId, PlayerShipID: value.PlayerShipId, X: value.X, Y: value.Y, World: mapWorldDefinition(value.World), CurrentBiomeID: value.CurrentBiomeId, InSafeZone: value.InSafeZone}
}
