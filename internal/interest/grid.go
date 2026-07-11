// Package interest provides the server-side spatial candidate index used by
// connection interest sets. Exact relevance remains the caller's decision.
package interest

import (
	"math"

	"github.com/ignoxx/spaceminer/internal/movement"
)

type cell struct{ x, y int64 }

// Grid indexes every entity without imposing a per-cell or query result cap.
type Grid struct {
	cellSize float64
	cells    map[cell]map[string]struct{}
	entity   map[string]cell
}

func NewGrid(cellSize float64) *Grid {
	return &Grid{cellSize: cellSize, cells: make(map[cell]map[string]struct{}), entity: make(map[string]cell)}
}

func (g *Grid) Upsert(id string, position movement.Point) {
	next := g.cellFor(position)
	if previous, exists := g.entity[id]; exists {
		if previous == next {
			return
		}
		delete(g.cells[previous], id)
		if len(g.cells[previous]) == 0 {
			delete(g.cells, previous)
		}
	}
	entities := g.cells[next]
	if entities == nil {
		entities = make(map[string]struct{})
		g.cells[next] = entities
	}
	entities[id] = struct{}{}
	g.entity[id] = next
}

func (g *Grid) Remove(id string) {
	occupied, exists := g.entity[id]
	if !exists {
		return
	}
	delete(g.entity, id)
	delete(g.cells[occupied], id)
	if len(g.cells[occupied]) == 0 {
		delete(g.cells, occupied)
	}
}

// Candidates returns every entity in a cell touched by the query square. The
// caller must perform an exact-distance check against the circular radius.
func (g *Grid) Candidates(center movement.Point, radius float64) []string {
	min := g.cellFor(movement.Point{X: center.X - radius, Y: center.Y - radius})
	max := g.cellFor(movement.Point{X: center.X + radius, Y: center.Y + radius})
	result := make([]string, 0)
	for y := min.y; y <= max.y; y++ {
		for x := min.x; x <= max.x; x++ {
			for id := range g.cells[cell{x: x, y: y}] {
				result = append(result, id)
			}
		}
	}
	return result
}

func (g *Grid) cellFor(position movement.Point) cell {
	return cell{x: int64(math.Floor(position.X / g.cellSize)), y: int64(math.Floor(position.Y / g.cellSize))}
}
