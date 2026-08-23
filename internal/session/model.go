// Package session contains transport-independent session domain values.
package session

import (
	"github.com/ignoxx/spaceminer/internal/exploration"
	"maps"
	"slices"
	"time"
)

type Identity struct {
	AccountID   string
	SessionID   string
	DisplayName string
}

type ShipDefinition struct {
	ID, Name, Description, Role, Visual                          string
	DefaultVisualVariationID                                     string
	VisualVariations                                             []ShipVisualVariation
	InsuranceMode                                                string
	Speed, BatteryCapacity, MaxHull, EnergyRegeneration          float64
	MiningSpeed, MiningRange, DrillStrength, RadiationResistance float64
	MiningEnergyPerSecond                                        float64
	CargoCapacity                                                uint32
	CreditCost                                                   uint64
	RequiredAchievementID                                        string
	InsurancePricePercent                                        float64
}

type ShipVisualVariation struct {
	ID, Name       string
	ShaderUniforms map[string]float64
}

func (v ShipVisualVariation) Clone() ShipVisualVariation {
	v.ShaderUniforms = maps.Clone(v.ShaderUniforms)
	return v
}

func (s ShipDefinition) Clone() ShipDefinition {
	s.VisualVariations = slices.Clone(s.VisualVariations)
	for i := range s.VisualVariations {
		s.VisualVariations[i] = s.VisualVariations[i].Clone()
	}
	return s
}

type BiomeDefinition struct {
	ID, Name, Background, ExplorationSignificance string
	Radiation, MinDistance, MaxDistance           float64
	DirectionDegrees, ArcDegrees                  float64
	MinAsteroids, MaxAsteroids                    uint32
	AsteroidFamilies                              []AsteroidFamilyWeight
	AsteroidTemplates                             []AsteroidTemplateWeight
}
type AsteroidFamilyWeight struct {
	FamilyID string
	Weight   float64
}
type AsteroidTemplateWeight struct {
	TemplateID string
	Weight     float64
}
type WorldDefinition struct {
	ID, StationID, StationName, StationVisual string
	StationX, StationY, SafeZoneRadius        float64
	AsteroidFieldGeneration                   AsteroidFieldGeneration
}
type AsteroidFieldGeneration struct {
	MinAsteroids, MaxAsteroids                   uint32
	PlacementMarginRatio, MinimumSeparationRatio float64
	BeltAsteroidRatio, BeltLengthRatio           float64
	BeltThicknessRatio                           float64
	StaticWeight, OrbitalWeight                  float64
}
type AsteroidFamilyDefinition struct{ ID, Name, Visual string }
type AsteroidDefinition struct {
	ID, FamilyID, Motion                                    string
	GenerationWeight, SemiMajorAxis, SemiMinorAxis          float64
	PeriodSeconds, PhaseRadians, Resistance, RespawnSeconds float64
	MaxHP                                                   uint32
}
type ResourceDefinition struct {
	ID, Name, Icon string
	CreditValue    uint32
}
type AchievementDefinition struct {
	ID, Name, Description, Icon, Condition, Title string
	Threshold                                     uint64
}

type PublicContent struct {
	Version          string
	Ships            []ShipDefinition
	Biomes           []BiomeDefinition
	AsteroidFamilies []AsteroidFamilyDefinition
	Asteroids        []AsteroidDefinition
	Resources        []ResourceDefinition
	Achievements     []AchievementDefinition
	World            WorldDefinition
}

func (c PublicContent) Clone() PublicContent {
	c.Ships = slices.Clone(c.Ships)
	for i := range c.Ships {
		c.Ships[i] = c.Ships[i].Clone()
	}
	c.Biomes = slices.Clone(c.Biomes)
	for i := range c.Biomes {
		c.Biomes[i].AsteroidFamilies = slices.Clone(c.Biomes[i].AsteroidFamilies)
		c.Biomes[i].AsteroidTemplates = slices.Clone(c.Biomes[i].AsteroidTemplates)
	}
	c.AsteroidFamilies = slices.Clone(c.AsteroidFamilies)
	c.Asteroids = slices.Clone(c.Asteroids)
	c.Resources = slices.Clone(c.Resources)
	c.Achievements = slices.Clone(c.Achievements)
	return c
}

type WorldSnapshot struct {
	UniverseID     string
	PlayerShipID   string
	X              int64
	Y              int64
	World          WorldDefinition
	CurrentBiomeID string
	InSafeZone     bool
}

type InitialState struct {
	Identity            Identity
	Content             PublicContent
	World               WorldSnapshot
	Progression         AccountProgression
	PersonalMap         exploration.Map
	ExplorationTileSize float64
	RecentChat          []ChatMessage
}
type ChatMessage struct {
	ID                           uint64
	Timestamp                    time.Time
	DisplayName, AccountID, Text string
}

type AccountProgression struct {
	Credits, LifetimeScore uint64
}
