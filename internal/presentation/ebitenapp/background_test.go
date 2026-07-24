package ebitenapp

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/ignoxx/spaceminer/internal/session"
)

func TestSpaceBackgroundShaderCompiles(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "..", "assets", filepath.FromSlash(SpaceBackgroundShaderPath)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ebiten.NewShader(source); err != nil {
		t.Fatalf("compile space background shader: %v", err)
	}
}

func TestMVPBiomesHaveDistinctStableBackgroundPalettes(t *testing.T) {
	ids := []string{"safe_belt", "crystal_reach", "ember_expanse", "iron_frontier"}
	seen := make(map[backgroundPalette]string)
	for _, id := range ids {
		first := backgroundPaletteFor(session.BiomeDefinition{ID: id})
		second := backgroundPaletteFor(session.BiomeDefinition{ID: id})
		if !reflect.DeepEqual(first, second) {
			t.Fatalf("%s palette is not stable: %+v != %+v", id, first, second)
		}
		if other := seen[first]; other != "" {
			t.Fatalf("%s and %s share a palette", id, other)
		}
		seen[first] = id
	}
}

func TestBackgroundQualityCyclesAllDetailLevels(t *testing.T) {
	value := backgroundQualityLow
	value = nextBackgroundQuality(value)
	if value != backgroundQualityMedium || backgroundQualityLevel(value) != 1 {
		t.Fatalf("low next = %q level %.0f", value, backgroundQualityLevel(value))
	}
	value = nextBackgroundQuality(value)
	if value != backgroundQualityHigh || backgroundQualityLevel(value) != 2 {
		t.Fatalf("medium next = %q level %.0f", value, backgroundQualityLevel(value))
	}
	if value = nextBackgroundQuality(value); value != backgroundQualityLow || backgroundQualityLevel(value) != 0 {
		t.Fatalf("high next = %q level %.0f", value, backgroundQualityLevel(value))
	}
}

func TestUnknownBiomePaletteUsesBackgroundReferenceAsStableSeed(t *testing.T) {
	a := backgroundPaletteFor(session.BiomeDefinition{ID: "future", Background: "images/a.png"})
	b := backgroundPaletteFor(session.BiomeDefinition{ID: "future", Background: "images/b.png"})
	if reflect.DeepEqual(a, b) {
		t.Fatalf("different authored background references produced the same palette: %+v", a)
	}
}
