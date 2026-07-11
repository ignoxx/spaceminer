package client

import (
	"math"
	"time"

	"github.com/ignoxx/spaceminer/internal/movement"
)

const (
	ModerateCorrectionDistance = 2.0
	SevereCorrectionDistance   = 20.0
)

type Flight struct{ State movement.State }

func (f *Flight) Predict(destination movement.Point, speed float64, now time.Time) {
	f.State = f.State.At(now)
	f.State.Destination, f.State.Speed, f.State.UpdatedAt = destination, speed, now
}

func (f *Flight) Correct(authoritative movement.State, now time.Time) {
	local := f.State.At(now)
	server := authoritative.At(now)
	errorDistance := math.Hypot(local.Position.X-server.Position.X, local.Position.Y-server.Position.Y)
	switch {
	case errorDistance >= SevereCorrectionDistance || server.Speed == 0:
		f.State = server
	case errorDistance >= ModerateCorrectionDistance:
		local.Position.X += (server.Position.X - local.Position.X) * .25
		local.Position.Y += (server.Position.Y - local.Position.Y) * .25
		local.Destination, local.Speed = server.Destination, server.Speed
		f.State = local
	default:
		local.Destination, local.Speed = server.Destination, server.Speed
		f.State = local
	}
}

type DestinationInput struct {
	held            bool
	last            movement.Point
	lastSent        time.Time
	MinimumChange   float64
	MinimumInterval time.Duration
}

func NewDestinationInput() DestinationInput {
	return DestinationInput{MinimumChange: .4, MinimumInterval: 100 * time.Millisecond}
}

// Update captures an empty-world press until release. Once captured, UI/entity
// hover no longer affects destination updates.
func (i *DestinationInput) Update(pressed, down bool, world movement.Point, overInteractive bool, now time.Time) (movement.Point, bool) {
	if pressed && !overInteractive {
		i.held = true
		i.last, i.lastSent = world, now
		return world, true
	}
	if !down {
		i.held = false
		return movement.Point{}, false
	}
	if !i.held || now.Sub(i.lastSent) < i.MinimumInterval {
		return movement.Point{}, false
	}
	return i.send(world, now)
}

func (i *DestinationInput) send(world movement.Point, now time.Time) (movement.Point, bool) {
	if !i.lastSent.IsZero() && math.Hypot(world.X-i.last.X, world.Y-i.last.Y) < i.MinimumChange {
		return movement.Point{}, false
	}
	i.last, i.lastSent = world, now
	return world, true
}
