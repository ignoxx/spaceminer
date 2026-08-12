package content

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

type metadata struct {
	CompatibilityVersion uint64 `toml:"compatibility_version"`
}

type ValidationError struct{ Problems []string }

func (e *ValidationError) Error() string {
	return "invalid authored content:\n - " + strings.Join(e.Problems, "\n - ")
}

var stableID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// Ship palette uniforms are a public authored-content contract. Runtime-only
// inputs such as Time and Throttle deliberately stay under presentation code's
// control and cannot be captured by a skin.
var shipPaletteUniforms = map[string]struct{}{
	"RecolorOn":    {},
	"MainHueStart": {}, "MainHueEnd": {}, "MainHueNew": {}, "MainBrightNew": {}, "MainValNew": {}, "MainOn": {},
	"SecondHueStart": {}, "SecondHueEnd": {}, "SecondHueNew": {}, "SecondBrightNew": {}, "SecondValNew": {}, "SecondOn": {},
	"ThirdHueStart": {}, "ThirdHueEnd": {}, "ThirdHueNew": {}, "ThirdBrightNew": {}, "ThirdValNew": {}, "ThirdOn": {},
	"EngineHueStart": {}, "EngineHueEnd": {}, "EngineHueNew": {}, "EngineBrightNew": {}, "EngineValNew": {}, "EngineOn": {},
	"LightHueStart": {}, "LightHueEnd": {}, "LightHueNew": {}, "LightBrightNew": {}, "LightValNew": {}, "LightOn": {},
	"OutlineOn": {}, "NormalMapOn": {}, "LightAngle": {}, "LightZ": {}, "ShadowDarkness": {},
	"RimStrength": {}, "RimColorR": {}, "RimColorG": {}, "RimColorB": {}, "GlowStrength": {}, "GlowRadius": {},
}

func Load(sourceRoot, assetRoot string) (*Snapshot, error) {
	files, err := tomlFiles(sourceRoot)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("load authored content from %q: no TOML files found", sourceRoot)
	}
	hash := sha256.New()
	publicHash := sha256.New()
	var public Public
	lootTables := make(map[string]LootTable)
	problems := make([]string, 0)
	for _, path := range files {
		relative, _ := filepath.Rel(sourceRoot, path)
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", filepath.ToSlash(relative), readErr))
			continue
		}
		_, _ = hash.Write([]byte(filepath.ToSlash(relative)))
		_, _ = hash.Write(data)
		if strings.HasPrefix(filepath.ToSlash(relative), "public/") {
			_, _ = publicHash.Write([]byte(filepath.ToSlash(relative)))
			_, _ = publicHash.Write(data)
		}
		decode := func(target any) {
			meta, decodeErr := toml.Decode(string(data), target)
			if decodeErr != nil {
				problems = append(problems, fmt.Sprintf("%s: %v", filepath.ToSlash(relative), decodeErr))
				return
			}
			if undecoded := meta.Undecoded(); len(undecoded) > 0 {
				problems = append(problems, fmt.Sprintf("%s: unknown field %q", filepath.ToSlash(relative), undecoded[0].String()))
			}
		}
		slash := filepath.ToSlash(relative)
		switch {
		case slash == "public/content.toml":
			var value metadata
			decode(&value)
			public.CompatibilityVersion = value.CompatibilityVersion
		case strings.HasPrefix(slash, "public/ships/"):
			var value Ship
			decode(&value)
			public.Ships = append(public.Ships, value)
		case strings.HasPrefix(slash, "public/biomes/"):
			var value Biome
			decode(&value)
			public.Biomes = append(public.Biomes, value)
		case strings.HasPrefix(slash, "public/world/"):
			var value World
			decode(&value)
			if public.World.ID != "" {
				problems = append(problems, "public content must define exactly one world")
			}
			public.World = value
		case strings.HasPrefix(slash, "public/asteroid_families/"):
			var value AsteroidFamily
			decode(&value)
			public.AsteroidFamilies = append(public.AsteroidFamilies, value)
		case strings.HasPrefix(slash, "public/asteroids/"):
			var value Asteroid
			decode(&value)
			public.Asteroids = append(public.Asteroids, value)
		case strings.HasPrefix(slash, "public/resources/"):
			var value Resource
			decode(&value)
			public.Resources = append(public.Resources, value)
		case strings.HasPrefix(slash, "public/achievements/"):
			var value Achievement
			decode(&value)
			public.Achievements = append(public.Achievements, value)
		case strings.HasPrefix(slash, "server/loot_tables/"):
			var value LootTable
			decode(&value)
			if _, duplicate := lootTables[value.ID]; duplicate && value.ID != "" {
				problems = append(problems, fmt.Sprintf("%s: duplicate loot table id %q", slash, value.ID))
			}
			lootTables[value.ID] = value
		default:
			problems = append(problems, fmt.Sprintf("%s: TOML file is not in a supported content group", slash))
		}
	}
	version := hex.EncodeToString(hash.Sum(nil))[:16]
	public.Version = hex.EncodeToString(publicHash.Sum(nil))[:16]
	problems = append(problems, validate(public, lootTables)...)
	if len(problems) > 0 {
		return nil, &ValidationError{Problems: problems}
	}
	warnings := missingVisuals(public, assetRoot)
	return newSnapshotWithVersion(version, public, lootTables, warnings), nil
}

func tomlFiles(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && strings.EqualFold(filepath.Ext(path), ".toml") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read authored content directory %q: %w", root, err)
	}
	sort.Strings(files)
	return files, nil
}

func validate(public Public, lootTables map[string]LootTable) []string {
	var problems []string
	if public.CompatibilityVersion == 0 {
		problems = append(problems, "public/content.toml: compatibility_version must be positive")
	}
	ships := make(map[string]struct{})
	biomes := make(map[string]struct{})
	families := make(map[string]struct{})
	asteroids := make(map[string]struct{})
	resources := make(map[string]struct{})
	achievements := make(map[string]struct{})
	checkID := func(kind, id string, seen map[string]struct{}) {
		if !stableID.MatchString(id) {
			problems = append(problems, fmt.Sprintf("%s id %q must match %s", kind, id, stableID))
			return
		}
		if _, exists := seen[id]; exists {
			problems = append(problems, fmt.Sprintf("duplicate %s id %q", kind, id))
		}
		seen[id] = struct{}{}
	}
	for _, value := range public.Ships {
		checkID("ship", value.ID, ships)
		if value.Name == "" || value.Description == "" || value.Role == "" {
			problems = append(problems, fmt.Sprintf("ship %q: name, description, and role are required", value.ID))
		}
		if value.Speed <= 0 || value.CargoCapacity == 0 || value.BatteryCapacity <= 0 || value.MaxHull <= 0 || value.HullRepairSeconds <= 0 || value.EnergyRegeneration <= 0 || value.MiningSpeed <= 0 || value.MiningEnergyPerSecond <= 0 || value.MiningRange <= 0 || value.DrillStrength <= 0 || value.RadiationResistance < 0 {
			problems = append(problems, fmt.Sprintf("ship %q: gameplay statistics must be positive (radiation_resistance may be zero)", value.ID))
		}
		if value.InsuranceMode != "unlimited" && value.InsuranceMode != "one_time_included" && value.InsuranceMode != "never" {
			problems = append(problems, fmt.Sprintf("ship %q: insurance_mode must be unlimited, one_time_included, or never", value.ID))
		}
		if value.InsurancePricePercent < 0 || value.InsurancePricePercent > 1 || value.RecoveryHullPercent <= 0 || value.RecoveryHullPercent > 1 || value.RecoveryEnergyPercent <= 0 || value.RecoveryEnergyPercent > 1 {
			problems = append(problems, fmt.Sprintf("ship %q: insurance price fraction must be in [0,1] and recovery percentages must be in (0,1]", value.ID))
		}
		problems = append(problems, validateVisual("ship", value.ID, value.Visual)...)
		variations := make(map[string]struct{}, len(value.VisualVariations))
		for variationIndex, variation := range value.VisualVariations {
			checkID(fmt.Sprintf("ship %q visual variation", value.ID), variation.ID, variations)
			if variation.Name == "" {
				problems = append(problems, fmt.Sprintf("ship %q visual variation %d: name is required", value.ID, variationIndex))
			}
			for uniform, number := range variation.ShaderUniforms {
				if _, known := shipPaletteUniforms[uniform]; !known {
					problems = append(problems, fmt.Sprintf("ship %q visual variation %q: unknown or runtime-only shader uniform %q", value.ID, variation.ID, uniform))
				}
				if math.IsNaN(number) || math.IsInf(number, 0) {
					problems = append(problems, fmt.Sprintf("ship %q visual variation %q: shader uniform %q must be finite", value.ID, variation.ID, uniform))
				}
			}
		}
		if len(value.VisualVariations) == 0 {
			problems = append(problems, fmt.Sprintf("ship %q: at least one visual_variation is required", value.ID))
		} else if _, exists := variations[value.DefaultVisualVariationID]; !exists {
			problems = append(problems, fmt.Sprintf("ship %q: default_visual_variation_id %q must name an authored visual variation", value.ID, value.DefaultVisualVariationID))
		}
	}
	for _, value := range public.Biomes {
		checkID("biome", value.ID, biomes)
		if value.Name == "" || value.ExplorationSignificance == "" || value.Radiation < 0 || value.RadiationDamagePerSecond < 0 || value.MinDistance < 0 || value.MaxDistance <= value.MinDistance || value.ArcDegrees <= 0 || value.ArcDegrees > 360 {
			problems = append(problems, fmt.Sprintf("biome %q: name, exploration_significance, valid distance bounds, non-negative radiation, and arc_degrees in (0,360] are required", value.ID))
		}
		if value.Radiation > 0 && value.RadiationDamagePerSecond <= 0 {
			problems = append(problems, fmt.Sprintf("biome %q: harmful radiation requires positive radiation_damage_per_second", value.ID))
		}
		problems = append(problems, validateVisual("biome", value.ID, value.Background)...)
	}
	checkID("world", public.World.ID, make(map[string]struct{}))
	checkID("station", public.World.StationID, make(map[string]struct{}))
	if public.World.StationName == "" || public.World.SafeZoneRadius <= 0 {
		problems = append(problems, "world: station_name and positive safe_zone_radius are required")
	}
	generation := public.World.AsteroidFieldGeneration
	generationNumbers := []float64{
		generation.PlacementMarginRatio,
		generation.MinimumSeparationRatio,
		generation.BeltAsteroidRatio,
		generation.BeltLengthRatio,
		generation.BeltThicknessRatio,
		generation.StaticWeight,
		generation.OrbitalWeight,
	}
	finiteGeneration := true
	for _, number := range generationNumbers {
		if math.IsNaN(number) || math.IsInf(number, 0) {
			finiteGeneration = false
			break
		}
	}
	if !finiteGeneration {
		problems = append(problems, "world asteroid_field_generation: ratios and weights must be finite")
	} else {
		if generation.MinAsteroids == 0 || generation.MaxAsteroids < generation.MinAsteroids {
			problems = append(problems, "world asteroid_field_generation: min_asteroids must be positive and no greater than max_asteroids")
		}
		if generation.PlacementMarginRatio < 0 || generation.PlacementMarginRatio >= .5 {
			problems = append(problems, "world asteroid_field_generation: placement_margin_ratio must be in [0,0.5)")
		}
		if generation.MinimumSeparationRatio <= 0 {
			problems = append(problems, "world asteroid_field_generation: minimum_separation_ratio must be positive")
		}
		if generation.BeltAsteroidRatio < 0 || generation.BeltAsteroidRatio > 1 {
			problems = append(problems, "world asteroid_field_generation: belt_asteroid_ratio must be in [0,1]")
		}
		usable := 1 - 2*generation.PlacementMarginRatio
		if generation.BeltAsteroidRatio > 0 && (generation.BeltLengthRatio <= 0 || generation.BeltLengthRatio > usable) {
			problems = append(problems, "world asteroid_field_generation: positive belt_asteroid_ratio requires belt_length_ratio in (0, usable area]")
		}
		if generation.BeltAsteroidRatio > 0 && (generation.BeltThicknessRatio <= 0 || generation.BeltThicknessRatio >= generation.BeltLengthRatio) {
			problems = append(problems, "world asteroid_field_generation: positive belt_asteroid_ratio requires belt_thickness_ratio in (0, belt_length_ratio)")
		}
		if generation.BeltAsteroidRatio > 0 && math.Hypot(generation.BeltLengthRatio, generation.BeltThicknessRatio) > usable {
			problems = append(problems, "world asteroid_field_generation: belt length and thickness must fit within the placement margin at every orientation")
		}
		if generation.BeltAsteroidRatio > 0 && generation.MinimumSeparationRatio > 0 {
			beltCapacity := (uint64(math.Floor(generation.BeltLengthRatio/generation.MinimumSeparationRatio)) + 1) * (uint64(math.Floor(generation.BeltThicknessRatio/generation.MinimumSeparationRatio)) + 1)
			requiredBelt := uint64(math.Ceil(float64(generation.MaxAsteroids) * generation.BeltAsteroidRatio))
			if beltCapacity < requiredBelt {
				problems = append(problems, "world asteroid_field_generation: authored asteroid share cannot fit within the belt at the minimum separation")
			}
		}
		if generation.StaticWeight < 0 || generation.OrbitalWeight < 0 || generation.StaticWeight+generation.OrbitalWeight <= 0 {
			problems = append(problems, "world asteroid_field_generation: motion weights must be non-negative with a positive total")
		}
		axisCapacity := uint64(math.Floor(usable/generation.MinimumSeparationRatio)) + 1
		requiredAxis := uint64(math.Ceil(math.Sqrt(float64(generation.MaxAsteroids))))
		if axisCapacity < requiredAxis {
			problems = append(problems, "world asteroid_field_generation: max_asteroids cannot fit within the placement margin at the minimum separation")
		}
	}
	problems = append(problems, validateVisual("station", public.World.StationID, public.World.StationVisual)...)
	for _, value := range public.AsteroidFamilies {
		checkID("asteroid family", value.ID, families)
		if value.Name == "" {
			problems = append(problems, fmt.Sprintf("asteroid family %q: name is required", value.ID))
		}
		problems = append(problems, validateVisual("asteroid family", value.ID, value.Visual)...)
	}
	for _, biome := range public.Biomes {
		if len(biome.FamilyWeights) == 0 {
			problems = append(problems, fmt.Sprintf("biome %q: at least one asteroid_family weight is required", biome.ID))
		}
		for i, weight := range biome.FamilyWeights {
			if _, exists := families[weight.FamilyID]; !exists || weight.Weight <= 0 {
				problems = append(problems, fmt.Sprintf("biome %q asteroid_family %d: known family_id and positive weight are required", biome.ID, i))
			}
		}
	}
	motionTemplates := make(map[string]int)
	for _, value := range public.Asteroids {
		checkID("asteroid", value.ID, asteroids)
		if _, exists := families[value.FamilyID]; !exists {
			problems = append(problems, fmt.Sprintf("asteroid %q: unknown family_id %q", value.ID, value.FamilyID))
		}
		if value.MaxHP == 0 || value.Resistance <= 0 || value.RespawnSeconds <= 0 {
			problems = append(problems, fmt.Sprintf("asteroid %q: max_hp, resistance, and respawn_seconds must be positive", value.ID))
		}
		values := []float64{value.GenerationWeight, value.SemiMajorAxis, value.SemiMinorAxis, value.PeriodSeconds, value.PhaseRadians}
		for _, number := range values {
			if math.IsNaN(number) || math.IsInf(number, 0) {
				problems = append(problems, fmt.Sprintf("asteroid %q: generation weight and orbit parameters must be finite", value.ID))
				break
			}
		}
		switch value.Motion {
		case "", "static":
			if value.SemiMajorAxis != 0 || value.SemiMinorAxis != 0 || value.PeriodSeconds != 0 || value.PhaseRadians != 0 {
				problems = append(problems, fmt.Sprintf("asteroid %q: static asteroid must omit orbit parameters", value.ID))
			}
		case "orbital":
			if value.SemiMajorAxis <= 0 || value.SemiMinorAxis <= 0 || value.PeriodSeconds <= 0 {
				problems = append(problems, fmt.Sprintf("asteroid %q: orbital asteroid requires positive semi_major_axis, semi_minor_axis, and period_seconds", value.ID))
			}
		default:
			problems = append(problems, fmt.Sprintf("asteroid %q: motion must be static or orbital", value.ID))
		}
		if value.GenerationWeight <= 0 {
			problems = append(problems, fmt.Sprintf("asteroid %q: generation_weight must be positive", value.ID))
		} else {
			motion := value.Motion
			if motion == "" {
				motion = "static"
			}
			motionTemplates[motion]++
		}
	}
	for _, biome := range public.Biomes {
		if (biome.MinAsteroids == 0) != (biome.MaxAsteroids == 0) || (biome.MinAsteroids > 0 && biome.MaxAsteroids < biome.MinAsteroids) {
			problems = append(problems, fmt.Sprintf("biome %q: min_asteroids and max_asteroids must both be omitted or define a positive ordered range", biome.ID))
		}
		if biome.MaxAsteroids > 0 {
			usable := 1 - 2*generation.PlacementMarginRatio
			axisCapacity := uint64(math.Floor(usable/generation.MinimumSeparationRatio)) + 1
			requiredAxis := uint64(math.Ceil(math.Sqrt(float64(biome.MaxAsteroids))))
			if axisCapacity < requiredAxis {
				problems = append(problems, fmt.Sprintf("biome %q: max_asteroids cannot fit within the world placement constraints", biome.ID))
			}
			if generation.BeltAsteroidRatio > 0 {
				beltCapacity := (uint64(math.Floor(generation.BeltLengthRatio/generation.MinimumSeparationRatio)) + 1) * (uint64(math.Floor(generation.BeltThicknessRatio/generation.MinimumSeparationRatio)) + 1)
				requiredBelt := uint64(math.Ceil(float64(biome.MaxAsteroids) * generation.BeltAsteroidRatio))
				if beltCapacity < requiredBelt {
					problems = append(problems, fmt.Sprintf("biome %q: authored asteroid share cannot fit within the world belt constraints", biome.ID))
				}
			}
		}
		seenTemplates := make(map[string]struct{}, len(biome.TemplateWeights))
		for index, weight := range biome.TemplateWeights {
			if _, exists := asteroids[weight.TemplateID]; !exists || weight.Weight <= 0 || math.IsNaN(weight.Weight) || math.IsInf(weight.Weight, 0) {
				problems = append(problems, fmt.Sprintf("biome %q asteroid_template %d: known template_id and finite positive weight are required", biome.ID, index))
			}
			if _, duplicate := seenTemplates[weight.TemplateID]; duplicate {
				problems = append(problems, fmt.Sprintf("biome %q: duplicate asteroid_template %q", biome.ID, weight.TemplateID))
			}
			seenTemplates[weight.TemplateID] = struct{}{}
		}
	}
	if generation.StaticWeight > 0 && motionTemplates["static"] == 0 {
		problems = append(problems, "world asteroid_field_generation: positive static_weight requires a static asteroid template")
	}
	if generation.OrbitalWeight > 0 && motionTemplates["orbital"] == 0 {
		problems = append(problems, "world asteroid_field_generation: positive orbital_weight requires an orbital asteroid template")
	}
	for _, value := range public.Resources {
		checkID("resource", value.ID, resources)
		if value.Name == "" || value.CreditValue == 0 {
			problems = append(problems, fmt.Sprintf("resource %q: name and positive credit_value are required", value.ID))
		}
		problems = append(problems, validateVisual("resource", value.ID, value.Icon)...)
	}
	for _, value := range public.Achievements {
		checkID("achievement", value.ID, achievements)
		if value.Name == "" || value.Description == "" {
			problems = append(problems, fmt.Sprintf("achievement %q: name and description are required", value.ID))
		}
		problems = append(problems, validateVisual("achievement", value.ID, value.Icon)...)
		switch value.Condition {
		case "discoveries", "expeditions", "credits_earned", "ships_collected", "deaths", "furthest_expedition", "largest_cargo_haul":
		default:
			problems = append(problems, fmt.Sprintf("achievement %q: unsupported condition %q", value.ID, value.Condition))
		}
		if value.Threshold == 0 {
			problems = append(problems, fmt.Sprintf("achievement %q: threshold must be positive", value.ID))
		}
	}
	for _, value := range public.Ships {
		if value.RequiredAchievementID != "" {
			if _, ok := achievements[value.RequiredAchievementID]; !ok {
				problems = append(problems, fmt.Sprintf("ship %q: unknown required_achievement_id %q", value.ID, value.RequiredAchievementID))
			}
		}
	}
	if len(ships) == 0 || len(biomes) == 0 || len(families) == 0 || len(asteroids) == 0 || len(resources) == 0 || len(achievements) == 0 {
		problems = append(problems, "public content must define at least one ship, biome, asteroid family, asteroid, resource, and achievement")
	}
	lootFamilies := make(map[string]string)
	for id, table := range lootTables {
		if !stableID.MatchString(id) {
			problems = append(problems, fmt.Sprintf("loot table id %q must match %s", id, stableID))
		}
		if _, exists := families[table.AsteroidFamilyID]; !exists {
			problems = append(problems, fmt.Sprintf("loot table %q: unknown asteroid_family_id %q", id, table.AsteroidFamilyID))
		}
		if previous, exists := lootFamilies[table.AsteroidFamilyID]; exists {
			problems = append(problems, fmt.Sprintf("loot tables %q and %q both target asteroid family %q", previous, id, table.AsteroidFamilyID))
		} else {
			lootFamilies[table.AsteroidFamilyID] = id
		}
		if len(table.Entries) == 0 {
			problems = append(problems, fmt.Sprintf("loot table %q: at least one entry is required", id))
		}
		for i, entry := range table.Entries {
			if _, exists := resources[entry.ResourceID]; !exists {
				problems = append(problems, fmt.Sprintf("loot table %q entry %d: unknown resource_id %q", id, i, entry.ResourceID))
			}
			if entry.Weight <= 0 {
				problems = append(problems, fmt.Sprintf("loot table %q entry %d: weight must be positive", id, i))
			}
		}
	}
	if len(lootTables) == 0 {
		problems = append(problems, "server content must define at least one hidden loot table")
	}
	for _, asteroid := range public.Asteroids {
		if _, exists := lootFamilies[asteroid.FamilyID]; !exists {
			problems = append(problems, fmt.Sprintf("asteroid %q: family %q has no hidden loot table", asteroid.ID, asteroid.FamilyID))
		}
	}
	for _, biome := range public.Biomes {
		for _, weight := range biome.FamilyWeights {
			if _, exists := lootFamilies[weight.FamilyID]; !exists {
				problems = append(problems, fmt.Sprintf("biome %q: generated asteroid family %q has no hidden loot table", biome.ID, weight.FamilyID))
			}
		}
	}
	return problems
}

func validateVisual(kind, id, path string) []string {
	if path == "" {
		return []string{fmt.Sprintf("%s %q: visual reference is required", kind, id)}
	}
	clean := filepath.Clean(filepath.FromSlash(path))
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return []string{fmt.Sprintf("%s %q: visual reference %q must stay beneath the asset root", kind, id, path)}
	}
	return nil
}

func missingVisuals(public Public, assetRoot string) []string {
	refs := make(map[string]struct{})
	for _, v := range public.Ships {
		refs[v.Visual] = struct{}{}
	}
	for _, v := range public.Biomes {
		refs[v.Background] = struct{}{}
	}
	for _, v := range public.AsteroidFamilies {
		refs[v.Visual] = struct{}{}
	}
	for _, v := range public.Resources {
		refs[v.Icon] = struct{}{}
	}
	for _, v := range public.Achievements {
		refs[v.Icon] = struct{}{}
	}
	refs[public.World.StationVisual] = struct{}{}
	paths := make([]string, 0, len(refs))
	for path := range refs {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	var warnings []string
	for _, path := range paths {
		info, err := os.Stat(filepath.Join(assetRoot, filepath.FromSlash(path)))
		if errors.Is(err, os.ErrNotExist) || err != nil || info.IsDir() {
			warnings = append(warnings, fmt.Sprintf("missing visual reference %q; client will use explicit placeholder", path))
		}
	}
	return warnings
}
