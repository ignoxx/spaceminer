package mining

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/ignoxx/spaceminer/internal/movement"
)

func TestTargetAndIntentTransitionsAreIdempotent(t *testing.T) {
	p := Player{}
	if !p.SelectTarget("a") || p.SelectTarget("a") || !p.StartMining() || p.StartMining() {
		t.Fatal("target/start transitions were not idempotent")
	}
	if !p.SelectTarget("b") || p.MiningIntent || p.MiningActive {
		t.Fatal("target change did not clear mining")
	}
	if !p.StartMining() || !p.StopMining() || p.StopMining() {
		t.Fatal("stop transitions were not idempotent")
	}
}

func TestRangePauseAndResumePreservesIntent(t *testing.T) {
	p, asteroid := fixture()
	p.SelectTarget(asteroid.ID)
	p.StartMining()
	rng := rand.New(rand.NewPCG(1, 2))
	Step(&p, &asteroid, loot(), time.Second, time.Unix(1, 0), rng)
	if !p.MiningActive || asteroid.HP != 90 {
		t.Fatalf("initial mining = active %v, hp %d", p.MiningActive, asteroid.HP)
	}
	p.Position.X = 1000
	Step(&p, &asteroid, loot(), time.Second, time.Unix(2, 0), rng)
	if p.MiningActive || !p.MiningIntent || asteroid.HP != 90 {
		t.Fatalf("out of range = active %v intent %v hp %d", p.MiningActive, p.MiningIntent, asteroid.HP)
	}
	p.Position.X = 0
	Step(&p, &asteroid, loot(), time.Second, time.Unix(3, 0), rng)
	if !p.MiningActive || asteroid.HP != 80 {
		t.Fatalf("return = active %v hp %d", p.MiningActive, asteroid.HP)
	}
}

func TestOrbitalPositionAtAbsoluteTimeControlsMiningRange(t *testing.T) {
	p, asteroid := fixture()
	p.MiningRange = 20
	asteroid.Orbit = &Orbit{Center: movement.Point{}, SemiMajorAxis: 100, SemiMinorAxis: 10, Period: 10 * time.Second}
	p.SelectTarget(asteroid.ID)
	p.StartMining()
	rng := rand.New(rand.NewPCG(11, 12))
	Step(&p, &asteroid, loot(), 0, time.Unix(0, 0), rng)
	if p.MiningActive {
		t.Fatal("mining active while orbital asteroid was outside range")
	}
	Step(&p, &asteroid, loot(), 0, time.Unix(0, int64(2500*time.Millisecond)), rng)
	if !p.MiningActive {
		t.Fatal("mining did not resume when absolute-time orbit entered range")
	}
}

func TestAtomicExtractionHonorsCargoEnergyAndEquipment(t *testing.T) {
	p, asteroid := fixture()
	p.CargoCapacity = 3
	p.Energy = 1
	p.MiningEnergyPerSecond = 1
	p.SelectTarget(asteroid.ID)
	p.StartMining()
	result := Step(&p, &asteroid, loot(), time.Second, time.Unix(1, 0), rand.New(rand.NewPCG(3, 4)))
	if asteroid.HP != 97 || p.CargoUsed != 3 || result.Extracted["ferrite"] != 3 || p.Energy < 0 {
		t.Fatalf("atomic step = hp %d cargo %d loot %+v energy %v", asteroid.HP, p.CargoUsed, result.Extracted, p.Energy)
	}
	Step(&p, &asteroid, loot(), time.Second, time.Unix(2, 0), rand.New(rand.NewPCG(3, 4)))
	if asteroid.HP != 97 || p.CargoUsed != 3 || p.MiningActive {
		t.Fatal("full cargo allowed further extraction")
	}
}

func TestEnergyCostStopsAtCargoOrAsteroidLimit(t *testing.T) {
	for _, test := range []struct {
		name          string
		cargoCapacity uint32
		asteroidHP    uint32
	}{
		{name: "cargo fills", cargoCapacity: 1, asteroidHP: 100},
		{name: "asteroid depletes", cargoCapacity: 100, asteroidHP: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			p, asteroid := fixture()
			p.CargoCapacity = test.cargoCapacity
			p.Energy = 50
			p.BatteryCapacity = 100
			p.EnergyRegeneration = 2
			p.MiningEnergyPerSecond = 5
			asteroid.HP = test.asteroidHP
			p.SelectTarget(asteroid.ID)
			p.StartMining()

			result := Step(&p, &asteroid, loot(), time.Second, time.Unix(1, 0), rand.New(rand.NewPCG(9, 10)))

			// One unit at 10 HP/s takes 0.1s and costs 0.5 energy. The
			// remaining 0.9s regenerates 1.8 energy.
			if math.Abs(p.Energy-51.3) > 1e-9 {
				t.Fatalf("energy = %v, want 51.3", p.Energy)
			}
			if math.Abs(result.ActiveSeconds-.1) > 1e-9 || math.Abs(result.EnergySpent-.5) > 1e-9 || result.HPRemoved != 1 {
				t.Fatalf("authoritative mining measurements = %+v", result)
			}
		})
	}
}

func TestEmptyBatteryLocksMiningUntilQuarterCharge(t *testing.T) {
	p, asteroid := fixture()
	p.Energy = 1
	p.EnergyRegeneration = 10
	p.MiningEnergyPerSecond = 10
	p.SelectTarget(asteroid.ID)
	p.StartMining()
	rng := rand.New(rand.NewPCG(31, 32))

	Step(&p, &asteroid, loot(), time.Second, time.Unix(1, 0), rng)
	if !p.EnergyLocked || p.MiningActive {
		t.Fatalf("empty battery did not lock mining: energy=%v locked=%v active=%v", p.Energy, p.EnergyLocked, p.MiningActive)
	}

	Step(&p, &asteroid, loot(), time.Second, time.Unix(2, 0), rng)
	if !p.EnergyLocked || p.MiningActive {
		t.Fatalf("mining resumed below recovery threshold: energy=%v locked=%v active=%v", p.Energy, p.EnergyLocked, p.MiningActive)
	}
	Step(&p, &asteroid, loot(), 2*time.Second, time.Unix(4, 0), rng)
	if p.EnergyLocked {
		t.Fatalf("mining remained locked at recovery threshold: energy=%v", p.Energy)
	}
}

func TestPassiveRechargeUnlocksAnEmptyBattery(t *testing.T) {
	p := Player{Energy: 0, BatteryCapacity: 100, EnergyRegeneration: 10}
	p.EnergyLocked = true
	if got := EnergyRecoveryDuration(&p, 3*time.Second); got != 2500*time.Millisecond {
		t.Fatalf("recovery duration = %s, want 2.5s", got)
	}
	if !Recharge(&p, 2*time.Second) {
		t.Fatal("recharge did not report a state change")
	}
	if p.Energy != 20 || !p.EnergyLocked {
		t.Fatalf("partial recharge = energy %v locked %v", p.Energy, p.EnergyLocked)
	}
	if !Recharge(&p, 500*time.Millisecond) {
		t.Fatal("threshold recharge did not report a state change")
	}
	if p.Energy != 25 || p.EnergyLocked {
		t.Fatalf("threshold recharge = energy %v locked %v", p.Energy, p.EnergyLocked)
	}
}

func TestDepletedAsteroidRejectsMiningThenRespawns(t *testing.T) {
	p, asteroid := fixture()
	asteroid.HP = 1
	p.SelectTarget(asteroid.ID)
	p.StartMining()
	rng := rand.New(rand.NewPCG(5, 6))
	result := Step(&p, &asteroid, loot(), time.Second, time.Unix(10, 0), rng)
	if !result.Depleted || asteroid.HP != 0 || p.MiningIntent || p.MiningActive {
		t.Fatalf("depletion = %+v hp %d intent %v active %v", result, asteroid.HP, p.MiningIntent, p.MiningActive)
	}
	respawnAt := asteroid.RespawnAt
	Step(&p, &asteroid, loot(), time.Second, time.Unix(14, 0), rng)
	if asteroid.HP != 0 || asteroid.RespawnAt != respawnAt {
		t.Fatal("asteroid changed before its respawn deadline")
	}
	result = Step(&p, &asteroid, loot(), 0, time.Unix(15, 0), rng)
	if !result.Respawned || asteroid.HP != asteroid.MaxHP || p.MiningIntent || p.MiningActive {
		t.Fatalf("respawn = %+v hp %d intent %v active %v", result, asteroid.HP, p.MiningIntent, p.MiningActive)
	}
	if result := Step(&p, &asteroid, loot(), 0, time.Unix(16, 0), rng); result.Respawned {
		t.Fatal("asteroid respawned more than once")
	}
	if asteroid.HP != asteroid.MaxHP {
		t.Fatal("idle respawned asteroid lost HP without deliberate mining activation")
	}
	if !p.StartMining() {
		t.Fatal("deliberate mining activation was rejected after respawn")
	}
	Step(&p, &asteroid, loot(), time.Second, time.Unix(17, 0), rng)
	if asteroid.HP >= asteroid.MaxHP || !p.MiningActive {
		t.Fatal("deliberate mining activation did not restart extraction")
	}
}

func TestStaleMiningIntentIsClearedWhileAsteroidIsDepleted(t *testing.T) {
	p, asteroid := fixture()
	asteroid.HP = 0
	asteroid.RespawnAt = time.Unix(20, 0)
	p.SelectTarget(asteroid.ID)
	p.StartMining()

	result := Step(&p, &asteroid, loot(), time.Second, time.Unix(10, 0), rand.New(rand.NewPCG(5, 6)))

	if !result.Changed || p.MiningIntent || p.MiningActive || asteroid.HP != 0 {
		t.Fatalf("stale request = result %+v intent %v active %v hp %d", result, p.MiningIntent, p.MiningActive, asteroid.HP)
	}
}

func TestWeightedLootGeneration(t *testing.T) {
	p, asteroid := fixture()
	p.SelectTarget(asteroid.ID)
	p.StartMining()
	entries := []LootEntry{{ResourceID: "common", Weight: 1}, {ResourceID: "rare", Weight: 1}}
	result := Step(&p, &asteroid, entries, time.Second, time.Unix(1, 0), rand.New(rand.NewPCG(7, 8)))
	if len(result.Extracted) != 2 || result.Extracted["common"]+result.Extracted["rare"] != 10 {
		t.Fatalf("loot = %+v", result.Extracted)
	}
}

func fixture() (Player, Asteroid) {
	return Player{Cargo: make(map[string]uint32), CargoCapacity: 100, Energy: 100, BatteryCapacity: 100, EnergyRegeneration: 1, MiningSpeed: 10, MiningEnergyPerSecond: 1, MiningRange: 100, DrillStrength: 10},
		Asteroid{ID: "a", Position: movement.Point{X: 10}, MaxHP: 100, HP: 100, Resistance: 10, RespawnDelay: 5 * time.Second}
}

func loot() []LootEntry { return []LootEntry{{ResourceID: "ferrite", Weight: 1}} }
