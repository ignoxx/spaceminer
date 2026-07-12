// Package worldcells owns demand materialization for deterministic world cells.
package worldcells

import (
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"math"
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
	MaxHP        uint32
	Resistance   float64
	RespawnDelay time.Duration
}

type Override struct {
	HP        uint32
	RespawnAt time.Time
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
	active    map[Coordinate]*cellState
	asteroids map[string]*mining.Asteroid
	overrides map[string]Override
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
				m.overrides[id] = Override{HP: asteroid.HP, RespawnAt: asteroid.RespawnAt}
			}
			delete(m.asteroids, id)
			change.Unloaded = append(change.Unloaded, asteroid)
		}
		delete(m.active, coordinate)
	}
	return change
}

func (m *Manager) Asteroids() map[string]*mining.Asteroid { return m.asteroids }

func (m *Manager) SetTemplates(templates []Template) {
	m.templates = append([]Template(nil), templates...)
}

func (m *Manager) ActiveCellCount() int { return len(m.active) }

func (m *Manager) materialize(coordinate Coordinate, now time.Time) *cellState {
	state := &cellState{asteroids: make(map[string]*mining.Asteroid)}
	origin := movement.Point{X: float64(coordinate.X) * m.config.CellSize, Y: float64(coordinate.Y) * m.config.CellSize}
	for _, template := range m.templates {
		id := stableEntityID(m.config.Seed, coordinate, template.ID)
		asteroid := &mining.Asteroid{
			ID: id, TemplateID: template.ID, FamilyID: template.FamilyID,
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
	return state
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
	hash := fnv.New64a()
	var value [8]byte
	binary.LittleEndian.PutUint64(value[:], seed)
	_, _ = hash.Write(value[:])
	binary.LittleEndian.PutUint64(value[:], uint64(coordinate.X))
	_, _ = hash.Write(value[:])
	binary.LittleEndian.PutUint64(value[:], uint64(coordinate.Y))
	_, _ = hash.Write(value[:])
	_, _ = hash.Write([]byte(templateID))
	return fmt.Sprintf("asteroid:%016x", hash.Sum64())
}
