package server

import (
	"maps"
	"math"
	"time"

	"github.com/anthdm/hollywood/actor"
	gamecontent "github.com/ignoxx/spaceminer/internal/content"
	"github.com/ignoxx/spaceminer/internal/mining"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/worldcells"
	"github.com/mlange-42/ark/ecs"
)

func worldTemplates(public gamecontent.Public) []worldcells.Template {
	templates := make([]worldcells.Template, 0, len(public.Asteroids))
	for _, definition := range public.Asteroids {
		template := worldcells.Template{
			ID: definition.ID, FamilyID: definition.FamilyID, Weight: definition.GenerationWeight,
			MaxHP: definition.MaxHP, Resistance: definition.Resistance, RespawnDelay: time.Duration(definition.RespawnSeconds * float64(time.Second)),
		}
		if definition.Motion == "orbital" {
			template.Orbit = &mining.Orbit{
				SemiMajorAxis: definition.SemiMajorAxis,
				SemiMinorAxis: definition.SemiMinorAxis, Period: time.Duration(definition.PeriodSeconds * float64(time.Second)), PhaseRadians: definition.PhaseRadians,
			}
		}
		templates = append(templates, template)
	}
	return templates
}

// SimulationWorldTemplates exposes the exact authored-template conversion used
// by the authoritative world to maintained offline simulation tooling.
func SimulationWorldTemplates(public gamecontent.Public) []worldcells.Template {
	return worldTemplates(public)
}

func worldRules(public gamecontent.Public) (worldcells.World, []worldcells.Biome) {
	generation := public.World.AsteroidFieldGeneration
	world := worldcells.World{
		ID: public.World.ID, StationID: public.World.StationID, StationName: public.World.StationName, StationVisual: public.World.StationVisual,
		Station: movement.Point{X: public.World.StationX, Y: public.World.StationY}, SafeZoneRadius: public.World.SafeZoneRadius,
		Generation: worldcells.Generation{
			MinAsteroids: generation.MinAsteroids, MaxAsteroids: generation.MaxAsteroids,
			PlacementMarginRatio: generation.PlacementMarginRatio, MinimumSeparationRatio: generation.MinimumSeparationRatio,
			BeltAsteroidRatio: generation.BeltAsteroidRatio, BeltLengthRatio: generation.BeltLengthRatio, BeltThicknessRatio: generation.BeltThicknessRatio,
			StaticWeight: generation.StaticWeight, OrbitalWeight: generation.OrbitalWeight,
		},
	}
	biomes := make([]worldcells.Biome, 0, len(public.Biomes))
	for _, value := range public.Biomes {
		biome := worldcells.Biome{ID: value.ID, Name: value.Name, Background: value.Background, ExplorationSignificance: value.ExplorationSignificance, Radiation: value.Radiation, RadiationDamagePerSecond: value.RadiationDamagePerSecond, MinDistance: value.MinDistance, MaxDistance: value.MaxDistance, DirectionDegrees: value.DirectionDegrees, ArcDegrees: value.ArcDegrees, MinAsteroids: value.MinAsteroids, MaxAsteroids: value.MaxAsteroids}
		for _, weight := range value.FamilyWeights {
			biome.FamilyWeights = append(biome.FamilyWeights, worldcells.FamilyWeight{FamilyID: weight.FamilyID, Weight: weight.Weight})
		}
		for _, weight := range value.TemplateWeights {
			biome.TemplateWeights = append(biome.TemplateWeights, worldcells.TemplateWeight{TemplateID: weight.TemplateID, Weight: weight.Weight})
		}
		biomes = append(biomes, biome)
	}
	return world, biomes
}

// SimulationWorldRules exposes the exact authored world and biome conversion
// used by the authoritative world to maintained offline simulation tooling.
func SimulationWorldRules(public gamecontent.Public) (worldcells.World, []worldcells.Biome) {
	return worldRules(public)
}

func (w *worldActor) ensureMiner(shipID string) {
	if w.miners[shipID] != nil {
		w.applyMinerBalance(shipID, w.miners[shipID])
		return
	}
	player := &mining.Player{Cargo: make(map[string]uint32)}
	w.miners[shipID] = player
	w.applyMinerBalance(shipID, player)
	player.Energy = player.BatteryCapacity
	player.Hull = player.MaxHull
}

func (w *worldActor) applyMiningBalance(ctx *actor.Context, now time.Time) {
	for shipID, player := range w.miners {
		w.applyMinerBalance(shipID, player)
	}
	w.cells.SetTemplates(worldTemplates(w.content.Active().Public()))
	world, biomes := worldRules(w.content.Active().Public())
	w.cells.SetWorldRules(world, biomes)
	for _, entity := range w.asteroidEntities {
		w.world.RemoveEntity(entity)
	}
	w.asteroidEntities = make(map[string]ecs.Entity)
	change := w.cells.RematerializeActive(now)
	w.removeDeletedAsteroids(ctx, change.Unloaded)
	for _, asteroid := range change.Loaded {
		w.asteroidEntities[asteroid.ID] = w.asteroidMap.NewEntity(&asteroidComponent{Asteroid: asteroid})
	}
}

func (w *worldActor) removeDeletedAsteroids(ctx *actor.Context, asteroids []*mining.Asteroid) {
	for _, asteroid := range asteroids {
		for shipID, player := range w.miners {
			if player.TargetID != asteroid.ID {
				continue
			}
			wasActive := player.MiningActive
			player.SelectTarget("")
			for _, connected := range w.sessions {
				if connected.shipID == shipID {
					ctx.Send(connected.actor, playerMiningUpdate(player))
					break
				}
			}
			if wasActive {
				w.publishMining(ctx, MiningStateUpdate{ShipID: shipID, AsteroidID: asteroid.ID})
			}
		}
		for sessionID, connected := range w.sessions {
			if connected.asteroids[asteroid.ID] {
				delete(connected.asteroids, asteroid.ID)
				ctx.Send(connected.actor, EntityLeft{EntityID: asteroid.ID})
				w.sessions[sessionID] = connected
			}
		}
	}
}

func (w *worldActor) syncWorldCells(ctx *actor.Context, now time.Time) {
	positions := make([]movement.Point, 0, len(w.sessions))
	for _, connected := range w.sessions {
		positions = append(positions, w.ships[connected.shipID].At(now).Position)
	}
	change := w.cells.Reconcile(positions, now)
	for _, asteroid := range change.Unloaded {
		if entity, exists := w.asteroidEntities[asteroid.ID]; exists {
			w.world.RemoveEntity(entity)
			delete(w.asteroidEntities, asteroid.ID)
		}
		for sessionID, connected := range w.sessions {
			if connected.asteroids[asteroid.ID] {
				delete(connected.asteroids, asteroid.ID)
				ctx.Send(connected.actor, EntityLeft{EntityID: asteroid.ID})
				w.sessions[sessionID] = connected
			}
		}
		for shipID, player := range w.miners {
			if player.TargetID == asteroid.ID && player.MiningActive {
				player.MiningActive = false
				for _, connected := range w.sessions {
					if connected.shipID == shipID {
						ctx.Send(connected.actor, playerMiningUpdate(player))
						break
					}
				}
				w.publishMining(ctx, MiningStateUpdate{ShipID: shipID, AsteroidID: asteroid.ID})
			}
		}
	}
	for _, asteroid := range change.Loaded {
		w.asteroidEntities[asteroid.ID] = w.asteroidMap.NewEntity(&asteroidComponent{Asteroid: asteroid})
	}
}

func (w *worldActor) updateAsteroidPositions(now time.Time) {
	for _, asteroid := range w.asteroids {
		asteroid.UpdatePosition(now)
	}
}

func (w *worldActor) applyMinerBalance(shipID string, player *mining.Player) {
	definition, exists := w.content.Active().Ship(w.shipDefinitions[shipID])
	if !exists {
		return
	}
	player.CargoCapacity = definition.CargoCapacity
	player.BatteryCapacity = definition.BatteryCapacity
	player.MaxHull = definition.MaxHull
	player.HullRepairPerSecond = definition.MaxHull / definition.HullRepairSeconds
	player.EnergyRegeneration = definition.EnergyRegeneration
	player.MiningSpeed = definition.MiningSpeed
	player.MiningEnergyPerSecond = definition.MiningEnergyPerSecond
	player.MiningRange = definition.MiningRange
	player.DrillStrength = definition.DrillStrength
	if player.Energy > player.BatteryCapacity {
		player.Energy = player.BatteryCapacity
	}
	if player.Hull > player.MaxHull {
		player.Hull = player.MaxHull
	}
}

func (w *worldActor) selectTarget(ctx *actor.Context, sessionID, asteroidID string) {
	connected, exists := w.sessions[sessionID]
	if !exists {
		return
	}
	if asteroidID != "" {
		asteroid, exists := w.asteroids[asteroidID]
		if !exists || !connected.asteroids[asteroidID] {
			ctx.Send(connected.actor, MiningCommandRejected{Reason: "invalid asteroid target"})
			return
		}
		if asteroid.HP == 0 {
			ctx.Send(connected.actor, MiningCommandRejected{Reason: "asteroid is depleted"})
			return
		}
	}
	player := w.miners[connected.shipID]
	oldTarget, wasActive := player.TargetID, player.MiningActive
	if !player.SelectTarget(asteroidID) {
		return
	}
	ctx.Send(connected.actor, playerMiningUpdate(player))
	if wasActive {
		w.publishMining(ctx, MiningStateUpdate{ShipID: connected.shipID, AsteroidID: oldTarget})
	}
}

func (w *worldActor) setMiningIntent(ctx *actor.Context, sessionID string, requested bool) {
	connected, exists := w.sessions[sessionID]
	if !exists {
		return
	}
	player := w.miners[connected.shipID]
	wasActive := player.MiningActive
	var changed bool
	if requested {
		asteroid := w.asteroids[player.TargetID]
		if player.TargetID == "" {
			ctx.Send(connected.actor, MiningCommandRejected{Reason: "no asteroid selected"})
			return
		}
		if asteroid == nil || !connected.asteroids[player.TargetID] {
			ctx.Send(connected.actor, MiningCommandRejected{Reason: "invalid asteroid target"})
			return
		}
		changed = player.StartMining()
		if changed {
			now := time.Now()
			player.Position = w.ships[connected.shipID].At(now).Position
			loot := w.lootFor(asteroid.FamilyID)
			mining.Step(player, asteroid, loot, 0, now, w.random)
			if !player.MiningActive {
				ctx.Send(connected.actor, MiningCommandRejected{Reason: miningUnavailableReason(player, asteroid, len(loot) > 0)})
			}
		}
	} else {
		changed = player.StopMining()
	}
	if !changed {
		return
	}
	ctx.Send(connected.actor, playerMiningUpdate(player))
	if wasActive != player.MiningActive {
		w.publishMining(ctx, MiningStateUpdate{ShipID: connected.shipID, AsteroidID: player.TargetID, Active: player.MiningActive})
	}
}

func miningUnavailableReason(player *mining.Player, asteroid *mining.Asteroid, hasLoot bool) string {
	switch {
	case asteroid.HP == 0:
		return "asteroid is depleted"
	case player.CargoUsed >= player.CargoCapacity:
		return "cargo is full"
	case player.Energy <= 0:
		return "insufficient energy"
	case player.EnergyLocked:
		return "mining systems are recharging"
	case player.MiningSpeed <= 0 || player.MiningRange <= 0 || player.DrillStrength <= 0 || player.MiningEnergyPerSecond <= 0:
		return "mining systems are unavailable"
	case !hasLoot:
		return "asteroid resources are unavailable"
	case pointDistance(player.Position, asteroid.Position) > player.MiningRange:
		return "asteroid is out of mining range"
	default:
		return "mining is unavailable"
	}
}

func (w *worldActor) stepMining(ctx *actor.Context, now time.Time) {
	targeted := make(map[string]bool)
	changedAsteroids := make(map[string]*mining.Asteroid)
	depletedAsteroids := make(map[string]struct{})
	for _, connected := range w.sessions {
		player := w.miners[connected.shipID]
		if player == nil {
			continue
		}
		asteroid := w.asteroids[player.TargetID]
		if asteroid == nil {
			if mining.Recharge(player, worldTickInterval) {
				ctx.Send(connected.actor, playerMiningUpdate(player))
			}
			continue
		}
		targeted[asteroid.ID] = true
		wasActive, oldEnergy := player.MiningActive, player.Energy
		result := mining.Step(player, asteroid, w.lootFor(asteroid.FamilyID), worldTickInterval, now, w.random)
		if result.Changed {
			// Many players may mine one shared asteroid during the same fixed
			// tick. Publish its final authoritative state once, not one
			// intermediate essential message per miner.
			changedAsteroids[asteroid.ID] = asteroid
		}
		if result.Depleted {
			depletedAsteroids[asteroid.ID] = struct{}{}
		}
		if result.Respawned {
			// A recovered stale request from the depleted incarnation must not
			// resume for another miner later in this same world tick.
			w.endMiningForDepletedAsteroid(ctx, asteroid.ID)
		}
		if wasActive != player.MiningActive {
			w.publishMining(ctx, MiningStateUpdate{ShipID: connected.shipID, AsteroidID: player.TargetID, Active: player.MiningActive})
		}
		if result.Changed || oldEnergy != player.Energy {
			ctx.Send(connected.actor, playerMiningUpdate(player))
		}
		if len(result.Extracted) > 0 {
			definitionID := w.shipDefinitions[connected.shipID]
			byShip := w.cargoOrigins[connected.shipID]
			if byShip == nil {
				byShip = make(map[string]map[string]uint32)
				w.cargoOrigins[connected.shipID] = byShip
			}
			resources := byShip[definitionID]
			if resources == nil {
				resources = make(map[string]uint32)
				byShip[definitionID] = resources
			}
			for resourceID, quantity := range result.Extracted {
				resources[resourceID] += quantity
				if journey := w.expeditions[connected.shipID]; journey != nil {
					journey.Extracted[resourceID] += quantity
				}
			}
			ctx.Send(connected.actor, cargoUpdate(player))
			ctx.Send(connected.actor, LootUpdate{Extracted: maps.Clone(result.Extracted)})
		}
	}
	for asteroidID := range depletedAsteroids {
		w.endMiningForDepletedAsteroid(ctx, asteroidID)
	}
	for _, asteroid := range changedAsteroids {
		w.publishAsteroid(ctx, asteroid)
	}
	for id, asteroid := range w.asteroids {
		if targeted[id] {
			continue
		}
		if asteroid.Respawn(now) {
			w.publishAsteroid(ctx, asteroid)
		}
	}
}

func (w *worldActor) endMiningForDepletedAsteroid(ctx *actor.Context, asteroidID string) {
	for _, connected := range w.sessions {
		player := w.miners[connected.shipID]
		if player.TargetID != asteroidID || (!player.MiningIntent && !player.MiningActive) {
			continue
		}
		wasActive := player.MiningActive
		player.StopMining()
		ctx.Send(connected.actor, playerMiningUpdate(player))
		if wasActive {
			w.publishMining(ctx, MiningStateUpdate{ShipID: connected.shipID, AsteroidID: asteroidID})
		}
	}
}

func (w *worldActor) lootFor(familyID string) []mining.LootEntry {
	table, exists := w.content.Active().LootTableForFamily(familyID)
	if !exists {
		return nil
	}
	entries := make([]mining.LootEntry, len(table.Entries))
	for i, entry := range table.Entries {
		entries[i] = mining.LootEntry{ResourceID: entry.ResourceID, Weight: entry.Weight}
	}
	return entries
}

func (w *worldActor) initialAsteroidInterest(connected *worldSession, now time.Time) ([]mining.Asteroid, []MiningStateUpdate) {
	observer := w.ships[connected.shipID].At(now).Position
	var asteroids []mining.Asteroid
	var active []MiningStateUpdate
	for id, asteroid := range w.asteroids {
		if pointDistance(observer, asteroid.Position) > w.config.FarRadius {
			continue
		}
		connected.asteroids[id] = true
		asteroids = append(asteroids, *asteroid)
		for shipID, player := range w.miners {
			if player.MiningActive && player.TargetID == id {
				active = append(active, MiningStateUpdate{ShipID: shipID, AsteroidID: id, Active: true})
			}
		}
	}
	return asteroids, active
}

func (w *worldActor) recalculateAsteroidInterest(ctx *actor.Context, connected *worldSession, now time.Time) {
	observer := w.ships[connected.shipID].At(now).Position
	for id, asteroid := range w.asteroids {
		interested := connected.asteroids[id]
		limit := w.config.FarRadius
		if interested {
			limit *= 1 + w.config.LeaveHysteresis
		}
		relevant := pointDistance(observer, asteroid.Position) <= limit
		switch {
		case relevant && !interested:
			connected.asteroids[id] = true
			ctx.Send(connected.actor, AsteroidUpdate{Asteroid: *asteroid})
			for shipID, player := range w.miners {
				if player.MiningActive && player.TargetID == id {
					ctx.Send(connected.actor, MiningStateUpdate{ShipID: shipID, AsteroidID: id, Active: true})
				}
			}
		case !relevant && interested:
			delete(connected.asteroids, id)
			ctx.Send(connected.actor, EntityLeft{EntityID: id})
		}
	}
}

func (w *worldActor) publishAsteroid(ctx *actor.Context, asteroid *mining.Asteroid) {
	for _, connected := range w.sessions {
		if connected.asteroids[asteroid.ID] {
			ctx.Send(connected.actor, AsteroidUpdate{Asteroid: *asteroid})
		}
	}
}

func (w *worldActor) publishMining(ctx *actor.Context, update MiningStateUpdate) {
	for _, connected := range w.sessions {
		if connected.asteroids[update.AsteroidID] {
			ctx.Send(connected.actor, update)
		}
	}
}

func playerMiningUpdate(player *mining.Player) PlayerMiningUpdate {
	return PlayerMiningUpdate{TargetID: player.TargetID, MiningIntent: player.MiningIntent, MiningActive: player.MiningActive, Energy: player.Energy, Hull: player.Hull, MaxHull: player.MaxHull, MaxEnergy: player.BatteryCapacity, Radiation: player.RadiationExposure}
}

func cargoUpdate(player *mining.Player) CargoUpdate {
	return CargoUpdate{Used: player.CargoUsed, Capacity: player.CargoCapacity, Items: maps.Clone(player.Cargo)}
}

func pointDistance(a, b movement.Point) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) }
