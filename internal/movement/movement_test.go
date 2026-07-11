package movement

import (
	"testing"
	"time"
)

func TestStateArrivesWithoutDependingOnRenderFrequency(t *testing.T) {
	start := time.Unix(10, 0)
	state := State{Position: Point{}, Destination: Point{X: 10}, Speed: 2, UpdatedAt: start}
	for i := 1; i <= 1000; i++ {
		_ = state.At(start.Add(time.Duration(i) * 5 * time.Millisecond))
	}
	got := state.At(start.Add(5 * time.Second))
	if got.Position != got.Destination || got.Speed != 0 {
		t.Fatalf("arrival = %+v", got)
	}
}

func TestDestinationReplacementAnalyticallyAdvancesFirst(t *testing.T) {
	start := time.Unix(10, 0)
	state := State{Destination: Point{X: 10}, Speed: 2, UpdatedAt: start}.At(start.Add(time.Second))
	state.Destination = Point{X: 2, Y: 10}
	if state.Position != (Point{X: 2}) {
		t.Fatalf("replacement position = %+v", state.Position)
	}
}
