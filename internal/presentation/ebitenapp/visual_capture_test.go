package ebitenapp

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	gameclient "github.com/ignoxx/spaceminer/internal/client"
	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/session"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

var capturePlaytestPanelsRan bool

func TestMain(m *testing.M) {
	if output := os.Getenv("SPACEMINER_CAPTURE_UI"); output != "" {
		capturePlaytestPanelsRan = true
		if err := runPlaytestPanelCapture(output); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	os.Exit(m.Run())
}

// TestCapturePlaytestPanels is an opt-in visual regression aid for the panels
// most susceptible to text scaling and overflow mistakes. It intentionally
// writes nothing during the regular test suite.
func TestCapturePlaytestPanels(t *testing.T) {
	if capturePlaytestPanelsRan {
		t.Skip("capture completed from TestMain on the macOS main thread")
	}
	output := os.Getenv("SPACEMINER_CAPTURE_UI")
	if output == "" {
		t.Skip("set SPACEMINER_CAPTURE_UI to an output directory")
	}
	t.Fatal("capture should be started from TestMain")
}

func runPlaytestPanelCapture(output string) error {
	if err := os.MkdirAll(output, 0o755); err != nil {
		return err
	}

	p := uiPalette{
		space: color.RGBA{R: 4, G: 9, B: 20, A: 255}, cyan: color.RGBA{R: 72, G: 224, B: 226, A: 255},
		cyanSoft: color.RGBA{R: 31, G: 101, B: 119, A: 190}, amber: color.RGBA{R: 255, G: 183, B: 77, A: 255}, danger: color.RGBA{R: 255, G: 76, B: 67, A: 255}, cargo: color.RGBA{R: 255, G: 151, B: 49, A: 255}, magenta: color.RGBA{R: 222, G: 117, B: 244, A: 255},
		panel: color.RGBA{R: 9, G: 24, B: 43, A: 255}, text: color.RGBA{R: 224, G: 242, B: 246, A: 255}, muted: color.RGBA{R: 125, G: 158, B: 173, A: 255},
	}
	ships := []session.ShipDefinition{
		{ID: "prototype_deep_miner", Name: "Prototype Deep Miner", Role: "deep-space mining", Description: "Specialist for long hazardous expeditions", Visual: "images/ships/starter.png", Speed: 100, CargoCapacity: 60, MaxHull: 120, BatteryCapacity: 150, EnergyRegeneration: 8, MiningSpeed: 7, MiningRange: 150, DrillStrength: 30, RadiationResistance: 3, CreditCost: 4000},
		{ID: "prototype_hauler", Name: "Prototype Hauler", Role: "heavy cargo platform", Description: "A durable hauler built for long returns with a full hold", Visual: "images/ships/starter.png", Speed: 80, CargoCapacity: 100, MaxHull: 170, RadiationResistance: 5, CreditCost: 7000, InsuranceMode: "single", InsurancePricePercent: .1},
		{ID: "prototype_scout", Name: "Prototype Scout", Role: "rapid survey craft", Description: "Fast and light for charting the edge of known space", Visual: "images/ships/starter.png", Speed: 190, CargoCapacity: 28, MaxHull: 65},
		{ID: "starter", Name: "Prototype Starter", Role: "balanced miner", Description: "A dependable first ship for nearby expeditions", Visual: "images/ships/starter.png", Speed: 105, CargoCapacity: 40, MaxHull: 90},
	}
	achievements := []session.AchievementDefinition{{ID: "first", Name: "Prototype First Haul"}, {ID: "collector", Name: "Prototype Collector"}, {ID: "earner", Name: "Prototype Earner"}, {ID: "fleet", Name: "Prototype Fleet"}, {ID: "regular", Name: "Prototype Regular"}}
	progress := []*spaceminerpb.AchievementProgress{{AchievementId: "first", Earned: true}, {AchievementId: "collector", Current: 2, Threshold: 5}, {AchievementId: "earner", Earned: true}, {AchievementId: "fleet", Earned: true}, {AchievementId: "regular", Earned: true}}
	stats := &spaceminerpb.AccountStatistics{Expeditions: 13, Distance: 37483, FurthestPoint: 1901, CargoUnits: 144, LargestCargoHaul: 48}
	g := &game{
		settings: DefaultSettings(), assets: newAssetRuntime(filepath.Join("..", "..", "..", "assets")),
		content:           sessionContent{world: session.WorldDefinition{StationName: "Central Station"}, ships: ships, resources: []session.ResourceDefinition{{ID: "ferrite", Name: "Prototype Ferrite", CreditValue: 12}, {ID: "prismite", Name: "Prototype Prismite", CreditValue: 34}}, achievements: achievements},
		station:           &spaceminerpb.StationState{Docked: true, Credits: 274, LifetimeScore: 434, SelectedShipId: "prototype_hauler", DiscoveryIds: []string{"ferrite", "prismite"}, Titles: []string{"Prototype Earner", "Prototype Fleetkeeper", "Prototype Prospector", "Prototype Regular"}, Statistics: stats, AchievementProgress: progress, OwnedShips: []*spaceminerpb.OwnedShip{{ShipId: "starter", Usable: true, Statistics: stats}, {ShipId: "prototype_scout", Usable: true, Statistics: stats}, {ShipId: "prototype_hauler", Usable: true, Statistics: stats}}},
		expeditionSummary: &spaceminerpb.ExpeditionSummary{ExpeditionNumber: 13, ShipId: "prototype_hauler", DurationMillis: 58000, Distance: 3385, FurthestPoint: 1611, Credits: 274, LifetimeScore: 434, CargoCreditValue: 708, AccountStatistics: stats, ShipStatistics: stats, AchievementProgress: progress, DiscoveryIds: []string{"ferrite", "prismite"}, NewDiscoveryIds: []string{"prismite"}, Cargo: []*spaceminerpb.CargoItem{{ResourceId: "ferrite", Quantity: 42}, {ResourceId: "prismite", Quantity: 6}}},
		profile:           &spaceminerpb.PublicProfile{DisplayName: "local-player", CurrentShipId: "prototype_hauler", Title: "Prototype Prospector", LatestAchievementId: "regular", LifetimeScore: 434, ShipsCollected: 3, DiscoveriesCollected: 2, FurthestExpedition: 1901, LargestCargoHaul: 48},
		credits:           486,
		currentShipID:     "prototype_hauler",
		mining:            &spaceminerpb.PlayerMiningState{Hull: 73, MaxHull: 100, Energy: 82, MaxEnergy: 100, RadiationExposure: 3, TargetAsteroidId: "capture-asteroid", MiningIntent: true},
		cargo:             &spaceminerpb.CargoUpdate{Used: 48, Capacity: 60, Items: []*spaceminerpb.CargoItem{{ResourceId: "ferrite", Quantity: 42}, {ResourceId: "prismite", Quantity: 6}}},
		asteroids: map[string]asteroidView{
			"capture-asteroid": {
				state:      &spaceminerpb.AsteroidState{AsteroidId: "capture-asteroid", Position: &spaceminerpb.QuantizedPoint{X: 120, Y: -80}, RemainingHp: 30, MaxHp: 70},
				receivedAt: time.Unix(1, 0),
			},
		},
	}
	now := time.Unix(1, 0)
	g.content.world = session.WorldDefinition{StationName: "Central Station", StationVisual: "images/stations/central.png", StationX: 0, StationY: 0, SafeZoneRadius: 500}
	g.content.asteroidFamilies = map[string]string{"crystal": "Crystal Cluster"}
	g.content.asteroidVisuals = map[string]string{"crystal": "images/asteroids/asteroid_001.png"}
	g.station.Docked = false
	g.session = &gameclient.GameSession{Initial: session.InitialState{Identity: session.Identity{DisplayName: "local-player"}, World: session.WorldSnapshot{PlayerShipID: "ship:local"}}}
	g.session.AcknowledgeRecovery()
	g.playerShipID = "ship:local"
	g.flights = map[string]*gameclient.Flight{"ship:local": {State: movement.State{Position: movement.Point{}, Destination: movement.Point{}, Speed: 105, UpdatedAt: now}}}
	g.asteroids["capture-asteroid"].state.Position = &spaceminerpb.QuantizedPoint{X: int32(280 * movement.UnitsPerWireUnit), Y: int32(-60 * movement.UnitsPerWireUnit)}
	g.asteroids["capture-asteroid"].state.FamilyId = "crystal"
	g.personalMap = exploration.Map{
		Tiles: map[exploration.Tile]struct{}{
			{X: -3, Y: -2}: {}, {X: -2, Y: -2}: {}, {X: -1, Y: -2}: {}, {X: 0, Y: -2}: {}, {X: 1, Y: -2}: {},
			{X: -3, Y: -1}: {}, {X: -2, Y: -1}: {}, {X: -1, Y: -1}: {}, {X: 0, Y: -1}: {}, {X: 1, Y: -1}: {}, {X: 2, Y: -1}: {},
			{X: -2, Y: 0}: {}, {X: -1, Y: 0}: {}, {X: 0, Y: 0}: {}, {X: 1, Y: 0}: {}, {X: 2, Y: 0}: {},
			{X: -1, Y: 1}: {}, {X: 0, Y: 1}: {}, {X: 1, Y: 1}: {}, {X: 2, Y: 1}: {},
		},
		Biomes: map[string]struct{}{"eventide_halo": {}, "crystal_reach": {}, "ember_expanse": {}},
		Destinations: map[string]exploration.SavedCoordinate{
			"ember":  {ID: "ember", Label: "Ember Drift", Point: movement.Point{X: 850, Y: 420}},
			"quiet":  {ID: "quiet", Label: "Quiet Expanse", Point: movement.Point{X: -900, Y: -650}},
			"vesper": {ID: "vesper", Label: "Vesper Shelf", Point: movement.Point{X: 320, Y: 980}},
		},
		Markers: map[string]exploration.SavedCoordinate{
			"ferric": {ID: "ferric", Label: "Rich ferric pocket", Point: movement.Point{X: -340, Y: 180}},
			"debris": {ID: "debris", Label: "Debris field", Point: movement.Point{X: 640, Y: -540}},
		},
	}
	g.content.biomes = []session.BiomeDefinition{{ID: "eventide_halo", Name: "Eventide Halo"}, {ID: "crystal_reach", Name: "Crystal Reach"}, {ID: "ember_expanse", Name: "Ember Expanse"}}
	g.leaderboardCategory = "lifetime_score"
	g.leaderboard = &spaceminerpb.Leaderboard{Category: "lifetime_score", Ranks: []*spaceminerpb.LeaderboardRank{{Rank: 41, DisplayName: "Mara", Value: 206400}, {Rank: 42, DisplayName: "local-player", Value: 184220, IsRequester: true}, {Rank: 43, DisplayName: "Ivo", Value: 181950}}}
	activeFontRuntime = g.assets.fonts
	const captureWidth, captureHeight = 1920, 1080
	g.width, g.height = captureWidth, captureHeight
	stationRect := layoutFor(captureWidth, captureHeight, 1).Station
	resetIntegrated := func() {
		g.settings = DefaultSettings()
		g.worldMapOpen, g.settingsOpen, g.stationOpen, g.returnSummaryOpen = false, false, false, false
		g.profileOpen, g.controlsOpen, g.deathNoticeOpen = false, false, false
		g.station.Docked, g.stationTab = false, 0
		g.saleResult, g.salePending = nil, false
		g.chat, g.chatExpanded, g.chatTyping, g.chatInput = nil, false, false, ""
		g.notifications, g.worldPopups = nil, nil
		g.biomeIntro, g.debugLegacyRadar, g.miningFeedback = biomeIntroState{}, false, false
		g.rebindingAction, g.bindingFeedback = "", ""
		g.stationHangarScrollStart, g.stationHangarScrollGrabY = 0, 0
		g.stationHangarScrollReady, g.stationHangarScrollDrag = false, false
		g.diagnosticsSlider = false
		g.galleryMotion = nil
		g.mining.TargetAsteroidId = "capture-asteroid"
		g.mining.MiningActive, g.mining.MiningIntent = false, false
		g.mining.Hull, g.mining.RadiationExposure = 73, 3
		g.travel = gameclient.TravelPresentation{}
		g.session.AcknowledgeRecovery()
	}
	captures := []struct {
		name string
		draw func(*ebiten.Image)
	}{{"flight", func(screen *ebiten.Image) {
		target := g.mining.TargetAsteroidId
		g.mining.TargetAsteroidId = ""
		g.drawInterface(screen, p, now, movement.Point{}, session.BiomeDefinition{ID: "eventide_halo", Name: "Eventide Halo"})
		g.mining.TargetAsteroidId = target
	}}, {"flight-mining", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.mining.MiningActive, g.mining.MiningIntent = true, true
		g.drawInterface(screen, p, now, movement.Point{}, session.BiomeDefinition{ID: "eventide_halo", Name: "Eventide Halo"})
	}}, {"flight-danger", func(screen *ebiten.Image) {
		g.mining.MiningActive, g.mining.MiningIntent = false, false
		g.mining.Hull, g.mining.RadiationExposure = 14, 7
		g.drawInterface(screen, p, now, movement.Point{}, session.BiomeDefinition{ID: "eventide_halo", Name: "Eventide Halo"})
	}}, {"flight-large-text", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.settings.TextScale = 1.5
		g.mining.MiningActive, g.mining.MiningIntent = true, true
		g.mining.Hull, g.mining.RadiationExposure = 73, 3
		g.drawInterface(screen, p, now, movement.Point{}, session.BiomeDefinition{ID: "eventide_halo", Name: "Eventide Halo"})
	}}, {"settings", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.galleryMotion = nil
		g.drawConnectedGallerySettings(screen, layoutFor(captureWidth, captureHeight, 1).Map)
	}}, {"controls", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.drawConnectedGalleryControls(screen, layoutFor(captureWidth, captureHeight, 1).Controls)
	}}, {"controls-large-text", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.settings.TextScale = 1.5
		g.drawConnectedGalleryControls(screen, layoutFor(captureWidth, captureHeight, 1).Controls)
	}}, {"map", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.resetWorldMapView()
		g.drawWorldMap(screen, layoutFor(captureWidth, captureHeight, 1).Map, p, movement.Point{})
	}}, {"map-large-text", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.settings.TextScale = 1.5
		g.resetWorldMapView()
		g.drawWorldMap(screen, layoutFor(captureWidth, captureHeight, 1).Map, p, movement.Point{})
	}}, {"sell-cargo", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.saleResult = nil
		g.drawReturnSummary(screen, stationRect, p)
	}}, {"sell-cargo-large-text", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.settings.TextScale = 1.5
		g.saleResult = nil
		g.drawReturnSummary(screen, stationRect, p)
	}}, {"sell-cargo-many-items-large-text", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.settings.TextScale = 1.5
		g.saleResult = nil
		resources, cargo := g.content.resources, g.cargo
		names := []string{"Ferrite", "Prismite", "Cobalt Glass", "Asterite", "Vesper Quartz", "Halo Crystal", "Ember Ore", "Quietstone", "Solar Nickel", "Void Copper", "Rime Silver", "Dusk Iridium", "Aurora Salt", "Comet Carbon", "Pale Osmium", "Deep Titanium", "Lumen Dust", "Orbit Gold"}
		g.content.resources = make([]session.ResourceDefinition, len(names))
		g.cargo = &spaceminerpb.CargoUpdate{Capacity: 180}
		for i, name := range names {
			id := fmt.Sprintf("stress-%02d", i)
			g.content.resources[i] = session.ResourceDefinition{ID: id, Name: name, CreditValue: uint32(8 + i)}
			g.cargo.Items = append(g.cargo.Items, &spaceminerpb.CargoItem{ResourceId: id, Quantity: uint32(i + 1)})
		}
		g.drawReturnSummary(screen, stationRect, p)
		g.content.resources, g.cargo = resources, cargo
	}}, {"sale-summary", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.saleResult = &spaceminerpb.SaleResult{Accepted: true, CreditsEarned: 708, Credits: 982, LifetimeScore: 1142}
		g.drawReturnSummary(screen, stationRect, p)
	}}, {"sale-summary-large-text", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.settings.TextScale = 1.5
		g.saleResult = &spaceminerpb.SaleResult{Accepted: true, CreditsEarned: 708, Credits: 982, LifetimeScore: 1142}
		g.drawReturnSummary(screen, stationRect, p)
	}}, {"hangar", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.saleResult = nil
		g.stationTab = 0
		g.drawStation(screen, stationRect, p)
	}}, {"hangar-large-text", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.settings.TextScale = 1.5
		g.stationTab = 0
		g.drawStation(screen, stationRect, p)
	}}, {"station-profile", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.stationTab = 1
		g.drawStation(screen, stationRect, p)
	}}, {"station-profile-large-text", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.settings.TextScale = 1.5
		g.stationTab = 1
		g.drawStation(screen, stationRect, p)
	}}, {"leaderboards", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.stationTab = 2
		g.drawStation(screen, stationRect, p)
	}}, {"leaderboards-large-text", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.settings.TextScale = 1.5
		g.stationTab = 2
		g.drawStation(screen, stationRect, p)
	}}, {"profile", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.drawProfileOverlay(screen, layoutFor(captureWidth, captureHeight, 1).Profile, p)
	}}, {"profile-large-text", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.settings.TextScale = 1.5
		g.drawProfileOverlay(screen, layoutFor(captureWidth, captureHeight, 1).Profile, p)
	}}, {"death-recovery", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.deathNotice = &spaceminerpb.DeathNotice{ShipId: "prototype_hauler", Recovered: true, CargoLost: true, RecoveryHull: 170, RecoveryEnergy: 150, ShipExpeditions: 13, ShipDistance: 37483, ShipCargoUnits: 144}
		g.drawConnectedGalleryDeath(screen, p)
	}}, {"death-recovery-large-text", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.settings.TextScale = 1.5
		g.drawConnectedGalleryDeath(screen, p)
	}}, {"sync-recovery", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.drawConnectedGalleryRecovery(screen)
	}}, {"sync-recovery-large-text", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.settings.TextScale = 1.5
		g.drawConnectedGalleryRecovery(screen)
	}}, {"notifications", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.notifications = []notification{{Kind: notificationDiscovery, Message: "Prototype Prismite entered the collection", At: now}, {Kind: notificationAchievement, Message: "Prototype First Haul", At: now}, {Kind: notificationCargo, Message: "Cargo hold is full", At: now}}
		g.drawNotifications(screen, layoutFor(captureWidth, captureHeight, 1).Notifications, p, now)
	}}, {"notifications-large-text", func(screen *ebiten.Image) {
		g.settings = DefaultSettings()
		g.settings.TextScale = 1.5
		g.drawNotifications(screen, layoutFor(captureWidth, captureHeight, 1).Notifications, p, now)
	}}, {"client-flight-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		stationX := g.content.world.StationX
		g.content.world.StationX = -3000
		g.Draw(screen)
		g.content.world.StationX = stationX
	}}, {"client-station-indicator-right-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		stationX, stationY := g.content.world.StationX, g.content.world.StationY
		g.content.world.StationX, g.content.world.StationY = 5000, -1200
		g.Draw(screen)
		g.content.world.StationX, g.content.world.StationY = stationX, stationY
	}}, {"client-station-indicator-crowded-edge-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		stationX, stationY := g.content.world.StationX, g.content.world.StationY
		g.content.world.StationX, g.content.world.StationY = -7500, 5000
		g.chatExpanded = true
		g.chat = []*spaceminerpb.ChatMessage{{DisplayName: "Mara", Text: "Station lane is clear."}, {DisplayName: "Ivo", Text: "Returning with a full hold."}}
		g.Draw(screen)
		g.content.world.StationX, g.content.world.StationY = stationX, stationY
	}}, {"client-station-indicator-diagnostics-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		stationX, stationY := g.content.world.StationX, g.content.world.StationY
		g.content.world.StationX, g.content.world.StationY = 5000, 0
		g.settings.Diagnostics = true
		g.Draw(screen)
		g.content.world.StationX, g.content.world.StationY = stationX, stationY
	}}, {"client-station-indicator-returning-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		stationX, stationY := g.content.world.StationX, g.content.world.StationY
		g.content.world.StationX, g.content.world.StationY = 5000, -3500
		station := g.stationPoint()
		g.travel.OrdinaryDestination = &station
		g.Draw(screen)
		g.content.world.StationX, g.content.world.StationY = stationX, stationY
	}}, {"client-world-labels-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		stationX := g.content.world.StationX
		g.content.world.StationX = -3000
		g.settings.ShowOwnShipLabel = true
		titles := g.shipTitles
		selectedTitle := g.station.SelectedTitle
		g.shipTitles = map[string]string{"ship:local": "Prototype Prospector"}
		g.station.SelectedTitle = "Prototype Prospector"
		g.mining.TargetAsteroidId = ""
		g.Draw(screen)
		g.shipTitles = titles
		g.station.SelectedTitle = selectedTitle
		g.content.world.StationX = stationX
	}}, {"client-missing-asset-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		visual := g.content.asteroidVisuals["crystal"]
		g.content.asteroidVisuals["crystal"] = "images/asteroids/does-not-exist.png"
		g.mining.TargetAsteroidId = ""
		g.Draw(screen)
		g.content.asteroidVisuals["crystal"] = visual
	}}, {"client-station-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		g.station.Docked, g.stationOpen, g.stationTab = true, true, 0
		g.mining.TargetAsteroidId = ""
		g.Draw(screen)
	}}, {"client-station-hangar-scrolled-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		originalShips := g.content.ships
		originalIndex, originalCursor := g.stationShipIndex, g.stationShipCursorID
		g.content.ships = append(append([]session.ShipDefinition(nil), originalShips...),
			session.ShipDefinition{ID: "capture-citadel", Name: "Citadel Barge", Role: "armored cargo platform", Description: "A slow and heavily protected industrial carrier", Visual: "images/ships/starter.png", Speed: 62, CargoCapacity: 120, MaxHull: 220, BatteryCapacity: 180, MiningSpeed: 5, RadiationResistance: 8, CreditCost: 12000},
			session.ShipDefinition{ID: "capture-ember", Name: "Ember Cutter", Role: "hazard-zone miner", Description: "Built to work through punishing thermal and radiation fields", Visual: "images/ships/starter.png", Speed: 122, CargoCapacity: 54, MaxHull: 110, BatteryCapacity: 160, MiningSpeed: 8, RadiationResistance: 9, CreditCost: 9400},
			session.ShipDefinition{ID: "capture-freight", Name: "Freight Mule", Role: "bulk hauler", Description: "Carries oversized manifests back from established routes", Visual: "images/ships/starter.png", Speed: 74, CargoCapacity: 150, MaxHull: 150, BatteryCapacity: 130, MiningSpeed: 4, RadiationResistance: 4, CreditCost: 10500},
			session.ShipDefinition{ID: "capture-horizon", Name: "Horizon Survey", Role: "long-range explorer", Description: "Efficient systems extend expeditions beyond mapped space", Visual: "images/ships/starter.png", Speed: 154, CargoCapacity: 44, MaxHull: 82, BatteryCapacity: 220, MiningSpeed: 6, RadiationResistance: 6, CreditCost: 8600},
			session.ShipDefinition{ID: "capture-ion", Name: "Ion Runner", Role: "interceptor miner", Description: "Trades storage for exceptional transit speed", Visual: "images/ships/starter.png", Speed: 238, CargoCapacity: 24, MaxHull: 58, BatteryCapacity: 145, MiningSpeed: 6, RadiationResistance: 2, CreditCost: 7800},
			session.ShipDefinition{ID: "capture-void", Name: "Void Lance", Role: "deep-space specialist", Description: "A focused mining platform for remote high-value targets", Visual: "images/ships/starter.png", Speed: 136, CargoCapacity: 68, MaxHull: 98, BatteryCapacity: 240, MiningSpeed: 10, RadiationResistance: 7, CreditCost: 14000},
		)
		sorted := sortedHangarShips(g.content.ships)
		g.stationShipIndex, g.stationShipCursorID = 8, sorted[8].ID
		g.stationHangarScrollReady = false
		g.station.Docked, g.stationOpen, g.stationTab = true, true, 0
		g.mining.TargetAsteroidId = ""
		g.Draw(screen)
		g.content.ships = originalShips
		g.stationShipIndex, g.stationShipCursorID = originalIndex, originalCursor
	}}, {"client-map-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		g.worldMapOpen = true
		g.resetWorldMapView()
		g.Draw(screen)
	}}, {"client-settings-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		g.settingsOpen = true
		g.Draw(screen)
	}}, {"client-settings-toggle-transition-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		g.settingsOpen = true
		g.galleryMotion = map[string]galleryMotionValue{"settings-toggle:background": {value: .46, updated: time.Now()}}
		g.Draw(screen)
	}}, {"client-settings-volume-zero-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		g.settingsOpen = true
		g.settings.MasterVolume = 0
		g.Draw(screen)
	}}, {"client-settings-rebinding-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		g.settingsOpen = true
		g.rebindingAction = "world_map"
		g.bindingFeedback = "Press a unique key for personal map"
		g.Draw(screen)
	}}, {"client-controls-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		g.controlsOpen = true
		g.Draw(screen)
	}}, {"client-profile-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		g.profileOpen = true
		g.Draw(screen)
	}}, {"client-station-profile-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		g.station.Docked, g.stationOpen, g.stationTab = true, true, 1
		g.Draw(screen)
	}}, {"client-leaderboards-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		g.station.Docked, g.stationOpen, g.stationTab = true, true, 2
		g.Draw(screen)
	}}, {"client-sell-cargo-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		g.station.Docked, g.returnSummaryOpen = true, true
		g.Draw(screen)
	}}, {"client-sale-summary-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		g.station.Docked, g.returnSummaryOpen = true, true
		g.saleResult = &spaceminerpb.SaleResult{Accepted: true, CreditsEarned: 708, Credits: 982, LifetimeScore: 1142}
		g.Draw(screen)
	}}, {"client-death-recovery-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		g.deathNoticeOpen = true
		g.deathNotice = &spaceminerpb.DeathNotice{ShipId: "prototype_hauler", Recovered: true, CargoLost: true, RecoveryHull: 170, RecoveryEnergy: 150, ShipExpeditions: 13, ShipDistance: 37483, ShipCargoUnits: 144}
		g.Draw(screen)
	}}, {"client-sync-recovery-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		sessionReady := g.session
		g.session = &gameclient.GameSession{Initial: sessionReady.Initial}
		g.Draw(screen)
		g.session = sessionReady
	}}, {"client-chat-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		g.chatExpanded, g.chatTyping, g.chatInput = true, true, "Found a rich prismite field"
		g.chat = []*spaceminerpb.ChatMessage{{DisplayName: "Mara", Text: "The Eventide route is clear."}, {DisplayName: "local-player", Text: "Heading back with a full hold."}, {DisplayName: "Ivo", Text: "Nice haul."}}
		g.Draw(screen)
	}}, {"client-chat-large-text-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		g.settings.TextScale = 1.5
		g.chatExpanded, g.chatTyping, g.chatInput = true, true, "Found a rich prismite field"
		g.chat = []*spaceminerpb.ChatMessage{{DisplayName: "Mara", Text: "The Eventide route is clear."}, {DisplayName: "local-player", Text: "Heading back with a full hold."}, {DisplayName: "Ivo", Text: "Nice haul."}}
		g.Draw(screen)
	}}, {"client-local-scan-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		g.debugLegacyRadar = true
		g.Draw(screen)
	}}, {"client-local-scan-large-text-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		g.settings.TextScale = 1.5
		g.debugLegacyRadar = true
		g.Draw(screen)
	}}, {"client-diagnostics-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		g.settings.Diagnostics = true
		g.frame = frameStats{FPS: 60, Update: 2*time.Millisecond + 140*time.Microsecond, Draw: 4*time.Millisecond + 720*time.Microsecond}
		g.render = renderFrameStats{TotalObjects: 18, DrawnObjects: 12, ActiveEffects: 3, World: 3*time.Millisecond + 180*time.Microsecond, Effects: 870 * time.Microsecond, UI: 640 * time.Microsecond}
		g.currentBiomeID = "eventide_halo"
		g.worldTransition = backgroundTransition{ftlIntensity: .18, flow: .62}
		g.Draw(screen)
	}}, {"client-diagnostics-large-text-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		g.settings.Diagnostics = true
		g.settings.TextScale = 1.5
		g.frame = frameStats{FPS: 60, Update: 2*time.Millisecond + 140*time.Microsecond, Draw: 4*time.Millisecond + 720*time.Microsecond}
		g.render = renderFrameStats{TotalObjects: 18, DrawnObjects: 12, ActiveEffects: 3, World: 3*time.Millisecond + 180*time.Microsecond, Effects: 870 * time.Microsecond, UI: 640 * time.Microsecond}
		g.currentBiomeID = "eventide_halo"
		g.worldTransition = backgroundTransition{ftlIntensity: .18, flow: .62}
		g.Draw(screen)
	}}, {"client-notifications-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		drawnAt := time.Now()
		g.notifications = []notification{{Kind: notificationDiscovery, Message: "Prototype Prismite entered the collection", At: drawnAt}, {Kind: notificationAchievement, Message: "Prototype First Haul", At: drawnAt}, {Kind: notificationCargo, Message: "Cargo hold is full", At: drawnAt}}
		g.Draw(screen)
	}}, {"client-biome-intro-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		biomes := g.content.biomes
		g.content.biomes = []session.BiomeDefinition{{ID: "eventide_halo", Name: "Eventide Halo", ExplorationSignificance: "frontier mineral belt", Radiation: 3, MinDistance: 0, MaxDistance: 10000, ArcDegrees: 360, AsteroidFamilies: []session.AsteroidFamilyWeight{{FamilyID: "crystal", Weight: 1}}}}
		g.biomeIntro = biomeIntroState{ID: "eventide_halo", StartedAt: time.Now().Add(-time.Second)}
		g.Draw(screen)
		g.content.biomes = biomes
	}}, {"client-world-feedback-integrated", func(screen *ebiten.Image) {
		resetIntegrated()
		drawnAt := time.Now()
		g.miningFeedback = true
		g.worldPopups = []worldPopup{{asteroidID: "capture-asteroid", kind: worldPopupLoot, text: "+6 PRISMITE", clr: galleryTheme.Warning, born: drawnAt.Add(-450 * time.Millisecond)}, {asteroidID: "capture-asteroid", kind: worldPopupStatus, text: "CARGO FULL", clr: galleryTheme.Danger, born: drawnAt.Add(-600 * time.Millisecond)}}
		g.Draw(screen)
	}}}
	if only := os.Getenv("SPACEMINER_CAPTURE_UI_SCREEN"); only != "" {
		for _, capture := range captures {
			if capture.name == only {
				captures = captures[:1]
				captures[0] = capture
				break
			}
		}
	}
	runner := &captureRunner{width: captureWidth, height: captureHeight, output: output, captures: captures}
	ebiten.SetWindowSize(runner.width, runner.height)
	if err := ebiten.RunGame(runner); err != nil && err != ebiten.Termination {
		return err
	}
	if runner.err != nil {
		return runner.err
	}
	return nil
}

type captureRunner struct {
	width, height int
	output        string
	captures      []struct {
		name string
		draw func(*ebiten.Image)
	}
	index int
	warm  bool
	done  bool
	err   error
}

func (r *captureRunner) Update() error {
	if r.done {
		return ebiten.Termination
	}
	return nil
}

func (r *captureRunner) Draw(screen *ebiten.Image) {
	if r.done || r.err != nil {
		return
	}
	capture := r.captures[r.index]
	screen.Clear()
	screen.Fill(galleryTheme.Canvas)
	capture.draw(screen)
	// Render every state once before reading pixels. Ebitengine uploads newly
	// created text and asset images lazily; capturing that first frame can leave
	// otherwise valid surfaces or labels absent from a multi-screen audit.
	if !r.warm {
		r.warm = true
		return
	}
	pixels := image.NewRGBA(image.Rect(0, 0, r.width, r.height))
	screen.ReadPixels(pixels.Pix)
	file, err := os.Create(filepath.Join(r.output, capture.name+".png"))
	if err == nil {
		err = png.Encode(file, pixels)
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
	}
	if err != nil {
		r.err, r.done = err, true
		return
	}
	r.index++
	r.warm = false
	r.done = r.index == len(r.captures)
}

func (r *captureRunner) Layout(_, _ int) (int, int) { return r.width, r.height }
