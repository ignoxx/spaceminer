// Package movement contains the shared, renderer-independent flight math.
package movement

import (
	"math"
	"time"
)

const UnitsPerWireUnit = 10.0

type Point struct{ X, Y float64 }

type State struct {
	Position    Point
	Destination Point
	Speed       float64
	UpdatedAt   time.Time
}

func (s State) At(now time.Time) State {
	if !now.After(s.UpdatedAt) || s.Speed <= 0 {
		return s
	}
	dx, dy := s.Destination.X-s.Position.X, s.Destination.Y-s.Position.Y
	distance := math.Hypot(dx, dy)
	travel := s.Speed * now.Sub(s.UpdatedAt).Seconds()
	if distance == 0 || travel >= distance {
		s.Position, s.Speed, s.UpdatedAt = s.Destination, 0, now
		return s
	}
	s.Position.X += dx / distance * travel
	s.Position.Y += dy / distance * travel
	s.UpdatedAt = now
	return s
}

func Quantize(p Point) (int32, int32) {
	return int32(math.Round(p.X * UnitsPerWireUnit)), int32(math.Round(p.Y * UnitsPerWireUnit))
}

func Dequantize(x, y int32) Point {
	return Point{X: float64(x) / UnitsPerWireUnit, Y: float64(y) / UnitsPerWireUnit}
}
