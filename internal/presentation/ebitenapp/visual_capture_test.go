package ebitenapp

import (
	"fmt"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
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
		cyanSoft: color.RGBA{R: 31, G: 101, B: 119, A: 190}, amber: color.RGBA{R: 255, G: 183, B: 77, A: 255}, cargo: color.RGBA{R: 255, G: 151, B: 49, A: 255}, magenta: color.RGBA{R: 222, G: 117, B: 244, A: 255},
		panel: color.RGBA{R: 9, G: 24, B: 43, A: 255}, text: color.RGBA{R: 224, G: 242, B: 246, A: 255}, muted: color.RGBA{R: 125, G: 158, B: 173, A: 255},
	}
	ships := []session.ShipDefinition{
		{ID: "prototype_deep_miner", Name: "Prototype Deep Miner", Role: "deep-space mining", Description: "Specialist for long hazardous expeditions", Visual: "images/ships/starter.png", Speed: 100, CargoCapacity: 60, MaxHull: 120, BatteryCapacity: 150, EnergyRegeneration: 8, MiningSpeed: 7, MiningRange: 150, DrillStrength: 30, RadiationResistance: 3, CreditCost: 4000},
		{ID: "prototype_hauler", Name: "Prototype Hauler", Visual: "images/ships/starter.png", Speed: 80, CargoCapacity: 100, MaxHull: 170},
		{ID: "prototype_scout", Name: "Prototype Scout", Visual: "images/ships/starter.png", Speed: 190, CargoCapacity: 28, MaxHull: 65},
		{ID: "starter", Name: "Prototype Starter", Visual: "images/ships/starter.png", Speed: 105, CargoCapacity: 40, MaxHull: 90},
	}
	achievements := []session.AchievementDefinition{{ID: "first", Name: "Prototype First Haul"}, {ID: "collector", Name: "Prototype Collector"}, {ID: "earner", Name: "Prototype Earner"}, {ID: "fleet", Name: "Prototype Fleet"}, {ID: "regular", Name: "Prototype Regular"}}
	progress := []*spaceminerpb.AchievementProgress{{AchievementId: "first", Earned: true}, {AchievementId: "collector", Current: 2, Threshold: 5}, {AchievementId: "earner", Earned: true}, {AchievementId: "fleet", Earned: true}, {AchievementId: "regular", Earned: true}}
	stats := &spaceminerpb.AccountStatistics{Expeditions: 13, Distance: 37483, FurthestPoint: 1901, CargoUnits: 144, LargestCargoHaul: 48}
	g := &game{
		settings: DefaultSettings(), assets: newAssetRuntime(filepath.Join("..", "..", "..", "assets")),
		content:           sessionContent{world: session.WorldDefinition{StationName: "Central Station"}, ships: ships, resources: []session.ResourceDefinition{{ID: "ferrite", Name: "Prototype Ferrite"}, {ID: "prismite", Name: "Prototype Prismite"}}, achievements: achievements},
		station:           &spaceminerpb.StationState{Docked: true, Credits: 274, LifetimeScore: 434, SelectedShipId: "prototype_hauler", DiscoveryIds: []string{"ferrite", "prismite"}, Titles: []string{"Prototype Earner", "Prototype Fleetkeeper", "Prototype Prospector", "Prototype Regular"}, Statistics: stats, AchievementProgress: progress, OwnedShips: []*spaceminerpb.OwnedShip{{ShipId: "starter", Usable: true, Statistics: stats}, {ShipId: "prototype_scout", Usable: true, Statistics: stats}, {ShipId: "prototype_hauler", Usable: true, Statistics: stats}}},
		expeditionSummary: &spaceminerpb.ExpeditionSummary{ExpeditionNumber: 13, ShipId: "prototype_hauler", DurationMillis: 58000, Distance: 3385, FurthestPoint: 1611, Credits: 274, LifetimeScore: 434, CargoCreditValue: 66, AccountStatistics: stats, ShipStatistics: stats, AchievementProgress: progress, DiscoveryIds: []string{"ferrite", "prismite"}, Cargo: []*spaceminerpb.CargoItem{{ResourceId: "ferrite", Quantity: 42}, {ResourceId: "prismite", Quantity: 6}}},
		profile:           &spaceminerpb.PublicProfile{DisplayName: "local-player", CurrentShipId: "prototype_hauler", Title: "Prototype Prospector", LatestAchievementId: "Prototype Regular", LifetimeScore: 434, ShipsCollected: 3, DiscoveriesCollected: 2, FurthestExpedition: 1901, LargestCargoHaul: 48},
		credits:           486,
		currentShipID:     "prototype_hauler",
		mining:            &spaceminerpb.PlayerMiningState{Hull: 73, MaxHull: 100, Energy: 82, MaxEnergy: 100, RadiationExposure: 3, TargetAsteroidId: "capture-asteroid", MiningIntent: true},
		cargo:             &spaceminerpb.CargoUpdate{Used: 37, Capacity: 60},
		asteroids: map[string]asteroidView{
			"capture-asteroid": {
				state:      &spaceminerpb.AsteroidState{AsteroidId: "capture-asteroid", Position: &spaceminerpb.QuantizedPoint{X: 120, Y: -80}, RemainingHp: 30, MaxHp: 70},
				receivedAt: time.Unix(1, 0),
			},
		},
	}
	g.content.world = session.WorldDefinition{StationName: "Central Station", StationX: 0, StationY: 0, SafeZoneRadius: 500}
	g.station.Docked = false
	activeFontRuntime = g.assets.fonts
	stationRect := rectangle{width: 1120 * .72, height: 780 * .72}
	captures := []struct {
		name string
		draw func(*ebiten.Image)
	}{{"flight-console", func(screen *ebiten.Image) {
		g.width, g.height = int(stationRect.width), int(stationRect.height)
		g.drawInterface(screen, p, time.Unix(1, 0), movement.Point{}, session.BiomeDefinition{ID: "eventide_halo", Name: "Eventide Halo"})
	}}, {"flight-console-pulse", func(screen *ebiten.Image) {
		g.width, g.height = int(stationRect.width), int(stationRect.height)
		g.settings = DefaultSettings()
		g.effectTime = .28
		g.flightMetricPulses = [4]flightMetricPulse{
			{lastFraction: .73, displayFraction: .73, lastFrameAt: .28, startedAt: 0, pulseActive: true, initialized: true, direction: 1},
			{lastFraction: .82, displayFraction: .82, lastFrameAt: .28, startedAt: 0, pulseActive: true, initialized: true, direction: 1},
			{lastFraction: 1, displayFraction: 1, lastFrameAt: .28, startedAt: 0, pulseActive: true, initialized: true, direction: -1},
			{lastFraction: 37.0 / 60.0, displayFraction: 37.0 / 60.0, lastFrameAt: .28, startedAt: 0, pulseActive: true, initialized: true, direction: 1},
		}
		g.drawInterface(screen, p, time.Unix(1, 0), movement.Point{}, session.BiomeDefinition{ID: "eventide_halo", Name: "Eventide Halo"})
	}}, {"flight-console-loot", func(screen *ebiten.Image) {
		g.width, g.height = int(stationRect.width), int(stationRect.height)
		g.lootFeedback = "LOOT  +1 FERRITE  ·  +2 PRISMITE"
		g.lootFeedbackUntil = time.Now().Add(time.Minute)
		g.drawInterface(screen, p, time.Unix(1, 0), movement.Point{}, session.BiomeDefinition{ID: "eventide_halo", Name: "Eventide Halo"})
		g.lootFeedback = ""
	}}, {"settings", func(screen *ebiten.Image) {
	}}, {"settings", func(screen *ebiten.Image) {
		g.width, g.height = int(stationRect.width), int(stationRect.height)
		g.settings = DefaultSettings()
		g.settings.UIScale, g.settings.TextScale, g.settings.MasterVolume = .85, .95, .8
		g.settingsOpen = true
		g.drawInterface(screen, p, time.Unix(1, 0), movement.Point{}, session.BiomeDefinition{ID: "eventide_halo", Name: "Eventide Halo"})
	}}, {"return", func(screen *ebiten.Image) { g.drawReturnSummary(screen, stationRect, p) }}, {"hangar", func(screen *ebiten.Image) { g.stationTab = 1; g.drawStation(screen, stationRect, p) }}, {"journal", func(screen *ebiten.Image) { g.stationTab = 2; g.drawStation(screen, stationRect, p) }}, {"profile", func(screen *ebiten.Image) {
		g.drawProfileOverlay(screen, rectangle{width: 720, height: 552}, p)
	}}}
	runner := &captureRunner{width: int(stationRect.width), height: int(stationRect.height), output: output, captures: captures}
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
	screen.Clear()
	capture := r.captures[r.index]
	capture.draw(screen)
	file, err := os.Create(filepath.Join(r.output, capture.name+".png"))
	if err == nil {
		err = png.Encode(file, screen)
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
	}
	if err != nil {
		r.err, r.done = err, true
		return
	}
	r.index++
	r.done = r.index == len(r.captures)
}

func (r *captureRunner) Layout(_, _ int) (int, int) { return r.width, r.height }
