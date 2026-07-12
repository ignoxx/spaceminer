package client

import (
	"time"

	"github.com/ignoxx/spaceminer/internal/mining"
	"github.com/ignoxx/spaceminer/internal/movement"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

// AsteroidPosition evaluates the same absolute-time ellipse used by the
// authoritative server. No per-tick position messages are required.
func AsteroidPosition(state *spaceminerpb.AsteroidState, serverTime time.Time) movement.Point {
	if state == nil {
		return movement.Point{}
	}
	if orbit := state.GetOrbit(); orbit != nil && orbit.GetCenter() != nil {
		return (mining.Orbit{
			Center: movement.Dequantize(orbit.Center.X, orbit.Center.Y), SemiMajorAxis: orbit.SemiMajorAxis,
			SemiMinorAxis: orbit.SemiMinorAxis, Period: time.Duration(orbit.PeriodSeconds * float64(time.Second)), PhaseRadians: orbit.PhaseRadians,
		}).PositionAt(serverTime)
	}
	if state.GetPosition() == nil {
		return movement.Point{}
	}
	return movement.Dequantize(state.Position.X, state.Position.Y)
}

// PredictedAsteroidPosition advances from the server-time anchor carried by
// the last asteroid state using only local elapsed time.
func PredictedAsteroidPosition(state *spaceminerpb.AsteroidState, receivedAt, now time.Time) movement.Point {
	serverTime := time.UnixMilli(state.GetServerTimeMillis()).Add(now.Sub(receivedAt))
	return AsteroidPosition(state, serverTime)
}
