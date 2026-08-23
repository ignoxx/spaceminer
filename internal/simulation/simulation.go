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
	ContentRoot             string
	AssetRoot               string
	Seed                    uint64
	Step                    time.Duration
	MaxExpeditionDuration   time.Duration
	RadiationDamageScale    float64
	MiningSpeedScale        float64
	MiningRangeScale        float64
	ShipSpeedScale          float64
	CargoCapacityScale      float64
	EnergyDrainScale        float64
	EnergyRegenerationScale float64
	StationServiceDuration  time.Duration
	PilotProfile            PilotProfile
}

// PilotProfile makes human decision latency an explicit simulation assumption.
// Mechanical remains the deterministic lower bound used for balance comparisons.
type PilotProfile string

const (
	MechanicalPilot PilotProfile = "mechanical"
	LearnedPilot    PilotProfile = "learned"
	NewPilot        PilotProfile = "new"
)

type pilotTiming struct {
	Departure, Target, Search, Return time.Duration
}

func DefaultConfig() Config {
	return Config{
		ContentRoot: "content/src", AssetRoot: "content/assets",
		Seed: 0x53504143454d494e, Step: 100 * time.Millisecond,
		MaxExpeditionDuration: 30 * time.Minute, RadiationDamageScale: 1, MiningSpeedScale: 1, MiningRangeScale: 1,
		ShipSpeedScale: 1, CargoCapacityScale: 1, EnergyDrainScale: 1, EnergyRegenerationScale: 1,
		StationServiceDuration: 15 * time.Second, PilotProfile: MechanicalPilot,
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
	if config.Step <= 0 || config.MaxExpeditionDuration <= 0 || config.RadiationDamageScale <= 0 || config.MiningSpeedScale <= 0 || config.MiningRangeScale <= 0 ||
		config.ShipSpeedScale <= 0 || config.CargoCapacityScale <= 0 || config.EnergyDrainScale <= 0 || config.EnergyRegenerationScale <= 0 {
		return nil, fmt.Errorf("simulation step, maximum expedition duration, and hypothesis scales must be positive")
	}
	if config.StationServiceDuration < 0 {
		return nil, fmt.Errorf("station service duration must not be negative")
	}
	if _, ok := pilotTimings[config.PilotProfile]; !ok {
		return nil, fmt.Errorf("unknown pilot profile %q", config.PilotProfile)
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
		engine.ships[ship.ID] = scaledShip(ship, config)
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
	// Pilot selects one persistent hull slot inside a shared campaign world.
	// Solo scenarios always use pilot zero.
	Pilot int `json:"pilot,omitempty"`
}

type Outcome struct {
	Scenario                   Scenario          `json:"scenario"`
	Completed                  bool              `json:"completed"`
	Died                       bool              `json:"died"`
	TimedOut                   bool              `json:"timed_out"`
	GameSeconds                float64           `json:"game_seconds"`
	StationServiceSeconds      float64           `json:"station_service_seconds"`
	TotalExpeditionSeconds     float64           `json:"total_expedition_seconds"`
	TravelSeconds              float64           `json:"travel_seconds"`
	OutboundTravelSeconds      float64           `json:"outbound_travel_seconds"`
	RepositionTravelSeconds    float64           `json:"reposition_travel_seconds"`
	ReturnTravelSeconds        float64           `json:"return_travel_seconds"`
	MiningSeconds              float64           `json:"mining_seconds"`
	EnergyWaitSeconds          float64           `json:"energy_wait_seconds"`
	EnergyRecoverySeconds      float64           `json:"energy_recovery_seconds"`
	EnergyRecoveryTravel       float64           `json:"energy_recovery_travel_seconds"`
	RadiationSeconds           float64           `json:"radiation_seconds"`
	Distance                   float64           `json:"distance"`
	FurthestDistance           float64           `json:"furthest_distance"`
	StartingHull               float64           `json:"starting_hull"`
	HullAtEnd                  float64           `json:"hull_at_end"`
	HullLost                   float64           `json:"hull_lost"`
	MinimumHull                float64           `json:"minimum_hull"`
	ReachedTargetBiome         bool              `json:"reached_target_biome"`
	TimeToTargetBiome          float64           `json:"time_to_target_biome_seconds"`
	HullOnTargetBiomeArrival   float64           `json:"hull_on_target_biome_arrival"`
	HullOnReturn               float64           `json:"hull_on_return"`
	MinimumSafetyMargin        float64           `json:"minimum_safety_margin_seconds"`
	CrossedNoReturnBoundary    bool              `json:"crossed_no_return_boundary"`
	CargoUnits                 uint32            `json:"cargo_units"`
	CargoUnitsExtracted        uint32            `json:"cargo_units_extracted"`
	CargoUnitsLost             uint32            `json:"cargo_units_lost"`
	CargoUnitsWasted           uint32            `json:"cargo_units_wasted_full_hold"`
	AsteroidHPLeftAtFullHold   uint32            `json:"asteroid_hp_left_when_hold_filled"`
	AsteroidsLeftAtFullHold    int               `json:"asteroids_left_when_hold_filled"`
	Cargo                      map[string]uint32 `json:"cargo"`
	Extracted                  map[string]uint32 `json:"extracted"`
	CreditsReturned            uint64            `json:"credits_returned"`
	GrossCargoValue            uint64            `json:"gross_cargo_value"`
	CargoValueLost             uint64            `json:"cargo_value_lost"`
	DistinctDiscoveries        int               `json:"distinct_discoveries"`
	AsteroidsVisited           int               `json:"asteroids_visited"`
	AsteroidsDepleted          int               `json:"asteroids_depleted"`
	AsteroidsAbandoned         int               `json:"asteroids_abandoned"`
	AsteroidsMinedByOthers     int               `json:"asteroids_mined_by_others"`
	ExtractionAttempts         uint32            `json:"extraction_attempts"`
	ExtractionHits             uint32            `json:"extraction_hits"`
	ExtractionMisses           uint32            `json:"extraction_misses"`
	LongestMissStreak          uint32            `json:"longest_miss_streak"`
	AsteroidHPRemoved          uint32            `json:"asteroid_hp_removed"`
	TimeToFirstResource        float64           `json:"time_to_first_resource_seconds"`
	SawMineableAsteroid        bool              `json:"saw_mineable_asteroid"`
	TimeToFirstVisible         float64           `json:"time_to_first_visible_asteroid_seconds"`
	EnergySpent                float64           `json:"energy_spent"`
	EnergyStalls               int               `json:"energy_stalls"`
	EnergyRepositions          int               `json:"energy_repositions"`
	RewardEvents               int               `json:"reward_events"`
	AverageRewardInterval      float64           `json:"average_reward_interval_seconds"`
	MedianRewardInterval       float64           `json:"median_reward_interval_seconds"`
	LongestRewardGap           float64           `json:"longest_reward_gap_seconds"`
	LongestMiningDrySpell      float64           `json:"longest_mining_dry_seconds"`
	DecisionCount              int               `json:"decision_count"`
	DecisionSeconds            float64           `json:"decision_seconds"`
	TargetDecisions            int               `json:"target_decisions"`
	CourseDecisions            int               `json:"course_decisions"`
	TargetSelectionDistance    float64           `json:"target_selection_distance"`
	AverageSelectionDistance   float64           `json:"average_target_selection_distance"`
	InRangeTargetSelections    int               `json:"in_range_target_selections"`
	InRangeTargetSelectionRate float64           `json:"in_range_target_selection_rate"`
	TargetApproachLegs         int               `json:"target_approach_legs"`
	TargetApproachSeconds      float64           `json:"target_approach_seconds"`
	TargetApproachDistance     float64           `json:"target_approach_distance"`
	AverageApproachSeconds     float64           `json:"average_target_approach_seconds"`
	VisibleTargetOptions       uint32            `json:"visible_target_options_across_choices"`
	WellMatchedTargetOptions   uint32            `json:"well_matched_target_options_across_choices"`
	ChoicesWithAlternatives    int               `json:"target_choices_with_alternatives"`
	AverageVisibleOptions      float64           `json:"average_visible_target_options"`
	AverageWellMatchedOptions  float64           `json:"average_well_matched_target_options"`
	ChoiceWithAlternativesRate float64           `json:"target_choice_with_alternatives_rate"`
	MeanNearestAlternative     float64           `json:"mean_nearest_alternative_distance"`
	SearchSeconds              float64           `json:"search_seconds"`
	SearchDistance             float64           `json:"search_distance"`
	SearchLegs                 int               `json:"search_legs"`
	CargoFillPercent           float64           `json:"cargo_fill_percent"`
	ReturnReason               string            `json:"return_reason"`
	ReturnQuality              string            `json:"return_quality"`
	Asteroids                  []AsteroidOutcome `json:"asteroids"`
	CargoUnitsPerGameMinute    float64           `json:"cargo_units_per_game_minute"`
	CargoUnitsPerMiningMinute  float64           `json:"cargo_units_per_mining_minute"`
	CreditsPerRealMinute       float64           `json:"credits_per_real_minute"`
	TravelToMiningRatio        float64           `json:"travel_to_mining_ratio"`
	NonProductiveShare         float64           `json:"non_productive_time_share"`
}

type AsteroidOutcome struct {
	TemplateID           string  `json:"template_id"`
	FamilyID             string  `json:"family_id"`
	BiomeID              string  `json:"biome_id"`
	MaxHP                uint32  `json:"max_hp"`
	StartingHP           uint32  `json:"starting_hp"`
	EndingHP             uint32  `json:"ending_hp"`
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
	now, started             time.Time
	ship                     gamecontent.Ship
	policy                   Policy
	world                    worldcells.World
	biomes                   []worldcells.Biome
	cells                    *worldcells.Manager
	movement                 movement.State
	miner                    *mining.Player
	random                   *rand.Rand
	outcome                  Outcome
	extracted                map[string]uint32
	campaign                 *campaignWorld
	returning                bool
	returnRequested          bool
	visibleRadius            float64
	targetBiome              gamecontent.Biome
	searchIndex              int
	searching                bool
	startedMining            bool
	rewardIntervals          []float64
	lastRewardAt             time.Time
	miningDrySeconds         float64
	alternativeDistanceTotal float64
	alternativeDistanceCount int
}

var pilotTimings = map[PilotProfile]pilotTiming{
	MechanicalPilot: {},
	LearnedPilot:    {Departure: 1500 * time.Millisecond, Target: 600 * time.Millisecond, Search: 800 * time.Millisecond, Return: 500 * time.Millisecond},
	NewPilot:        {Departure: 5 * time.Second, Target: 2 * time.Second, Search: 2500 * time.Millisecond, Return: 1500 * time.Millisecond},
}

type campaignAsteroid struct {
	HP        uint32
	RespawnAt time.Time
	// LastPilot records which pilot slot last extracted from this deposit so
	// crowded careers can distinguish competition from a pilot's own returns.
	LastPilot int
}

// campaignWorld is one persistent shared universe: asteroid damage and respawn
// timers survive station visits, and the clock advances through every pilot's
// expedition. Solo careers use a single pilot slot; crowd careers share one
// world across several pilot slots so shared depletion pressure is observable.
type campaignWorld struct {
	seed      uint64
	now       time.Time
	asteroids map[string]campaignAsteroid
	hulls     []campaignHull
}

type campaignHull struct {
	hull            float64
	hullInitialized bool
}

func newCampaignWorld(seed uint64, now time.Time, pilots int) *campaignWorld {
	return &campaignWorld{seed: seed, now: now, asteroids: make(map[string]campaignAsteroid), hulls: make([]campaignHull, max(1, pilots))}
}

func (w *campaignWorld) hullOf(pilot int) (float64, bool) {
	if w == nil || pilot < 0 || pilot >= len(w.hulls) {
		return 0, false
	}
	hull := w.hulls[pilot]
	return hull.hull, hull.hullInitialized
}

func (w *campaignWorld) setHull(pilot int, hull float64, initialized bool) {
	w.hulls[pilot] = campaignHull{hull: hull, hullInitialized: initialized}
}

func (e *Engine) RunExpedition(scenario Scenario) (Outcome, error) {
	return e.runExpedition(scenario, nil)
}

func (e *Engine) runExpedition(scenario Scenario, campaign *campaignWorld) (Outcome, error) {
	ship, ok := e.ships[scenario.ShipID]
	if !ok {
		return Outcome{}, fmt.Errorf("unknown ship %q", scenario.ShipID)
	}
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
	startingHull := ship.MaxHull
	if campaign != nil {
		if hull, initialized := campaign.hullOf(scenario.Pilot); initialized {
			// Production owns one physical miner entity per account. Selecting a
			// different hangar definition changes its maximum hull and clamps the
			// current absolute value; it does not conjure a fully repaired ship.
			startingHull = min(hull, ship.MaxHull)
		}
	}
	state := &runState{
		now: start, started: start, ship: ship, policy: scenario.Policy, world: world, biomes: biomes, cells: cells,
		movement: movement.State{Position: world.Station, Destination: world.Station, UpdatedAt: start},
		miner: &mining.Player{
			Position: world.Station, Cargo: make(map[string]uint32), CargoCapacity: ship.CargoCapacity,
			Energy: ship.BatteryCapacity, BatteryCapacity: ship.BatteryCapacity, EnergyRegeneration: ship.EnergyRegeneration,
			Hull: startingHull, MaxHull: ship.MaxHull, HullRepairPerSecond: ship.MaxHull / ship.HullRepairSeconds,
			MiningSpeed: ship.MiningSpeed, MiningEnergyPerSecond: ship.MiningEnergyPerSecond,
			MiningRange: ship.MiningRange, DrillStrength: ship.DrillStrength,
		},
		random:    rand.New(rand.NewPCG(scenario.Seed, scenario.Seed^0x9e3779b97f4a7c15)),
		outcome:   Outcome{Scenario: scenario, StartingHull: startingHull, MinimumHull: startingHull, MinimumSafetyMargin: math.Inf(1), Cargo: make(map[string]uint32), Extracted: make(map[string]uint32)},
		extracted: make(map[string]uint32), campaign: campaign, visibleRadius: serverConfig.Interest.FarRadius,
		targetBiome: targetBiome, lastRewardAt: start,
	}
	e.reconcile(state)
	e.recordTargetBiomeArrival(state)
	e.recordVisibleAsteroid(state)
	state.outcome.DecisionCount++
	state.outcome.CourseDecisions++
	e.decisionPause(state, pilotTimings[e.config.PilotProfile].Departure)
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
			state.searching = true
			state.outcome.CourseDecisions++
			state.outcome.DecisionCount++
			e.decisionPause(state, pilotTimings[e.config.PilotProfile].Search)
			if !e.travel(state, e.nextSearchWaypoint(state, waypoint)) {
				break
			}
			state.outcome.SearchLegs++
			state.searching = false
			continue
		}
		state.outcome.TargetDecisions++
		state.outcome.DecisionCount++
		selectionDistance := distance(state.movement.Position, asteroid.PositionAt(state.now))
		state.outcome.TargetSelectionDistance += selectionDistance
		if selectionDistance <= state.ship.MiningRange {
			state.outcome.InRangeTargetSelections++
		}
		e.decisionPause(state, pilotTimings[e.config.PilotProfile].Target)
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
		if state.campaign != nil {
			if record, ok := state.campaign.asteroids[asteroid.ID]; ok &&
				record.LastPilot >= 0 && record.LastPilot != state.outcome.Scenario.Pilot && record.HP < asteroid.MaxHP {
				state.outcome.AsteroidsMinedByOthers++
			}
		}
		stalling := false
		repositioned := false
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
			lootTable, found := e.snapshot.LootTableForFamily(asteroid.FamilyID)
			if !found {
				return Outcome{}, fmt.Errorf("asteroid family %q has no hidden loot table", asteroid.FamilyID)
			}
			loot := make([]mining.LootEntry, len(lootTable.Entries))
			for i, entry := range lootTable.Entries {
				loot[i] = mining.LootEntry{ResourceID: entry.ResourceID, Weight: entry.Weight}
			}
			result := mining.Step(state.miner, asteroid, loot, e.config.Step, state.now, state.random)
			e.persistCampaignAsteroid(state, asteroid, result.HPRemoved)
			if result.ActiveSeconds > 0 {
				state.startedMining = true
				state.outcome.MiningSeconds += result.ActiveSeconds
				asteroidEvidence.MiningSeconds += result.ActiveSeconds
			}
			if result.EnergyRecoverySeconds > 0 {
				state.outcome.EnergyWaitSeconds += result.EnergyRecoverySeconds
				asteroidEvidence.EnergyWaitSeconds += result.EnergyRecoverySeconds
				state.outcome.EnergyRecoverySeconds += result.EnergyRecoverySeconds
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
			state.outcome.EnergySpent += result.EnergySpent
			var extractedUnits uint32
			for id, quantity := range result.Extracted {
				state.extracted[id] += quantity
				extractedUnits += quantity
				asteroidEvidence.Credits += uint64(quantity) * uint64(e.resources[id].CreditValue)
			}
			state.outcome.ExtractionAttempts += result.ExtractionAttempts
			state.outcome.ExtractionHits += result.ExtractionHits
			state.outcome.ExtractionMisses += result.ExtractionMisses
			state.outcome.AsteroidHPRemoved += result.HPRemoved
			asteroidEvidence.HPRemoved += result.HPRemoved
			asteroidEvidence.CargoUnits += extractedUnits
			if extractedUnits > 0 {
				state.recordReward()
				if state.outcome.TimeToFirstResource == 0 {
					state.outcome.TimeToFirstResource = state.now.Sub(state.started).Seconds()
				}
			} else if result.ActiveSeconds > 0 {
				state.extendMiningDrySpell(result.ActiveSeconds)
			} else {
				state.closeMiningDrySpell()
			}
			if result.Depleted {
				state.outcome.AsteroidsDepleted++
				asteroidEvidence.Depleted = true
			}
			e.reconcile(state)
			e.stepRadiation(state)
			if state.miner.EnergyLocked && e.policyRepositionsOnEnergy(state.policy) {
				if alternate := e.chooseAlternateAsteroid(state, asteroid.ID); alternate != nil {
					state.miner.StopMining()
					state.miner.SelectTarget("")
					state.outcome.CourseDecisions++
					state.outcome.DecisionCount++
					if e.approach(state, alternate) {
						state.outcome.EnergyRepositions++
						repositioned = true
					}
					break
				}
			}
			if state.now.Sub(state.started) >= e.config.MaxExpeditionDuration {
				break
			}
		}
		if !asteroidEvidence.Depleted && asteroidEvidence.HPRemoved > 0 {
			asteroidEvidence.Abandoned = true
			state.outcome.AsteroidsAbandoned++
		}
		asteroidEvidence.EndingHP = asteroid.HP
		if asteroid.HP > 0 && state.miner.CargoUsed >= state.miner.CargoCapacity {
			// Production caps extraction before rolling loot, so actual cargo
			// waste is zero. This is the finite deposit value left behind when
			// capacity—not depletion—ended the visit.
			state.outcome.AsteroidHPLeftAtFullHold += asteroid.HP
			state.outcome.AsteroidsLeftAtFullHold++
		}
		state.closeMiningDrySpell()
		state.outcome.Asteroids = append(state.outcome.Asteroids, asteroidEvidence)
		if repositioned {
			continue
		}
	}
	if !state.outcome.Died {
		state.outcome.CourseDecisions++
		state.outcome.DecisionCount++
		e.decisionPause(state, pilotTimings[e.config.PilotProfile].Return)
		state.miner.StopMining()
		state.miner.SelectTarget("")
		state.returning = true
		e.travel(state, world.Station)
	}
	if !state.outcome.Died && state.movement.Position == world.Station {
		state.outcome.Completed = true
		state.outcome.HullOnReturn = state.miner.Hull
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

func scaledShip(ship gamecontent.Ship, config Config) gamecontent.Ship {
	ship.Speed *= config.ShipSpeedScale
	ship.CargoCapacity = max(1, uint32(math.Round(float64(ship.CargoCapacity)*config.CargoCapacityScale)))
	ship.MiningSpeed *= config.MiningSpeedScale
	ship.MiningRange *= config.MiningRangeScale
	ship.MiningEnergyPerSecond *= config.EnergyDrainScale
	ship.EnergyRegeneration *= config.EnergyRegenerationScale
	return ship
}

func (e *Engine) travel(state *runState, destination movement.Point) bool {
	state.movement.Destination, state.movement.Speed, state.movement.UpdatedAt = destination, state.ship.Speed, state.now
	if state.movement.Position == destination {
		state.movement.Speed = 0
		return true
	}
	for state.movement.Speed > 0 && !state.outcome.Died && state.now.Sub(state.started) < e.config.MaxExpeditionDuration {
		previous := state.movement.Position
		recovery := mining.EnergyRecoveryDuration(state.miner, e.config.Step)
		state.now = state.now.Add(e.config.Step)
		state.movement = state.movement.At(state.now)
		state.miner.Position = state.movement.Position
		travelled := distance(previous, state.movement.Position)
		state.outcome.Distance += travelled
		state.outcome.FurthestDistance = max(state.outcome.FurthestDistance, distance(state.world.Station, state.movement.Position))
		state.outcome.TravelSeconds += e.config.Step.Seconds()
		if state.searching {
			state.outcome.SearchSeconds += e.config.Step.Seconds()
			state.outcome.SearchDistance += travelled
		}
		if recovery > 0 {
			state.outcome.EnergyRecoverySeconds += recovery.Seconds()
			state.outcome.EnergyRecoveryTravel += recovery.Seconds()
		}
		if state.returning {
			state.outcome.ReturnTravelSeconds += e.config.Step.Seconds()
		} else if state.startedMining {
			state.outcome.RepositionTravelSeconds += e.config.Step.Seconds()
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
		e.recordTargetBiomeArrival(state)
		e.recordVisibleAsteroid(state)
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

func (e *Engine) persistCampaignAsteroid(state *runState, asteroid *mining.Asteroid, hpRemoved uint32) {
	if state.campaign == nil {
		return
	}
	lastPilot := -1
	if previous, ok := state.campaign.asteroids[asteroid.ID]; ok {
		lastPilot = previous.LastPilot
	}
	if hpRemoved > 0 {
		lastPilot = state.outcome.Scenario.Pilot
	}
	state.campaign.asteroids[asteroid.ID] = campaignAsteroid{HP: asteroid.HP, RespawnAt: asteroid.RespawnAt, LastPilot: lastPilot}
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
	startedTravel, startedDistance := state.outcome.TravelSeconds, state.outcome.Distance
	if !e.travel(state, destination) {
		state.outcome.TargetApproachLegs++
		state.outcome.TargetApproachSeconds += state.outcome.TravelSeconds - startedTravel
		state.outcome.TargetApproachDistance += state.outcome.Distance - startedDistance
		return false
	}
	state.outcome.TargetApproachLegs++
	state.outcome.TargetApproachSeconds += state.outcome.TravelSeconds - startedTravel
	state.outcome.TargetApproachDistance += state.outcome.Distance - startedDistance
	// Orbital targets can move away during an approach. The mining loop will
	// recalculate and continue that chase; only a policy-requested turn aborts
	// the asteroid visit here.
	return !state.returnRequested
}

func (e *Engine) chooseAsteroid(state *runState) *mining.Asteroid {
	var candidates []*mining.Asteroid
	for _, asteroid := range state.cells.Asteroids() {
		if asteroid.HP > 0 && asteroid.BiomeID == state.targetBiome.ID && distance(state.movement.Position, asteroid.PositionAt(state.now)) <= state.visibleRadius {
			candidates = append(candidates, asteroid)
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		left, right := e.asteroidScore(state, candidates[i]), e.asteroidScore(state, candidates[j])
		if left != right {
			return left < right
		}
		return candidates[i].ID < candidates[j].ID
	})
	if len(candidates) == 0 {
		return nil
	}
	state.outcome.VisibleTargetOptions += uint32(len(candidates))
	for _, candidate := range candidates {
		if min(1, state.ship.DrillStrength/candidate.Resistance) >= .75 {
			state.outcome.WellMatchedTargetOptions++
		}
	}
	if len(candidates) > 1 {
		state.outcome.ChoicesWithAlternatives++
		nearest := math.Inf(1)
		for _, alternative := range candidates[1:] {
			nearest = min(nearest, distance(state.movement.Position, alternative.PositionAt(state.now)))
		}
		if !math.IsInf(nearest, 1) {
			state.alternativeDistanceTotal += nearest
			state.alternativeDistanceCount++
		}
	}
	state.recordVisibleAsteroid()
	return candidates[0]
}

func (e *Engine) recordVisibleAsteroid(state *runState) {
	if state.outcome.SawMineableAsteroid {
		return
	}
	for _, asteroid := range state.cells.Asteroids() {
		if asteroid.HP > 0 && asteroid.BiomeID == state.targetBiome.ID && distance(state.movement.Position, asteroid.PositionAt(state.now)) <= state.visibleRadius {
			state.recordVisibleAsteroid()
			return
		}
	}
}

func (state *runState) recordVisibleAsteroid() {
	if state.outcome.SawMineableAsteroid {
		return
	}
	state.outcome.SawMineableAsteroid = true
	state.outcome.TimeToFirstVisible = state.now.Sub(state.started).Seconds()
}

func (e *Engine) chooseAlternateAsteroid(state *runState, excludedID string) *mining.Asteroid {
	var candidates []*mining.Asteroid
	for _, asteroid := range state.cells.Asteroids() {
		d := distance(state.movement.Position, asteroid.PositionAt(state.now))
		if asteroid.ID != excludedID && asteroid.BiomeID == state.targetBiome.ID && asteroid.HP > 0 && d <= state.visibleRadius && d > state.ship.MiningRange*.85 {
			candidates = append(candidates, asteroid)
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		left := distance(state.movement.Position, candidates[i].PositionAt(state.now))
		right := distance(state.movement.Position, candidates[j].PositionAt(state.now))
		if left != right {
			return left < right
		}
		return candidates[i].ID < candidates[j].ID
	})
	if len(candidates) == 0 {
		return nil
	}
	return candidates[0]
}

func (e *Engine) nextSearchWaypoint(state *runState, fallback movement.Point) movement.Point {
	state.searchIndex++
	if state.searchIndex == 1 && state.movement.Position != fallback {
		return fallback
	}
	// A golden-angle walk avoids repeatedly searching the same line while
	// keeping each leg inside the same client-visible neighborhood.
	angle := (state.targetBiome.DirectionDegrees + float64(state.searchIndex)*137.507764) * math.Pi / 180
	leg := state.visibleRadius * .7
	candidate := movement.Point{
		X: state.movement.Position.X + math.Cos(angle)*leg,
		Y: state.movement.Position.Y + math.Sin(angle)*leg,
	}
	radius := distance(state.world.Station, candidate)
	minimum := state.targetBiome.MinDistance + min(100, (state.targetBiome.MaxDistance-state.targetBiome.MinDistance)*.05)
	maximum := state.targetBiome.MaxDistance - min(100, (state.targetBiome.MaxDistance-state.targetBiome.MinDistance)*.05)
	clamped := min(max(radius, minimum), maximum)
	if radius <= 0 {
		return fallback
	}
	scale := clamped / radius
	return movement.Point{
		X: state.world.Station.X + (candidate.X-state.world.Station.X)*scale,
		Y: state.world.Station.Y + (candidate.Y-state.world.Station.Y)*scale,
	}
}

func (e *Engine) decisionPause(state *runState, duration time.Duration) {
	if duration <= 0 || state.outcome.Died {
		return
	}
	state.outcome.DecisionSeconds += duration.Seconds()
	remaining := duration
	for remaining > 0 && !state.outcome.Died && state.now.Sub(state.started) < e.config.MaxExpeditionDuration {
		step := min(e.config.Step, remaining)
		recovery := mining.EnergyRecoveryDuration(state.miner, step)
		state.now = state.now.Add(step)
		mining.Recharge(state.miner, step)
		if recovery > 0 {
			state.outcome.EnergyRecoverySeconds += recovery.Seconds()
		}
		e.reconcile(state)
		e.recordTargetBiomeArrival(state)
		e.recordVisibleAsteroid(state)
		e.stepRadiation(state)
		remaining -= step
	}
}

func (state *runState) recordReward() {
	state.closeMiningDrySpell()
	interval := state.now.Sub(state.lastRewardAt).Seconds()
	if interval >= 0 {
		state.rewardIntervals = append(state.rewardIntervals, interval)
	}
	state.lastRewardAt = state.now
	state.outcome.RewardEvents++
}

func (state *runState) extendMiningDrySpell(seconds float64) {
	state.miningDrySeconds += seconds
}

func (state *runState) closeMiningDrySpell() {
	if state.miningDrySeconds <= 0 {
		return
	}
	state.outcome.LongestMiningDrySpell = max(state.outcome.LongestMiningDrySpell, state.miningDrySeconds)
	state.miningDrySeconds = 0
}

func (e *Engine) policyRepositionsOnEnergy(policy Policy) bool {
	switch policy {
	case Cautious, Explorer, Selective, Opportunist, Progression:
		return true
	default:
		return false
	}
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

func (e *Engine) recordTargetBiomeArrival(state *runState) {
	if state.outcome.ReachedTargetBiome {
		return
	}
	biome, known := state.cells.BiomeAt(state.movement.Position)
	if !known || biome.ID != state.targetBiome.ID {
		return
	}
	state.outcome.ReachedTargetBiome = true
	state.outcome.TimeToTargetBiome = state.now.Sub(state.started).Seconds()
	state.outcome.HullOnTargetBiomeArrival = state.miner.Hull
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
	state.closeMiningDrySpell()
	terminalGap := state.now.Sub(state.lastRewardAt).Seconds()
	if terminalGap >= 0 {
		state.outcome.LongestRewardGap = terminalGap
	}
	for _, interval := range state.rewardIntervals {
		state.outcome.LongestRewardGap = max(state.outcome.LongestRewardGap, interval)
	}
	state.outcome.AverageRewardInterval = mean(state.rewardIntervals)
	state.outcome.MedianRewardInterval = quantile(state.rewardIntervals, .5)
	outcome := state.outcome
	outcome.GameSeconds = state.now.Sub(state.started).Seconds()
	outcome.StationServiceSeconds = e.config.StationServiceDuration.Seconds()
	outcome.TotalExpeditionSeconds = outcome.GameSeconds + outcome.StationServiceSeconds
	outcome.HullAtEnd = state.miner.Hull
	outcome.HullLost = outcome.StartingHull - state.miner.Hull
	if outcome.TargetDecisions > 0 {
		outcome.AverageSelectionDistance = outcome.TargetSelectionDistance / float64(outcome.TargetDecisions)
		outcome.InRangeTargetSelectionRate = float64(outcome.InRangeTargetSelections) / float64(outcome.TargetDecisions)
		outcome.AverageVisibleOptions = float64(outcome.VisibleTargetOptions) / float64(outcome.TargetDecisions)
		outcome.AverageWellMatchedOptions = float64(outcome.WellMatchedTargetOptions) / float64(outcome.TargetDecisions)
		outcome.ChoiceWithAlternativesRate = float64(outcome.ChoicesWithAlternatives) / float64(outcome.TargetDecisions)
	}
	if outcome.TargetApproachLegs > 0 {
		outcome.AverageApproachSeconds = outcome.TargetApproachSeconds / float64(outcome.TargetApproachLegs)
	}
	if state.alternativeDistanceCount > 0 {
		outcome.MeanNearestAlternative = state.alternativeDistanceTotal / float64(state.alternativeDistanceCount)
	}
	if math.IsInf(outcome.MinimumSafetyMargin, 1) {
		outcome.MinimumSafetyMargin = 0
	}
	if outcome.MiningSeconds > 0 {
		var units uint32
		for _, quantity := range state.extracted {
			units += quantity
		}
		outcome.CargoUnitsExtracted = units
		outcome.CargoUnitsPerMiningMinute = float64(units) / outcome.MiningSeconds * 60
	}
	outcome.DistinctDiscoveries = len(state.extracted)
	outcome.Extracted = cloneCargo(state.extracted)
	for id, quantity := range state.extracted {
		outcome.GrossCargoValue += uint64(quantity) * uint64(e.resources[id].CreditValue)
	}
	if state.miner.CargoCapacity > 0 {
		outcome.CargoFillPercent = float64(outcome.CargoUnits) / float64(state.miner.CargoCapacity) * 100
	}
	if outcome.Died {
		outcome.CargoUnitsLost = outcome.CargoUnitsExtracted
		outcome.CargoValueLost = outcome.GrossCargoValue
		outcome.CargoUnits, outcome.Cargo, outcome.CreditsReturned = 0, map[string]uint32{}, 0
	}
	if outcome.TotalExpeditionSeconds > 0 {
		outcome.CreditsPerRealMinute = float64(outcome.CreditsReturned) / outcome.TotalExpeditionSeconds * 60
	}
	if outcome.MiningSeconds > 0 {
		outcome.TravelToMiningRatio = outcome.TravelSeconds / outcome.MiningSeconds
	}
	if outcome.GameSeconds > 0 {
		outcome.CargoUnitsPerGameMinute = float64(outcome.CargoUnitsExtracted) / outcome.GameSeconds * 60
		outcome.NonProductiveShare = max(0, outcome.GameSeconds-outcome.MiningSeconds) / outcome.GameSeconds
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
	Expedition          int      `json:"expedition"`
	ShipID              string   `json:"ship_id"`
	BiomeID             string   `json:"biome_id"`
	Died                bool     `json:"died"`
	ShipRecovered       bool     `json:"ship_recovered"`
	ShipLost            bool     `json:"ship_lost"`
	WasInsured          bool     `json:"was_insured"`
	CreditsEarned       uint64   `json:"credits_earned"`
	CreditBalance       uint64   `json:"credit_balance"`
	NewAchievements     []string `json:"new_achievements"`
	NewDiscoveries      []string `json:"new_discoveries"`
	TotalDiscoveries    int      `json:"total_discoveries"`
	PurchasedShips      []string `json:"purchased_ships"`
	PreparedShipID      string   `json:"prepared_ship_id"`
	GameSeconds         float64  `json:"game_seconds"`
	StationSeconds      float64  `json:"station_seconds"`
	CargoUnits          uint32   `json:"cargo_units"`
	ExtractedCargoUnits uint32   `json:"extracted_cargo_units"`
	CargoCapacity       uint32   `json:"cargo_capacity"`
	CargoValue          uint64   `json:"cargo_value"`
	ReturnReason        string   `json:"return_reason"`
	BiomeReached        string   `json:"biome_reached"`
	ReachedTargetBiome  bool     `json:"reached_target_biome"`
	StartingHull        float64  `json:"starting_hull"`
	HullOnArrival       float64  `json:"hull_on_arrival"`
	HullOnReturn        float64  `json:"hull_on_return"`
	HullAfterService    float64  `json:"hull_after_station_service"`
	SearchSeconds       float64  `json:"search_seconds"`
	AsteroidsVisited    int      `json:"asteroids_visited"`
	AsteroidsDepleted   int      `json:"asteroids_depleted"`
	AsteroidsAbandoned  int      `json:"asteroids_abandoned"`
	PreMinedTargets     int      `json:"premined_targets"`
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
	ShipsCollected           []string                   `json:"ships_collected"`
	Discoveries              []string                   `json:"discoveries"`
	Achievements             []string                   `json:"achievements"`
	Deaths                   uint64                     `json:"deaths"`
	InsuranceRecoveries      uint64                     `json:"insurance_recoveries"`
	ShipsLost                uint64                     `json:"ships_lost"`
	GameSeconds              float64                    `json:"game_seconds"`
	WallSeconds              float64                    `json:"wall_seconds"`
	StationTripsPerHour      float64                    `json:"station_trips_per_hour"`
	AverageExpeditionMinutes float64                    `json:"average_expedition_minutes"`
	SearchSeconds            float64                    `json:"search_seconds"`
	AsteroidsVisited         int                        `json:"asteroids_visited"`
	AsteroidsDepleted        int                        `json:"asteroids_depleted"`
	AsteroidsAbandoned       int                        `json:"asteroids_abandoned"`
	PreMinedTargets          int                        `json:"premined_targets"`
	UnlockedAt               map[string]CareerMilestone `json:"unlocked_at"`
	AffordableAt             map[string]CareerMilestone `json:"affordable_at"`
	PurchasedAt              map[string]CareerMilestone `json:"purchased_at"`
	Biomes                   []string                   `json:"biomes_reached"`
}

func (e *Engine) RunCareer(policy Policy, seed uint64, expeditions int) (Career, error) {
	account := persistence.Account{
		Credits: 0, SelectedShipID: "starter",
		Ships:       map[string]persistence.Ship{"starter": {Usable: true, Insured: true, Discoveries: map[string]struct{}{}}},
		Discoveries: map[string]struct{}{}, Achievements: map[string]struct{}{}, Titles: map[string]struct{}{},
	}
	career := Career{Policy: policy, Seed: seed, UnlockedAt: make(map[string]CareerMilestone), AffordableAt: make(map[string]CareerMilestone), PurchasedAt: make(map[string]CareerMilestone)}
	campaign := newCampaignWorld(seed, time.Unix(1_700_000_000, 0), 1)
	for expedition := 1; expedition <= expeditions; expedition++ {
		if err := e.runCareerExpedition(&account, policy, campaign, 0, seed, expedition, &career); err != nil {
			return Career{}, err
		}
	}
	return e.finishCareer(account, career), nil
}

// runCareerExpedition performs one station-to-station career step for one
// pilot slot inside a possibly shared campaign world. Solo careers pass a
// single-account world and pilot zero; crowd careers call it round-robin for
// every pilot sharing the same persistent asteroid state and clock.
func (e *Engine) runCareerExpedition(account *persistence.Account, policy Policy, campaign *campaignWorld, pilot int, seedBase uint64, expedition int, career *Career) error {
	shipID := e.chooseCareerShip(*account, policy)
	biomeID := e.chooseCareerBiome(*account, e.ships[shipID], policy, expedition)
	outcome, err := e.runExpedition(Scenario{ShipID: shipID, BiomeID: biomeID, Policy: policy, Seed: seedBase + uint64(expedition)*7919 + uint64(pilot)*104729, Pilot: pilot}, campaign)
	if err != nil {
		return err
	}
	recordCareerExpedition(account, outcome)
	// The authoritative server records discoveries from everything extracted
	// when an expedition ends, even when destruction subsequently loses cargo.
	var newDiscoveries []string
	for id := range outcome.Extracted {
		if _, known := account.Discoveries[id]; !known {
			newDiscoveries = append(newDiscoveries, id)
		}
		account.Discoveries[id] = struct{}{}
	}
	sort.Strings(newDiscoveries)
	newAchievements := progression.Evaluate(account, e.public.Achievements)
	shipRecovered, shipLost, wasInsured := false, false, false
	if outcome.Died {
		account.Statistics.Deaths++
		owned := account.Ships[shipID]
		wasInsured = owned.Insured
		recovered, remainsInsured := server.SimulationInsuranceOutcome(e.ships[shipID].InsuranceMode, owned.Insured)
		owned.Usable, owned.Insured = recovered, remainsInsured
		account.Ships[shipID] = owned
		shipRecovered, shipLost = recovered, !recovered
		if recovered {
			career.InsuranceRecoveries++
		} else {
			career.ShipsLost++
		}
	} else {
		account.Credits += outcome.CreditsReturned
		account.LifetimeScore += outcome.CreditsReturned
		account.Statistics.CreditsEarned += outcome.CreditsReturned
		newAchievements = append(newAchievements, progression.Evaluate(account, e.public.Achievements)...)
	}
	elapsedWallMinutes := (career.WallSeconds + outcome.GameSeconds + e.config.StationServiceDuration.Seconds()) / 60
	for _, candidate := range e.public.Ships {
		if candidate.ID == "starter" {
			continue
		}
		milestone := CareerMilestone{Expedition: expedition, WallMinutes: elapsedWallMinutes}
		if _, exists := career.UnlockedAt[candidate.ID]; !exists && progression.Unlocked(*account, candidate) {
			career.UnlockedAt[candidate.ID] = milestone
		}
		if _, exists := career.AffordableAt[candidate.ID]; !exists && account.Credits >= candidate.CreditCost {
			career.AffordableAt[candidate.ID] = milestone
		}
	}
	purchased := e.purchaseAvailable(account, policy)
	for _, shipID := range purchased {
		if _, recorded := career.PurchasedAt[shipID]; !recorded {
			career.PurchasedAt[shipID] = CareerMilestone{Expedition: expedition, WallMinutes: elapsedWallMinutes}
		}
	}
	nextShipID := e.chooseCareerShip(*account, policy)
	hullAfterService := e.settleCampaignHull(campaign, pilot, shipID, nextShipID, outcome, shipRecovered, shipLost)
	newAchievements = append(newAchievements, progression.Evaluate(account, e.public.Achievements)...)
	career.GameSeconds += outcome.GameSeconds
	career.WallSeconds += outcome.GameSeconds + e.config.StationServiceDuration.Seconds()
	reachedBiome := ""
	if outcome.ReachedTargetBiome {
		reachedBiome = biomeID
	}
	searchSeconds, asteroidsVisited, asteroidsDepleted, asteroidsAbandoned := outcome.SearchSeconds, outcome.AsteroidsVisited, outcome.AsteroidsDepleted, outcome.AsteroidsAbandoned
	preMinedTargets := outcome.AsteroidsMinedByOthers
	career.SearchSeconds += searchSeconds
	career.AsteroidsVisited += asteroidsVisited
	career.AsteroidsDepleted += asteroidsDepleted
	career.AsteroidsAbandoned += asteroidsAbandoned
	career.PreMinedTargets += preMinedTargets
	career.Events = append(career.Events, CareerEvent{
		Expedition: expedition, ShipID: shipID, BiomeID: biomeID, Died: outcome.Died,
		ShipRecovered: shipRecovered, ShipLost: shipLost, WasInsured: wasInsured,
		CreditsEarned: outcome.CreditsReturned, CreditBalance: account.Credits,
		NewAchievements: uniqueSorted(newAchievements), PurchasedShips: purchased, GameSeconds: outcome.GameSeconds,
		PreparedShipID: nextShipID,
		NewDiscoveries: newDiscoveries, TotalDiscoveries: len(account.Discoveries),
		StationSeconds: e.config.StationServiceDuration.Seconds(), CargoUnits: outcome.CargoUnits,
		ExtractedCargoUnits: outcome.CargoUnitsExtracted,
		CargoCapacity:       e.ships[shipID].CargoCapacity, CargoValue: outcome.CreditsReturned,
		ReturnReason: outcome.ReturnReason, BiomeReached: reachedBiome,
		ReachedTargetBiome: outcome.ReachedTargetBiome, StartingHull: outcome.StartingHull,
		HullOnArrival: outcome.HullOnTargetBiomeArrival, HullOnReturn: outcome.HullOnReturn, HullAfterService: hullAfterService,
		SearchSeconds: searchSeconds, AsteroidsVisited: asteroidsVisited,
		AsteroidsDepleted: asteroidsDepleted, AsteroidsAbandoned: asteroidsAbandoned,
		PreMinedTargets: preMinedTargets,
	})
	return nil
}

// finishCareer folds final account state into the career summary.
func (e *Engine) finishCareer(account persistence.Account, career Career) Career {
	career.Credits, career.Lifetime, career.Deaths = account.Credits, account.LifetimeScore, account.Statistics.Deaths
	if career.WallSeconds > 0 {
		career.StationTripsPerHour = float64(len(career.Events)) / career.WallSeconds * 3600
	}
	if len(career.Events) > 0 {
		career.AverageExpeditionMinutes = career.GameSeconds / float64(len(career.Events)) / 60
	}
	for id, ship := range account.Ships {
		career.ShipsCollected = append(career.ShipsCollected, id)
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
	sort.Strings(career.ShipsCollected)
	sort.Strings(career.Discoveries)
	sort.Strings(career.Achievements)
	biomeSet := make(map[string]struct{})
	for _, event := range career.Events {
		if event.BiomeReached != "" {
			biomeSet[event.BiomeReached] = struct{}{}
		}
	}
	for id := range biomeSet {
		career.Biomes = append(career.Biomes, id)
	}
	sort.Strings(career.Biomes)
	return career
}

// settleCampaignHull mirrors the authoritative station rules: docking fills
// energy immediately, while hull repair accrues over real docked time. The
// physical miner state is shared when the player selects a different authored
// ship, so runExpedition carries this absolute hull value into the next choice.
func (e *Engine) settleCampaignHull(campaign *campaignWorld, pilot int, shipID, nextShipID string, outcome Outcome, recovered, lost bool) float64 {
	ship, nextShip := e.ships[shipID], e.ships[nextShipID]
	if lost {
		// Production replaces a lost active ship with a usable docked ship at
		// full condition. The career policy then selects its next usable hull.
		campaign.setHull(pilot, nextShip.MaxHull, true)
		return nextShip.MaxHull
	}
	hull := outcome.HullAtEnd
	if recovered {
		hull = ship.MaxHull * ship.RecoveryHullPercent
	}
	// Station actions are modeled at arrival, leaving StationServiceDuration
	// for the next policy-selected hull to repair before departure. This makes
	// the duration a real turnaround budget instead of repairing the old hull
	// and switching at the final instant.
	hull = min(hull, nextShip.MaxHull)
	if nextShip.HullRepairSeconds > 0 {
		hull += nextShip.MaxHull / nextShip.HullRepairSeconds * e.config.StationServiceDuration.Seconds()
	}
	hull = min(nextShip.MaxHull, max(0, hull))
	campaign.setHull(pilot, hull, true)
	return hull
}

func recordCareerExpedition(account *persistence.Account, outcome Outcome) {
	account.Statistics.Expeditions++
	account.Statistics.DurationMillis += uint64(outcome.GameSeconds * 1000)
	account.Statistics.Distance += outcome.Distance
	account.Statistics.FurthestPoint = max(account.Statistics.FurthestPoint, outcome.FurthestDistance)
	account.Statistics.CargoUnits += uint64(outcome.CargoUnitsExtracted)
	account.Statistics.LargestCargoHaul = max(account.Statistics.LargestCargoHaul, uint64(outcome.CargoUnitsExtracted))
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
	// A greedy pilot stretches into the nearest ring beyond the ship's rating,
	// but only when the hull can physically reach that field with reserve.
	// Stretching into a band the ship cannot enter wastes the whole expedition,
	// so an unreachable stretch falls back to the deepest rated ring instead.
	if policy == Greedy && ship.RadiationResistance > 0 {
		stretch, fallback := "", ""
		deepestRated := math.Inf(-1)
		for _, biome := range e.public.Biomes {
			if biome.Radiation <= ship.RadiationResistance {
				if float64(biome.MinDistance) > deepestRated {
					deepestRated = float64(biome.MinDistance)
					fallback = biome.ID
				}
				continue
			}
			if stretch != "" && biome.MinDistance >= e.biomeMinDistance(stretch) {
				continue
			}
			if biome.RadiationDamagePerSecond <= 0 {
				continue
			}
			exposureBudget := .75 * ship.MaxHull / biome.RadiationDamagePerSecond
			reachSeconds := float64(biome.MinDistance) / ship.Speed
			if exposureBudget >= reachSeconds {
				stretch = biome.ID
			}
		}
		if stretch != "" {
			return stretch
		}
		if fallback != "" {
			return fallback
		}
	}
	for _, biome := range biomes {
		if biome.Radiation <= ship.RadiationResistance {
			return biome.ID
		}
	}
	return biomes[len(biomes)-1].ID
}

func (e *Engine) biomeMinDistance(id string) float64 {
	for _, biome := range e.public.Biomes {
		if biome.ID == id {
			return float64(biome.MinDistance)
		}
	}
	return math.Inf(1)
}

func (e *Engine) purchaseAvailable(account *persistence.Account, policy Policy) []string {
	ships := slices.Clone(e.public.Ships)
	sort.Slice(ships, func(i, j int) bool {
		if ships[i].CreditCost != ships[j].CreditCost {
			return ships[i].CreditCost < ships[j].CreditCost
		}
		return ships[i].ID < ships[j].ID
	})
	var candidates []gamecontent.Ship
	for _, ship := range ships {
		if ship.ID == "starter" || account.Ships[ship.ID].Usable || !progression.Unlocked(*account, ship) || account.Credits < ship.CreditCost {
			continue
		}
		candidates = append(candidates, ship)
	}
	if len(candidates) == 0 {
		return nil
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		left, right := careerPurchaseScore(candidates[i], policy), careerPurchaseScore(candidates[j], policy)
		if left != right {
			return left > right
		}
		if candidates[i].CreditCost != candidates[j].CreditCost {
			return candidates[i].CreditCost < candidates[j].CreditCost
		}
		return candidates[i].ID < candidates[j].ID
	})
	ship := candidates[0]
	if policy != Progression {
		bestOwned := math.Inf(-1)
		for id, owned := range account.Ships {
			if owned.Usable {
				bestOwned = max(bestOwned, careerPurchaseScore(e.ships[id], policy))
			}
		}
		// Goal-directed pilots save for a ship that improves their strategy.
		// Buying an unlocked but unused sidegrade was draining careers before
		// they could afford the hauler or specialist they actually preferred.
		if careerPurchaseScore(ship, policy) <= bestOwned {
			return nil
		}
	}
	account.Credits -= ship.CreditCost
	account.Ships[ship.ID] = persistence.Ship{Usable: true, Insured: ship.InsuranceMode != "never", Discoveries: map[string]struct{}{}}
	return []string{ship.ID}
}

func careerPurchaseScore(ship gamecontent.Ship, policy Policy) float64 {
	switch policy {
	case Explorer:
		return ship.Speed + ship.RadiationResistance*40 + ship.MiningRange*.1
	case Selective:
		return ship.DrillStrength*15 + ship.MiningSpeed*20 + ship.EnergyRegeneration*3
	case Greedy, Opportunist:
		return float64(ship.CargoCapacity)*3 + ship.MiningSpeed*20
	case Cautious:
		return ship.MaxHull + ship.RadiationResistance*60 + ship.Speed*.25
	case Reckless:
		return ship.MiningSpeed*30 + ship.DrillStrength*10 + ship.Speed*.5
	case Progression:
		// Progression deliberately samples breadth; affordability breaks ties so
		// one station visit cannot unrealistically purchase the whole catalogue.
		return 1_000_000 - float64(ship.CreditCost)
	default:
		return 0
	}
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
