package simulation

import (
	"fmt"
	"sort"
	"time"

	"github.com/ignoxx/spaceminer/internal/persistence"
)

// Crowd careers place several pilots in one persistent shared universe. The
// pilots alternate expeditions against the same asteroid state and clock, so
// the mode measures shared depletion, respawn windows, and search-cost pressure
// under serialized departures. It does not model concurrently travelling
// pilots; simultaneous same-rock extraction fairness is covered by the
// contention lab.
type CrowdConfig struct {
	Policies            []Policy
	GroupSizes          []int
	Runs                int
	Expeditions         int
	IncludeObservations bool
}

type CrowdObservation struct {
	Pilots             int     `json:"pilots"`
	Run                int     `json:"run"`
	Slot               int     `json:"slot"`
	Policy             Policy  `json:"policy"`
	Expedition         int     `json:"expedition"`
	BiomeID            string  `json:"biome_id"`
	GameSeconds        float64 `json:"game_seconds"`
	CreditsReturned    uint64  `json:"credits_returned"`
	Died               bool    `json:"died"`
	ReachedTargetBiome bool    `json:"reached_target_biome"`
	SearchSeconds      float64 `json:"search_seconds"`
	AsteroidsVisited   int     `json:"asteroids_visited"`
	AsteroidsDepleted  int     `json:"asteroids_depleted"`
	AsteroidsAbandoned int     `json:"asteroids_abandoned"`
	PreMinedTargets    int     `json:"premined_targets"`
}

type CrowdGroup struct {
	Pilots                   int                `json:"pilots"`
	Expeditions              int                `json:"expeditions"`
	MeanGameSeconds          float64            `json:"mean_game_seconds"`
	MeanSearchSeconds        float64            `json:"mean_search_seconds"`
	MedianSearchSeconds      float64            `json:"median_search_seconds"`
	MeanAsteroidsVisited     float64            `json:"mean_asteroids_visited"`
	MeanAsteroidsDepleted    float64            `json:"mean_asteroids_depleted"`
	MeanAsteroidsAbandoned   float64            `json:"mean_asteroids_abandoned"`
	PreMinedTargetShare      float64            `json:"premined_target_share"`
	MeanCreditsPerRealMinute float64            `json:"mean_credits_per_real_minute"`
	ProductiveReturnRate     float64            `json:"productive_return_rate"`
	DeathRate                float64            `json:"death_rate"`
	BiomeReachRate           float64            `json:"biome_reach_rate"`
	ByPolicy                 []CrowdPolicySlice `json:"by_policy,omitempty"`
	BySlot                   []CrowdSlotSlice   `json:"by_slot,omitempty"`
}

type CrowdPolicySlice struct {
	Policy                   Policy  `json:"policy"`
	Expeditions              int     `json:"expeditions"`
	MeanSearchSeconds        float64 `json:"mean_search_seconds"`
	MeanAsteroidsDepleted    float64 `json:"mean_asteroids_depleted"`
	PreMinedTargetShare      float64 `json:"premined_target_share"`
	MeanCreditsPerRealMinute float64 `json:"mean_credits_per_real_minute"`
}

type CrowdSlotSlice struct {
	Slot                     int     `json:"slot"`
	Expeditions              int     `json:"expeditions"`
	MeanSearchSeconds        float64 `json:"mean_search_seconds"`
	PreMinedTargetShare      float64 `json:"premined_target_share"`
	MeanCreditsPerRealMinute float64 `json:"mean_credits_per_real_minute"`
}

type CrowdReport struct {
	Parameters          ReportParameters   `json:"parameters"`
	Policies            []Policy           `json:"policies"`
	RunsPerGroup        int                `json:"runs_per_group"`
	ExpeditionsPerPilot int                `json:"expeditions_per_pilot"`
	Groups              []CrowdGroup       `json:"groups"`
	Observations        []CrowdObservation `json:"observations,omitempty"`
}

// RunCrowd executes one homogeneous-policy set of crowded universes for every
// requested group size plus the solo reference, all on deterministic seeds.
func (e *Engine) RunCrowd(config CrowdConfig) (*CrowdReport, error) {
	if len(config.Policies) == 0 {
		return nil, fmt.Errorf("crowd mode requires at least one policy")
	}
	if config.Runs <= 0 || config.Expeditions <= 0 {
		return nil, fmt.Errorf("crowd runs and expeditions must be positive")
	}
	sizes := config.GroupSizes
	if len(sizes) == 0 {
		sizes = []int{1, 2, 4, 8}
	}
	sort.Ints(sizes)
	service := e.config.StationServiceDuration.Seconds()
	report := &CrowdReport{
		Parameters:          e.ReportParameters(),
		Policies:            append([]Policy(nil), config.Policies...),
		RunsPerGroup:        config.Runs,
		ExpeditionsPerPilot: config.Expeditions,
	}
	for _, size := range sizes {
		if size <= 0 {
			return nil, fmt.Errorf("crowd group sizes must be positive")
		}
		var observations []CrowdObservation
		for run := 0; run < config.Runs; run++ {
			// Every group size replays the SAME deterministic worlds so the only
			// difference between groups is the number of competing pilots.
			worldSeed := ScenarioSeed(e.config.Seed, "crowd", "world", "paired", run)
			campaign := newCampaignWorld(worldSeed, time.Unix(1_700_000_000, 0), size)
			pilots := make([]crowdPilot, size)
			for slot := range pilots {
				pilots[slot] = crowdPilot{
					policy: config.Policies[slot%len(config.Policies)],
					account: persistence.Account{
						Credits: 0, SelectedShipID: "starter",
						Ships:       map[string]persistence.Ship{"starter": {Usable: true, Insured: true, Discoveries: map[string]struct{}{}}},
						Discoveries: map[string]struct{}{}, Achievements: map[string]struct{}{}, Titles: map[string]struct{}{},
					},
					career: Career{UnlockedAt: map[string]CareerMilestone{}, AffordableAt: map[string]CareerMilestone{}, PurchasedAt: map[string]CareerMilestone{}},
				}
			}
			for expedition := 1; expedition <= config.Expeditions; expedition++ {
				// Rotate which pilot departs first each round so no slot keeps a
				// systematic fresh-field advantage.
				first := (expedition - 1) % size
				for offset := 0; offset < size; offset++ {
					slot := (first + offset) % size
					pilot := &pilots[slot]
					before := len(pilot.career.Events)
					if err := e.runCareerExpedition(&pilot.account, pilot.policy, campaign, slot, worldSeed, expedition, &pilot.career); err != nil {
						return nil, fmt.Errorf("crowd size %d run %d slot %d: %w", size, run, slot, err)
					}
					event := pilot.career.Events[len(pilot.career.Events)-1]
					if len(pilot.career.Events) == before {
						continue
					}
					observations = append(observations, CrowdObservation{
						Pilots: size, Run: run, Slot: slot, Policy: pilot.policy, Expedition: expedition,
						BiomeID: event.BiomeID, GameSeconds: event.GameSeconds, CreditsReturned: event.CreditsEarned,
						Died: event.Died, ReachedTargetBiome: event.ReachedTargetBiome,
						SearchSeconds: event.SearchSeconds, AsteroidsVisited: event.AsteroidsVisited,
						AsteroidsDepleted: event.AsteroidsDepleted, AsteroidsAbandoned: event.AsteroidsAbandoned,
						PreMinedTargets: event.PreMinedTargets,
					})
				}
			}
		}
		report.Groups = append(report.Groups, e.summarizeCrowdGroup(size, service, observations))
		if config.IncludeObservations {
			report.Observations = append(report.Observations, observations...)
		}
	}
	return report, nil
}

type crowdPilot struct {
	policy  Policy
	account persistence.Account
	career  Career
}

func (e *Engine) summarizeCrowdGroup(pilots int, service float64, observations []CrowdObservation) CrowdGroup {
	group := CrowdGroup{Pilots: pilots, Expeditions: len(observations)}
	if len(observations) == 0 {
		return group
	}
	var search []float64
	var gameSeconds, credits float64
	var visited, depleted, abandoned, preMined, productive, deaths, reached int
	byPolicy := map[Policy][]CrowdObservation{}
	bySlot := map[int][]CrowdObservation{}
	for _, observation := range observations {
		search = append(search, observation.SearchSeconds)
		gameSeconds += observation.GameSeconds
		credits += float64(observation.CreditsReturned)
		visited += observation.AsteroidsVisited
		depleted += observation.AsteroidsDepleted
		abandoned += observation.AsteroidsAbandoned
		preMined += observation.PreMinedTargets
		if observation.CreditsReturned > 0 {
			productive++
		}
		if observation.Died {
			deaths++
		}
		if observation.ReachedTargetBiome {
			reached++
		}
		byPolicy[observation.Policy] = append(byPolicy[observation.Policy], observation)
		bySlot[observation.Slot] = append(bySlot[observation.Slot], observation)
	}
	n := float64(len(observations))
	visitedTotal := max(1, visited)
	group.MeanGameSeconds = gameSeconds / n
	group.MeanSearchSeconds = mean(search)
	group.MedianSearchSeconds = quantile(search, .5)
	group.MeanAsteroidsVisited = float64(visited) / n
	group.MeanAsteroidsDepleted = float64(depleted) / n
	group.MeanAsteroidsAbandoned = float64(abandoned) / n
	group.PreMinedTargetShare = float64(preMined) / float64(visitedTotal)
	group.MeanCreditsPerRealMinute = credits / (gameSeconds + float64(len(observations))*service) * 60
	group.ProductiveReturnRate = float64(productive) / n
	group.DeathRate = float64(deaths) / n
	group.BiomeReachRate = float64(reached) / n
	for policy, slice := range byPolicy {
		group.ByPolicy = append(group.ByPolicy, e.crowdPolicySlice(policy, service, slice))
	}
	sort.Slice(group.ByPolicy, func(i, j int) bool { return group.ByPolicy[i].Policy < group.ByPolicy[j].Policy })
	for slot := 0; slot < pilots; slot++ {
		if slice, ok := bySlot[slot]; ok {
			group.BySlot = append(group.BySlot, e.crowdSlotSlice(slot, service, slice))
		}
	}
	return group
}

func (e *Engine) crowdPolicySlice(policy Policy, service float64, observations []CrowdObservation) CrowdPolicySlice {
	slice := CrowdPolicySlice{Policy: policy, Expeditions: len(observations)}
	var search []float64
	var gameSeconds, credits float64
	var depleted, preMined, visited int
	for _, observation := range observations {
		search = append(search, observation.SearchSeconds)
		gameSeconds += observation.GameSeconds
		credits += float64(observation.CreditsReturned)
		depleted += observation.AsteroidsDepleted
		preMined += observation.PreMinedTargets
		visited += observation.AsteroidsVisited
	}
	n := float64(len(observations))
	slice.MeanSearchSeconds = mean(search)
	slice.MeanAsteroidsDepleted = float64(depleted) / n
	slice.PreMinedTargetShare = float64(preMined) / float64(max(1, visited))
	slice.MeanCreditsPerRealMinute = credits / (gameSeconds + float64(len(observations))*service) * 60
	return slice
}

func (e *Engine) crowdSlotSlice(slot int, service float64, observations []CrowdObservation) CrowdSlotSlice {
	slice := CrowdSlotSlice{Slot: slot, Expeditions: len(observations)}
	var search []float64
	var gameSeconds, credits float64
	var preMined, visited int
	for _, observation := range observations {
		search = append(search, observation.SearchSeconds)
		gameSeconds += observation.GameSeconds
		credits += float64(observation.CreditsReturned)
		preMined += observation.PreMinedTargets
		visited += observation.AsteroidsVisited
	}
	slice.MeanSearchSeconds = mean(search)
	slice.PreMinedTargetShare = float64(preMined) / float64(max(1, visited))
	slice.MeanCreditsPerRealMinute = credits / (gameSeconds + float64(len(observations))*service) * 60
	return slice
}
