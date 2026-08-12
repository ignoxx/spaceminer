// Package worldcells owns demand materialization for deterministic world cells.
package worldcells

import (
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"math"
	"sort"
	"time"

	"github.com/ignoxx/spaceminer/internal/mining"
	"github.com/ignoxx/spaceminer/internal/movement"
)

type Coordinate struct{ X, Y int64 }

type Config struct {
	Seed           uint64
	CellSize       float64
	InterestRadius float64
	PrefetchMargin float64
	UnloadCooldown time.Duration
}

type Template struct {
	ID, FamilyID string
	Position     movement.Point
	Orbit        *mining.Orbit
	Weight       float64
	MaxHP        uint32
	Resistance   float64
	RespawnDelay time.Duration
}

type FamilyWeight struct {
	FamilyID string
	Weight   float64
}

type TemplateWeight struct {
	TemplateID string
	Weight     float64
}

type Biome struct {
	ID, Name, Background, ExplorationSignificance string
	Radiation, RadiationDamagePerSecond           float64
	MinDistance, MaxDistance                      float64
	DirectionDegrees, ArcDegrees                  float64
	MinAsteroids, MaxAsteroids                    uint32
	FamilyWeights                                 []FamilyWeight
	TemplateWeights                               []TemplateWeight
}

type World struct {
	ID, StationID, StationName, StationVisual string
	Station                                   movement.Point
	SafeZoneRadius                            float64
	Generation                                Generation
}

type Generation struct {
	MinAsteroids, MaxAsteroids                   uint32
	PlacementMarginRatio, MinimumSeparationRatio float64
	BeltAsteroidRatio, BeltLengthRatio           float64
	BeltThicknessRatio                           float64
	StaticWeight, OrbitalWeight                  float64
}

type Override struct {
	Coordinate Coordinate
	HP         uint32
	RespawnAt  time.Time
}

type cellState struct {
	asteroids  map[string]*mining.Asteroid
	unneededAt time.Time
}

type Change struct {
	Loaded   []*mining.Asteroid
	Unloaded []*mining.Asteroid
}

type Manager struct {
	config    Config
	templates []Template
	world     World
	biomes    []Biome
	active    map[Coordinate]*cellState
	asteroids map[string]*mining.Asteroid
	overrides map[string]Override
}

// Snapshot captures materialized cells and mutable depletion overrides so a
// restarted world actor can restore the exact asteroid set before demand
// reconciliation creates any new cells.
type Snapshot struct {
	Active    map[Coordinate]CellSnapshot
	Overrides map[string]Override
}

type CellSnapshot struct {
	UnneededAt time.Time
	Asteroids  map[string]mining.Asteroid
}

func New(config Config, templates []Template) *Manager {
	return &Manager{
		config: config, templates: append([]Template(nil), templates...),
		active: make(map[Coordinate]*cellState), asteroids: make(map[string]*mining.Asteroid), overrides: make(map[string]Override),
	}
}

// Reconcile materializes exactly the cells demanded by connected player
// interest plus prefetch, retaining cells through the configured cooldown.
func (m *Manager) Reconcile(players []movement.Point, now time.Time) Change {
	for id, override := range m.overrides {
		if override.HP == 0 && !override.RespawnAt.IsZero() && !now.Before(override.RespawnAt) {
			delete(m.overrides, id)
		}
	}
	demanded := make(map[Coordinate]struct{})
	radius := m.config.InterestRadius + m.config.PrefetchMargin
	for _, player := range players {
		for coordinate := range cellsIntersectingCircle(player, radius, m.config.CellSize) {
			demanded[coordinate] = struct{}{}
		}
	}

	var change Change
	for coordinate := range demanded {
		if state := m.active[coordinate]; state != nil {
			state.unneededAt = time.Time{}
			continue
		}
		state := m.materialize(coordinate, now)
		m.active[coordinate] = state
		for id, asteroid := range state.asteroids {
			m.asteroids[id] = asteroid
			change.Loaded = append(change.Loaded, asteroid)
		}
	}
	for coordinate, state := range m.active {
		if _, needed := demanded[coordinate]; needed {
			continue
		}
		if state.unneededAt.IsZero() {
			state.unneededAt = now.Add(m.config.UnloadCooldown)
		}
		if now.Before(state.unneededAt) {
			continue
		}
		for id, asteroid := range state.asteroids {
			if asteroid.HP == asteroid.MaxHP && asteroid.RespawnAt.IsZero() {
				delete(m.overrides, id)
			} else {
				m.overrides[id] = Override{Coordinate: coordinate, HP: asteroid.HP, RespawnAt: asteroid.RespawnAt}
			}
			delete(m.asteroids, id)
			change.Unloaded = append(change.Unloaded, asteroid)
		}
		delete(m.active, coordinate)
	}
	return change
}

func (m *Manager) Asteroids() map[string]*mining.Asteroid { return m.asteroids }

func (m *Manager) Snapshot() Snapshot {
	snapshot := Snapshot{Active: make(map[Coordinate]CellSnapshot, len(m.active)), Overrides: make(map[string]Override, len(m.overrides))}
	for coordinate, state := range m.active {
		cell := CellSnapshot{UnneededAt: state.unneededAt, Asteroids: make(map[string]mining.Asteroid, len(state.asteroids))}
		for id, asteroid := range state.asteroids {
			cell.Asteroids[id] = cloneAsteroid(*asteroid)
		}
		snapshot.Active[coordinate] = cell
	}
	for id, override := range m.overrides {
		snapshot.Overrides[id] = override
	}
	return snapshot
}

func (s Snapshot) Clone() Snapshot {
	clone := Snapshot{Active: make(map[Coordinate]CellSnapshot, len(s.Active)), Overrides: make(map[string]Override, len(s.Overrides))}
	for coordinate, cell := range s.Active {
		copyCell := CellSnapshot{UnneededAt: cell.UnneededAt, Asteroids: make(map[string]mining.Asteroid, len(cell.Asteroids))}
		for id, asteroid := range cell.Asteroids {
			copyCell.Asteroids[id] = cloneAsteroid(asteroid)
		}
		clone.Active[coordinate] = copyCell
	}
	for id, override := range s.Overrides {
		clone.Overrides[id] = override
	}
	return clone
}

func cloneAsteroid(asteroid mining.Asteroid) mining.Asteroid {
	if asteroid.Orbit != nil {
		orbit := *asteroid.Orbit
		asteroid.Orbit = &orbit
	}
	return asteroid
}

func (m *Manager) Restore(snapshot Snapshot) {
	m.active = make(map[Coordinate]*cellState, len(snapshot.Active))
	m.asteroids = make(map[string]*mining.Asteroid)
	m.overrides = make(map[string]Override, len(snapshot.Overrides))
	for id, override := range snapshot.Overrides {
		m.overrides[id] = override
	}
	for coordinate, cell := range snapshot.Active {
		state := &cellState{asteroids: make(map[string]*mining.Asteroid, len(cell.Asteroids)), unneededAt: cell.UnneededAt}
		for id, asteroid := range cell.Asteroids {
			value := asteroid
			if asteroid.Orbit != nil {
				orbit := *asteroid.Orbit
				value.Orbit = &orbit
			}
			state.asteroids[id] = &value
			m.asteroids[id] = &value
		}
		m.active[coordinate] = state
	}
}

func (m *Manager) SetTemplates(templates []Template) {
	m.templates = append([]Template(nil), templates...)
}

func (m *Manager) SetWorldRules(world World, biomes []Biome) {
	m.world = world
	m.biomes = append([]Biome(nil), biomes...)
}

// RematerializeActive reapplies the current templates and world rules to every
// loaded cell while preserving mutable depletion state by stable entity ID.
// The owning world actor calls this only at a content activation boundary.
func (m *Manager) RematerializeActive(now time.Time) Change {
	change := Change{Loaded: make([]*mining.Asteroid, 0, len(m.asteroids))}
	for coordinate, previous := range m.active {
		next := m.materialize(coordinate, now)
		next.unneededAt = previous.unneededAt
		for id, asteroid := range next.asteroids {
			if old := previous.asteroids[id]; old != nil {
				asteroid.HP = min(old.HP, asteroid.MaxHP)
				asteroid.RespawnAt = old.RespawnAt
				asteroid.Respawn(now)
			}
			m.asteroids[id] = asteroid
			change.Loaded = append(change.Loaded, asteroid)
		}
		for id := range previous.asteroids {
			if next.asteroids[id] == nil {
				change.Unloaded = append(change.Unloaded, previous.asteroids[id])
				delete(m.asteroids, id)
			}
		}
		m.active[coordinate] = next
	}
	return change
}

func (m *Manager) World() World { return m.world }

func (m *Manager) BiomeAt(position movement.Point) (Biome, bool) {
	dx, dy := position.X-m.world.Station.X, position.Y-m.world.Station.Y
	distance := math.Hypot(dx, dy)
	direction := math.Mod(math.Atan2(dy, dx)*180/math.Pi+360, 360)
	for _, biome := range m.biomes {
		if distance < biome.MinDistance || distance >= biome.MaxDistance {
			continue
		}
		delta := math.Abs(math.Mod(direction-biome.DirectionDegrees+540, 360) - 180)
		if biome.ArcDegrees == 360 || delta < biome.ArcDegrees/2 || (delta == biome.ArcDegrees/2 && direction <= biome.DirectionDegrees) {
			return biome, true
		}
	}
	return Biome{}, false
}

func (m *Manager) IsSafe(position movement.Point) bool {
	return math.Hypot(position.X-m.world.Station.X, position.Y-m.world.Station.Y) <= m.world.SafeZoneRadius
}

func (m *Manager) ActiveCellCount() int { return len(m.active) }

func (m *Manager) materialize(coordinate Coordinate, now time.Time) *cellState {
	state := &cellState{asteroids: make(map[string]*mining.Asteroid)}
	origin := movement.Point{X: float64(coordinate.X) * m.config.CellSize, Y: float64(coordinate.Y) * m.config.CellSize}
	center := movement.Point{X: origin.X + m.config.CellSize/2, Y: origin.Y + m.config.CellSize/2}
	biome, exists := m.BiomeAt(center)
	if !exists && len(m.biomes) > 0 {
		m.pruneOrphanedOverrides(coordinate, state)
		return state
	}
	fieldID := stableID("field", m.config.Seed, coordinate, biome.ID)
	if m.world.Generation.MinAsteroids > 0 {
		m.materializeGenerated(state, coordinate, origin, biome, fieldID, now)
		m.pruneOrphanedOverrides(coordinate, state)
		return state
	}
	m.materializeLegacy(state, coordinate, origin, biome, fieldID, now)
	m.pruneOrphanedOverrides(coordinate, state)
	return state
}

func (m *Manager) pruneOrphanedOverrides(coordinate Coordinate, state *cellState) {
	for id, override := range m.overrides {
		if override.Coordinate == coordinate && state.asteroids[id] == nil {
			delete(m.overrides, id)
		}
	}
}

func (m *Manager) materializeLegacy(state *cellState, coordinate Coordinate, origin movement.Point, biome Biome, fieldID string, now time.Time) {
	for _, template := range m.templates {
		id := stableEntityID(m.config.Seed, coordinate, template.ID)
		familyID := selectFamily(m.config.Seed, coordinate, template.ID, biome.FamilyWeights)
		if familyID == "" {
			familyID = template.FamilyID
		}
		asteroid := &mining.Asteroid{
			ID: id, TemplateID: template.ID, FamilyID: familyID, BiomeID: biome.ID, FieldID: fieldID,
			Position: movement.Point{X: origin.X + template.Position.X, Y: origin.Y + template.Position.Y}, CellOrigin: origin,
			MaxHP: template.MaxHP, HP: template.MaxHP, Resistance: template.Resistance, RespawnDelay: template.RespawnDelay,
		}
		if template.Orbit != nil {
			orbit := *template.Orbit
			orbit.Center.X += origin.X
			orbit.Center.Y += origin.Y
			asteroid.Orbit = &orbit
			asteroid.UpdatePosition(now)
		}
		if override, exists := m.overrides[id]; exists {
			asteroid.HP = min(override.HP, asteroid.MaxHP)
			asteroid.RespawnAt = override.RespawnAt
			asteroid.Respawn(now)
		}
		state.asteroids[id] = asteroid
	}
}

func (m *Manager) materializeGenerated(state *cellState, coordinate Coordinate, origin movement.Point, biome Biome, fieldID string, now time.Time) {
	generation := m.world.Generation
	if biome.MinAsteroids > 0 {
		generation.MinAsteroids = biome.MinAsteroids
		generation.MaxAsteroids = biome.MaxAsteroids
	}
	count := generation.MinAsteroids
	if span := generation.MaxAsteroids - generation.MinAsteroids + 1; span > 1 {
		count += uint32(hashValue(m.config.Seed, coordinate, "field:count") % uint64(span))
	}
	positions := generatedPositions(m.config, coordinate, int(count), generation)
	for slot, relative := range positions {
		slotID := fmt.Sprintf("slot-%06d", slot)
		template := selectTemplate(m.config.Seed, coordinate, slotID, m.templates, generation, biome.TemplateWeights)
		if template == nil {
			continue
		}
		// Generated identity belongs to the deterministic field slot, not the
		// currently selected template. Compatible weight changes may replace
		// that slot's template while its mutable depletion state remains.
		id := stableEntityID(m.config.Seed, coordinate, slotID)
		familyID := selectFamily(m.config.Seed, coordinate, slotID, biome.FamilyWeights)
		if familyID == "" {
			familyID = template.FamilyID
		}
		position := movement.Point{X: origin.X + relative.X, Y: origin.Y + relative.Y}
		asteroid := &mining.Asteroid{
			ID: id, TemplateID: template.ID, FamilyID: familyID, BiomeID: biome.ID, FieldID: fieldID,
			Position: position, CellOrigin: origin, MaxHP: template.MaxHP, HP: template.MaxHP,
			Resistance: template.Resistance, RespawnDelay: template.RespawnDelay,
		}
		if template.Orbit != nil {
			orbit := *template.Orbit
			orbit.Center = position
			asteroid.Orbit = &orbit
			asteroid.UpdatePosition(now)
		}
		if override, exists := m.overrides[id]; exists {
			asteroid.HP = min(override.HP, asteroid.MaxHP)
			asteroid.RespawnAt = override.RespawnAt
			asteroid.Respawn(now)
		}
		state.asteroids[id] = asteroid
	}
}

func selectTemplate(seed uint64, coordinate Coordinate, salt string, templates []Template, generation Generation, overrides []TemplateWeight) *Template {
	if len(overrides) > 0 {
		var total float64
		for _, override := range overrides {
			total += override.Weight
		}
		if total <= 0 {
			return nil
		}
		choice := unitHash(seed, coordinate, salt+":template") * total
		for _, override := range overrides {
			if choice < override.Weight {
				for i := range templates {
					if templates[i].ID == override.TemplateID {
						return &templates[i]
					}
				}
				return nil
			}
			choice -= override.Weight
		}
		return nil
	}
	motionChoice := unitHash(seed, coordinate, salt+":motion") * (generation.StaticWeight + generation.OrbitalWeight)
	wantOrbital := motionChoice >= generation.StaticWeight
	var total float64
	for i := range templates {
		if (templates[i].Orbit != nil) == wantOrbital {
			total += templates[i].Weight
		}
	}
	if total <= 0 {
		return nil
	}
	choice := unitHash(seed, coordinate, salt+":template") * total
	for i := range templates {
		if (templates[i].Orbit != nil) != wantOrbital {
			continue
		}
		if choice < templates[i].Weight {
			return &templates[i]
		}
		choice -= templates[i].Weight
	}
	return nil
}

func generatedPositions(config Config, coordinate Coordinate, count int, generation Generation) []movement.Point {
	if generation.BeltAsteroidRatio <= 0 || count < 2 {
		return generatedUniformPositions(config, coordinate, count, generation, nil)
	}
	beltCount := int(math.Round(float64(count) * generation.BeltAsteroidRatio))
	beltCount = max(2, min(beltCount, count))
	positions, ok := generatedBeltPositions(config, coordinate, beltCount, generation)
	if !ok {
		return generatedGridPositions(config, coordinate, count, generation)
	}
	positions = generatedUniformPositions(config, coordinate, count-beltCount, generation, positions)
	if len(positions) != count {
		return generatedGridPositions(config, coordinate, count, generation)
	}
	return positions
}

func generatedBeltPositions(config Config, coordinate Coordinate, count int, generation Generation) ([]movement.Point, bool) {
	margin := generation.PlacementMarginRatio * config.CellSize
	separation := generation.MinimumSeparationRatio * config.CellSize
	usable := config.CellSize - 2*margin
	length := generation.BeltLengthRatio * config.CellSize
	thickness := generation.BeltThicknessRatio * config.CellSize
	angle := unitHash(config.Seed, coordinate, "belt:angle") * 2 * math.Pi
	tangentX, tangentY := math.Cos(angle), math.Sin(angle)
	normalX, normalY := -tangentY, tangentX
	halfWidth := math.Abs(tangentX)*length/2 + math.Abs(normalX)*thickness/2
	halfHeight := math.Abs(tangentY)*length/2 + math.Abs(normalY)*thickness/2
	center := movement.Point{X: config.CellSize / 2, Y: config.CellSize / 2}
	if slack := usable/2 - halfWidth; slack > 0 {
		center.X += (unitHash(config.Seed, coordinate, "belt:center:x")*2 - 1) * slack
	}
	if slack := usable/2 - halfHeight; slack > 0 {
		center.Y += (unitHash(config.Seed, coordinate, "belt:center:y")*2 - 1) * slack
	}

	positions := make([]movement.Point, 0, count)
	for slot := 0; slot < count; slot++ {
		accepted := false
		for attempt := 0; attempt < 256; attempt++ {
			salt := fmt.Sprintf("belt:%06d:position:%03d", slot, attempt)
			along := (unitHash(config.Seed, coordinate, salt+":along") - .5) * length
			// Averaging two samples keeps most asteroids near the belt's spine
			// while retaining a few wider, natural-looking outliers.
			across := (unitHash(config.Seed, coordinate, salt+":across:a") + unitHash(config.Seed, coordinate, salt+":across:b") - 1) * thickness / 2
			candidate := movement.Point{
				X: center.X + tangentX*along + normalX*across,
				Y: center.Y + tangentY*along + normalY*across,
			}
			if candidate.X >= margin && candidate.X <= margin+usable && candidate.Y >= margin && candidate.Y <= margin+usable && separated(candidate, positions, separation) {
				positions = append(positions, candidate)
				accepted = true
				break
			}
		}
		if !accepted {
			return nil, false
		}
	}
	return positions, true
}

func generatedUniformPositions(config Config, coordinate Coordinate, count int, generation Generation, positions []movement.Point) []movement.Point {
	margin := generation.PlacementMarginRatio * config.CellSize
	separation := generation.MinimumSeparationRatio * config.CellSize
	usable := config.CellSize - 2*margin
	positions = append([]movement.Point(nil), positions...)
	for slot := 0; slot < count; slot++ {
		accepted := false
		for attempt := 0; attempt < 256; attempt++ {
			salt := fmt.Sprintf("scatter:%06d:position:%03d", slot, attempt)
			candidate := movement.Point{
				X: margin + unitHash(config.Seed, coordinate, salt+":x")*usable,
				Y: margin + unitHash(config.Seed, coordinate, salt+":y")*usable,
			}
			if separated(candidate, positions, separation) {
				positions = append(positions, candidate)
				accepted = true
				break
			}
		}
		if !accepted {
			return positions
		}
	}
	return positions
}

func generatedGridPositions(config Config, coordinate Coordinate, count int, generation Generation) []movement.Point {
	margin := generation.PlacementMarginRatio * config.CellSize
	separation := generation.MinimumSeparationRatio * config.CellSize
	usable := config.CellSize - 2*margin
	axisCount := int(math.Floor(usable/separation)) + 1
	candidates := make([]movement.Point, 0, axisCount*axisCount)
	for y := 0; y < axisCount; y++ {
		for x := 0; x < axisCount; x++ {
			candidates = append(candidates, movement.Point{X: margin + float64(x)*separation, Y: margin + float64(y)*separation})
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		left := hashValue(config.Seed, coordinate, fmt.Sprintf("grid:%f:%f", candidates[i].X, candidates[i].Y))
		right := hashValue(config.Seed, coordinate, fmt.Sprintf("grid:%f:%f", candidates[j].X, candidates[j].Y))
		if left == right {
			if candidates[i].Y == candidates[j].Y {
				return candidates[i].X < candidates[j].X
			}
			return candidates[i].Y < candidates[j].Y
		}
		return left < right
	})
	if count > len(candidates) {
		count = len(candidates)
	}
	return candidates[:count]
}

func separated(candidate movement.Point, positions []movement.Point, minimum float64) bool {
	for _, position := range positions {
		if math.Hypot(candidate.X-position.X, candidate.Y-position.Y) < minimum {
			return false
		}
	}
	return true
}

func selectFamily(seed uint64, coordinate Coordinate, salt string, weights []FamilyWeight) string {
	var total float64
	for _, weight := range weights {
		total += weight.Weight
	}
	if total <= 0 {
		return ""
	}
	choice := unitHash(seed, coordinate, salt+":family") * total
	for _, weight := range weights {
		if choice < weight.Weight {
			return weight.FamilyID
		}
		choice -= weight.Weight
	}
	return weights[len(weights)-1].FamilyID
}

func unitHash(seed uint64, coordinate Coordinate, salt string) float64 {
	return float64(hashValue(seed, coordinate, salt)>>11) / float64(uint64(1)<<53)
}

func cellsIntersectingCircle(center movement.Point, radius, size float64) map[Coordinate]struct{} {
	result := make(map[Coordinate]struct{})
	minX := int64(math.Floor(math.Nextafter(center.X-radius, math.Inf(-1)) / size))
	maxX := int64(math.Floor((center.X + radius) / size))
	minY := int64(math.Floor(math.Nextafter(center.Y-radius, math.Inf(-1)) / size))
	maxY := int64(math.Floor((center.Y + radius) / size))
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			left, right := float64(x)*size, float64(x+1)*size
			top, bottom := float64(y)*size, float64(y+1)*size
			dx := math.Max(math.Max(left-center.X, 0), center.X-right)
			dy := math.Max(math.Max(top-center.Y, 0), center.Y-bottom)
			if math.Hypot(dx, dy) <= radius {
				result[Coordinate{X: x, Y: y}] = struct{}{}
			}
		}
	}
	return result
}

func stableEntityID(seed uint64, coordinate Coordinate, templateID string) string {
	return fmt.Sprintf("asteroid:%016x", hashValue(seed, coordinate, templateID))
}

func stableID(prefix string, seed uint64, coordinate Coordinate, salt string) string {
	return fmt.Sprintf("%s:%016x", prefix, hashValue(seed, coordinate, salt))
}

func hashValue(seed uint64, coordinate Coordinate, salt string) uint64 {
	hash := fnv.New64a()
	var value [8]byte
	binary.LittleEndian.PutUint64(value[:], seed)
	_, _ = hash.Write(value[:])
	binary.LittleEndian.PutUint64(value[:], uint64(coordinate.X))
	_, _ = hash.Write(value[:])
	binary.LittleEndian.PutUint64(value[:], uint64(coordinate.Y))
	_, _ = hash.Write(value[:])
	_, _ = hash.Write([]byte(salt))
	return hash.Sum64()
}
