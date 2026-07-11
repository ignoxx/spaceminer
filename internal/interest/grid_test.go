package interest

import (
	"fmt"
	"testing"

	"github.com/ignoxx/spaceminer/internal/movement"
)

func TestCandidatesCrossPositiveAndNegativeCellBoundaries(t *testing.T) {
	grid := NewGrid(100)
	grid.Upsert("negative", movement.Point{X: -0.1})
	grid.Upsert("positive", movement.Point{X: 100.1})
	grid.Upsert("outside", movement.Point{X: 201})

	got := make(map[string]bool)
	for _, id := range grid.Candidates(movement.Point{X: 50}, 51) {
		got[id] = true
	}
	if !got["negative"] || !got["positive"] || got["outside"] {
		t.Fatalf("boundary candidates = %v", got)
	}
}

func TestCandidatesDoNotCapColocatedEntities(t *testing.T) {
	grid := NewGrid(100)
	const count = 1000
	for i := 0; i < count; i++ {
		grid.Upsert(fmt.Sprintf("ship:%d", i), movement.Point{})
	}
	if got := len(grid.Candidates(movement.Point{}, 10)); got != count {
		t.Fatalf("colocated candidates = %d, want %d", got, count)
	}
}

func TestUpsertMovesEntityBetweenCellsAndRemoveDeletesIt(t *testing.T) {
	grid := NewGrid(10)
	grid.Upsert("ship", movement.Point{})
	grid.Upsert("ship", movement.Point{X: 25})
	if got := grid.Candidates(movement.Point{}, 1); len(got) != 0 {
		t.Fatalf("old cell candidates = %v", got)
	}
	grid.Remove("ship")
	if got := grid.Candidates(movement.Point{X: 25}, 1); len(got) != 0 {
		t.Fatalf("removed candidates = %v", got)
	}
}
