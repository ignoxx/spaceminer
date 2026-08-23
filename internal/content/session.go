package content

import "github.com/ignoxx/spaceminer/internal/session"

// SessionContent maps immutable authored public content into the
// transport-independent representation shared by the connected client and the
// offline showcase. Keeping this mapping here prevents those entry points from
// growing separate presentation definitions.
func (p Public) SessionContent() session.PublicContent {
	generation := p.World.AsteroidFieldGeneration
	result := session.PublicContent{Version: p.Version, World: session.WorldDefinition{
		ID: p.World.ID, StationID: p.World.StationID, StationName: p.World.StationName, StationVisual: p.World.StationVisual,
		StationX: p.World.StationX, StationY: p.World.StationY, SafeZoneRadius: p.World.SafeZoneRadius,
		AsteroidFieldGeneration: session.AsteroidFieldGeneration{
			MinAsteroids: generation.MinAsteroids, MaxAsteroids: generation.MaxAsteroids,
			PlacementMarginRatio: generation.PlacementMarginRatio, MinimumSeparationRatio: generation.MinimumSeparationRatio,
			BeltAsteroidRatio: generation.BeltAsteroidRatio, BeltLengthRatio: generation.BeltLengthRatio, BeltThicknessRatio: generation.BeltThicknessRatio,
			StaticWeight: generation.StaticWeight, OrbitalWeight: generation.OrbitalWeight,
		},
	}}
	for _, value := range p.Ships {
		ship := session.ShipDefinition{
			ID: value.ID, Name: value.Name, Description: value.Description, Role: value.Role, Visual: value.Visual,
			DefaultVisualVariationID: value.DefaultVisualVariationID,
			Speed:                    value.Speed, CargoCapacity: value.CargoCapacity, BatteryCapacity: value.BatteryCapacity, MaxHull: value.MaxHull,
			EnergyRegeneration: value.EnergyRegeneration, MiningSpeed: value.MiningSpeed, MiningRange: value.MiningRange,
			DrillStrength: value.DrillStrength, RadiationResistance: value.RadiationResistance,
			MiningEnergyPerSecond: value.MiningEnergyPerSecond, CreditCost: value.CreditCost,
			RequiredAchievementID: value.RequiredAchievementID, InsuranceMode: value.InsuranceMode,
			InsurancePricePercent: value.InsurancePricePercent,
		}
		for _, variation := range value.VisualVariations {
			ship.VisualVariations = append(ship.VisualVariations, session.ShipVisualVariation{
				ID: variation.ID, Name: variation.Name, ShaderUniforms: cloneUniforms(variation.ShaderUniforms),
			})
		}
		result.Ships = append(result.Ships, ship)
	}
	for _, value := range p.Biomes {
		biome := session.BiomeDefinition{ID: value.ID, Name: value.Name, Background: value.Background, ExplorationSignificance: value.ExplorationSignificance, Radiation: value.Radiation, MinDistance: value.MinDistance, MaxDistance: value.MaxDistance, DirectionDegrees: value.DirectionDegrees, ArcDegrees: value.ArcDegrees, MinAsteroids: value.MinAsteroids, MaxAsteroids: value.MaxAsteroids}
		for _, weight := range value.FamilyWeights {
			biome.AsteroidFamilies = append(biome.AsteroidFamilies, session.AsteroidFamilyWeight{FamilyID: weight.FamilyID, Weight: weight.Weight})
		}
		for _, weight := range value.TemplateWeights {
			biome.AsteroidTemplates = append(biome.AsteroidTemplates, session.AsteroidTemplateWeight{TemplateID: weight.TemplateID, Weight: weight.Weight})
		}
		result.Biomes = append(result.Biomes, biome)
	}
	for _, value := range p.AsteroidFamilies {
		result.AsteroidFamilies = append(result.AsteroidFamilies, session.AsteroidFamilyDefinition{ID: value.ID, Name: value.Name, Visual: value.Visual})
	}
	for _, value := range p.Asteroids {
		result.Asteroids = append(result.Asteroids, session.AsteroidDefinition{ID: value.ID, FamilyID: value.FamilyID, Motion: value.Motion, GenerationWeight: value.GenerationWeight, SemiMajorAxis: value.SemiMajorAxis, SemiMinorAxis: value.SemiMinorAxis, PeriodSeconds: value.PeriodSeconds, PhaseRadians: value.PhaseRadians, MaxHP: value.MaxHP, Resistance: value.Resistance, RespawnSeconds: value.RespawnSeconds})
	}
	for _, value := range p.Resources {
		result.Resources = append(result.Resources, session.ResourceDefinition{ID: value.ID, Name: value.Name, Icon: value.Icon, CreditValue: value.CreditValue})
	}
	for _, value := range p.Achievements {
		result.Achievements = append(result.Achievements, session.AchievementDefinition{ID: value.ID, Name: value.Name, Description: value.Description, Icon: value.Icon, Condition: value.Condition, Threshold: value.Threshold, Title: value.Title})
	}
	return result
}

func (s *Snapshot) SessionContent() session.PublicContent {
	if s == nil {
		return session.PublicContent{}
	}
	return s.Public().SessionContent()
}

func cloneUniforms(value map[string]float64) map[string]float64 {
	if value == nil {
		return nil
	}
	result := make(map[string]float64, len(value))
	for name, number := range value {
		result[name] = number
	}
	return result
}
