package protocol

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ignoxx/spaceminer/internal/content"
	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/mining"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/persistence"
	"github.com/ignoxx/spaceminer/internal/progression"
	"github.com/ignoxx/spaceminer/internal/session"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestProgressionCommandsAndPrivacySafeSocialResponses(t *testing.T) {
	purchase, err := MarshalPurchaseShip("scout")
	if err != nil {
		t.Fatal(err)
	}
	selection, err := MarshalSelectShip("scout")
	if err != nil {
		t.Fatal(err)
	}
	insuranceCommand, err := MarshalBuyInsurance("scout")
	if err != nil {
		t.Fatal(err)
	}
	profile, err := MarshalGetProfile("private-key", 41)
	if err != nil {
		t.Fatal(err)
	}
	leaderboard, err := MarshalGetLeaderboard("lifetime_score", "private-key", 2)
	if err != nil {
		t.Fatal(err)
	}
	titleCommand, err := MarshalEquipTitle("Prospector")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		payload []byte
		check   func(ClientMessage) bool
	}{
		{purchase, func(m ClientMessage) bool { return m.PurchaseShip != nil && *m.PurchaseShip == "scout" }},
		{selection, func(m ClientMessage) bool { return m.SelectShip != nil && *m.SelectShip == "scout" }},
		{insuranceCommand, func(m ClientMessage) bool { return m.BuyInsurance != nil && *m.BuyInsurance == "scout" }},
		{titleCommand, func(m ClientMessage) bool { return m.EquipTitle != nil && *m.EquipTitle == "Prospector" }},
		{profile, func(m ClientMessage) bool {
			return m.ProfileAccountID != nil && *m.ProfileAccountID == "private-key" && m.ProfileRequestID == 41
		}},
		{leaderboard, func(m ClientMessage) bool { return m.Leaderboard != nil && m.Leaderboard.Radius == 2 }},
	} {
		m, err := UnmarshalClient(tc.payload)
		if err != nil || !tc.check(m) {
			t.Fatalf("command decode=%+v err=%v", m, err)
		}
	}
	payload, err := MarshalProfile(progression.Profile{DisplayName: "Pilot", LifetimeScore: 9}, 41)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(payload), "private-key") {
		t.Fatal("profile leaked account key")
	}
	envelope, err := UnmarshalServer(payload)
	if err != nil || envelope.GetProfile().RequestId != 41 {
		t.Fatalf("profile request correlation = %+v err=%v", envelope.GetProfile(), err)
	}
	payload, err = MarshalLeaderboard("lifetime_score", []progression.Rank{{Rank: 1, AccountID: "private-key", DisplayName: "Pilot", Value: 9}}, "private-key")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(payload), "private-key") {
		t.Fatal("leaderboard leaked account key")
	}
}

func TestDeathAndInsuranceEventsRetainRecoveryFacts(t *testing.T) {
	death, err := MarshalDeathNotice("ember_cutter", false, true, "starter", 90, 100, "radiation exposure")
	if err != nil {
		t.Fatal(err)
	}
	deathEnvelope, err := UnmarshalServer(death)
	if err != nil || deathEnvelope.GetDeathNotice() == nil {
		t.Fatalf("death envelope = %+v err=%v", deathEnvelope.GetDeathNotice(), err)
	}
	if got := deathEnvelope.GetDeathNotice(); got.ShipId != "ember_cutter" || got.Recovered || !got.CargoLost || got.ReplacementShipId != "starter" || got.RecoveryHull != 90 {
		t.Fatalf("death notice = %+v", got)
	}
	insurance, err := MarshalInsuranceResult(true, "", "op-1", "horizon_survey", 130, 870, true)
	if err != nil {
		t.Fatal(err)
	}
	insuranceEnvelope, err := UnmarshalServer(insurance)
	if err != nil || insuranceEnvelope.GetInsuranceResult() == nil || !insuranceEnvelope.GetInsuranceResult().Accepted || insuranceEnvelope.GetInsuranceResult().Credits != 870 {
		t.Fatalf("insurance envelope = %+v err=%v", insuranceEnvelope.GetInsuranceResult(), err)
	}
}

func TestStationProjectionAndSummaryExposeOnlyAuthoritativePublicFacts(t *testing.T) {
	account := persistence.Account{Credits: 90, LifetimeScore: 140, SelectedShipID: "starter", SelectedTitle: "Prospector", Ships: map[string]persistence.Ship{"starter": {Usable: true, Insured: true, Expeditions: 2, Discoveries: map[string]struct{}{"ferrite": {}}}}, Discoveries: map[string]struct{}{"ferrite": {}}, Achievements: map[string]struct{}{"first_haul": {}}, Titles: map[string]struct{}{"Prospector": {}}, Statistics: persistence.Statistics{Expeditions: 2, CreditsEarned: 140}}
	payload, err := MarshalStationState(true, account, []content.Achievement{{ID: "first_haul", Condition: "credits_earned", Threshold: 1}})
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := UnmarshalServer(payload)
	if err != nil {
		t.Fatal(err)
	}
	station := envelope.GetStationState()
	if station == nil || !station.Docked || station.Credits != 90 || len(station.OwnedShips) != 1 || !station.OwnedShips[0].Insured || !station.AchievementProgress[0].Earned {
		t.Fatalf("station=%+v", station)
	}
	summaryPayload, err := MarshalExpeditionSummary(ExpeditionSummary{ID: "account:2", ShipID: "starter", CompletedAt: time.Unix(10, 0), Cargo: map[string]uint32{"ferrite": 3}, ExpeditionNumber: 2, Credits: 90, LifetimeScore: 140, CargoCreditValue: 21, AccountStatistics: persistence.Statistics{Expeditions: 2, LargestCargoHaul: 3}, ShipStatistics: persistence.Statistics{Expeditions: 2, LargestCargoHaul: 3}, AchievementProgress: []AchievementProgress{{ID: "first_haul", Current: 140, Threshold: 1, Earned: true}}, DiscoveryIDs: []string{"ferrite"}})
	if err != nil {
		t.Fatal(err)
	}
	summaryEnvelope, err := UnmarshalServer(summaryPayload)
	if err != nil {
		t.Fatal(err)
	}
	summary := summaryEnvelope.GetExpeditionSummary()
	if summary == nil || summary.Id != "account:2" || len(summary.Cargo) != 1 || summary.Cargo[0].Quantity != 3 || summary.Credits != 90 || summary.LifetimeScore != 140 || summary.CargoCreditValue != 21 || summary.AccountStatistics.LargestCargoHaul != 3 || !summary.AchievementProgress[0].Earned || summary.DiscoveryIds[0] != "ferrite" {
		t.Fatalf("summary=%+v", summary)
	}
	request, err := MarshalGetStationState()
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := UnmarshalClient(request)
	if err != nil || !decoded.GetStationState {
		t.Fatalf("station request=%+v err=%v", decoded, err)
	}
}

func TestPlayerMiningCarriesAuthoritativeExpeditionVitals(t *testing.T) {
	payload, err := MarshalPlayerMining(PlayerMiningState{TargetID: "asteroid-1", MiningIntent: true, MiningActive: true, Energy: 44, Hull: 75, MaxHull: 100, MaxEnergy: 80, Radiation: 2.5})
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := UnmarshalServer(payload)
	if err != nil {
		t.Fatal(err)
	}
	got := envelope.GetPlayerMining()
	if got == nil || got.Hull != 75 || got.MaxHull != 100 || got.MaxEnergy != 80 || got.RadiationExposure != 2.5 {
		t.Fatalf("player mining = %+v", got)
	}
}

func TestCoordinateDeletionCarriesTypedAuthoritativeIdentity(t *testing.T) {
	payload, err := MarshalDeleteCoordinate(uint8(spaceminerpb.CoordinateKind_MARKER), "death-3")
	if err != nil {
		t.Fatal(err)
	}
	message, err := UnmarshalClient(payload)
	if err != nil {
		t.Fatal(err)
	}
	if message.DeleteCoordinate == nil || message.DeleteCoordinate.Kind != uint8(spaceminerpb.CoordinateKind_MARKER) || message.DeleteCoordinate.ID != "death-3" {
		t.Fatalf("delete coordinate = %+v", message.DeleteCoordinate)
	}
	if _, err := MarshalDeleteCoordinate(uint8(spaceminerpb.CoordinateKind_MARKER), ""); err == nil {
		t.Fatal("accepted coordinate deletion without ID")
	}
}

func TestProgressNotificationRequiresAuthoritativeIdentityAndKind(t *testing.T) {
	if _, err := MarshalProgressNotification("", spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_DISCOVERY, "Ferrite"); err == nil {
		t.Fatal("accepted notification without id")
	}
	payload, err := MarshalProgressNotification("discovery:ferrite", spaceminerpb.ProgressNotificationKind_PROGRESS_NOTIFICATION_DISCOVERY, "Ferrite")
	if err != nil {
		t.Fatal(err)
	}
	message, err := UnmarshalServer(payload)
	if err != nil {
		t.Fatal(err)
	}
	if got := message.GetProgressNotification(); got == nil || got.Id != "discovery:ferrite" {
		t.Fatalf("notification=%+v", got)
	}
}
func TestProtocolRoundTrip(t *testing.T) {
	helloBytes, err := MarshalClientHello(CurrentCompatibilityVersion)
	if err != nil {
		t.Fatal(err)
	}
	hello, err := UnmarshalClient(helloBytes)
	if err != nil {
		t.Fatal(err)
	}
	if hello.CompatibilityVersion != CurrentCompatibilityVersion {
		t.Fatalf("compatibility version = %d", hello.CompatibilityVersion)
	}

	want := session.InitialState{
		Identity: session.Identity{AccountID: "dev:miner", SessionID: "dev:miner:1", DisplayName: "miner"},
		Content: session.PublicContent{
			Version: "content-7",
			Ships: []session.ShipDefinition{{ID: "starter", Name: "Starter Ship", Description: "Balanced", Role: "generalist", Visual: "ships/starter.png", Speed: 120, CargoCapacity: 24,
				DefaultVisualVariationID: "factory", VisualVariations: []session.ShipVisualVariation{{ID: "factory", Name: "Factory", ShaderUniforms: map[string]float64{"MainHueNew": .6}}}}},
			Biomes: []session.BiomeDefinition{{
				ID: "safe", Name: "Safe", Background: "biomes/safe.png", ExplorationSignificance: "First", MinDistance: 0, MaxDistance: 100, ArcDegrees: 360,
				MinAsteroids: 4, MaxAsteroids: 6,
				AsteroidFamilies:  []session.AsteroidFamilyWeight{{FamilyID: "foundation", Weight: 1}},
				AsteroidTemplates: []session.AsteroidTemplateWeight{{TemplateID: "static", Weight: 2}},
			}},
			AsteroidFamilies: []session.AsteroidFamilyDefinition{{ID: "foundation", Name: "Foundation", Visual: "asteroids/foundation.png"}},
			Asteroids:        []session.AsteroidDefinition{{ID: "static", FamilyID: "foundation", Motion: "static", GenerationWeight: 2, MaxHP: 10, Resistance: 1, RespawnSeconds: 5}},
			Resources:        []session.ResourceDefinition{{ID: "ferrite", Name: "Ferrite", Icon: "resources/ferrite.png", CreditValue: 5}},
			Achievements:     []session.AchievementDefinition{{ID: "first", Name: "First", Description: "First haul", Icon: "achievements/first.png", Condition: "credits_earned", Threshold: 1, Title: "Prospector"}},
			World: session.WorldDefinition{ID: "shared-universe", StationID: "central", StationName: "Central", StationVisual: "stations/central.png", SafeZoneRadius: 100,
				AsteroidFieldGeneration: session.AsteroidFieldGeneration{MinAsteroids: 3, MaxAsteroids: 5, PlacementMarginRatio: .1, MinimumSeparationRatio: .2, BeltAsteroidRatio: .75, BeltLengthRatio: .7, BeltThicknessRatio: .1, StaticWeight: 3, OrbitalWeight: 1}},
		},
		World: session.WorldSnapshot{UniverseID: "shared-universe", PlayerShipID: "ship:dev:miner", X: 12, Y: -8, CurrentBiomeID: "safe", InSafeZone: true, World: session.WorldDefinition{ID: "shared-universe", StationID: "central", StationName: "Central", StationVisual: "stations/central.png", SafeZoneRadius: 100}},
	}
	messages, err := MarshalInitialState(want)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 4 {
		t.Fatalf("message count = %d, want 4", len(messages))
	}
	for i, data := range messages {
		envelope, err := UnmarshalServer(data)
		if err != nil {
			t.Fatalf("message %d: %v", i, err)
		}
		switch i {
		case 0:
			if got := envelope.GetAuthenticated().GetAccountId(); got != want.Identity.AccountID {
				t.Fatalf("account = %q", got)
			}
		case 1:
			public := envelope.GetPublicContent()
			if got := public.GetShips()[0].GetId(); got != want.Content.Ships[0].ID {
				t.Fatalf("ship = %q", got)
			}
			if len(public.Biomes) != 1 || len(public.AsteroidFamilies) != 1 || len(public.Resources) != 1 || len(public.Achievements) != 1 {
				t.Fatalf("incomplete public content = %+v", public)
			}
			fields := public.ProtoReflect().Descriptor().Fields()
			if fields.ByName(protoreflect.Name("loot_tables")) != nil || fields.ByName(protoreflect.Name("loot_entries")) != nil {
				t.Fatal("public protocol exposes hidden loot fields")
			}
			if public.World.StationId != "central" || public.Biomes[0].AsteroidFamilies[0].FamilyId != "foundation" {
				t.Fatalf("public world facts = %+v", public)
			}
			if public.Biomes[0].MinAsteroids != 4 || public.Biomes[0].MaxAsteroids != 6 || public.Biomes[0].AsteroidTemplates[0].TemplateId != "static" {
				t.Fatalf("public biome generation facts = %+v", public.Biomes[0])
			}
			if public.World.AsteroidFieldGeneration.GetMaxAsteroids() != 5 || public.World.AsteroidFieldGeneration.GetBeltAsteroidRatio() != .75 || public.Asteroids[0].GenerationWeight != 2 {
				t.Fatalf("public generation constraints = %+v / %+v", public.World.AsteroidFieldGeneration, public.Asteroids)
			}
			if ship := public.Ships[0]; ship.DefaultVisualVariationId != "factory" || len(ship.VisualVariations) != 1 || ship.VisualVariations[0].ShaderUniforms["MainHueNew"] != .6 {
				t.Fatalf("public ship visual variations = %+v", ship)
			}
		case 2:
			if got := envelope.GetWorld().GetX(); got != want.World.X {
				t.Fatalf("x = %d", got)
			}
			if !envelope.GetWorld().InSafeZone || envelope.GetWorld().CurrentBiomeId != "safe" {
				t.Fatalf("world facts = %+v", envelope.GetWorld())
			}
		case 3:
			if _, ok := envelope.Payload.(*spaceminerpb.ServerEnvelope_InputEnabled); !ok {
				t.Fatalf("last payload = %T", envelope.Payload)
			}
		}
	}
}

func TestPersonalMapProjectionContainsOnlyAccountMapFacts(t *testing.T) {
	value := exploration.NewMap()
	value.Tiles[exploration.Tile{X: -1, Y: 2}] = struct{}{}
	value.Biomes["crystal"] = struct{}{}
	value.Markers["mine"] = exploration.SavedCoordinate{ID: "mine", Label: "Mine", Point: movement.Point{X: -10, Y: 20}}
	data, err := MarshalPersonalMap(value, 750)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := UnmarshalServer(data)
	if err != nil {
		t.Fatal(err)
	}
	got := envelope.GetPersonalMap()
	if got.ExplorationTileSize != 750 || len(got.RevealedTiles) != 1 || got.RevealedTiles[0].X != -1 || len(got.DiscoveredBiomeIds) != 1 || len(got.Markers) != 1 {
		t.Fatalf("personal map = %+v", got)
	}
	fields := got.ProtoReflect().Descriptor().Fields()
	for _, hidden := range []protoreflect.Name{"loot_tables", "asteroids", "resource_probabilities"} {
		if fields.ByName(hidden) != nil {
			t.Fatalf("personal map exposes hidden field %q", hidden)
		}
	}
}

func TestMovementProtocolRoundTripUsesQuantizedCoordinates(t *testing.T) {
	want := movement.Point{X: 12.3, Y: -4.5}
	data, err := MarshalMoveTo(want)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := UnmarshalClient(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.MoveTo == nil || *decoded.MoveTo != want {
		t.Fatalf("MoveTo = %+v", decoded.MoveTo)
	}
	state := movement.State{Position: want, Destination: movement.Point{X: 20}, Speed: 120, UpdatedAt: time.Unix(5, 0)}
	data, err = MarshalMovement("ship:one", "prototype_hauler", state, true, OrdinaryTravel, "")
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := UnmarshalServer(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := envelope.GetMovement(); got.ShipId != "ship:one" || got.ShipDefinitionId != "prototype_hauler" || got.Start.X != 123 || got.Speed != 1200 || !got.Moving {
		t.Fatalf("movement = %+v", got)
	}
	data, err = MarshalMovementWithTitle("ship:one", "prototype_hauler", state, true, OrdinaryTravel, "", "PATHFINDER")
	if err != nil {
		t.Fatal(err)
	}
	envelope, err = UnmarshalServer(data)
	if err != nil || envelope.GetMovement().GetTitle() != "PATHFINDER" {
		t.Fatalf("movement title = %+v err=%v", envelope.GetMovement(), err)
	}
}

func TestAutopilotProtocolCarriesSavedIdentityAndAuthoritativeMode(t *testing.T) {
	data, err := MarshalStartAutopilot("camp")
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := UnmarshalClient(data)
	if err != nil || decoded.AutopilotDestinationID == nil || *decoded.AutopilotDestinationID != "camp" {
		t.Fatalf("autopilot command = %+v, %v", decoded, err)
	}
	stop, err := MarshalStopAutopilot()
	if err != nil {
		t.Fatal(err)
	}
	decoded, err = UnmarshalClient(stop)
	if err != nil || !decoded.StopAutopilot {
		t.Fatalf("stop autopilot command = %+v, %v", decoded, err)
	}
	state := movement.State{Position: movement.Point{X: 1}, Destination: movement.Point{X: 50}, Speed: 120, UpdatedAt: time.Unix(1, 0)}
	data, err = MarshalMovement("ship:one", "starter", state, true, AutopilotTravel, "camp")
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := UnmarshalServer(data)
	if err != nil {
		t.Fatal(err)
	}
	update := envelope.GetMovement()
	if update.TravelMode != spaceminerpb.TravelMode_TRAVEL_MODE_AUTOPILOT || update.SavedDestinationId != "camp" || update.Destination.X != 500 {
		t.Fatalf("autopilot movement = %+v", update)
	}
}

func TestExplicitMiningCommandsRoundTrip(t *testing.T) {
	selectBytes, err := MarshalSelectTarget("foundation-static")
	if err != nil {
		t.Fatal(err)
	}
	selected, err := UnmarshalClient(selectBytes)
	if err != nil || selected.SelectTarget == nil || *selected.SelectTarget != "foundation-static" {
		t.Fatalf("SelectTarget = %+v, %v", selected, err)
	}
	startBytes, _ := MarshalStartMining()
	started, err := UnmarshalClient(startBytes)
	if err != nil || !started.StartMining {
		t.Fatalf("StartMining = %+v, %v", started, err)
	}
	stopBytes, _ := MarshalStopMining()
	stopped, err := UnmarshalClient(stopBytes)
	if err != nil || !stopped.StopMining {
		t.Fatalf("StopMining = %+v, %v", stopped, err)
	}
	rejectedBytes, err := MarshalMiningCommandRejected("asteroid is out of mining range")
	if err != nil {
		t.Fatal(err)
	}
	rejected, err := UnmarshalServer(rejectedBytes)
	if err != nil || rejected.GetMiningCommandRejected().GetReason() != "asteroid is out of mining range" {
		t.Fatalf("MiningCommandRejected = %+v, %v", rejected, err)
	}
}

func TestSharedAsteroidAndMiningUpdatesContainNoPrivateLootData(t *testing.T) {
	asteroid := mining.Asteroid{ID: "foundation-orbital", FamilyID: "foundation", MaxHP: 20, HP: 10, Orbit: &mining.Orbit{Center: movement.Point{X: 100}, SemiMajorAxis: 20, SemiMinorAxis: 10, Period: 30 * time.Second}}
	data, err := MarshalAsteroid(&asteroid)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := UnmarshalServer(data)
	if err != nil || envelope.GetAsteroid().GetRemainingHp() != 10 {
		t.Fatalf("asteroid = %+v, %v", envelope.GetAsteroid(), err)
	}
	if orbit := envelope.GetAsteroid().GetOrbit(); orbit == nil || orbit.GetPeriodSeconds() != 30 || envelope.GetAsteroid().GetServerTimeMillis() == 0 {
		t.Fatalf("orbital derivation state = %+v", envelope.GetAsteroid())
	}
	fields := envelope.GetAsteroid().ProtoReflect().Descriptor().Fields()
	for _, name := range []protoreflect.Name{"loot", "cargo", "weight", "probability"} {
		if fields.ByName(name) != nil {
			t.Fatalf("shared asteroid exposes private field %q", name)
		}
	}
	data, err = MarshalMining(MiningUpdate{ShipID: "ship:miner", AsteroidID: asteroid.ID, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	envelope, err = UnmarshalServer(data)
	if err != nil || !envelope.GetMining().GetActive() {
		t.Fatalf("mining update = %+v, %v", envelope.GetMining(), err)
	}
	data, err = MarshalLoot(map[string]uint32{"ferrite": 2})
	if err != nil {
		t.Fatal(err)
	}
	envelope, err = UnmarshalServer(data)
	if err != nil || envelope.GetLoot().GetExtracted()[0].GetQuantity() != 2 {
		t.Fatalf("private loot = %+v, %v", envelope.GetLoot(), err)
	}
}

func TestDepletedAndRespawnedAsteroidStatesAreExplicit(t *testing.T) {
	respawnAt := time.Now().Add(time.Minute).Truncate(time.Millisecond)
	asteroid := mining.Asteroid{ID: "asteroid:depletion", MaxHP: 20, RespawnAt: respawnAt}
	data, err := MarshalAsteroid(&asteroid)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := UnmarshalServer(data)
	if err != nil {
		t.Fatal(err)
	}
	depleted := envelope.GetAsteroid()
	if !depleted.GetDepleted() || depleted.GetRemainingHp() != 0 || depleted.GetRespawnAtMillis() != respawnAt.UnixMilli() {
		t.Fatalf("depleted asteroid state = %+v", depleted)
	}

	asteroid.HP = asteroid.MaxHP
	asteroid.RespawnAt = time.Time{}
	data, err = MarshalAsteroid(&asteroid)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err = UnmarshalServer(data)
	if err != nil {
		t.Fatal(err)
	}
	respawned := envelope.GetAsteroid()
	if respawned.GetDepleted() || respawned.GetRemainingHp() != asteroid.MaxHP || respawned.GetRespawnAtMillis() != 0 {
		t.Fatalf("respawned asteroid state = %+v", respawned)
	}
}

func TestEntityLeftProtocolRoundTrip(t *testing.T) {
	data, err := MarshalEntityLeft("ship:one")
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := UnmarshalServer(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := envelope.GetEntityLeft().GetEntityId(); got != "ship:one" {
		t.Fatalf("entity left = %q", got)
	}
}

func TestInterestSnapshotDoesNotCapColocatedEntities(t *testing.T) {
	const count = 300
	entities := make([]EntityMovement, count)
	for i := range entities {
		entities[i] = EntityMovement{EntityID: fmt.Sprintf("ship:%d", i), ShipDefinitionID: "starter", Title: "PILOT", State: movement.State{UpdatedAt: time.Unix(1, 0)}}
	}
	data, err := MarshalInterestSnapshot(entities)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := UnmarshalServer(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(envelope.GetInterestSnapshot().GetEntities()); got != count {
		t.Fatalf("snapshot entities = %d, want %d", got, count)
	}
	if got := envelope.GetInterestSnapshot().GetEntities()[count-1].GetShipDefinitionId(); got != "starter" {
		t.Fatalf("snapshot ship definition = %q", got)
	}
	if got := envelope.GetInterestSnapshot().GetEntities()[count-1].GetTitle(); got != "PILOT" {
		t.Fatalf("snapshot title = %q", got)
	}
}

func TestSaleProtocolRoundTrip(t *testing.T) {
	request, err := MarshalSellCargo()
	if err != nil {
		t.Fatal(err)
	}
	message, err := UnmarshalClient(request)
	if err != nil || !message.SellCargo {
		t.Fatalf("sale request = %+v, err = %v", message, err)
	}
	response, err := MarshalSaleResult(true, "", "operation-1", 7, 17, 27)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := UnmarshalServer(response)
	if err != nil {
		t.Fatal(err)
	}
	result := envelope.GetSaleResult()
	if result == nil || !result.Accepted || result.OperationId != "operation-1" || result.CreditsEarned != 7 || result.Credits != 17 || result.LifetimeScore != 27 {
		t.Fatalf("sale response = %+v", result)
	}
}
