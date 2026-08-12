// Package content loads and validates immutable authored gameplay snapshots.
package content

import (
	"fmt"
	"maps"
	"slices"
)

type Ship struct {
	ID                       string                `toml:"id"`
	Name                     string                `toml:"name"`
	Description              string                `toml:"description"`
	Role                     string                `toml:"role"`
	Visual                   string                `toml:"visual"`
	DefaultVisualVariationID string                `toml:"default_visual_variation_id"`
	VisualVariations         []ShipVisualVariation `toml:"visual_variation"`
	Speed                    float64               `toml:"speed"`
	CargoCapacity            uint32                `toml:"cargo_capacity"`
	BatteryCapacity          float64               `toml:"battery_capacity"`
	MaxHull                  float64               `toml:"max_hull"`
	HullRepairSeconds        float64               `toml:"hull_repair_seconds"`
	EnergyRegeneration       float64               `toml:"energy_regeneration"`
	MiningSpeed              float64               `toml:"mining_speed"`
	MiningEnergyPerSecond    float64               `toml:"mining_energy_per_second"`
	MiningRange              float64               `toml:"mining_range"`
	DrillStrength            float64               `toml:"drill_strength"`
	RadiationResistance      float64               `toml:"radiation_resistance"`
	InsuranceMode            string                `toml:"insurance_mode"`
	InsurancePricePercent    float64               `toml:"insurance_price_percent"`
	RecoveryHullPercent      float64               `toml:"recovery_hull_percent"`
	RecoveryEnergyPercent    float64               `toml:"recovery_energy_percent"`
	CreditCost               uint64                `toml:"credit_cost"`
	RequiredAchievementID    string                `toml:"required_achievement_id"`
}

// ShipVisualVariation is an authored ship skin/palette. ShaderUniforms are
// overrides layered over the presentation shader's established defaults; this
// keeps a palette compact while retaining a stable ID for future ownership and
// unlock state.
type ShipVisualVariation struct {
	ID             string             `toml:"id"`
	Name           string             `toml:"name"`
	ShaderUniforms map[string]float64 `toml:"shader_uniforms"`
}

type Biome struct {
	ID                       string                   `toml:"id"`
	Name                     string                   `toml:"name"`
	Background               string                   `toml:"background"`
	ExplorationSignificance  string                   `toml:"exploration_significance"`
	Radiation                float64                  `toml:"radiation"`
	RadiationDamagePerSecond float64                  `toml:"radiation_damage_per_second"`
	MinDistance              float64                  `toml:"min_distance"`
	MaxDistance              float64                  `toml:"max_distance"`
	DirectionDegrees         float64                  `toml:"direction_degrees"`
	ArcDegrees               float64                  `toml:"arc_degrees"`
	MinAsteroids             uint32                   `toml:"min_asteroids"`
	MaxAsteroids             uint32                   `toml:"max_asteroids"`
	FamilyWeights            []AsteroidFamilyWeight   `toml:"asteroid_family"`
	TemplateWeights          []AsteroidTemplateWeight `toml:"asteroid_template"`
}

type AsteroidFamilyWeight struct {
	FamilyID string  `toml:"family_id"`
	Weight   float64 `toml:"weight"`
}

type AsteroidTemplateWeight struct {
	TemplateID string  `toml:"template_id"`
	Weight     float64 `toml:"weight"`
}

type World struct {
	ID                      string                  `toml:"id"`
	StationID               string                  `toml:"station_id"`
	StationName             string                  `toml:"station_name"`
	StationVisual           string                  `toml:"station_visual"`
	StationX                float64                 `toml:"station_x"`
	StationY                float64                 `toml:"station_y"`
	SafeZoneRadius          float64                 `toml:"safe_zone_radius"`
	AsteroidFieldGeneration AsteroidFieldGeneration `toml:"asteroid_field_generation"`
}

type AsteroidFieldGeneration struct {
	MinAsteroids           uint32  `toml:"min_asteroids"`
	MaxAsteroids           uint32  `toml:"max_asteroids"`
	PlacementMarginRatio   float64 `toml:"placement_margin_ratio"`
	MinimumSeparationRatio float64 `toml:"minimum_separation_ratio"`
	BeltAsteroidRatio      float64 `toml:"belt_asteroid_ratio"`
	BeltLengthRatio        float64 `toml:"belt_length_ratio"`
	BeltThicknessRatio     float64 `toml:"belt_thickness_ratio"`
	StaticWeight           float64 `toml:"static_weight"`
	OrbitalWeight          float64 `toml:"orbital_weight"`
}

type AsteroidFamily struct {
	ID     string `toml:"id"`
	Name   string `toml:"name"`
	Visual string `toml:"visual"`
}

type Asteroid struct {
	ID               string  `toml:"id"`
	FamilyID         string  `toml:"family_id"`
	Motion           string  `toml:"motion"`
	GenerationWeight float64 `toml:"generation_weight"`
	SemiMajorAxis    float64 `toml:"semi_major_axis"`
	SemiMinorAxis    float64 `toml:"semi_minor_axis"`
	PeriodSeconds    float64 `toml:"period_seconds"`
	PhaseRadians     float64 `toml:"phase_radians"`
	MaxHP            uint32  `toml:"max_hp"`
	Resistance       float64 `toml:"resistance"`
	RespawnSeconds   float64 `toml:"respawn_seconds"`
}

type Resource struct {
	ID          string `toml:"id"`
	Name        string `toml:"name"`
	Icon        string `toml:"icon"`
	CreditValue uint32 `toml:"credit_value"`
}

type Achievement struct {
	ID          string `toml:"id"`
	Name        string `toml:"name"`
	Description string `toml:"description"`
	Icon        string `toml:"icon"`
	Condition   string `toml:"condition"`
	Threshold   uint64 `toml:"threshold"`
	Title       string `toml:"title"`
}

type LootEntry struct {
	ResourceID string  `toml:"resource_id"`
	Weight     float64 `toml:"weight"`
}

type LootTable struct {
	ID               string      `toml:"id"`
	AsteroidFamilyID string      `toml:"asteroid_family_id"`
	Entries          []LootEntry `toml:"entry"`
}

type Public struct {
	Version              string
	CompatibilityVersion uint64
	Ships                []Ship
	Biomes               []Biome
	AsteroidFamilies     []AsteroidFamily
	Asteroids            []Asteroid
	Resources            []Resource
	Achievements         []Achievement
	World                World
}

// Snapshot has no exported mutable fields. Accessors return copies so a loaded
// snapshot can safely be treated as immutable after it crosses an actor boundary.
type Snapshot struct {
	version    string
	public     Public
	lootTables map[string]LootTable
	warnings   []string
}

func newSnapshot(public Public, lootTables map[string]LootTable, warnings []string) *Snapshot {
	return newSnapshotWithVersion(public.Version, public, lootTables, warnings)
}

func newSnapshotWithVersion(version string, public Public, lootTables map[string]LootTable, warnings []string) *Snapshot {
	return &Snapshot{version: version, public: clonePublic(public), lootTables: cloneLootTables(lootTables), warnings: slices.Clone(warnings)}
}

func (s *Snapshot) Public() Public               { return clonePublic(s.public) }
func (s *Snapshot) Version() string              { return s.version }
func (s *Snapshot) PublicVersion() string        { return s.public.Version }
func (s *Snapshot) CompatibilityVersion() uint64 { return s.public.CompatibilityVersion }
func (s *Snapshot) Warnings() []string           { return slices.Clone(s.warnings) }

func (s *Snapshot) Ship(id string) (Ship, bool) {
	for _, ship := range s.public.Ships {
		if ship.ID == id {
			return ship, true
		}
	}
	return Ship{}, false
}

func (s *Snapshot) LootTableForFamily(familyID string) (LootTable, bool) {
	for _, table := range s.lootTables {
		if table.AsteroidFamilyID == familyID {
			table.Entries = slices.Clone(table.Entries)
			return table, true
		}
	}
	return LootTable{}, false
}

func (s *Snapshot) LootTable(id string) (LootTable, bool) {
	table, ok := s.lootTables[id]
	table.Entries = slices.Clone(table.Entries)
	return table, ok
}

func clonePublic(value Public) Public {
	value.Ships = slices.Clone(value.Ships)
	for i := range value.Ships {
		value.Ships[i].VisualVariations = slices.Clone(value.Ships[i].VisualVariations)
		for j := range value.Ships[i].VisualVariations {
			value.Ships[i].VisualVariations[j].ShaderUniforms = maps.Clone(value.Ships[i].VisualVariations[j].ShaderUniforms)
		}
	}
	value.Biomes = slices.Clone(value.Biomes)
	for i := range value.Biomes {
		value.Biomes[i].FamilyWeights = slices.Clone(value.Biomes[i].FamilyWeights)
		value.Biomes[i].TemplateWeights = slices.Clone(value.Biomes[i].TemplateWeights)
	}
	value.AsteroidFamilies = slices.Clone(value.AsteroidFamilies)
	value.Asteroids = slices.Clone(value.Asteroids)
	value.Resources = slices.Clone(value.Resources)
	value.Achievements = slices.Clone(value.Achievements)
	return value
}

func cloneLootTables(values map[string]LootTable) map[string]LootTable {
	cloned := maps.Clone(values)
	for id, table := range cloned {
		table.Entries = slices.Clone(table.Entries)
		cloned[id] = table
	}
	return cloned
}

// Activator owns the pending/active transition used at a simulation boundary.
type Activator struct {
	compatibilityVersion uint64
	active               *Snapshot
	pending              *Snapshot
}

func NewActivator(initial *Snapshot, compatibilityVersion uint64) (*Activator, error) {
	if initial == nil {
		return nil, fmt.Errorf("initial content snapshot is required")
	}
	if initial.CompatibilityVersion() != compatibilityVersion {
		return nil, fmt.Errorf("content compatibility version %d does not match server version %d", initial.CompatibilityVersion(), compatibilityVersion)
	}
	return &Activator{active: initial, compatibilityVersion: compatibilityVersion}, nil
}

func (a *Activator) Active() *Snapshot { return a.active }

func (a *Activator) Propose(candidate *Snapshot) error {
	if candidate == nil {
		return fmt.Errorf("candidate content snapshot is required")
	}
	if candidate.CompatibilityVersion() != a.compatibilityVersion {
		return fmt.Errorf("content compatibility version %d does not match server version %d", candidate.CompatibilityVersion(), a.compatibilityVersion)
	}
	a.pending = candidate
	return nil
}

// ActivatePending is called only by the owner at a world-tick boundary.
func (a *Activator) ActivatePending() (*Snapshot, bool) {
	if a.pending == nil || a.pending.Version() == a.active.Version() {
		a.pending = nil
		return a.active, false
	}
	a.active, a.pending = a.pending, nil
	return a.active, true
}
