package ebitenapp

import (
	"math"
	"sort"

	"github.com/ignoxx/spaceminer/internal/exploration"
)

const mapTileRenderBudget = 720

// mapTileBucketSize chooses a level of detail before any draw calls are
// issued. At a far zoom a single authored tile can be sub-pixel wide; drawing
// every one preserves no useful information and makes a large personal map
// dominate the frame. Coarse cells preserve the explored silhouette while
// bounding both draw submissions and the retained render plan.
func mapTileBucketSize(tileCount int, tileSize, radius float64, area rectangle) int64 {
	if tileCount <= 0 {
		return 1
	}
	bucketSize := int64(1)
	if tileSize > 0 && radius > 0 && area.width > 0 {
		tilePixels := tileSize * float64(area.width) / (2 * radius)
		if tilePixels < 6 {
			bucketSize = int64(math.Ceil(6 / tilePixels))
		}
	}
	if tileCount > mapTileRenderBudget {
		countSize := int64(math.Ceil(math.Sqrt(float64(tileCount) / float64(mapTileRenderBudget))))
		bucketSize = max(bucketSize, countSize)
	}
	return max(1, bucketSize)
}

func mapTileBucketCoordinate(value, bucketSize int64) int64 {
	if bucketSize <= 1 {
		return value
	}
	quotient, remainder := value/bucketSize, value%bucketSize
	if remainder < 0 {
		quotient--
	}
	return quotient
}

func groupedMapTiles(tiles map[exploration.Tile]struct{}, bucketSize int64) []exploration.Tile {
	if bucketSize <= 0 {
		bucketSize = 1
	}
	groups := make(map[exploration.Tile]struct{}, min(len(tiles), mapTileRenderBudget))
	for tile := range tiles {
		groups[exploration.Tile{X: mapTileBucketCoordinate(tile.X, bucketSize), Y: mapTileBucketCoordinate(tile.Y, bucketSize)}] = struct{}{}
	}
	result := make([]exploration.Tile, 0, len(groups))
	for tile := range groups {
		result = append(result, tile)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Y != result[j].Y {
			return result[i].Y < result[j].Y
		}
		return result[i].X < result[j].X
	})
	return result
}

func boundedMapTileGroups(tiles map[exploration.Tile]struct{}, bucketSize int64) (int64, []exploration.Tile) {
	bucketSize = max(1, bucketSize)
	for {
		groups := groupedMapTiles(tiles, bucketSize)
		if len(groups) <= mapTileRenderBudget || len(groups) == 0 {
			return bucketSize, groups
		}
		bucketSize *= 2
	}
}
