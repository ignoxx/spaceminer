package client

import (
	"testing"
	"time"

	"github.com/ignoxx/spaceminer/internal/mining"
	"github.com/ignoxx/spaceminer/internal/movement"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

func TestAsteroidPositionMatchesAuthoritativeAbsoluteTimeOrbit(t *testing.T) {
	now := time.Unix(1234, 0)
	orbit := mining.Orbit{Center: movement.Point{X: 12, Y: -8}, SemiMajorAxis: 40, SemiMinorAxis: 10, Period: 30 * time.Second, PhaseRadians: .4}
	state := &spaceminerpb.AsteroidState{Orbit: &spaceminerpb.OrbitParameters{
		Center: &spaceminerpb.QuantizedPoint{X: 120, Y: -80}, SemiMajorAxis: 40, SemiMinorAxis: 10, PeriodSeconds: 30, PhaseRadians: .4,
	}}
	if got, want := AsteroidPosition(state, now), orbit.PositionAt(now); got != want {
		t.Fatalf("client orbit position = %+v, want authoritative %+v", got, want)
	}
}

func TestPredictedAsteroidPositionUsesServerTimeAnchor(t *testing.T) {
	receivedAt := time.Unix(10_000, 0)
	state := &spaceminerpb.AsteroidState{ServerTimeMillis: 2_000, Orbit: &spaceminerpb.OrbitParameters{
		Center: &spaceminerpb.QuantizedPoint{}, SemiMajorAxis: 10, SemiMinorAxis: 5, PeriodSeconds: 8,
	}}
	got := PredictedAsteroidPosition(state, receivedAt, receivedAt.Add(2*time.Second))
	want := (mining.Orbit{SemiMajorAxis: 10, SemiMinorAxis: 5, Period: 8 * time.Second}).PositionAt(time.Unix(4, 0))
	if got != want {
		t.Fatalf("anchored position = %+v, want %+v", got, want)
	}
}
