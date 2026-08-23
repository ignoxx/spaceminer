// Package protocol is the transport boundary between generated Protobuf values
// and the game's domain models.
package protocol

import (
	"fmt"
	"sort"
	"time"

	"github.com/ignoxx/spaceminer/internal/content"
	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/mining"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/persistence"
	"github.com/ignoxx/spaceminer/internal/progression"
	"github.com/ignoxx/spaceminer/internal/session"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
	"google.golang.org/protobuf/proto"
)

const CurrentCompatibilityVersion uint64 = 18

type TravelMode uint8

const (
	OrdinaryTravel TravelMode = iota
	AutopilotTravel
)

type ClientMessage struct {
	CompatibilityVersion                       uint64
	SteamTicket                                []byte
	DevelopmentIdentity                        string
	MoveTo                                     *movement.Point
	AutopilotDestinationID                     *string
	StopAutopilot                              bool
	SelectTarget                               *string
	StartMining                                bool
	StopMining                                 bool
	SellCargo                                  bool
	SaveCoordinate                             *SaveCoordinate
	DeleteCoordinate                           *DeleteCoordinate
	PurchaseShip, SelectShip, ProfileAccountID *string
	BuyInsurance                               *string
	EquipTitle                                 *string
	ProfileRequestID                           uint64
	Leaderboard                                *LeaderboardQuery
	PublishChat                                *string
	MuteAccount                                *MuteAccount
	ListActiveMutes                            bool
	UnmuteAccount                              *string
	SafeLogout                                 bool
	GetStationState                            bool
}
type MuteAccount struct {
	AccountID       string
	DurationSeconds uint32
}
type ChatMessage struct {
	ID                           uint64
	Timestamp                    time.Time
	DisplayName, AccountID, Text string
}
type ActiveMute struct {
	AccountID, DisplayName string
	ExpiresAt              time.Time
}
type LeaderboardQuery struct {
	Category, NearbyAccountID string
	Radius                    uint32
}

type ExpeditionSummary struct {
	ID, ShipID                        string
	CompletedAt                       time.Time
	DurationMillis, ExpeditionNumber  uint64
	Distance, FurthestPoint           float64
	Cargo                             map[string]uint32
	NewDiscoveryIDs, AchievementIDs   []string
	Credits, LifetimeScore            uint64
	CargoCreditValue                  uint64
	AccountStatistics, ShipStatistics persistence.Statistics
	AchievementProgress               []AchievementProgress
	DiscoveryIDs                      []string
}

type AchievementProgress struct {
	ID                 string
	Current, Threshold uint64
	Earned             bool
}

type SaveCoordinate struct {
	Kind  uint8
	Value exploration.SavedCoordinate
}

type DeleteCoordinate struct {
	Kind uint8
	ID   string
}

func MarshalMoveTo(destination movement.Point) ([]byte, error) {
	x, y := movement.Quantize(destination)
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_MoveTo{MoveTo: &spaceminerpb.MoveTo{Destination: &spaceminerpb.QuantizedPoint{X: x, Y: y}}}})
}

func MarshalStartAutopilot(savedDestinationID string) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_StartAutopilot{StartAutopilot: &spaceminerpb.StartAutopilot{SavedDestinationId: savedDestinationID}}})
}

func MarshalStopAutopilot() ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_StopAutopilot{StopAutopilot: &spaceminerpb.StopAutopilot{}}})
}

func MarshalDeleteCoordinate(kind uint8, id string) ([]byte, error) {
	if id == "" {
		return nil, fmt.Errorf("coordinate ID is required")
	}
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_DeleteCoordinate{DeleteCoordinate: &spaceminerpb.DeleteCoordinate{
		Id: id, Kind: spaceminerpb.CoordinateKind(kind),
	}}})
}

func MarshalSelectTarget(asteroidID string) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_SelectTarget{SelectTarget: &spaceminerpb.SelectTarget{AsteroidId: asteroidID}}})
}

func MarshalStartMining() ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_StartMining{StartMining: &spaceminerpb.StartMining{}}})
}

func MarshalStopMining() ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_StopMining{StopMining: &spaceminerpb.StopMining{}}})
}

func MarshalSafeLogout() ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_SafeLogout{SafeLogout: &spaceminerpb.SafeLogout{}}})
}

func MarshalGetStationState() ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_GetStationState{GetStationState: &spaceminerpb.GetStationState{}}})
}

func MarshalSellCargo() ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_SellCargo{SellCargo: &spaceminerpb.SellCargo{}}})
}
func MarshalPurchaseShip(id string) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_PurchaseShip{PurchaseShip: &spaceminerpb.PurchaseShip{ShipId: id}}})
}
func MarshalBuyInsurance(id string) ([]byte, error) {
	if id == "" {
		return nil, fmt.Errorf("ship ID is required")
	}
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_BuyInsurance{BuyInsurance: &spaceminerpb.BuyInsurance{ShipId: id}}})
}
func MarshalSelectShip(id string) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_SelectShip{SelectShip: &spaceminerpb.SelectShip{ShipId: id}}})
}
func MarshalEquipTitle(title string) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_EquipTitle{EquipTitle: &spaceminerpb.EquipTitle{Title: title}}})
}
func MarshalGetProfile(id string, requestID uint64) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_GetProfile{GetProfile: &spaceminerpb.GetProfile{AccountId: id, RequestId: requestID}}})
}
func MarshalGetLeaderboard(category, nearby string, radius uint32) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_GetLeaderboard{GetLeaderboard: &spaceminerpb.GetLeaderboard{Category: category, NearbyAccountId: nearby, Radius: radius}}})
}
func MarshalPublishChat(text string) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_PublishChat{PublishChat: &spaceminerpb.PublishChat{Text: text}}})
}
func MarshalMuteAccount(id string, duration time.Duration) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_MuteAccount{MuteAccount: &spaceminerpb.MuteAccount{AccountId: id, DurationSeconds: uint32(duration / time.Second)}}})
}
func MarshalListActiveMutes() ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_ListActiveMutes{ListActiveMutes: &spaceminerpb.ListActiveMutes{}}})
}
func MarshalUnmuteAccount(id string) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_UnmuteAccount{UnmuteAccount: &spaceminerpb.UnmuteAccount{AccountId: id}}})
}

func MarshalSaveCoordinate(kind uint8, value exploration.SavedCoordinate) ([]byte, error) {
	x, y := movement.Quantize(value.Point)
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_SaveCoordinate{SaveCoordinate: &spaceminerpb.SaveCoordinate{Id: value.ID, Label: value.Label, Coordinate: &spaceminerpb.QuantizedPoint{X: x, Y: y}, Kind: spaceminerpb.CoordinateKind(kind)}}})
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

func MarshalSteamAuth(ticket []byte) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ClientEnvelope{Payload: &spaceminerpb.ClientEnvelope_SteamAuth{
		SteamAuth: &spaceminerpb.SteamAuth{WebApiTicket: ticket},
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
	case *spaceminerpb.ClientEnvelope_SteamAuth:
		return ClientMessage{SteamTicket: append([]byte(nil), payload.SteamAuth.WebApiTicket...)}, nil
	case *spaceminerpb.ClientEnvelope_MoveTo:
		if payload.MoveTo.Destination == nil {
			return ClientMessage{}, fmt.Errorf("MoveTo has no destination")
		}
		point := movement.Dequantize(payload.MoveTo.Destination.X, payload.MoveTo.Destination.Y)
		return ClientMessage{MoveTo: &point}, nil
	case *spaceminerpb.ClientEnvelope_StartAutopilot:
		id := payload.StartAutopilot.SavedDestinationId
		return ClientMessage{AutopilotDestinationID: &id}, nil
	case *spaceminerpb.ClientEnvelope_StopAutopilot:
		return ClientMessage{StopAutopilot: true}, nil
	case *spaceminerpb.ClientEnvelope_SelectTarget:
		asteroidID := payload.SelectTarget.AsteroidId
		return ClientMessage{SelectTarget: &asteroidID}, nil
	case *spaceminerpb.ClientEnvelope_StartMining:
		return ClientMessage{StartMining: true}, nil
	case *spaceminerpb.ClientEnvelope_StopMining:
		return ClientMessage{StopMining: true}, nil
	case *spaceminerpb.ClientEnvelope_SafeLogout:
		return ClientMessage{SafeLogout: true}, nil
	case *spaceminerpb.ClientEnvelope_GetStationState:
		return ClientMessage{GetStationState: true}, nil
	case *spaceminerpb.ClientEnvelope_SellCargo:
		return ClientMessage{SellCargo: true}, nil
	case *spaceminerpb.ClientEnvelope_SaveCoordinate:
		if payload.SaveCoordinate.Coordinate == nil {
			return ClientMessage{}, fmt.Errorf("SaveCoordinate has no coordinate")
		}
		v := exploration.SavedCoordinate{ID: payload.SaveCoordinate.Id, Label: payload.SaveCoordinate.Label, Point: movement.Dequantize(payload.SaveCoordinate.Coordinate.X, payload.SaveCoordinate.Coordinate.Y)}
		return ClientMessage{SaveCoordinate: &SaveCoordinate{Kind: uint8(payload.SaveCoordinate.Kind), Value: v}}, nil
	case *spaceminerpb.ClientEnvelope_DeleteCoordinate:
		if payload.DeleteCoordinate.Id == "" {
			return ClientMessage{}, fmt.Errorf("DeleteCoordinate has no ID")
		}
		return ClientMessage{DeleteCoordinate: &DeleteCoordinate{Kind: uint8(payload.DeleteCoordinate.Kind), ID: payload.DeleteCoordinate.Id}}, nil
	case *spaceminerpb.ClientEnvelope_PurchaseShip:
		v := payload.PurchaseShip.ShipId
		return ClientMessage{PurchaseShip: &v}, nil
	case *spaceminerpb.ClientEnvelope_SelectShip:
		v := payload.SelectShip.ShipId
		return ClientMessage{SelectShip: &v}, nil
	case *spaceminerpb.ClientEnvelope_BuyInsurance:
		v := payload.BuyInsurance.ShipId
		return ClientMessage{BuyInsurance: &v}, nil
	case *spaceminerpb.ClientEnvelope_EquipTitle:
		v := payload.EquipTitle.Title
		return ClientMessage{EquipTitle: &v}, nil
	case *spaceminerpb.ClientEnvelope_GetProfile:
		v := payload.GetProfile.AccountId
		return ClientMessage{ProfileAccountID: &v, ProfileRequestID: payload.GetProfile.RequestId}, nil
	case *spaceminerpb.ClientEnvelope_GetLeaderboard:
		v := payload.GetLeaderboard
		return ClientMessage{Leaderboard: &LeaderboardQuery{Category: v.Category, NearbyAccountID: v.NearbyAccountId, Radius: v.Radius}}, nil
	case *spaceminerpb.ClientEnvelope_PublishChat:
		v := payload.PublishChat.Text
		return ClientMessage{PublishChat: &v}, nil
	case *spaceminerpb.ClientEnvelope_MuteAccount:
		return ClientMessage{MuteAccount: &MuteAccount{AccountID: payload.MuteAccount.AccountId, DurationSeconds: payload.MuteAccount.DurationSeconds}}, nil
	case *spaceminerpb.ClientEnvelope_ListActiveMutes:
		return ClientMessage{ListActiveMutes: true}, nil
	case *spaceminerpb.ClientEnvelope_UnmuteAccount:
		v := payload.UnmuteAccount.AccountId
		return ClientMessage{UnmuteAccount: &v}, nil
	default:
		return ClientMessage{}, fmt.Errorf("client message has no supported payload")
	}
}

func chatMessage(v ChatMessage) *spaceminerpb.ChatMessage {
	return &spaceminerpb.ChatMessage{Id: v.ID, TimestampMillis: v.Timestamp.UnixMilli(), DisplayName: v.DisplayName, AccountId: v.AccountID, Text: v.Text}
}
func MarshalChatHistory(values []ChatMessage) ([]byte, error) {
	messages := make([]*spaceminerpb.ChatMessage, len(values))
	for i, v := range values {
		messages[i] = chatMessage(v)
	}
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_ChatHistory{ChatHistory: &spaceminerpb.ChatHistory{Messages: messages}}})
}
func MarshalChatMessage(v ChatMessage) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_ChatMessage{ChatMessage: chatMessage(v)}})
}
func MarshalChatRejected(reason string) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_ChatRejected{ChatRejected: &spaceminerpb.ChatRejected{Reason: reason}}})
}
func MarshalMiningCommandRejected(reason string) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_MiningCommandRejected{MiningCommandRejected: &spaceminerpb.MiningCommandRejected{Reason: reason}}})
}
func MarshalActiveMutes(values []ActiveMute) ([]byte, error) {
	mutes := make([]*spaceminerpb.ActiveMute, len(values))
	for i, v := range values {
		mutes[i] = &spaceminerpb.ActiveMute{AccountId: v.AccountID, DisplayName: v.DisplayName, ExpiresAtMillis: v.ExpiresAt.UnixMilli()}
	}
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_ActiveMutes{ActiveMutes: &spaceminerpb.ActiveMutes{Mutes: mutes}}})
}

func MarshalChatPermissions(administrator bool) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_ChatPermissions{ChatPermissions: &spaceminerpb.ChatPermissions{Administrator: administrator}}})
}

func accountStatistics(value persistence.Statistics) *spaceminerpb.AccountStatistics {
	return &spaceminerpb.AccountStatistics{Expeditions: value.Expeditions, DurationMillis: value.DurationMillis, CargoUnits: value.CargoUnits, CreditsEarned: value.CreditsEarned, Deaths: value.Deaths, Distance: value.Distance, FurthestPoint: value.FurthestPoint, LargestCargoHaul: value.LargestCargoHaul}
}

func MarshalStationState(docked bool, account persistence.Account, definitions []content.Achievement) ([]byte, error) {
	value := &spaceminerpb.StationState{Docked: docked, Credits: account.Credits, LifetimeScore: account.LifetimeScore, SelectedShipId: account.SelectedShipID, SelectedTitle: account.SelectedTitle, Statistics: accountStatistics(account.Statistics)}
	for id, ship := range account.Ships {
		stats := &spaceminerpb.AccountStatistics{Expeditions: ship.Expeditions, DurationMillis: ship.DurationMillis, CargoUnits: ship.CargoUnits, CreditsEarned: ship.CreditsEarned, Distance: ship.Distance, LargestCargoHaul: ship.LargestCargoHaul}
		owned := &spaceminerpb.OwnedShip{ShipId: id, Usable: ship.Usable, Insured: ship.Insured, Statistics: stats}
		for discoveryID := range ship.Discoveries {
			owned.DiscoveryIds = append(owned.DiscoveryIds, discoveryID)
		}
		sort.Strings(owned.DiscoveryIds)
		value.OwnedShips = append(value.OwnedShips, owned)
	}
	sort.Slice(value.OwnedShips, func(i, j int) bool { return value.OwnedShips[i].ShipId < value.OwnedShips[j].ShipId })
	for id := range account.Discoveries {
		value.DiscoveryIds = append(value.DiscoveryIds, id)
	}
	for id := range account.Achievements {
		value.AchievementIds = append(value.AchievementIds, id)
	}
	for id := range account.Titles {
		value.Titles = append(value.Titles, id)
	}
	sort.Strings(value.DiscoveryIds)
	sort.Strings(value.AchievementIds)
	sort.Strings(value.Titles)
	for _, definition := range definitions {
		current := progression.AchievementValue(account, definition.Condition)
		_, earned := account.Achievements[definition.ID]
		value.AchievementProgress = append(value.AchievementProgress, &spaceminerpb.AchievementProgress{AchievementId: definition.ID, Current: current, Threshold: definition.Threshold, Earned: earned})
	}
	sort.Slice(value.AchievementProgress, func(i, j int) bool {
		return value.AchievementProgress[i].AchievementId < value.AchievementProgress[j].AchievementId
	})
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_StationState{StationState: value}})
}

func MarshalExpeditionSummary(summary ExpeditionSummary) ([]byte, error) {
	value := &spaceminerpb.ExpeditionSummary{Id: summary.ID, ShipId: summary.ShipID, CompletedAtMillis: summary.CompletedAt.UnixMilli(), DurationMillis: summary.DurationMillis, Distance: summary.Distance, FurthestPoint: summary.FurthestPoint, Cargo: cargoItems(summary.Cargo), NewDiscoveryIds: append([]string(nil), summary.NewDiscoveryIDs...), AchievementIds: append([]string(nil), summary.AchievementIDs...), ExpeditionNumber: summary.ExpeditionNumber, Credits: summary.Credits, LifetimeScore: summary.LifetimeScore, CargoCreditValue: summary.CargoCreditValue, AccountStatistics: accountStatistics(summary.AccountStatistics), ShipStatistics: accountStatistics(summary.ShipStatistics), DiscoveryIds: append([]string(nil), summary.DiscoveryIDs...)}
	for _, progress := range summary.AchievementProgress {
		value.AchievementProgress = append(value.AchievementProgress, &spaceminerpb.AchievementProgress{AchievementId: progress.ID, Current: progress.Current, Threshold: progress.Threshold, Earned: progress.Earned})
	}
	sort.Strings(value.NewDiscoveryIds)
	sort.Strings(value.AchievementIds)
	sort.Strings(value.DiscoveryIds)
	sort.Slice(value.AchievementProgress, func(i, j int) bool {
		return value.AchievementProgress[i].AchievementId < value.AchievementProgress[j].AchievementId
	})
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_ExpeditionSummary{ExpeditionSummary: value}})
}

func MarshalPersonalMap(value exploration.Map, tileSize float64) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_PersonalMap{PersonalMap: personalMapMessage(value, tileSize)}})
}

func personalMapMessage(value exploration.Map, tileSize float64) *spaceminerpb.PersonalMap {
	message := &spaceminerpb.PersonalMap{ExplorationTileSize: tileSize}
	for tile := range value.Tiles {
		message.RevealedTiles = append(message.RevealedTiles, &spaceminerpb.ExplorationTile{X: tile.X, Y: tile.Y})
	}
	for id := range value.Biomes {
		message.DiscoveredBiomeIds = append(message.DiscoveredBiomeIds, id)
	}
	appendSaved := func(values map[string]exploration.SavedCoordinate) []*spaceminerpb.SavedCoordinate {
		result := make([]*spaceminerpb.SavedCoordinate, 0, len(values))
		for _, v := range values {
			x, y := movement.Quantize(v.Point)
			result = append(result, &spaceminerpb.SavedCoordinate{Id: v.ID, Label: v.Label, Coordinate: &spaceminerpb.QuantizedPoint{X: x, Y: y}})
		}
		sort.Slice(result, func(i, j int) bool { return result[i].Id < result[j].Id })
		return result
	}
	message.Destinations, message.Markers = appendSaved(value.Destinations), appendSaved(value.Markers)
	sort.Slice(message.RevealedTiles, func(i, j int) bool {
		if message.RevealedTiles[i].X == message.RevealedTiles[j].X {
			return message.RevealedTiles[i].Y < message.RevealedTiles[j].Y
		}
		return message.RevealedTiles[i].X < message.RevealedTiles[j].X
	})
	sort.Strings(message.DiscoveredBiomeIds)
	return message
}

func MarshalRecoveryStarted() ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_RecoveryStarted{RecoveryStarted: &spaceminerpb.RecoveryStarted{}}})
}

func MarshalRecoverySnapshot(entities []EntityMovement, asteroids []mining.Asteroid, miningUpdates []MiningUpdate, player PlayerMiningState, cargoUsed, cargoCapacity uint32, cargo map[string]uint32, credits, lifetime uint64, personalMap exploration.Map, tileSize float64) ([]byte, error) {
	interest := &spaceminerpb.InterestSnapshot{}
	for _, entity := range entities {
		interest.Entities = append(interest.Entities, movementMessageWithTitle(entity.EntityID, entity.ShipDefinitionID, entity.State, entity.State.Speed > 0, entity.Mode, entity.SavedDestinationID, entity.Title))
	}
	for i := range asteroids {
		interest.Asteroids = append(interest.Asteroids, asteroidMessage(&asteroids[i]))
	}
	for _, update := range miningUpdates {
		interest.Mining = append(interest.Mining, miningMessage(update))
	}
	value := &spaceminerpb.RecoverySnapshot{Interest: interest, PlayerMining: &spaceminerpb.PlayerMiningState{TargetAsteroidId: player.TargetID, MiningIntent: player.MiningIntent, MiningActive: player.MiningActive, Energy: player.Energy, Hull: player.Hull, MaxHull: player.MaxHull, MaxEnergy: player.MaxEnergy, RadiationExposure: player.Radiation}, Cargo: &spaceminerpb.CargoUpdate{Used: cargoUsed, Capacity: cargoCapacity, Items: cargoItems(cargo)}, Progression: &spaceminerpb.AccountProgression{Credits: credits, LifetimeScore: lifetime}, PersonalMap: personalMapMessage(personalMap, tileSize)}
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_RecoverySnapshot{RecoverySnapshot: value}})
}

type PlayerMiningState struct {
	TargetID                   string
	MiningIntent, MiningActive bool
	Energy                     float64
	Hull, MaxHull, MaxEnergy   float64
	Radiation                  float64
}

func MarshalMovement(shipID, shipDefinitionID string, state movement.State, moving bool, mode TravelMode, savedDestinationID string) ([]byte, error) {
	return MarshalMovementWithTitle(shipID, shipDefinitionID, state, moving, mode, savedDestinationID, "")
}

func movementMessage(shipID, shipDefinitionID string, state movement.State, moving bool, mode TravelMode, savedDestinationID string) *spaceminerpb.MovementUpdate {
	return movementMessageWithTitle(shipID, shipDefinitionID, state, moving, mode, savedDestinationID, "")
}

func MarshalMovementWithTitle(shipID, shipDefinitionID string, state movement.State, moving bool, mode TravelMode, savedDestinationID, title string) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_Movement{Movement: movementMessageWithTitle(shipID, shipDefinitionID, state, moving, mode, savedDestinationID, title)}})
}

func movementMessageWithTitle(shipID, shipDefinitionID string, state movement.State, moving bool, mode TravelMode, savedDestinationID, title string) *spaceminerpb.MovementUpdate {
	sx, sy := movement.Quantize(state.Position)
	dx, dy := movement.Quantize(state.Destination)
	return &spaceminerpb.MovementUpdate{
		ShipId: shipID, Start: &spaceminerpb.QuantizedPoint{X: sx, Y: sy}, Destination: &spaceminerpb.QuantizedPoint{X: dx, Y: dy},
		Speed: uint32(movement.UnitsPerWireUnit * state.Speed), ServerTimeMillis: state.UpdatedAt.UnixMilli(), Moving: moving,
		TravelMode: spaceminerpb.TravelMode(mode), SavedDestinationId: savedDestinationID, ShipDefinitionId: shipDefinitionID, Title: title,
	}
}

type EntityMovement struct {
	EntityID           string
	ShipDefinitionID   string
	Title              string
	State              movement.State
	Mode               TravelMode
	SavedDestinationID string
}

type MiningUpdate struct {
	ShipID, AsteroidID string
	Active             bool
}

func MarshalInterestSnapshot(entities []EntityMovement) ([]byte, error) {
	return MarshalWorldInterestSnapshot(entities, nil, nil)
}

func MarshalWorldInterestSnapshot(entities []EntityMovement, asteroids []mining.Asteroid, miningUpdates []MiningUpdate) ([]byte, error) {
	messages := make([]*spaceminerpb.MovementUpdate, len(entities))
	for i, entity := range entities {
		messages[i] = movementMessageWithTitle(entity.EntityID, entity.ShipDefinitionID, entity.State, entity.State.Speed > 0, entity.Mode, entity.SavedDestinationID, entity.Title)
	}
	asteroidMessages := make([]*spaceminerpb.AsteroidState, len(asteroids))
	for i := range asteroids {
		asteroidMessages[i] = asteroidMessage(&asteroids[i])
	}
	miningMessages := make([]*spaceminerpb.MiningUpdate, len(miningUpdates))
	for i, update := range miningUpdates {
		miningMessages[i] = miningMessage(update)
	}
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_InterestSnapshot{InterestSnapshot: &spaceminerpb.InterestSnapshot{Entities: messages, Asteroids: asteroidMessages, Mining: miningMessages}}})
}

func MarshalAsteroid(asteroid *mining.Asteroid) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_Asteroid{Asteroid: asteroidMessage(asteroid)}})
}

func asteroidMessage(asteroid *mining.Asteroid) *spaceminerpb.AsteroidState {
	now := time.Now()
	x, y := movement.Quantize(asteroid.PositionAt(now))
	var respawnAt int64
	if !asteroid.RespawnAt.IsZero() {
		respawnAt = asteroid.RespawnAt.UnixMilli()
	}
	message := &spaceminerpb.AsteroidState{AsteroidId: asteroid.ID, FamilyId: asteroid.FamilyID, BiomeId: asteroid.BiomeID, FieldId: asteroid.FieldID, Position: &spaceminerpb.QuantizedPoint{X: x, Y: y}, MaxHp: asteroid.MaxHP, RemainingHp: asteroid.HP, Depleted: asteroid.HP == 0, RespawnAtMillis: respawnAt, ServerTimeMillis: now.UnixMilli()}
	if asteroid.Orbit != nil {
		cx, cy := movement.Quantize(asteroid.Orbit.Center)
		message.Orbit = &spaceminerpb.OrbitParameters{
			Center: &spaceminerpb.QuantizedPoint{X: cx, Y: cy}, SemiMajorAxis: asteroid.Orbit.SemiMajorAxis,
			SemiMinorAxis: asteroid.Orbit.SemiMinorAxis, PeriodSeconds: asteroid.Orbit.Period.Seconds(), PhaseRadians: asteroid.Orbit.PhaseRadians,
		}
	}
	return message
}

func MarshalPlayerMining(state PlayerMiningState) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_PlayerMining{PlayerMining: &spaceminerpb.PlayerMiningState{TargetAsteroidId: state.TargetID, MiningIntent: state.MiningIntent, MiningActive: state.MiningActive, Energy: state.Energy, Hull: state.Hull, MaxHull: state.MaxHull, MaxEnergy: state.MaxEnergy, RadiationExposure: state.Radiation}}})
}

func MarshalMining(update MiningUpdate) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_Mining{Mining: miningMessage(update)}})
}

func miningMessage(update MiningUpdate) *spaceminerpb.MiningUpdate {
	return &spaceminerpb.MiningUpdate{ShipId: update.ShipID, AsteroidId: update.AsteroidID, Active: update.Active}
}

func MarshalCargo(used, capacity uint32, items map[string]uint32) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_Cargo{Cargo: &spaceminerpb.CargoUpdate{Used: used, Capacity: capacity, Items: cargoItems(items)}}})
}

func MarshalLoot(extracted map[string]uint32) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_Loot{Loot: &spaceminerpb.LootUpdate{Extracted: cargoItems(extracted)}}})
}

func MarshalProgression(credits, lifetimeScore uint64) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_Progression{Progression: &spaceminerpb.AccountProgression{Credits: credits, LifetimeScore: lifetimeScore}}})
}

func MarshalProgressNotification(id string, kind spaceminerpb.ProgressNotificationKind, label string) ([]byte, error) {
	if id == "" || label == "" || kind == spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_KIND_UNSPECIFIED {
		return nil, fmt.Errorf("progress notification requires id, kind, and label")
	}
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_ProgressNotification{ProgressNotification: &spaceminerpb.ProgressNotification{Id: id, Kind: kind, Label: label}}})
}

func MarshalSaleResult(accepted bool, reason, operationID string, earned, credits, lifetimeScore uint64) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_SaleResult{SaleResult: &spaceminerpb.SaleResult{Accepted: accepted, Reason: reason, OperationId: operationID, CreditsEarned: earned, Credits: credits, LifetimeScore: lifetimeScore}}})
}
func MarshalPurchaseResult(accepted bool, reason, operationID, shipID string, cost, credits uint64) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_PurchaseResult{PurchaseResult: &spaceminerpb.PurchaseResult{Accepted: accepted, Reason: reason, OperationId: operationID, ShipId: shipID, Cost: cost, Credits: credits}}})
}
func MarshalShipSelectionResult(accepted bool, reason, shipID string) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_ShipSelectionResult{ShipSelectionResult: &spaceminerpb.ShipSelectionResult{Accepted: accepted, Reason: reason, ShipId: shipID}}})
}

func MarshalDeathNotice(shipID string, recovered, cargoLost bool, replacementShipID string, recoveryHull, recoveryEnergy float64, reason string) ([]byte, error) {
	return MarshalDeathNoticeWithStatistics(shipID, recovered, cargoLost, replacementShipID, recoveryHull, recoveryEnergy, reason, persistence.Statistics{})
}

func MarshalDeathNoticeWithStatistics(shipID string, recovered, cargoLost bool, replacementShipID string, recoveryHull, recoveryEnergy float64, reason string, stats persistence.Statistics) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_DeathNotice{DeathNotice: &spaceminerpb.DeathNotice{ShipId: shipID, Recovered: recovered, CargoLost: cargoLost, ReplacementShipId: replacementShipID, RecoveryHull: recoveryHull, RecoveryEnergy: recoveryEnergy, Reason: reason, ShipExpeditions: stats.Expeditions, ShipDistance: stats.Distance, ShipCargoUnits: stats.CargoUnits, ShipLargestCargoHaul: stats.LargestCargoHaul}}})
}

func MarshalInsuranceResult(accepted bool, reason, operationID, shipID string, cost, credits uint64, insured bool) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_InsuranceResult{InsuranceResult: &spaceminerpb.InsuranceResult{Accepted: accepted, Reason: reason, OperationId: operationID, ShipId: shipID, Cost: cost, Credits: credits, Insured: insured}}})
}

func MarshalTitleSelectionResult(accepted bool, reason, title string) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_TitleSelectionResult{TitleSelectionResult: &spaceminerpb.TitleSelectionResult{Accepted: accepted, Reason: reason, Title: title}}})
}

func MarshalSafeLogoutResult(accepted bool, reason string) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_SafeLogoutResult{SafeLogoutResult: &spaceminerpb.SafeLogoutResult{Accepted: accepted, Reason: reason}}})
}
func MarshalProfile(p progression.Profile, requestID uint64) ([]byte, error) {
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_Profile{Profile: &spaceminerpb.PublicProfile{DisplayName: p.DisplayName, CurrentShipId: p.CurrentShipID, Title: p.Title, LatestAchievementId: p.LatestAchievementID, LifetimeScore: p.LifetimeScore, ShipsCollected: p.ShipsCollected, DiscoveriesCollected: p.DiscoveriesCollected, FurthestExpedition: p.FurthestExpedition, LargestCargoHaul: p.LargestCargoHaul, RequestId: requestID}}})
}
func MarshalLeaderboard(category string, ranks []progression.Rank, requester string) ([]byte, error) {
	values := make([]*spaceminerpb.LeaderboardRank, len(ranks))
	for i, r := range ranks {
		values[i] = &spaceminerpb.LeaderboardRank{Rank: r.Rank, DisplayName: r.DisplayName, Value: r.Value, IsRequester: r.AccountID == requester}
	}
	return proto.Marshal(&spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_Leaderboard{Leaderboard: &spaceminerpb.Leaderboard{Category: category, Ranks: values}}})
}

func cargoItems(values map[string]uint32) []*spaceminerpb.CargoItem {
	ids := make([]string, 0, len(values))
	for id := range values {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	items := make([]*spaceminerpb.CargoItem, 0, len(ids))
	for _, id := range ids {
		items = append(items, &spaceminerpb.CargoItem{ResourceId: id, Quantity: values[id]})
	}
	return items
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
	publicContent, err := publicContentMessage(state.Content)
	if err != nil {
		return nil, err
	}
	messages := []*spaceminerpb.ServerEnvelope{
		{Payload: &spaceminerpb.ServerEnvelope_Authenticated{Authenticated: &spaceminerpb.Authenticated{AccountId: state.Identity.AccountID, SessionId: state.Identity.SessionID, DisplayName: state.Identity.DisplayName}}},
		publicContent,
		{Payload: &spaceminerpb.ServerEnvelope_World{World: worldSnapshotMessage(state.World)}},
		{Payload: &spaceminerpb.ServerEnvelope_InputEnabled{InputEnabled: &spaceminerpb.InputEnabled{}}},
	}
	encoded := make([][]byte, len(messages))
	for i, message := range messages {
		encoded[i], err = proto.Marshal(message)
		if err != nil {
			return nil, fmt.Errorf("encode initial message %d: %w", i, err)
		}
	}
	return encoded, nil
}

func worldDefinitionMessage(value session.WorldDefinition) *spaceminerpb.WorldDefinition {
	x, y := movement.Quantize(movement.Point{X: value.StationX, Y: value.StationY})
	generation := value.AsteroidFieldGeneration
	return &spaceminerpb.WorldDefinition{
		Id: value.ID, StationId: value.StationID, StationName: value.StationName, StationVisual: value.StationVisual,
		Station: &spaceminerpb.QuantizedPoint{X: x, Y: y}, SafeZoneRadius: value.SafeZoneRadius,
		AsteroidFieldGeneration: &spaceminerpb.AsteroidFieldGeneration{
			MinAsteroids: generation.MinAsteroids, MaxAsteroids: generation.MaxAsteroids,
			PlacementMarginRatio: generation.PlacementMarginRatio, MinimumSeparationRatio: generation.MinimumSeparationRatio,
			BeltAsteroidRatio: generation.BeltAsteroidRatio, BeltLengthRatio: generation.BeltLengthRatio, BeltThicknessRatio: generation.BeltThicknessRatio,
			StaticWeight: generation.StaticWeight, OrbitalWeight: generation.OrbitalWeight,
		},
	}
}

func worldSnapshotMessage(value session.WorldSnapshot) *spaceminerpb.WorldSnapshot {
	return &spaceminerpb.WorldSnapshot{UniverseId: value.UniverseID, PlayerShipId: value.PlayerShipID, X: value.X, Y: value.Y, World: worldDefinitionMessage(value.World), CurrentBiomeId: value.CurrentBiomeID, InSafeZone: value.InSafeZone}
}

func MarshalPublicContent(value session.PublicContent) ([]byte, error) {
	message, err := publicContentMessage(value)
	if err != nil {
		return nil, err
	}
	return proto.Marshal(message)
}

func publicContentMessage(value session.PublicContent) (*spaceminerpb.ServerEnvelope, error) {
	ships := make([]*spaceminerpb.ShipDefinition, len(value.Ships))
	for i, ship := range value.Ships {
		variations := make([]*spaceminerpb.ShipVisualVariation, len(ship.VisualVariations))
		for j, variation := range ship.VisualVariations {
			variations[j] = &spaceminerpb.ShipVisualVariation{Id: variation.ID, Name: variation.Name, ShaderUniforms: variation.ShaderUniforms}
		}
		ships[i] = &spaceminerpb.ShipDefinition{Id: ship.ID, Name: ship.Name, Description: ship.Description, Role: ship.Role, Visual: ship.Visual, Speed: ship.Speed, CargoCapacity: ship.CargoCapacity, BatteryCapacity: ship.BatteryCapacity, MaxHull: ship.MaxHull, EnergyRegeneration: ship.EnergyRegeneration, MiningSpeed: ship.MiningSpeed, MiningRange: ship.MiningRange, DrillStrength: ship.DrillStrength, RadiationResistance: ship.RadiationResistance, MiningEnergyPerSecond: ship.MiningEnergyPerSecond, CreditCost: ship.CreditCost, RequiredAchievementId: ship.RequiredAchievementID, InsuranceMode: ship.InsuranceMode, InsurancePricePercent: ship.InsurancePricePercent, VisualVariations: variations, DefaultVisualVariationId: ship.DefaultVisualVariationID}
	}
	biomes := make([]*spaceminerpb.BiomeDefinition, len(value.Biomes))
	for i, v := range value.Biomes {
		weights := make([]*spaceminerpb.AsteroidFamilyWeight, len(v.AsteroidFamilies))
		for j, weight := range v.AsteroidFamilies {
			weights[j] = &spaceminerpb.AsteroidFamilyWeight{FamilyId: weight.FamilyID, Weight: weight.Weight}
		}
		templates := make([]*spaceminerpb.AsteroidTemplateWeight, len(v.AsteroidTemplates))
		for j, weight := range v.AsteroidTemplates {
			templates[j] = &spaceminerpb.AsteroidTemplateWeight{TemplateId: weight.TemplateID, Weight: weight.Weight}
		}
		biomes[i] = &spaceminerpb.BiomeDefinition{Id: v.ID, Name: v.Name, Background: v.Background, Radiation: v.Radiation, ExplorationSignificance: v.ExplorationSignificance, MinDistance: v.MinDistance, MaxDistance: v.MaxDistance, DirectionDegrees: v.DirectionDegrees, ArcDegrees: v.ArcDegrees, AsteroidFamilies: weights, MinAsteroids: v.MinAsteroids, MaxAsteroids: v.MaxAsteroids, AsteroidTemplates: templates}
	}
	families := make([]*spaceminerpb.AsteroidFamilyDefinition, len(value.AsteroidFamilies))
	for i, v := range value.AsteroidFamilies {
		families[i] = &spaceminerpb.AsteroidFamilyDefinition{Id: v.ID, Name: v.Name, Visual: v.Visual}
	}
	resources := make([]*spaceminerpb.ResourceDefinition, len(value.Resources))
	for i, v := range value.Resources {
		resources[i] = &spaceminerpb.ResourceDefinition{Id: v.ID, Name: v.Name, Icon: v.Icon, CreditValue: v.CreditValue}
	}
	achievements := make([]*spaceminerpb.AchievementDefinition, len(value.Achievements))
	for i, v := range value.Achievements {
		achievements[i] = &spaceminerpb.AchievementDefinition{Id: v.ID, Name: v.Name, Description: v.Description, Icon: v.Icon, Condition: v.Condition, Threshold: v.Threshold, Title: v.Title}
	}
	asteroids := make([]*spaceminerpb.AsteroidDefinition, len(value.Asteroids))
	for i, v := range value.Asteroids {
		asteroids[i] = &spaceminerpb.AsteroidDefinition{Id: v.ID, FamilyId: v.FamilyID, MaxHp: v.MaxHP, Resistance: v.Resistance, RespawnSeconds: v.RespawnSeconds, Motion: v.Motion, SemiMajorAxis: v.SemiMajorAxis, SemiMinorAxis: v.SemiMinorAxis, PeriodSeconds: v.PeriodSeconds, PhaseRadians: v.PhaseRadians, GenerationWeight: v.GenerationWeight}
	}
	return &spaceminerpb.ServerEnvelope{Payload: &spaceminerpb.ServerEnvelope_PublicContent{PublicContent: &spaceminerpb.PublicContentSnapshot{Version: value.Version, Ships: ships, Biomes: biomes, AsteroidFamilies: families, Resources: resources, Achievements: achievements, Asteroids: asteroids, World: worldDefinitionMessage(value.World)}}}, nil
}

func UnmarshalServer(data []byte) (*spaceminerpb.ServerEnvelope, error) {
	var envelope spaceminerpb.ServerEnvelope
	if err := proto.Unmarshal(data, &envelope); err != nil {
		return nil, fmt.Errorf("decode server message: %w", err)
	}
	return &envelope, nil
}
