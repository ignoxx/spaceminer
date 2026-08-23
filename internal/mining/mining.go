// Package mining contains the server-authoritative static asteroid mining state machine.
package mining

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/ignoxx/spaceminer/internal/movement"
)

type LootEntry struct {
	ResourceID string
	Weight     float64
}

type Asteroid struct {
	ID, TemplateID, FamilyID string
	BiomeID, FieldID         string
	Position, CellOrigin     movement.Point
	Orbit                    *Orbit
	MaxHP, HP                uint32
	Resistance               float64
	RespawnDelay             time.Duration
	RespawnAt                time.Time
}

// Orbit is an explicit, deterministic ellipse evaluated from absolute server
// time. It is gameplay geometry, not a physics simulation.
type Orbit struct {
	Center        movement.Point
	SemiMajorAxis float64
	SemiMinorAxis float64
	Period        time.Duration
	PhaseRadians  float64
}

func (o Orbit) PositionAt(now time.Time) movement.Point {
	periodSeconds := o.Period.Seconds()
	if periodSeconds <= 0 {
		return o.Center
	}
	elapsed := math.Mod(float64(now.UnixNano())/float64(time.Second), periodSeconds)
	angle := o.PhaseRadians + 2*math.Pi*elapsed/periodSeconds
	return movement.Point{
		X: o.Center.X + o.SemiMajorAxis*math.Cos(angle),
		Y: o.Center.Y + o.SemiMinorAxis*math.Sin(angle),
	}
}

func (a *Asteroid) PositionAt(now time.Time) movement.Point {
	if a.Orbit == nil {
		return a.Position
	}
	return a.Orbit.PositionAt(now)
}

func (a *Asteroid) UpdatePosition(now time.Time) { a.Position = a.PositionAt(now) }

type Player struct {
	Position                                    movement.Point
	TargetID                                    string
	MiningIntent, MiningActive                  bool
	EnergyLocked                                bool
	Cargo                                       map[string]uint32
	CargoUsed, CargoCapacity                    uint32
	Energy, BatteryCapacity, EnergyRegeneration float64
	Hull, MaxHull, HullRepairPerSecond          float64
	RadiationExposure                           float64
	MiningSpeed, MiningEnergyPerSecond          float64
	MiningRange, DrillStrength                  float64
	progress                                    float64
}

type Result struct {
	Extracted             map[string]uint32
	HPRemoved             uint32
	ExtractionAttempts    uint32
	ExtractionHits        uint32
	ExtractionMisses      uint32
	ActiveSeconds         float64
	EnergySpent           float64
	EnergyRecoverySeconds float64
	Depleted              bool
	Respawned             bool
	Changed               bool
}

func (a *Asteroid) Respawn(now time.Time) bool {
	if a.HP != 0 || a.RespawnAt.IsZero() || now.Before(a.RespawnAt) {
		return false
	}
	a.HP = a.MaxHP
	a.RespawnAt = time.Time{}
	return true
}

func (p *Player) SelectTarget(targetID string) bool {
	if p.TargetID == targetID {
		return false
	}
	p.TargetID = targetID
	p.MiningIntent = false
	p.MiningActive = false
	p.progress = 0
	return true
}

func (p *Player) StartMining() bool {
	if p.TargetID == "" || p.MiningIntent {
		return false
	}
	p.MiningIntent = true
	return true
}

func (p *Player) StopMining() bool {
	if !p.MiningIntent && !p.MiningActive {
		return false
	}
	p.MiningIntent = false
	p.MiningActive = false
	p.progress = 0
	return true
}

// Step applies one atomic authoritative mining step. Asteroid HP is removed
// only for cargo units granted by the same call.
func Step(p *Player, asteroid *Asteroid, loot []LootEntry, elapsed time.Duration, now time.Time, random *rand.Rand) Result {
	asteroid.UpdatePosition(now)
	result := Result{Extracted: make(map[string]uint32)}
	if p.Energy <= 0 {
		p.EnergyLocked = true
	}
	if asteroid.HP == 0 {
		if p.StopMining() {
			result.Changed = true
		}
		if asteroid.Respawn(now) {
			result.Respawned, result.Changed = true, true
		}
		result.EnergyRecoverySeconds = energyRecoveryDuration(p, elapsed.Seconds())
		regenerate(p, elapsed.Seconds())
		return result
	}
	wasActive := p.MiningActive
	p.MiningActive = valid(p, asteroid) && len(loot) > 0
	if wasActive != p.MiningActive {
		result.Changed = true
	}
	seconds := elapsed.Seconds()
	if seconds <= 0 {
		return result
	}
	if !p.MiningActive {
		result.EnergyRecoverySeconds = energyRecoveryDuration(p, seconds)
		regenerate(p, seconds)
		return result
	}

	efficiency := 1.0
	if asteroid.Resistance > p.DrillStrength {
		efficiency = p.DrillStrength / asteroid.Resistance
	}
	rate := p.MiningSpeed * efficiency
	activeSeconds := seconds
	if p.MiningEnergyPerSecond > 0 {
		activeSeconds = math.Min(activeSeconds, p.Energy/p.MiningEnergyPerSecond)
	}
	potential := p.progress + rate*activeSeconds
	units := uint32(math.Floor(potential + 1e-9))
	capacity := p.CargoCapacity - p.CargoUsed
	if units > capacity {
		units = capacity
	}
	if units > asteroid.HP {
		units = asteroid.HP
	}
	extractionSeconds := activeSeconds
	if units == capacity || units == asteroid.HP {
		extractionSeconds = math.Min(activeSeconds, math.Max(0, (float64(units)-p.progress)/rate))
	}
	result.ActiveSeconds = extractionSeconds
	p.progress = potential - float64(units)
	if units == capacity || units == asteroid.HP {
		p.progress = 0
	}
	result.EnergySpent = math.Min(p.Energy, p.MiningEnergyPerSecond*extractionSeconds)
	p.Energy = math.Max(0, p.Energy-result.EnergySpent)
	if p.Energy <= 0 {
		p.EnergyLocked = true
	}
	if p.Cargo == nil {
		p.Cargo = make(map[string]uint32)
	}
	for range units {
		resourceID := roll(loot, random)
		p.Cargo[resourceID]++
		result.Extracted[resourceID]++
	}
	p.CargoUsed += units
	asteroid.HP -= units
	result.HPRemoved = units
	result.ExtractionAttempts = units
	result.ExtractionHits = units
	if units > 0 {
		result.Changed = true
	}
	if asteroid.HP == 0 {
		asteroid.RespawnAt = now.Add(asteroid.RespawnDelay)
		result.Depleted = true
		p.StopMining()
	}
	result.EnergyRecoverySeconds = energyRecoveryDuration(p, seconds-extractionSeconds)
	regenerate(p, seconds-extractionSeconds)
	p.MiningActive = valid(p, asteroid)
	return result
}

// Recharge advances passive battery recovery when no materialized target is
// available. The server still owns when this is called; keeping the rule here
// ensures an unloaded target cannot strand a ship below its recovery threshold.
func Recharge(p *Player, elapsed time.Duration) bool {
	if p == nil || elapsed <= 0 {
		return false
	}
	previousEnergy, previousLocked := p.Energy, p.EnergyLocked
	if p.Energy <= 0 {
		p.EnergyLocked = true
	}
	regenerate(p, elapsed.Seconds())
	return previousEnergy != p.Energy || previousLocked != p.EnergyLocked
}

// EnergyRecoveryDuration reports how much of an inactive interval is spent
// below the lock-release threshold. Keeping the measurement beside Recharge
// lets simulation evidence use the production recovery rule without copying
// its threshold arithmetic.
func EnergyRecoveryDuration(p *Player, elapsed time.Duration) time.Duration {
	if p == nil || elapsed <= 0 {
		return 0
	}
	seconds := energyRecoveryDuration(p, elapsed.Seconds())
	return time.Duration(seconds * float64(time.Second))
}

func energyRecoveryDuration(p *Player, seconds float64) float64 {
	if p == nil || !p.EnergyLocked || seconds <= 0 {
		return 0
	}
	if p.EnergyRegeneration <= 0 {
		return seconds
	}
	needed := math.Max(0, p.BatteryCapacity*.25-p.Energy)
	return math.Min(seconds, needed/p.EnergyRegeneration)
}

func valid(p *Player, asteroid *Asteroid) bool {
	if !p.MiningIntent || p.TargetID != asteroid.ID || asteroid.HP == 0 || p.CargoUsed >= p.CargoCapacity || p.Energy <= 0 || p.EnergyLocked {
		return false
	}
	if p.MiningSpeed <= 0 || p.MiningRange <= 0 || p.DrillStrength <= 0 || p.MiningEnergyPerSecond <= 0 {
		return false
	}
	return math.Hypot(p.Position.X-asteroid.Position.X, p.Position.Y-asteroid.Position.Y) <= p.MiningRange
}

func regenerate(p *Player, seconds float64) {
	if seconds <= 0 {
		return
	}
	p.Energy = math.Min(p.BatteryCapacity, p.Energy+p.EnergyRegeneration*seconds)
	if p.EnergyLocked && p.BatteryCapacity > 0 && p.Energy >= p.BatteryCapacity*.25 {
		p.EnergyLocked = false
	}
}

func roll(entries []LootEntry, random *rand.Rand) string {
	total := 0.0
	for _, entry := range entries {
		total += entry.Weight
	}
	value := random.Float64() * total
	for _, entry := range entries {
		value -= entry.Weight
		if value < 0 {
			return entry.ResourceID
		}
	}
	return entries[len(entries)-1].ResourceID
}
