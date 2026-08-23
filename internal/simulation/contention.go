package simulation

import (
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"time"

	gamecontent "github.com/ignoxx/spaceminer/internal/content"
	"github.com/ignoxx/spaceminer/internal/mining"
	"github.com/ignoxx/spaceminer/internal/movement"
)

// ContentionLabReport isolates the multiplayer case production expedition
// simulations cannot see: several server-owned miners consuming one shared,
// finite asteroid. It intentionally excludes travel and target discovery.
type ContentionLabReport struct {
	Parameters     ReportParameters    `json:"parameters"`
	RunsPerMatchup int                 `json:"runs_per_matchup"`
	OrderModel     string              `json:"same_tick_order_model"`
	Homogeneous    []ContentionMatchup `json:"homogeneous_groups"`
	MixedPairs     []ContentionMatchup `json:"mixed_ship_pairs"`
}

type ContentionMatchup struct {
	Group                  string                       `json:"group"`
	ShipIDs                []string                     `json:"ship_ids"`
	TemplateID             string                       `json:"template_id"`
	FamilyID               string                       `json:"family_id"`
	MinerCount             int                          `json:"miner_count"`
	AsteroidHP             uint32                       `json:"asteroid_hp"`
	Resistance             float64                      `json:"resistance"`
	AggregateCargoCapacity uint32                       `json:"aggregate_cargo_capacity"`
	Runs                   int                          `json:"runs"`
	DepletionRate          float64                      `json:"depletion_rate"`
	MedianElapsedSeconds   float64                      `json:"median_elapsed_seconds"`
	P10ElapsedSeconds      float64                      `json:"p10_elapsed_seconds"`
	P90ElapsedSeconds      float64                      `json:"p90_elapsed_seconds"`
	MedianTotalCredits     float64                      `json:"median_total_credits"`
	P10TotalCredits        float64                      `json:"p10_total_credits"`
	P90TotalCredits        float64                      `json:"p90_total_credits"`
	MedianTopMinerShare    float64                      `json:"median_top_miner_cargo_share"`
	P90TopMinerShare       float64                      `json:"p90_top_miner_cargo_share"`
	MeanCargoGini          float64                      `json:"mean_cargo_gini"`
	ZeroRewardMinerRate    float64                      `json:"zero_reward_miner_rate"`
	FullHoldMinerRate      float64                      `json:"full_hold_miner_rate"`
	SpeedupVersusSolo      float64                      `json:"speedup_versus_solo,omitempty"`
	ParallelEfficiency     float64                      `json:"parallel_efficiency,omitempty"`
	Participants           []ContentionParticipantStats `json:"participants"`
}

type ContentionParticipantStats struct {
	ShipID                   string  `json:"ship_id"`
	Samples                  int     `json:"samples"`
	MeanCargoUnits           float64 `json:"mean_cargo_units"`
	P10CargoUnits            float64 `json:"p10_cargo_units"`
	MedianCargoUnits         float64 `json:"median_cargo_units"`
	P90CargoUnits            float64 `json:"p90_cargo_units"`
	MeanCargoShare           float64 `json:"mean_cargo_share"`
	P10CargoShare            float64 `json:"p10_cargo_share"`
	P90CargoShare            float64 `json:"p90_cargo_share"`
	MeanCredits              float64 `json:"mean_credits"`
	MeanActiveSeconds        float64 `json:"mean_active_seconds"`
	MeanEnergyWaitSeconds    float64 `json:"mean_energy_wait_seconds"`
	MeanEnergyStalls         float64 `json:"mean_energy_stalls"`
	ZeroRewardRate           float64 `json:"zero_reward_rate"`
	FullHoldRate             float64 `json:"full_hold_rate"`
	ExpectedUncontestedShare float64 `json:"expected_uncontested_rate_share"`
}

type contentionRun struct {
	depleted     float64
	elapsed      float64
	totalCredits float64
	topShare     float64
	gini         float64
	participants []contentionParticipantRun
}

type contentionParticipantRun struct {
	shipID        string
	cargo         float64
	share         float64
	credits       float64
	active        float64
	wait          float64
	stalls        float64
	zeroReward    float64
	fullHold      float64
	expectedShare float64
}

func (e *Engine) RunContentionLab(runs int) (ContentionLabReport, error) {
	if runs <= 0 {
		return ContentionLabReport{}, fmt.Errorf("contention lab runs must be positive")
	}
	report := ContentionLabReport{
		Parameters: e.ReportParameters(), RunsPerMatchup: runs,
		OrderModel: "deterministically shuffled every tick to sample production's unspecified session-map iteration order",
	}
	ships := append([]gamecontent.Ship(nil), e.public.Ships...)
	templates := append([]gamecontent.Asteroid(nil), e.public.Asteroids...)
	sort.Slice(ships, func(i, j int) bool { return ships[i].ID < ships[j].ID })
	sort.Slice(templates, func(i, j int) bool { return templates[i].ID < templates[j].ID })
	for index := range ships {
		ships[index] = scaledShip(ships[index], e.config)
	}
	for _, ship := range ships {
		for _, template := range templates {
			loot, ok := e.miningLoot(template.FamilyID)
			if !ok {
				return ContentionLabReport{}, fmt.Errorf("asteroid family %q has no hidden loot table", template.FamilyID)
			}
			for _, count := range []int{1, 2, 4} {
				group := make([]gamecontent.Ship, count)
				for i := range group {
					group[i] = ship
				}
				report.Homogeneous = append(report.Homogeneous, e.runContentionMatchup("homogeneous", group, template, loot, runs))
			}
		}
	}
	for left := 0; left < len(ships); left++ {
		for right := left + 1; right < len(ships); right++ {
			for _, template := range templates {
				loot, ok := e.miningLoot(template.FamilyID)
				if !ok {
					return ContentionLabReport{}, fmt.Errorf("asteroid family %q has no hidden loot table", template.FamilyID)
				}
				report.MixedPairs = append(report.MixedPairs, e.runContentionMatchup("mixed_pair", []gamecontent.Ship{ships[left], ships[right]}, template, loot, runs))
			}
		}
	}
	applyHomogeneousSpeedups(report.Homogeneous)
	return report, nil
}

func (e *Engine) runContentionMatchup(groupName string, ships []gamecontent.Ship, template gamecontent.Asteroid, loot []mining.LootEntry, runs int) ContentionMatchup {
	shipIDs := make([]string, len(ships))
	var capacity uint32
	for i, ship := range ships {
		shipIDs[i] = ship.ID
		capacity += ship.CargoCapacity
	}
	matchup := ContentionMatchup{
		Group: groupName, ShipIDs: shipIDs, TemplateID: template.ID, FamilyID: template.FamilyID,
		MinerCount: len(ships), AsteroidHP: template.MaxHP, Resistance: template.Resistance,
		AggregateCargoCapacity: capacity, Runs: runs,
	}
	values := make([]contentionRun, 0, runs)
	seedGroup := strings.Join(shipIDs, "+")
	for run := 0; run < runs; run++ {
		seed := ScenarioSeed(e.config.Seed, seedGroup, template.ID, Policy("contention"), run)
		values = append(values, e.runContentionCase(ships, template, loot, seed))
	}
	return summarizeContentionMatchup(matchup, values, ships, template)
}

func (e *Engine) runContentionCase(ships []gamecontent.Ship, template gamecontent.Asteroid, loot []mining.LootEntry, seed uint64) contentionRun {
	now := time.Unix(1_700_000_000, 0)
	asteroid := &mining.Asteroid{
		ID: "contested", TemplateID: template.ID, FamilyID: template.FamilyID,
		Position: movement.Point{}, MaxHP: template.MaxHP, HP: template.MaxHP,
		Resistance: template.Resistance, RespawnDelay: time.Duration(template.RespawnSeconds * float64(time.Second)),
	}
	players := make([]*mining.Player, len(ships))
	for index, ship := range ships {
		players[index] = &mining.Player{
			Position: movement.Point{}, Cargo: make(map[string]uint32), CargoCapacity: ship.CargoCapacity,
			Energy: ship.BatteryCapacity, BatteryCapacity: ship.BatteryCapacity, EnergyRegeneration: ship.EnergyRegeneration,
			MiningSpeed: ship.MiningSpeed, MiningEnergyPerSecond: ship.MiningEnergyPerSecond,
			MiningRange: ship.MiningRange, DrillStrength: ship.DrillStrength,
		}
		players[index].SelectTarget(asteroid.ID)
		players[index].StartMining()
	}
	lootRandom := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	orderRandom := rand.New(rand.NewPCG(seed^0xd1b54a32d192ed03, seed^0x94d049bb133111eb))
	order := make([]int, len(players))
	active := make([]float64, len(players))
	wait := make([]float64, len(players))
	stalls := make([]float64, len(players))
	credits := make([]float64, len(players))
	stalling := make([]bool, len(players))
	result := contentionRun{}
	for asteroid.HP > 0 && result.elapsed < e.config.MaxExpeditionDuration.Seconds() {
		allFull := true
		for index, player := range players {
			order[index] = index
			if player.CargoUsed < player.CargoCapacity {
				allFull = false
			}
		}
		if allFull {
			break
		}
		orderRandom.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
		now = now.Add(e.config.Step)
		result.elapsed += e.config.Step.Seconds()
		for _, index := range order {
			player := players[index]
			step := mining.Step(player, asteroid, loot, e.config.Step, now, lootRandom)
			active[index] += step.ActiveSeconds
			wait[index] += step.EnergyRecoverySeconds
			if player.EnergyLocked {
				if !stalling[index] {
					stalls[index]++
					stalling[index] = true
				}
			} else {
				stalling[index] = false
			}
			for resourceID, quantity := range step.Extracted {
				credits[index] += float64(quantity) * float64(e.resources[resourceID].CreditValue)
			}
		}
	}
	if asteroid.HP == 0 {
		result.depleted = 1
	}
	var totalCargo float64
	for _, player := range players {
		totalCargo += float64(player.CargoUsed)
	}
	shares := make([]float64, len(players))
	for index, player := range players {
		cargo := float64(player.CargoUsed)
		share := 0.0
		if totalCargo > 0 {
			share = cargo / totalCargo
		}
		shares[index] = share
		participant := contentionParticipantRun{
			shipID: ships[index].ID, cargo: cargo, share: share, credits: credits[index],
			active: active[index], wait: wait[index], stalls: stalls[index],
		}
		if cargo == 0 {
			participant.zeroReward = 1
		}
		if player.CargoUsed >= player.CargoCapacity {
			participant.fullHold = 1
		}
		result.totalCredits += credits[index]
		result.participants = append(result.participants, participant)
	}
	result.topShare = maximum(shares)
	result.gini = gini(shares)
	return result
}

func summarizeContentionMatchup(matchup ContentionMatchup, runs []contentionRun, ships []gamecontent.Ship, template gamecontent.Asteroid) ContentionMatchup {
	var depleted, elapsed, credits, topShare, ginis []float64
	byShip := make(map[string][]contentionParticipantRun)
	var zeroReward, fullHold float64
	for _, run := range runs {
		depleted, elapsed = append(depleted, run.depleted), append(elapsed, run.elapsed)
		credits, topShare, ginis = append(credits, run.totalCredits), append(topShare, run.topShare), append(ginis, run.gini)
		for _, participant := range run.participants {
			byShip[participant.shipID] = append(byShip[participant.shipID], participant)
			zeroReward += participant.zeroReward
			fullHold += participant.fullHold
		}
	}
	matchup.DepletionRate = mean(depleted)
	matchup.MedianElapsedSeconds, matchup.P10ElapsedSeconds, matchup.P90ElapsedSeconds = quantile(elapsed, .5), quantile(elapsed, .1), quantile(elapsed, .9)
	matchup.MedianTotalCredits, matchup.P10TotalCredits, matchup.P90TotalCredits = quantile(credits, .5), quantile(credits, .1), quantile(credits, .9)
	matchup.MedianTopMinerShare, matchup.P90TopMinerShare, matchup.MeanCargoGini = quantile(topShare, .5), quantile(topShare, .9), mean(ginis)
	participants := float64(len(runs) * len(ships))
	if participants > 0 {
		matchup.ZeroRewardMinerRate, matchup.FullHoldMinerRate = zeroReward/participants, fullHold/participants
	}
	var totalEffectiveRate float64
	for _, ship := range ships {
		totalEffectiveRate += ship.MiningSpeed * min(1, ship.DrillStrength/template.Resistance)
	}
	shipIDs := make([]string, 0, len(byShip))
	for id := range byShip {
		shipIDs = append(shipIDs, id)
	}
	sort.Strings(shipIDs)
	for _, id := range shipIDs {
		values := byShip[id]
		var cargo, share, participantCredits, active, wait, stalls, zeros, full []float64
		for _, value := range values {
			cargo, share = append(cargo, value.cargo), append(share, value.share)
			participantCredits, active = append(participantCredits, value.credits), append(active, value.active)
			wait, stalls = append(wait, value.wait), append(stalls, value.stalls)
			zeros, full = append(zeros, value.zeroReward), append(full, value.fullHold)
		}
		ship := ships[0]
		for _, candidate := range ships {
			if candidate.ID == id {
				ship = candidate
				break
			}
		}
		effectiveRate := ship.MiningSpeed * min(1, ship.DrillStrength/template.Resistance)
		expectedShare := 0.0
		if totalEffectiveRate > 0 {
			expectedShare = effectiveRate / totalEffectiveRate
		}
		matchup.Participants = append(matchup.Participants, ContentionParticipantStats{
			ShipID: id, Samples: len(values), MeanCargoUnits: mean(cargo),
			P10CargoUnits: quantile(cargo, .1), MedianCargoUnits: quantile(cargo, .5), P90CargoUnits: quantile(cargo, .9),
			MeanCargoShare: mean(share), P10CargoShare: quantile(share, .1), P90CargoShare: quantile(share, .9),
			MeanCredits: mean(participantCredits), MeanActiveSeconds: mean(active), MeanEnergyWaitSeconds: mean(wait), MeanEnergyStalls: mean(stalls),
			ZeroRewardRate: mean(zeros), FullHoldRate: mean(full), ExpectedUncontestedShare: expectedShare,
		})
	}
	return matchup
}

func applyHomogeneousSpeedups(matchups []ContentionMatchup) {
	type soloKey struct{ ship, template string }
	solo := make(map[soloKey]float64)
	for _, matchup := range matchups {
		if matchup.MinerCount == 1 && matchup.DepletionRate == 1 {
			solo[soloKey{ship: matchup.ShipIDs[0], template: matchup.TemplateID}] = matchup.MedianElapsedSeconds
		}
	}
	for index := range matchups {
		matchup := &matchups[index]
		baseline := solo[soloKey{ship: matchup.ShipIDs[0], template: matchup.TemplateID}]
		if baseline <= 0 || matchup.MedianElapsedSeconds <= 0 || matchup.DepletionRate < 1 {
			continue
		}
		matchup.SpeedupVersusSolo = baseline / matchup.MedianElapsedSeconds
		matchup.ParallelEfficiency = matchup.SpeedupVersusSolo / float64(matchup.MinerCount)
	}
}

func maximum(values []float64) float64 {
	result := 0.0
	for _, value := range values {
		result = max(result, value)
	}
	return result
}

func gini(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	ordered := append([]float64(nil), values...)
	sort.Float64s(ordered)
	var sum, weighted float64
	for index, value := range ordered {
		sum += value
		weighted += float64(index+1) * value
	}
	if sum == 0 {
		return 0
	}
	return (2*weighted)/(float64(len(ordered))*sum) - (float64(len(ordered))+1)/float64(len(ordered))
}
