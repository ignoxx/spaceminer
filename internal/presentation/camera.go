package presentation

import "github.com/ignoxx/spaceminer/internal/movement"

// Camera is a direct-follow view of the universe. Scale is screen pixels per
// game unit; the MVP connected view intentionally has no easing or effects.
type Camera struct {
	Center         movement.Point
	ViewportWidth  float64
	ViewportHeight float64
	Scale          float64
}

func NewCamera(center movement.Point, width, height float64) Camera {
	return Camera{Center: center, ViewportWidth: width, ViewportHeight: height, Scale: 1}
}

func (c Camera) WorldToScreen(world movement.Point) Point {
	return Point{
		X: float32((world.X-c.Center.X)*c.Scale + c.ViewportWidth/2),
		Y: float32((world.Y-c.Center.Y)*c.Scale + c.ViewportHeight/2),
	}
}

func (c Camera) ScreenToWorld(screen Point) movement.Point {
	return movement.Point{
		X: (float64(screen.X)-c.ViewportWidth/2)/c.Scale + c.Center.X,
		Y: (float64(screen.Y)-c.ViewportHeight/2)/c.Scale + c.Center.Y,
	}
}
