package ebitenapp

import (
	"testing"

	"github.com/ignoxx/spaceminer/internal/exploration"
)

func TestMapTileBucketSizeBoundsFarZoomWork(t *testing.T) {
	area := rectangle{width: 900, height: 500}
	if got := mapTileBucketSize(20, 250, 500, area); got != 1 {
		t.Fatalf("near map bucket size = %d, want 1", got)
	}
	if got := mapTileBucketSize(10000, 250, 2_000_000, area); got < 67 {
		t.Fatalf("far map bucket size = %d, want at least 67 tiles per cell", got)
	}
}

func TestGroupedMapTilesHandlesNegativeCoordinatesAndBudget(t *testing.T) {
	tiles := map[exploration.Tile]struct{}{
		{X: -1, Y: -1}: {}, {X: -2, Y: -2}: {}, {X: 0, Y: 0}: {}, {X: 1, Y: 1}: {}, {X: 2, Y: 2}: {},
	}
	groups := groupedMapTiles(tiles, 2)
	if len(groups) != 3 {
		t.Fatalf("groups = %v, want 3 cells", groups)
	}
	if groups[0] != (exploration.Tile{X: -1, Y: -1}) {
		t.Fatalf("negative bucket = %+v, want (-1,-1)", groups[0])
	}
	sparse := make(map[exploration.Tile]struct{}, mapTileRenderBudget+1)
	for i := 0; i < mapTileRenderBudget+1; i++ {
		sparse[exploration.Tile{X: int64(i) * 10000, Y: int64(i) * -10000}] = struct{}{}
	}
	bucketSize, bounded := boundedMapTileGroups(sparse, 1)
	if len(bounded) > mapTileRenderBudget || bucketSize <= 1 {
		t.Fatalf("sparse map plan = bucket %d, groups %d; want bounded coarsening", bucketSize, len(bounded))
	}
}
