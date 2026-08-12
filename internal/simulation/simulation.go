// Package simulation runs the authored expedition loop against production
// movement, mining, world-generation, progression, radiation, and insurance
// rules using a deterministic virtual clock.
package simulation

import (
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"slices"
	"sort"
	"time"

	gamecontent "github.com/ignoxx/spaceminer/internal/content"
	"github.com/ignoxx/spaceminer/internal/mining"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/persistence"
	"github.com/ignoxx/spaceminer/internal/progression"
	"github.com/ignoxx/spaceminer/internal/server"
	"github.com/ignoxx/spaceminer/internal/worldcells"
)

type Policy string

const (
	Cautious    Policy = "cautious"
	Greedy      Policy = "greedy"
	Explorer    Policy = "explorer"
	Selective   Policy = "selective"
	Opportunist Policy = "opportunist"
	Progression Policy = "progression"
	Reckless    Policy = "reckless"
)

var Policies = []Policy{Cautious, Greedy, Explorer, Selective, Opportunist, Progression, Reckless}

type Config struct {
	ContentRoot            string
	AssetRoot              string
	Seed                   uint64
	Step                   time.Duration
	MaxExpeditionDuration  time.Duration
	RadiationDamageScale   float64
	MiningSpeedScale       float64
	StationServiceDuration time.Duration
}

func DefaultConfig() Config {
	return Config{
		ContentRoot: "content/src", AssetRoot: "content/assets",
		Seed: 0x53504143454d494e, Step: 100 * time.Millisecond,
		MaxExpeditionDuration: 30 * time.Minute, RadiationDamageScale: 1, MiningSpeedScale: 1,
		StationServiceDuration: 15 * time.Second,
	}
}

type Engine struct {
	config       Config
	snapshot     *gamecontent.Snapshot
	public       gamecontent.Public
	ships        map[string]gamecontent.Ship
	resources    map[string]gamecontent.Resource
	achievements map[string]gamecontent.Achievement
}

func Load(config Config) (*Engine, error) {
	if config.Step <= 0 || config.MaxExpeditionDuration <= 0 || config.RadiationDamageScale <= 0 || config.MiningSpeedScale <= 0 {
		return nil, fmt.Errorf("simulation step, maximum expedition duration, and hypothesis scales must be positive")
	}
	snapshot, err := gamecontent.Load(config.ContentRoot, config.AssetRoot)
	if err != nil {
		return nil, err
	}
	public := snapshot.Public()
	engine := &Engine{
		config: config, snapshot: snapshot, public: public,
		ships: make(map[string]gamecontent.Ship), resources: make(map[string]gamecontent.Resource), achievements: make(map[string]gamecontent.Achievement),
	}
	for _, ship := range public.Ships {
		engine.ships[ship.ID] = ship
	}
	for _, resource := range public.Resources {
		engine.resources[resource.ID] = resource
	}
	for _, achievement := range public.Achievements {
		engine.achievements[achievement.ID] = achievement
	}
	return engine, nil
}

func (e *Engine) Public() gamecontent.Public { return e.public }

type Scenario struct {
	ShipID  string `json:"ship_id"`
	BiomeID string `json:"biome_id"`
	Policy  Policy `json:"policy"`
	Seed    uint64 `json:"seed"`
}

type Outcome struct {
	Scenario                 Scenario          `json:"scenario"`
	Completed                bool              `json:"completed"`
	Died                     bool              `json:"died"`
	TimedOut                 bool              `json:"timed_out"`
	GameSeconds              float64           `json:"game_seconds"`
	StationServiceSeconds    float64           `json:"station_service_seconds"`
	TotalExpeditionSeconds   float64           `json:"total_expedition_seconds"`
	TravelSeconds            float64           `json:"travel_seconds"`
	OutboundTravelSeconds    float64           `json:"outbound_travel_seconds"`
	ReturnTravelSeconds      float64           `json:"return_travel_seconds"`
	MiningSeconds            float64           `json:"mining_seconds"`
	EnergyWaitSeconds        float64           `json:"energy_wait_seconds"`
	RadiationSeconds         float64           `json:"radiation_seconds"`
	Distance                 float64           `json:"distance"`
	FurthestDistance         float64           `json:"furthest_distance"`
	HullLost                 float64           `json:"hull_lost"`
	MinimumHull              float64           `json:"minimum_hull"`
	MinimumSafetyMargin      float64           `json:"minimum_safety_margin_seconds"`
	CrossedNoReturnBoundary  bool              `json:"crossed_no_return_boundary"`
	CargoUnits               uint32            `json:"cargo_units"`
	Cargo                    map[string]uint32 `json:"cargo"`
	Extracted                map[string]uint32 `json:"extracted"`
	CreditsReturned          uint64            `json:"credits_returned"`
	DistinctDiscoveries      int               `json:"distinct_discoveries"`
	AsteroidsVisited         int               `json:"asteroids_visited"`
	AsteroidsDepleted        int               `json:"asteroids_depleted"`
	AsteroidsAbandoned       int               `json:"asteroids_abandoned"`
	ExtractionAttempts       uint32            `json:"extraction_attempts"`
	ExtractionHits           uint32            `json:"extraction_hits"`
	ExtractionMisses         uint32            `json:"extraction_misses"`
	LongestMissStreak        uint32            `json:"longest_miss_streak"`
	AsteroidHPRemoved        uint32            `json:"asteroid_hp_removed"`
	TimeToFirstResource      float64           `json:"time_to_first_resource_seconds"`
	EnergySpent              float64           `json:"energy_spent"`
	EnergyStalls             int               `json:"energy_stalls"`
	CargoFillPercent         float64           `json:"cargo_fill_percent"`
	ReturnReason             string            `json:"return_reason"`
	ReturnQuality            string            `json:"return_quality"`
	Asteroids                []AsteroidOutcome `json:"asteroids"`
	MiningUnitsPerGameMinute float64           `json:"mining_units_per_game_minute"`
	CreditsPerRealMinute     float64           `json:"credits_per_real_minute"`
}

type AsteroidOutcome struct {
	TemplateID           string  `json:"template_id"`
	FamilyID             string  `json:"family_id"`
	BiomeID              string  `json:"biome_id"`
	MaxHP                uint32  `json:"max_hp"`
	StartingHP           uint32  `json:"starting_hp"`
	HPRemoved            uint32  `json:"hp_removed"`
	CargoUnits           uint32  `json:"cargo_units"`
	Credits              uint64  `json:"credits"`
	Resistance           float64 `json:"resistance"`
	EffectiveMiningSpeed float64 `json:"effective_mining_speed"`
	MiningSeconds        float64 `json:"mining_seconds"`
	EnergyWaitSeconds    float64 `json:"energy_wait_seconds"`
	EnergyStalls         int     `json:"energy_stalls"`
	Depleted             bool    `json:"depleted"`
	Abandoned            bool    `json:"abandoned"`
}

type runState struct {
	now, started    time.Time
	ship            gamecontent.Ship
	policy          Policy
	world           worldcells.World
	biomes          []worldcells.Biome
	cells           *worldcells.Manager
	movement        movement.State
	miner           *mining.Player
	random          *rand.Rand
	outcome         Outcome
	extracted       map[string]uint32
	campaign        *campaignWorld
	returning       bool
	returnRequested bool
}

type campaignAsteroid struct {
	HP        uint32
	RespawnAt time.Time
}

type campaignWorld struct {
	seed      uint64
	now       time.Time
	asteroids map[string]campaignAsteroid
}

func (e *Engine) RunExpedition(scenario Scenario) (Outcome, error) {
	return e.runExpedition(scenario, nil)
}

func (e *Engine) runExpedition(scenario Scenario, campaign *campaignWorld) (Outcome, error) {
	ship, ok := e.ships[scenario.ShipID]
	if !ok {
		return Outcome{}, fmt.Errorf("unknown ship %q", scenario.ShipID)
	}
	ship.MiningSpeed *= e.config.MiningSpeedScale
	var targetBiome gamecontent.Biome
	for _, biome := range e.public.Biomes {
		if biome.ID == scenario.BiomeID {
			targetBiome = biome
			break
		}
	}
	if targetBiome.ID == "" {
		return Outcome{}, fmt.Errorf("unknown biome %q", scenario.BiomeID)
	}
	serverConfig := server.DefaultConfig()
	world, biomes := server.SimulationWorldRules(e.public)
	worldSeed := scenario.Seed
	if campaign != nil {
		worldSeed = campaign.seed
	}
	cells := worldcells.New(worldcells.Config{
		Seed: worldSeed, CellSize: serverConfig.World.CellSize,
		InterestRadius: serverConfig.Interest.FarRadius, PrefetchMargin: serverConfig.World.PrefetchMargin,
		UnloadCooldown: serverConfig.World.UnloadCooldown,
	}, server.SimulationWorldTemplates(e.public))
	cells.SetWorldRules(world, biomes)
	start := time.Unix(1_700_000_000, 0)
	if campaign != nil && !campaign.now.IsZero() {
		start = campaign.now
	}
	state := &runState{
		now: start, started: start, ship: ship, policy: scenario.Policy, world: world, biomes: biomes, cells: cells,
		movement: movement.State{Position: world.Station, Destination: world.Station, UpdatedAt: start},
		miner: &mining.Player{
			Position: world.Station, Cargo: make(map[string]uint32), CargoCapacity: ship.CargoCapacity,
			Energy: ship.BatteryCapacity, BatteryCapacity: ship.BatteryCapacity, EnergyRegeneration: ship.EnergyRegeneration,
			Hull: ship.MaxHull, MaxHull: ship.MaxHull, HullRepairPerSecond: ship.MaxHull / ship.HullRepairSeconds,
			MiningSpeed: ship.MiningSpeed, MiningEnergyPerSecond: ship.MiningEnergyPerSecond,
			MiningRange: ship.MiningRange, DrillStrength: ship.DrillStrength,
		},
		random:    rand.New(rand.NewPCG(scenario.Seed, scenario.Seed^0x9e3779b97f4a7c15)),
		outcome:   Outcome{Scenario: scenario, MinimumHull: ship.MaxHull, MinimumSafetyMargin: math.Inf(1), Cargo: make(map[string]uint32), Extracted: make(map[string]uint32)},
		extracted: make(map[string]uint32), campaign: campaign,
	}
	e.reconcile(state)
	waypoint := biomeWaypoint(world.Station, targetBiome)
	// Human players mine the first useful deposit they can see. The previous
	// simulator always flew to an arbitrary point 3,500 GU into the safe belt
	// before target selection, overstating real playtest travel time by roughly
	// a minute per run. Hazardous biomes still require an explicit crossing.
	if targetBiome.MinDistance > 0 {
		if !e.travel(state, waypoint) {
			return e.completeRun(state), nil
		}
	}
	for !state.outcome.Died && state.miner.CargoUsed < state.miner.CargoCapacity && state.now.Sub(state.started) < e.config.MaxExpeditionDuration {
		if shouldReturn, reason := e.returnDecision(state); shouldReturn {
			state.outcome.ReturnReason = reason
			break
		}
		asteroid := e.chooseAsteroid(state)
		if asteroid == nil {
			if !e.travel(state, waypoint) {
				break
			}
			state.now = state.now.Add(e.config.Step)
			e.reconcile(state)
			e.stepRadiation(state)
			continue
		}
		state.outcome.AsteroidsVisited++
		if !e.approach(state, asteroid) {
			break
		}
		state.miner.SelectTarget(asteroid.ID)
		state.miner.StartMining()
		asteroidEvidence := AsteroidOutcome{
			TemplateID: asteroid.TemplateID, FamilyID: asteroid.FamilyID, BiomeID: asteroid.BiomeID,
			MaxHP: asteroid.MaxHP, StartingHP: asteroid.HP, Resistance: asteroid.Resistance,
			EffectiveMiningSpeed: ship.MiningSpeed * min(1, ship.DrillStrength/asteroid.Resistance),
		}
		stalling := false
		for !state.outcome.Died && asteroid.HP > 0 && state.miner.CargoUsed < state.miner.CargoCapacity {
			if shouldReturn, reason := e.returnDecision(state); shouldReturn {
				state.outcome.ReturnReason = reason
				state.miner.StopMining()
				break
			}
			if distance(state.movement.Position, asteroid.PositionAt(state.now)) > state.ship.MiningRange {
				if !e.approach(state, asteroid) {
					break
				}
				continue
			}
			state.now = state.now.Add(e.config.Step)
			state.miner.Position = state.movement.Position
			beforeEnergy := state.miner.Energy
			wasEnergyLocked := state.miner.EnergyLocked
			lootTable, found := e.snapshot.LootTableForFamily(asteroid.FamilyID)
			if !found {
				return Outcome{}, fmt.Errorf("asteroid family %q has no hidden loot table", asteroid.FamilyID)
			}
			loot := make([]mining.LootEntry, len(lootTable.Entries))
			for i, entry := range lootTable.Entries {
				loot[i] = mining.LootEntry{ResourceID: entry.ResourceID, Weight: entry.Weight}
			}
			result := mining.Step(state.miner, asteroid, loot, e.config.Step, state.now, state.random)
			e.persistCampaignAsteroid(state, asteroid)
			if state.miner.MiningActive || len(result.Extracted) > 0 {
				state.outcome.MiningSeconds += e.config.Step.Seconds()
				asteroidEvidence.MiningSeconds += e.config.Step.Seconds()
			} else if wasEnergyLocked || state.miner.EnergyLocked {
				state.outcome.EnergyWaitSeconds += e.config.Step.Seconds()
				asteroidEvidence.EnergyWaitSeconds += e.config.Step.Seconds()
			}
			if state.miner.EnergyLocked {
				if !stalling {
					state.outcome.EnergyStalls++
					asteroidEvidence.EnergyStalls++
					stalling = true
				}
			} else {
				stalling = false
			}
			state.outcome.EnergySpent += max(0, beforeEnergy-state.miner.Energy)
			var extractedUnits uint32
			for id, quantity := range result.Extracted {
				state.extracted[id] += quantity
				extractedUnits += quantity
				asteroidEvidence.Credits += uint64(quantity) * uint64(e.resources[id].CreditValue)
			}
			if extractedUnits > 0 {
				if state.outcome.TimeToFirstResource == 0 {
					state.outcome.TimeToFirstResource = state.now.Sub(state.started).Seconds()
				}
				state.outcome.ExtractionAttempts += extractedUnits
				state.outcome.ExtractionHits += extractedUnits
				state.outcome.AsteroidHPRemoved += extractedUnits
				asteroidEvidence.HPRemoved += extractedUnits
				asteroidEvidence.CargoUnits += extractedUnits
			}
			if result.Depleted {
				state.outcome.AsteroidsDepleted++
				asteroidEvidence.Depleted = true
			}
			e.reconcile(state)
			e.stepRadiation(state)
			if state.now.Sub(state.started) >= e.config.MaxExpeditionDuration {
				break
			}
		}
		if !asteroidEvidence.Depleted && asteroidEvidence.HPRemoved > 0 {
			asteroidEvidence.Abandoned = true
			state.outcome.AsteroidsAbandoned++
		}
		state.outcome.Asteroids = append(state.outcome.Asteroids, asteroidEvidence)
	}
	if !state.outcome.Died {
		state.miner.StopMining()
		state.miner.SelectTarget("")
		state.returning = true
		e.travel(state, world.Station)
	}
	if !state.outcome.Died && state.movement.Position == world.Station {
		state.outcome.Completed = true
		state.outcome.CargoUnits = state.miner.CargoUsed
		state.outcome.Cargo = cloneCargo(state.miner.Cargo)
		for id, quantity := range state.miner.Cargo {
			state.outcome.CreditsReturned += uint64(quantity) * uint64(e.resources[id].CreditValue)
		}
	}
	if state.now.Sub(state.started) >= e.config.MaxExpeditionDuration && !state.outcome.Completed && !state.outcome.Died {
		state.outcome.TimedOut = true
	}
	if state.outcome.ReturnReason == "" {
		switch {
		case state.outcome.Died:
			state.outcome.ReturnReason = "destroyed"
		case state.outcome.TimedOut:
			state.outcome.ReturnReason = "time_limit"
		case state.miner.CargoUsed >= state.miner.CargoCapacity:
			state.outcome.ReturnReason = "cargo_full"
		default:
			state.outcome.ReturnReason = "policy_margin"
		}
	}
	return e.completeRun(state), nil
}

func (e *Engine) travel(state *runState, destination movement.Point) bool {
	state.movement.Destination, state.movement.Speed, state.movement.UpdatedAt = destination, state.ship.Speed, state.now
	if state.movement.Position == destination {
		state.movement.Speed = 0
		return true
	}
	for state.movement.Speed > 0 && !state.outcome.Died && state.now.Sub(state.started) < e.config.MaxExpeditionDuration {
		previous := state.movement.Position
		state.now = state.now.Add(e.config.Step)
		state.movement = state.movement.At(state.now)
		state.miner.Position = state.movement.Position
		travelled := distance(previous, state.movement.Position)
		state.outcome.Distance += travelled
		state.outcome.FurthestDistance = max(state.outcome.FurthestDistance, distance(state.world.Station, state.movement.Position))
		state.outcome.TravelSeconds += e.config.Step.Seconds()
		if state.returning {
			state.outcome.ReturnTravelSeconds += e.config.Step.Seconds()
		} else {
			state.outcome.OutboundTravelSeconds += e.config.Step.Seconds()
		}
		// Production advances the same passive recharge rule whenever the
		// player is not actively extracting. Travel and repositioning are
		// therefore recovery opportunities, not frozen-energy phases.
		if !state.miner.MiningActive {
			mining.Recharge(state.miner, e.config.Step)
		}
		e.reconcile(state)
		e.stepRadiation(state)
		// Policies model a pilot who can reconsider an approach while the ship is
		// moving. Without this check, cautious pilots could recognize a depleted
		// return margin while mining but blindly cross the same no-return boundary
		// on the way to a deposit.
		if shouldReturn, reason := e.returnDecision(state); !state.returning && shouldReturn {
			state.outcome.ReturnReason = reason
			state.returnRequested = true
			break
		}
	}
	return !state.outcome.Died
}

func (e *Engine) reconcile(state *runState) {
	state.cells.Reconcile([]movement.Point{state.movement.Position}, state.now)
	if state.campaign == nil {
		return
	}
	for id, asteroid := range state.cells.Asteroids() {
		persisted, ok := state.campaign.asteroids[id]
		if !ok {
			continue
		}
		if persisted.HP == 0 && !persisted.RespawnAt.IsZero() && !state.now.Before(persisted.RespawnAt) {
			delete(state.campaign.asteroids, id)
			continue
		}
		asteroid.HP = persisted.HP
		asteroid.RespawnAt = persisted.RespawnAt
	}
}

func (e *Engine) persistCampaignAsteroid(state *runState, asteroid *mining.Asteroid) {
	if state.campaign == nil {
		return
	}
	state.campaign.asteroids[asteroid.ID] = campaignAsteroid{HP: asteroid.HP, RespawnAt: asteroid.RespawnAt}
}

func (e *Engine) completeRun(state *runState) Outcome {
	outcome := e.finishOutcome(state)
	if state.campaign != nil {
		state.campaign.now = state.now.Add(e.config.StationServiceDuration)
	}
	return outcome
}

func (e *Engine) approach(state *runState, asteroid *mining.Asteroid) bool {
	position := asteroid.PositionAt(state.now)
	d := distance(state.movement.Position, position)
	if d <= state.ship.MiningRange*.85 {
		return true
	}
	standOff := state.ship.MiningRange * .75
	ratio := max(0, (d-standOff)/d)
	destination := movement.Point{
		X: state.movement.Position.X + (position.X-state.movement.Position.X)*ratio,
		Y: state.movement.Position.Y + (position.Y-state.movement.Position.Y)*ratio,
	}
	if !e.travel(state, destination) {
		return false
	}
	// Orbital targets can move away during an approach. The mining loop will
	// recalculate and continue that chase; only a policy-requested turn aborts
	// the asteroid visit here.
	return !state.returnRequested
}

func (e *Engine) chooseAsteroid(state *runState) *mining.Asteroid {
	var candidates []*mining.Asteroid
	for _, asteroid := range state.cells.Asteroids() {
		if asteroid.HP > 0 {
			candidates = append(candidates, asteroid)
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		return e.asteroidScore(state, candidates[i]) < e.asteroidScore(state, candidates[j])
	})
	if len(candidates) == 0 {
		return nil
	}
	return candidates[0]
}

func (e *Engine) asteroidScore(state *runState, asteroid *mining.Asteroid) float64 {
	d := distance(state.movement.Position, asteroid.PositionAt(state.now))
	switch state.policy {
	case Selective, Progression:
		efficiency := min(1, state.ship.DrillStrength/asteroid.Resistance)
		return d + 500*(1-efficiency)
	case Greedy, Reckless:
		return d - float64(asteroid.HP)*8
	case Explorer:
		if asteroid.Orbit != nil {
			return d - 300
		}
	}
	return d
}

func (e *Engine) returnDecision(state *runState) (bool, string) {
	if state.returnRequested {
		return true, state.outcome.ReturnReason
	}
	fraction := float64(state.miner.CargoUsed) / float64(state.miner.CargoCapacity)
	margin, harmful := e.safetyMargin(state)
	cargoTarget, safetyTarget := 1.0, math.Inf(-1)
	switch state.policy {
	case Cautious:
		cargoTarget, safetyTarget = .75, 12
	case Explorer:
		cargoTarget, safetyTarget = .85, 8
	case Selective:
		cargoTarget, safetyTarget = .9, 8
	case Progression:
		cargoTarget, safetyTarget = .9, 8
	case Greedy:
		safetyTarget = 3
	case Opportunist:
		safetyTarget = 6
	}
	if fraction >= cargoTarget {
		if fraction >= 1 {
			return true, "cargo_full"
		}
		return true, "cargo_target"
	}
	if harmful && margin <= safetyTarget {
		return true, "radiation_margin"
	}
	return false, ""
}

func (e *Engine) stepRadiation(state *runState) {
	biome, known := state.cells.BiomeAt(state.movement.Position)
	if !known {
		return
	}
	harmful := biome.Radiation > state.ship.RadiationResistance && !state.cells.IsSafe(state.movement.Position)
	if harmful {
		state.outcome.RadiationSeconds += e.config.Step.Seconds()
	}
	state.miner.RadiationExposure = biome.Radiation
	state.miner.Hull = server.SimulationRadiationHull(
		state.miner.Hull, biome.Radiation, state.ship.RadiationResistance,
		biome.RadiationDamagePerSecond*e.config.RadiationDamageScale, state.cells.IsSafe(state.movement.Position), e.config.Step.Seconds(),
	)
	state.outcome.MinimumHull = min(state.outcome.MinimumHull, state.miner.Hull)
	margin, marginHarmful := e.safetyMargin(state)
	if marginHarmful {
		state.outcome.MinimumSafetyMargin = min(state.outcome.MinimumSafetyMargin, margin)
		if margin < 0 {
			state.outcome.CrossedNoReturnBoundary = true
		}
	}
	if state.miner.Hull <= 0 {
		state.outcome.Died = true
		state.miner.Cargo = make(map[string]uint32)
		state.miner.CargoUsed = 0
	}
}

func (e *Engine) safetyMargin(state *runState) (float64, bool) {
	biome, known := state.cells.BiomeAt(state.movement.Position)
	if !known || biome.Radiation <= state.ship.RadiationResistance || state.cells.IsSafe(state.movement.Position) || biome.RadiationDamagePerSecond <= 0 {
		return math.Inf(1), false
	}
	radius := distance(state.world.Station, state.movement.Position)
	// In the radial world a pilot does not need to retreat all the way to the
	// station to escape radiation: crossing inward into the nearest band their
	// hull is rated for is enough. The old directional sectors extended to
	// infinity, so the station safe zone was previously the only refuge.
	safeRadius := state.world.SafeZoneRadius
	for _, candidate := range state.biomes {
		if candidate.Radiation <= state.ship.RadiationResistance &&
			candidate.MaxDistance <= radius && candidate.MaxDistance > safeRadius {
			safeRadius = candidate.MaxDistance
		}
	}
	timeToSafety := max(0, radius-safeRadius) / state.ship.Speed
	return state.miner.Hull/(biome.RadiationDamagePerSecond*e.config.RadiationDamageScale) - timeToSafety, true
}

func (e *Engine) finishOutcome(state *runState) Outcome {
	outcome := state.outcome
	outcome.GameSeconds = state.now.Sub(state.started).Seconds()
	outcome.StationServiceSeconds = e.config.StationServiceDuration.Seconds()
	outcome.TotalExpeditionSeconds = outcome.GameSeconds + outcome.StationServiceSeconds
	outcome.HullLost = state.ship.MaxHull - state.miner.Hull
	if math.IsInf(outcome.MinimumSafetyMargin, 1) {
		outcome.MinimumSafetyMargin = 0
	}
	if outcome.MiningSeconds > 0 {
		var units uint32
		for _, quantity := range state.extracted {
			units += quantity
		}
		outcome.MiningUnitsPerGameMinute = float64(units) / outcome.MiningSeconds * 60
	}
	outcome.DistinctDiscoveries = len(state.extracted)
	outcome.Extracted = cloneCargo(state.extracted)
	if state.miner.CargoCapacity > 0 {
		outcome.CargoFillPercent = float64(outcome.CargoUnits) / float64(state.miner.CargoCapacity) * 100
	}
	if outcome.Died {
		outcome.CargoUnits, outcome.Cargo, outcome.CreditsReturned = 0, map[string]uint32{}, 0
	}
	if outcome.TotalExpeditionSeconds > 0 {
		outcome.CreditsPerRealMinute = float64(outcome.CreditsReturned) / outcome.TotalExpeditionSeconds * 60
	}
	switch {
	case outcome.Died:
		outcome.ReturnQuality = "destroyed"
	case outcome.TimedOut:
		outcome.ReturnQuality = "timed_out"
	case outcome.RadiationSeconds > 0 && outcome.MinimumSafetyMargin <= 3:
		outcome.ReturnQuality = "narrow"
	case outcome.CargoUnits == 0:
		outcome.ReturnQuality = "too_early"
	default:
		outcome.ReturnQuality = "safe"
	}
	return outcome
}

func biomeWaypoint(station movement.Point, biome gamecontent.Biome) movement.Point {
	// Enter a radial band near its inner edge. This mirrors a human explorer
	// probing a newly reached ring instead of spending most of their survival
	// margin flying arbitrarily deep before looking for a field.
	radius := biome.MinDistance + 250
	if biome.MinDistance == 0 {
		radius = min(biome.MaxDistance*.55, 3500)
	}
	angle := biome.DirectionDegrees * math.Pi / 180
	return movement.Point{X: station.X + radius*math.Cos(angle), Y: station.Y + radius*math.Sin(angle)}
}

func distance(a, b movement.Point) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) }

func cloneCargo(value map[string]uint32) map[string]uint32 {
	result := make(map[string]uint32, len(value))
	for id, quantity := range value {
		result[id] = quantity
	}
	return result
}

type CareerEvent struct {
	Expedition      int      `json:"expedition"`
	ShipID          string   `json:"ship_id"`
	BiomeID         string   `json:"biome_id"`
	Died            bool     `json:"died"`
	CreditsEarned   uint64   `json:"credits_earned"`
	CreditBalance   uint64   `json:"credit_balance"`
	NewAchievements []string `json:"new_achievements"`
	PurchasedShips  []string `json:"purchased_ships"`
	GameSeconds     float64  `json:"game_seconds"`
	StationSeconds  float64  `json:"station_seconds"`
	CargoUnits      uint32   `json:"cargo_units"`
	CargoCapacity   uint32   `json:"cargo_capacity"`
	CargoValue      uint64   `json:"cargo_value"`
	ReturnReason    string   `json:"return_reason"`
	BiomeReached    string   `json:"biome_reached"`
}

type CareerMilestone struct {
	Expedition  int     `json:"expedition"`
	WallMinutes float64 `json:"wall_minutes"`
}

type Career struct {
	Policy                   Policy                     `json:"policy"`
	Seed                     uint64                     `json:"seed"`
	Events                   []CareerEvent              `json:"events"`
	Credits                  uint64                     `json:"credits"`
	Lifetime                 uint64                     `json:"lifetime_credits"`
	Ships                    []string                   `json:"ships"`
	Discoveries              []string                   `json:"discoveries"`
	Achievements             []string                   `json:"achievements"`
	Deaths                   uint64                     `json:"deaths"`
	GameSeconds              float64                    `json:"game_seconds"`
	WallSeconds              float64                    `json:"wall_seconds"`
	StationTripsPerHour      float64                    `json:"station_trips_per_hour"`
	AverageExpeditionMinutes float64                    `json:"average_expedition_minutes"`
	UnlockedAt               map[string]CareerMilestone `json:"unlocked_at"`
	AffordableAt             map[string]CareerMilestone `json:"affordable_at"`
	PurchasedAt              map[string]CareerMilestone `json:"purchased_at"`
}

func (e *Engine) RunCareer(policy Policy, seed uint64, expeditions int) (Career, error) {
	account := persistence.Account{
		Credits: 0, SelectedShipID: "starter",
		Ships:       map[string]persistence.Ship{"starter": {Usable: true, Insured: true, Discoveries: map[string]struct{}{}}},
		Discoveries: map[string]struct{}{}, Achievements: map[string]struct{}{}, Titles: map[string]struct{}{},
	}
	career := Career{Policy: policy, Seed: seed, UnlockedAt: make(map[string]CareerMilestone), AffordableAt: make(map[string]CareerMilestone), PurchasedAt: make(map[string]CareerMilestone)}
	campaign := &campaignWorld{seed: seed, now: time.Unix(1_700_000_000, 0), asteroids: make(map[string]campaignAsteroid)}
	for expedition := 1; expedition <= expeditions; expedition++ {
		shipID := e.chooseCareerShip(account, policy)
		biomeID := e.chooseCareerBiome(account, e.ships[shipID], policy, expedition)
		outcome, err := e.runExpedition(Scenario{ShipID: shipID, BiomeID: biomeID, Policy: policy, Seed: seed + uint64(expedition)*7919}, campaign)
		if err != nil {
			return Career{}, err
		}
		account.Statistics.Expeditions++
		account.Statistics.DurationMillis += uint64(outcome.GameSeconds * 1000)
		account.Statistics.Distance += outcome.Distance
		account.Statistics.FurthestPoint = max(account.Statistics.FurthestPoint, outcome.FurthestDistance)
		// The authoritative server records discoveries from everything extracted
		// when an expedition ends, even when destruction subsequently loses cargo.
		for id := range outcome.Extracted {
			account.Discoveries[id] = struct{}{}
		}
		newAchievements := progression.Evaluate(&account, e.public.Achievements)
		if outcome.Died {
			account.Statistics.Deaths++
			owned := account.Ships[shipID]
			recovered, remainsInsured := server.SimulationInsuranceOutcome(e.ships[shipID].InsuranceMode, owned.Insured)
			owned.Usable, owned.Insured = recovered, remainsInsured
			account.Ships[shipID] = owned
		} else {
			account.Credits += outcome.CreditsReturned
			account.LifetimeScore += outcome.CreditsReturned
			account.Statistics.CreditsEarned += outcome.CreditsReturned
			newAchievements = append(newAchievements, progression.Evaluate(&account, e.public.Achievements)...)
		}
		elapsedWallMinutes := (career.WallSeconds + outcome.GameSeconds + e.config.StationServiceDuration.Seconds()) / 60
		for _, candidate := range e.public.Ships {
			if candidate.ID == "starter" {
				continue
			}
			milestone := CareerMilestone{Expedition: expedition, WallMinutes: elapsedWallMinutes}
			if _, exists := career.UnlockedAt[candidate.ID]; !exists && progression.Unlocked(account, candidate) {
				career.UnlockedAt[candidate.ID] = milestone
			}
			if _, exists := career.AffordableAt[candidate.ID]; !exists && account.Credits >= candidate.CreditCost {
				career.AffordableAt[candidate.ID] = milestone
			}
		}
		purchased := e.purchaseAvailable(&account)
		for _, shipID := range purchased {
			career.PurchasedAt[shipID] = CareerMilestone{Expedition: expedition, WallMinutes: elapsedWallMinutes}
		}
		newAchievements = append(newAchievements, progression.Evaluate(&account, e.public.Achievements)...)
		career.GameSeconds += outcome.GameSeconds
		career.WallSeconds += outcome.GameSeconds + e.config.StationServiceDuration.Seconds()
		career.Events = append(career.Events, CareerEvent{
			Expedition: expedition, ShipID: shipID, BiomeID: biomeID, Died: outcome.Died,
			CreditsEarned: outcome.CreditsReturned, CreditBalance: account.Credits,
			NewAchievements: uniqueSorted(newAchievements), PurchasedShips: purchased, GameSeconds: outcome.GameSeconds,
			StationSeconds: e.config.StationServiceDuration.Seconds(), CargoUnits: outcome.CargoUnits,
			CargoCapacity: e.ships[shipID].CargoCapacity, CargoValue: outcome.CreditsReturned,
			ReturnReason: outcome.ReturnReason, BiomeReached: biomeID,
		})
	}
	career.Credits, career.Lifetime, career.Deaths = account.Credits, account.LifetimeScore, account.Statistics.Deaths
	if career.WallSeconds > 0 {
		career.StationTripsPerHour = float64(len(career.Events)) / career.WallSeconds * 3600
	}
	if len(career.Events) > 0 {
		career.AverageExpeditionMinutes = career.GameSeconds / float64(len(career.Events)) / 60
	}
	for id, ship := range account.Ships {
		if ship.Usable {
			career.Ships = append(career.Ships, id)
		}
	}
	for id := range account.Discoveries {
		career.Discoveries = append(career.Discoveries, id)
	}
	for id := range account.Achievements {
		career.Achievements = append(career.Achievements, id)
	}
	sort.Strings(career.Ships)
	sort.Strings(career.Discoveries)
	sort.Strings(career.Achievements)
	return career, nil
}

func (e *Engine) chooseCareerShip(account persistence.Account, policy Policy) string {
	candidates := make([]gamecontent.Ship, 0)
	for id, owned := range account.Ships {
		if owned.Usable {
			candidates = append(candidates, e.ships[id])
		}
	}
	if len(candidates) == 0 {
		return "starter"
	}
	sort.Slice(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		var left, right float64
		switch policy {
		case Explorer:
			left, right = a.Speed+a.RadiationResistance*30, b.Speed+b.RadiationResistance*30
		case Progression:
			// Use the exploration specialist to sample newly unlocked rings;
			// cargo value alone previously made the policy fly the hauler into
			// radiation it was not designed to cross.
			left, right = a.Speed+a.RadiationResistance*100, b.Speed+b.RadiationResistance*100
		case Selective:
			left, right = a.DrillStrength+a.MiningSpeed, b.DrillStrength+b.MiningSpeed
		case Greedy, Opportunist:
			left, right = float64(a.CargoCapacity)+a.MiningSpeed, float64(b.CargoCapacity)+b.MiningSpeed
		case Cautious:
			left, right = a.MaxHull+a.RadiationResistance*30, b.MaxHull+b.RadiationResistance*30
		default:
			left, right = float64(a.CreditCost), float64(b.CreditCost)
		}
		if left != right {
			return left > right
		}
		return a.ID < b.ID
	})
	return candidates[0].ID
}

func (e *Engine) chooseCareerBiome(account persistence.Account, ship gamecontent.Ship, policy Policy, expedition int) string {
	biomes := slices.Clone(e.public.Biomes)
	sort.Slice(biomes, func(i, j int) bool { return biomes[i].Radiation > biomes[j].Radiation })
	if policy == Explorer {
		outer := make([]gamecontent.Biome, 0, len(biomes))
		for _, biome := range biomes {
			if biome.Radiation > 0 {
				outer = append(outer, biome)
			}
		}
		return outer[(expedition-1)%len(outer)].ID
	}
	if policy == Reckless {
		return biomes[0].ID
	}
	if policy == Progression {
		if _, scout := account.Ships["prototype_scout"]; !scout {
			return "safe_belt"
		}
		if _, hauler := account.Ships["prototype_hauler"]; !hauler {
			return "crystal_reach"
		}
		outer := []string{"crystal_reach", "ember_expanse", "iron_frontier"}
		return outer[(expedition-1)%len(outer)]
	}
	// A greedy pilot stretches a ship into the nearest biome beyond its rated
	// shielding, but does not treat an entirely unshielded starter as disposable.
	// This keeps the policy aggressive without turning every new career into the
	// same guaranteed 90-second death loop.
	if policy == Greedy && ship.RadiationResistance > 0 {
		for i := len(biomes) - 1; i >= 0; i-- {
			if biomes[i].Radiation > ship.RadiationResistance {
				return biomes[i].ID
			}
		}
	}
	for _, biome := range biomes {
		if biome.Radiation <= ship.RadiationResistance {
			return biome.ID
		}
	}
	return biomes[len(biomes)-1].ID
}

func (e *Engine) purchaseAvailable(account *persistence.Account) []string {
	ships := slices.Clone(e.public.Ships)
	sort.Slice(ships, func(i, j int) bool {
		if ships[i].CreditCost != ships[j].CreditCost {
			return ships[i].CreditCost < ships[j].CreditCost
		}
		return ships[i].ID < ships[j].ID
	})
	var purchased []string
	for _, ship := range ships {
		if ship.ID == "starter" || account.Ships[ship.ID].Usable || !progression.Unlocked(*account, ship) || account.Credits < ship.CreditCost {
			continue
		}
		account.Credits -= ship.CreditCost
		account.Ships[ship.ID] = persistence.Ship{Usable: true, Insured: ship.InsuranceMode != "never", Discoveries: map[string]struct{}{}}
		purchased = append(purchased, ship.ID)
	}
	return purchased
}

func uniqueSorted(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		seen[value] = struct{}{}
	}
	result := make([]string, 0, len(seen))
	for value := range seen {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func ScenarioSeed(base uint64, shipID, biomeID string, policy Policy, run int) uint64 {
	hash := fnv.New64a()
	_, _ = fmt.Fprintf(hash, "%d:%s:%s:%s:%d", base, shipID, biomeID, policy, run)
	return hash.Sum64()
}
